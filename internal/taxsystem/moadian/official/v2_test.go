package official

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func testV2Identity(t *testing.T) (*V2Certificate, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 1, 10, 20, 30, 0, time.UTC)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{SerialNumber: "00123456789"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := ParseV2Certificate(key, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}
	return identity, key
}

func TestV2JWSHasCertificateAndValidRS256Signature(t *testing.T) {
	identity, key := testV2Identity(t)
	c := NewV2Client("https://example.invalid", nil)
	c.now = func() time.Time { return time.Date(2026, 9, 1, 10, 20, 30, 0, time.UTC) }
	jws, err := c.signJWS([]byte(`{"nonce":"n","clientId":"A12345"}`), identity)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(jws, ".")
	if len(parts) != 3 {
		t.Fatalf("compact JWS parts=%d", len(parts))
	}
	var header map[string]any
	h, _ := rawBase64.DecodeString(parts[0])
	if err := json.Unmarshal(h, &header); err != nil {
		t.Fatal(err)
	}
	if header["alg"] != "RS256" || header["sigT"] != "2026-09-01T10:20:30Z" {
		t.Fatalf("header=%v", header)
	}
	if len(header["x5c"].([]any)) != 1 {
		t.Fatalf("x5c=%v", header["x5c"])
	}
	sig, _ := rawBase64.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
		t.Fatal(err)
	}
}

func TestV2JWEUsesOAEP256AndGCMCompactSerialization(t *testing.T) {
	identity, _ := testV2Identity(t)
	serverPrivate, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatal(err)
	}
	c := NewV2Client("https://example.invalid", nil)
	jwe, err := c.EncryptInvoice([]byte(`{"header":{},"body":[],"payments":[]}`), identity,
		&ServerKey{ID: "key-1", Key: &serverPrivate.PublicKey})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(jwe, ".")
	if len(parts) != 5 {
		t.Fatalf("compact JWE parts=%d", len(parts))
	}
	headerRaw, _ := rawBase64.DecodeString(parts[0])
	if string(headerRaw) != `{"alg":"RSA-OAEP-256","enc":"A256GCM","kid":"key-1"}` {
		t.Fatalf("header=%s", headerRaw)
	}
	encryptedKey, _ := rawBase64.DecodeString(parts[1])
	key, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, serverPrivate, encryptedKey, nil)
	if err != nil || len(key) != 32 {
		t.Fatalf("decrypt key: %v len=%d", err, len(key))
	}
	iv, _ := rawBase64.DecodeString(parts[2])
	if len(iv) != 12 {
		t.Fatalf("iv len=%d", len(iv))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAuthenticatedV2RequestUsesFreshNonceToken(t *testing.T) {
	identity, _ := testV2Identity(t)
	requests := 0
	hc := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		requests++
		body := `{"nonce":"n","expDate":"x"}`
		if strings.Contains(req.URL.Path, "fiscal-information") {
			if !strings.HasPrefix(req.Header.Get("Authorization"), "Bearer ey") {
				t.Fatalf("authorization=%q", req.Header.Get("Authorization"))
			}
			body = `{"nameTrade":"x","fiscalStatus":"ACTIVE","nationalId":"1","economicCode":"2"}`
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: ioNopCloser(body)}, nil
	})}
	c := NewV2Client("https://tp.example/requestsmanager", hc)
	if _, err := c.FiscalInformationV2(context.Background(), "A12345", "A12345", identity); err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests=%d want nonce + API", requests)
	}
}

func TestSendInvoicesMarksTransportFailureAsDeliveryUncertain(t *testing.T) {
	identity, _ := testV2Identity(t)
	hc := &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "/nonce") {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: ioNopCloser(`{"nonce":"n","expDate":"x"}`)}, nil
		}
		return nil, errors.New("connection reset after write")
	})}
	c := NewV2Client("https://tp.example/requestsmanager", hc)
	packet := V2InvoicePacket{Payload: "jwe"}
	packet.Header.RequestTraceID, packet.Header.FiscalID = "cf019c26-f235-11ed-a05b-0242ac120003", "A12345"
	_, err := c.SendInvoices(context.Background(), "A12345", identity, []V2InvoicePacket{packet})
	var uncertain *DeliveryUncertainError
	if !errors.As(err, &uncertain) {
		t.Fatalf("err=%T %v; want DeliveryUncertainError", err, err)
	}
}

type stringReadCloser struct{ *strings.Reader }

func (stringReadCloser) Close() error       { return nil }
func ioNopCloser(s string) stringReadCloser { return stringReadCloser{strings.NewReader(s)} }

func TestParseV2CertificateRejectsMismatchedKey(t *testing.T) {
	identity, _ := testV2Identity(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	pemCert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: identity.Chain[0].Raw})
	if _, err := ParseV2Certificate(other, string(pemCert)); err == nil {
		t.Fatal("expected mismatch")
	}
}

func TestX5CUsesStandardBase64DER(t *testing.T) {
	identity, _ := testV2Identity(t)
	want := base64.StdEncoding.EncodeToString(identity.Chain[0].Raw)
	if strings.ContainsAny(want, "-_") {
		t.Fatal("x5c must use standard base64")
	}
}

func TestVerifyV2Confirmation(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	header := rawBase64.EncodeToString([]byte(`{"alg":"RS256","sigT":"2026-09-01T10:20:30Z"}`))
	payload := rawBase64.EncodeToString([]byte(`{"referenceNumber":"ref-1","clientId":"A12345","taxId":"A12345X","receivedDate":"2026-09-01T10:20:30Z"}`))
	input := header + "." + payload
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	out, err := VerifyV2Confirmation(input+"."+rawBase64.EncodeToString(sig), &ServerKey{ID: "k", Key: &key.PublicKey})
	if err != nil || out.ReferenceNumber != "ref-1" || out.ClientID != "A12345" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if _, err := VerifyV2Confirmation(input+"."+rawBase64.EncodeToString(append([]byte(nil), sig[:len(sig)-1]...)), &ServerKey{ID: "k", Key: &key.PublicKey}); err == nil {
		t.Fatal("tampered signature accepted")
	}
}

func TestBuildInvoiceV79UsesPercentAndOmitsOrdinaryRegistrationTime(t *testing.T) {
	in := &InvoiceInput{TaxID: "A123450000100000000001", Serial: "0000000001", Issued: time.Unix(1_800_000_000, 0),
		Subject: 1, SellerEconomicCode: "14001234567", BuyerType: 5, Settlement: 1,
		Lines: []InvoiceLine{{ItemCode: "1234567890123", UnitCode: "1627", Name: "x", Quantity: decimal.NewFromInt(2), UnitPrice: decimal.NewFromInt(100), Gross: decimal.NewFromInt(200), VATRate: decimal.NewFromInt(10), VATAmount: decimal.NewFromInt(20)}}}
	raw, err := BuildInvoiceV79(in)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Header   map[string]any   `json:"header"`
		Body     []map[string]any `json:"body"`
		Payments []any            `json:"payments"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if _, exists := out.Header["indati2m"]; exists {
		t.Fatalf("ordinary invoice contains indati2m=%v", out.Header["indati2m"])
	}
	if _, exists := out.Header["insr"]; exists {
		t.Fatalf("ordinary invoice contains insr=%v", out.Header["insr"])
	}
	if _, exists := out.Header["dpvb"]; exists {
		t.Fatalf("ordinary invoice contains unsupported dpvb=%v", out.Header["dpvb"])
	}
	if out.Body[0]["sstid"] != "1234567890123" || out.Body[0]["mu"] != "1627" {
		t.Fatalf("string identifiers missing from body=%v", out.Body[0])
	}
	if out.Body[0]["vra"] != float64(10) || out.Body[0]["fee"] != float64(100) {
		t.Fatalf("body=%v", out.Body[0])
	}
	if out.Payments == nil || len(out.Payments) != 0 {
		t.Fatalf("payments=%v", out.Payments)
	}
}

func TestBuildInvoiceV79LateType2UsesArticle9FieldsAndOmitsSettlementFields(t *testing.T) {
	issued := time.Date(2026, 10, 24, 12, 0, 0, 0, time.FixedZone("Asia/Tehran", 3*60*60+30*60))
	registered := time.Date(2026, 11, 11, 10, 36, 57, 596099000, time.UTC)
	in := &InvoiceInput{TaxID: "A48WWG0000100000000001", Serial: "0000000001", Issued: issued, Registered: registered, SendRule: 1,
		InvoiceType: 2, Pattern: 1, Subject: 1, SellerEconomicCode: "14001234567", BuyerType: 5, Settlement: 1,
		Lines: []InvoiceLine{{ItemCode: "2902437800063", UnitCode: "1613", Name: "x", Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(2376000), Gross: decimal.NewFromInt(2376000), VATRate: decimal.NewFromInt(10), VATAmount: decimal.Zero}}}
	raw, err := BuildInvoiceV79(in)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Header map[string]any   `json:"header"`
		Body   []map[string]any `json:"body"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.Header["insr"] != float64(1) || out.Header["indati2m"] != float64(registered.UnixMilli()) {
		t.Fatalf("article 9 fields=%v", out.Header)
	}
	for _, field := range []string{"setm", "cap", "insp", "dpvb"} {
		if value, exists := out.Header[field]; exists {
			t.Fatalf("type-2 invoice contains %s=%v", field, value)
		}
	}
	if out.Body[0]["vra"] != float64(10) {
		t.Fatalf("vra=%v", out.Body[0]["vra"])
	}
	if out.Body[0]["vam"] != float64(237600) || out.Body[0]["tsstam"] != float64(2613600) || out.Header["tvam"] != float64(237600) || out.Header["tbill"] != float64(2613600) {
		t.Fatalf("calculated VAT totals: header=%v body=%v", out.Header, out.Body[0])
	}
}

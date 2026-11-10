package official

// پیاده سازی پروتکل requestsmanager API v2 بر اساس RC_TICS.IS v1.6.
// این پروتکل با self-tsp قدیمی متفاوت است: هر درخواست احرازشده nonce و JWT
// یک بارمصرف دارد و هر صورتحساب ابتدا JWS و سپس JWE می شود.

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const DefaultV2BaseURL = "https://tp.tax.gov.ir/requestsmanager/"

var rawBase64 = base64.RawURLEncoding

type V2Client struct {
	base string
	http *http.Client
	now  func() time.Time
	rand io.Reader
}

func NewV2Client(baseURL string, hc *http.Client) *V2Client {
	if baseURL == "" {
		baseURL = DefaultV2BaseURL
	}
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	if hc == nil {
		hc = &http.Client{Timeout: 45 * time.Second}
	}
	return &V2Client{base: baseURL, http: hc, now: time.Now, rand: rand.Reader}
}

type V2Certificate struct {
	Signer crypto.Signer
	Chain  []*x509.Certificate
}

func ParseV2Certificate(signer crypto.Signer, pemChain string) (*V2Certificate, error) {
	chain, rest := []*x509.Certificate{}, []byte(strings.TrimSpace(pemChain))
	for len(rest) > 0 {
		block, next := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = next
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("گواهی X.509 خوانده نشد: %w", err)
		}
		chain = append(chain, cert)
	}
	if signer == nil || len(chain) == 0 {
		return nil, errors.New("کلید خصوصی و گواهی امضای X.509 برای API نسخه ۲ الزامی است")
	}
	certKey, ok := chain[0].PublicKey.(*rsa.PublicKey)
	signerKey, okSigner := signer.Public().(*rsa.PublicKey)
	if !ok || !okSigner || certKey.N.Cmp(signerKey.N) != 0 || certKey.E != signerKey.E {
		return nil, errors.New("گواهی امضا با کلید خصوصی تطابق ندارد")
	}
	return &V2Certificate{Signer: signer, Chain: chain}, nil
}

type v2ProtectedHeader struct {
	Algorithm string   `json:"alg"`
	X5C       []string `json:"x5c"`
	SigT      string   `json:"sigT"`
	Critical  []string `json:"crit"`
}

func (c *V2Client) signJWS(payload []byte, identity *V2Certificate) (string, error) {
	x5c := make([]string, 0, len(identity.Chain))
	for _, cert := range identity.Chain {
		x5c = append(x5c, base64.StdEncoding.EncodeToString(cert.Raw))
	}
	header, err := json.Marshal(v2ProtectedHeader{Algorithm: "RS256", X5C: x5c,
		SigT: c.now().UTC().Format("2006-01-02T15:04:05Z"), Critical: []string{"sigT"}})
	if err != nil {
		return "", err
	}
	input := rawBase64.EncodeToString(header) + "." + rawBase64.EncodeToString(payload)
	digest := sha256.Sum256([]byte(input))
	sig, err := identity.Signer.Sign(c.rand, digest[:], crypto.SHA256)
	if err != nil {
		return "", err
	}
	return input + "." + rawBase64.EncodeToString(sig), nil
}

type Nonce struct {
	Value   string `json:"nonce"`
	ExpDate string `json:"expDate"`
}

func (c *V2Client) Nonce(ctx context.Context, ttl int) (*Nonce, error) {
	if ttl < 10 || ttl > 200 {
		ttl = 30
	}
	var out Nonce
	if err := c.request(ctx, http.MethodGet, "api/v2/nonce?timeToLive="+strconv.Itoa(ttl), "", nil, &out); err != nil {
		return nil, err
	}
	if out.Value == "" {
		return nil, &Error{Detail: "nonce در پاسخ سامانه وجود ندارد"}
	}
	return &out, nil
}

func (c *V2Client) token(ctx context.Context, clientID string, identity *V2Certificate) (string, error) {
	nonce, err := c.Nonce(ctx, 30)
	if err != nil {
		return "", fmt.Errorf("دریافت nonce ناموفق: %w", err)
	}
	payload, _ := json.Marshal(struct {
		Nonce    string `json:"nonce"`
		ClientID string `json:"clientId"`
	}{nonce.Value, clientID})
	return c.signJWS(payload, identity)
}

func (c *V2Client) authenticated(ctx context.Context, method, path, clientID string, identity *V2Certificate, body any, out any) error {
	token, err := c.token(ctx, clientID, identity)
	if err != nil {
		return err
	}
	return c.request(ctx, method, path, "Bearer "+token, body, out)
}

func (c *V2Client) request(ctx context.Context, method, path, authorization string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+strings.TrimPrefix(path, "/"), reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return &Error{Detail: "ارتباط با سامانه برقرار نشد: " + err.Error()}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	var env struct {
		Errors []struct{ Code, Message string } `json:"errors"`
	}
	_ = json.Unmarshal(raw, &env)
	if res.StatusCode >= 300 || len(env.Errors) > 0 {
		httpStatus := 0
		if res.StatusCode >= 300 {
			httpStatus = res.StatusCode
		}
		e := &Error{HTTPStatus: httpStatus, RemoteResponse: remoteText(raw),
			WWWAuthenticate: strings.TrimSpace(res.Header.Get("WWW-Authenticate")), RemoteTraceID: responseTraceID(res.Header)}
		if len(env.Errors) > 0 {
			e.Code, e.Detail = env.Errors[0].Code, env.Errors[0].Message
		}
		return e
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &Error{HTTPStatus: res.StatusCode, Detail: "پاسخ JSON سامانه نامعتبر است: " + err.Error(), RemoteResponse: remoteText(raw)}
	}
	return nil
}

type V2ServerInformation struct {
	ServerTime int64 `json:"serverTime"`
	PublicKeys []struct {
		Key, ID, Algorithm string
		Purpose            int
	} `json:"publicKeys"`
}

func (c *V2Client) ServerInformationV2(ctx context.Context, clientID string, identity *V2Certificate) (*V2ServerInformation, []*ServerKey, error) {
	var out V2ServerInformation
	if err := c.authenticated(ctx, http.MethodGet, "api/v2/server-information", clientID, identity, nil, &out); err != nil {
		return nil, nil, err
	}
	keys := make([]*ServerKey, 0, len(out.PublicKeys))
	for _, item := range out.PublicKeys {
		key, err := ParseServerKey(item.ID, item.Key)
		if err != nil {
			return nil, nil, err
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		return nil, nil, &Error{Detail: "کلید عمومی سامانه در پاسخ server-information وجود ندارد"}
	}
	return &out, keys, nil
}

type V2FiscalInformation struct {
	NameTrade, FiscalStatus, NationalID, EconomicCode string
	SaleThreshold                                     float64 `json:"saleThreshold"`
}

func (c *V2Client) FiscalInformationV2(ctx context.Context, clientID, memoryID string, identity *V2Certificate) (*V2FiscalInformation, error) {
	var out V2FiscalInformation
	path := "api/v2/fiscal-information?memoryId=" + url.QueryEscape(memoryID)
	err := c.authenticated(ctx, http.MethodGet, path, clientID, identity, nil, &out)
	return &out, err
}

type V2InvoicePacket struct {
	Payload string `json:"payload"`
	Header  struct {
		RequestTraceID string `json:"requestTraceId"`
		FiscalID       string `json:"fiscalId"`
	} `json:"header"`
}

type V2SendResult struct {
	UID, PacketType, ReferenceNumber string
	Data                             json.RawMessage
}

// DeliveryUncertainError means the invoice request may have reached the
// official service, but no reliable acknowledgement was received. Callers
// must recover it by the stable requestTraceId/uid and must not resend it.
type DeliveryUncertainError struct{ Err error }

func (e *DeliveryUncertainError) Error() string {
	return "نتیجه ارسال نامشخص است و باید با uid استعلام شود: " + e.Err.Error()
}
func (e *DeliveryUncertainError) Unwrap() error { return e.Err }

type v2Envelope[T any] struct {
	Timestamp int64 `json:"timestamp"`
	Result    T     `json:"result"`
}

func (c *V2Client) EncryptInvoice(invoiceJSON []byte, identity *V2Certificate, server *ServerKey) (string, error) {
	jws, err := c.signJWS(invoiceJSON, identity)
	if err != nil {
		return "", err
	}
	header, _ := json.Marshal(struct {
		Algorithm  string `json:"alg"`
		Encryption string `json:"enc"`
		KeyID      string `json:"kid"`
	}{"RSA-OAEP-256", "A256GCM", server.ID})
	protected := rawBase64.EncodeToString(header)
	key, iv := make([]byte, 32), make([]byte, 12)
	if _, err = io.ReadFull(c.rand, key); err != nil {
		return "", err
	}
	if _, err = io.ReadFull(c.rand, iv); err != nil {
		return "", err
	}
	encryptedKey, err := rsa.EncryptOAEP(sha256.New(), c.rand, server.Key, key, nil)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, iv, []byte(jws), []byte(protected))
	tagAt := len(sealed) - gcm.Overhead()
	return strings.Join([]string{protected, rawBase64.EncodeToString(encryptedKey), rawBase64.EncodeToString(iv),
		rawBase64.EncodeToString(sealed[:tagAt]), rawBase64.EncodeToString(sealed[tagAt:])}, "."), nil
}

func (c *V2Client) SendInvoices(ctx context.Context, clientID string, identity *V2Certificate, packets []V2InvoicePacket) ([]V2SendResult, error) {
	if len(packets) == 0 || len(packets) > 1000 {
		return nil, errors.New("تعداد صورتحساب در هر درخواست API v2 باید بین ۱ تا ۱۰۰۰ باشد")
	}
	var out v2Envelope[[]V2SendResult]
	token, err := c.token(ctx, clientID, identity)
	if err != nil {
		return nil, err
	}
	err = c.request(ctx, http.MethodPost, "api/v2/invoice", "Bearer "+token, packets, &out)
	if err != nil {
		var remote *Error
		// خطای 4xx یا خطای ساختاری اعلام‌شده توسط سامانه یعنی درخواست قطعاً رد
		// شده است. قطع ارتباط، 5xx یا پاسخ 2xx نامعتبر نتیجه‌ای نامعلوم دارد.
		if !errors.As(err, &remote) || remote.HTTPStatus >= 500 || (remote.HTTPStatus == 0 && remote.Code == "") || (remote.HTTPStatus >= 200 && remote.HTTPStatus < 300) {
			return nil, &DeliveryUncertainError{Err: err}
		}
	}
	return out.Result, err
}

type V2InquiryData struct {
	Error   []V2Message `json:"error"`
	Warning []V2Message `json:"warning"`
	Success bool        `json:"success"`
}
type V2Message struct{ Code, Message, ErrorType string }
type V2InquiryResult struct {
	ReferenceNumber, UID, Status, PacketType, FiscalID, Sign string
	Data                                                     V2InquiryData
}

type V2Confirmation struct {
	ReferenceNumber string    `json:"referenceNumber"`
	ClientID        string    `json:"clientId"`
	TaxID           string    `json:"taxId"`
	ReceivedDate    time.Time `json:"receivedDate"`
}

func VerifyV2Confirmation(compact string, server *ServerKey) (*V2Confirmation, error) {
	parts := strings.Split(compact, ".")
	if len(parts) != 3 {
		return nil, errors.New("امضای پاسخ سامانه ساختار JWS معتبر ندارد")
	}
	headerRaw, err := rawBase64.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("سرآیند امضای پاسخ سامانه نامعتبر است")
	}
	var header struct {
		Algorithm string `json:"alg"`
	}
	if json.Unmarshal(headerRaw, &header) != nil || header.Algorithm != "RS256" {
		return nil, errors.New("الگوریتم امضای پاسخ سامانه RS256 نیست")
	}
	signature, err := rawBase64.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("امضای پاسخ سامانه Base64URL معتبر نیست")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(server.Key, crypto.SHA256, digest[:], signature); err != nil {
		return nil, errors.New("امضای پاسخ استعلام سامانه مودیان معتبر نیست")
	}
	payload, err := rawBase64.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("محتوای امضاشده پاسخ سامانه نامعتبر است")
	}
	var out V2Confirmation
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, errors.New("محتوای امضاشده پاسخ سامانه JSON معتبر نیست")
	}
	return &out, nil
}

func (c *V2Client) InquiryByReferenceV2(ctx context.Context, clientID string, identity *V2Certificate, references []string, start, end time.Time) ([]V2InquiryResult, error) {
	values := url.Values{}
	for _, ref := range references {
		values.Add("referenceIds", ref)
	}
	if !start.IsZero() {
		values.Set("start", start.Format(time.RFC3339Nano))
	}
	if !end.IsZero() {
		values.Set("end", end.Format(time.RFC3339Nano))
	}
	var out v2Envelope[[]V2InquiryResult]
	err := c.authenticated(ctx, http.MethodGet, "api/v2/inquiry-by-reference-id?"+values.Encode(), clientID, identity, nil, &out)
	return out.Result, err
}

func (c *V2Client) InquiryByUIDV2(ctx context.Context, clientID string, identity *V2Certificate, uids []string, fiscalID string, start, end time.Time) ([]V2InquiryResult, error) {
	values := url.Values{}
	for _, uid := range uids {
		values.Add("uidList", uid)
	}
	values.Set("fiscalId", fiscalID)
	if !start.IsZero() {
		values.Set("start", start.Format(time.RFC3339Nano))
	}
	if !end.IsZero() {
		values.Set("end", end.Format(time.RFC3339Nano))
	}
	var out v2Envelope[[]V2InquiryResult]
	err := c.authenticated(ctx, http.MethodGet, "api/v2/inquiry-by-uid?"+values.Encode(), clientID, identity, nil, &out)
	return out.Result, err
}

func (c *V2Client) InquiryRangeV2(ctx context.Context, clientID string, identity *V2Certificate, start, end time.Time, page, size int, status string) ([]V2InquiryResult, error) {
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 100 {
		size = 50
	}
	values := url.Values{"pageNumber": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(size)}}
	if !start.IsZero() {
		values.Set("start", start.Format(time.RFC3339Nano))
	}
	if !end.IsZero() {
		values.Set("end", end.Format(time.RFC3339Nano))
	}
	if status != "" {
		values.Set("status", status)
	}
	var out v2Envelope[[]V2InquiryResult]
	err := c.authenticated(ctx, http.MethodGet, "api/v2/inquiry?"+values.Encode(), clientID, identity, nil, &out)
	return out.Result, err
}

type V2TaxpayerInformation struct {
	NameTrade      string `json:"nameTrade"`
	TaxpayerStatus string `json:"taxpayerStatus"`
	NationalID     string `json:"nationalId"`
}

func (c *V2Client) TaxpayerInformation(ctx context.Context, clientID string, identity *V2Certificate, economicCode string) (*V2TaxpayerInformation, error) {
	var out V2TaxpayerInformation
	path := "api/v2/taxpayer?economicCode=" + url.QueryEscape(economicCode)
	err := c.authenticated(ctx, http.MethodGet, path, clientID, identity, nil, &out)
	return &out, err
}

type V2InvoiceStatus struct {
	TaxID          string  `json:"taxId"`
	InvoiceStatus  string  `json:"invoiceStatus"`
	Article6Status string  `json:"article6Status"`
	Error          *string `json:"error"`
}

func (c *V2Client) InvoiceStatuses(ctx context.Context, clientID string, identity *V2Certificate, taxIDs []string) ([]V2InvoiceStatus, error) {
	values := url.Values{}
	for _, taxID := range taxIDs {
		values.Add("taxIds", taxID)
	}
	var out []V2InvoiceStatus
	err := c.authenticated(ctx, http.MethodGet, "api/v2/inquiry-invoice-status?"+values.Encode(), clientID, identity, nil, &out)
	return out, err
}

type V2PaymentRequest struct {
	TaxID           string      `json:"taxId"`
	PaidAmount      json.Number `json:"paidAmount"`
	PaymentDate     int64       `json:"paymentDate"`
	PaymentMethod   string      `json:"paymentMethod"`
	TerminalNumber  string      `json:"terminalNumber,omitempty"`
	ReferenceNumber string      `json:"referenceNumber,omitempty"`
}

type V2PaymentResponse struct {
	RequestStatus string      `json:"requestStatus"`
	Error         []V2Message `json:"error"`
}

func (c *V2Client) SendPayment(ctx context.Context, clientID string, identity *V2Certificate, payment *V2PaymentRequest) (*V2PaymentResponse, error) {
	var out V2PaymentResponse
	err := c.authenticated(ctx, http.MethodPost, "api/v2/invoice-payment", clientID, identity, payment, &out)
	return &out, err
}

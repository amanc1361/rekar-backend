package moadian_test

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian/official"
)

func TestOfficialGatewayEndToEnd(t *testing.T) {
	ctx, db, tn, user := setup(t)
	org, _ := rsa.GenerateKey(rand.Reader, 2048)
	der, _ := x509.MarshalPKIXPublicKey(&org.PublicKey)
	var invoice map[string]any
	var retryFlags []bool
	var sentTaxIDs []string
	var sentUIDs []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		switch r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:] {
		case "GET_SERVER_INFORMATION":
			_, _ = w.Write([]byte(`{"result":{"data":{"serverTime":1,"publicKeys":[{"key":"` + base64.StdEncoding.EncodeToString(der) + `","id":"kid","algorithm":"RSA","purpose":1}]}}}`))
		case "GET_TOKEN":
			_, _ = w.Write([]byte(`{"result":{"data":{"token":"jwt","expiresIn":4102444800000}}}`))
		case "GET_FISCAL_INFORMATION":
			_, _ = w.Write([]byte(`{"result":{"data":{"nameTrade":"فروشگاه","fiscalStatus":"ACTIVE","saleThreshold":50,"economicCode":"14001234567"}}}`))
		case "normal-enqueue": // رمزگشایی با کلید خصوصی سازمان، به‌ترتیب عکس بند ۶-۳
			var body struct{ Packets []official.Packet }
			_ = json.Unmarshal(raw, &body)
			p := body.Packets[0]
			ek, _ := base64.StdEncoding.DecodeString(p.SymmetricKey)
			kh, _ := rsa.DecryptOAEP(sha256.New(), nil, org, ek, nil)
			key, _ := hex.DecodeString(string(kh))
			iv, _ := hex.DecodeString(p.IV)
			block, _ := aes.NewCipher(key)
			gcm, _ := cipher.NewGCMWithNonceSize(block, 16)
			ct, _ := base64.StdEncoding.DecodeString(p.Data.(string))
			x, err := gcm.Open(nil, iv, ct, nil)
			if err != nil {
				t.Error("رمزگشایی:", err)
			}
			for i := range x {
				x[i] ^= key[i%len(key)]
			}
			_ = json.Unmarshal(x, &invoice)
			retryFlags = append(retryFlags, p.Retry)
			if p.UID != nil {
				sentUIDs = append(sentUIDs, *p.UID)
			}
			if header, ok := invoice["header"].(map[string]any); ok {
				sentTaxIDs = append(sentTaxIDs, header["taxid"].(string))
			}
			_, _ = w.Write([]byte(`{"result":[{"uid":"` + *p.UID + `","referenceNumber":"REF-77"}]}`))
		case "INQUIRY_BY_REFERENCE_NUMBER":
			_, _ = w.Write([]byte(`{"result":{"data":[{"referenceNumber":"REF-77","status":"SUCCESS","data":{"taxResult":"SUCCESS"},"packetType":"RECEIVE_INVOICE_CONFIRM"}]}}`))
		}
	}))
	defer srv.Close()
	priv, _ := rsa.GenerateKey(rand.Reader, 2048)
	s := moadian.NewSettings(db, moadian.PendingGateway{})
	_, _ = s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "AA56CD", EconomicCode: "14001234567", PrivateKeyPEM: pemOf(priv), IsActive: true})
	client := official.NewClient(srv.URL+"/req/", srv.Client())
	// تست ارتباط واقعی (بدون صورتحساب)
	if r := moadian.NewSettings(db, moadian.NewOfficialGateway(db, client, srv.URL, official.TaxID{})).Test(ctx, tn); !r.ConfigurationOK || !r.OfficialOK || !strings.Contains(r.Official, "اتصال برقرار شد") {
		t.Fatalf("تست ارتباط: %+v", r)
	}
	gw := moadian.NewOfficialGateway(db, client, srv.URL, official.TaxID{})
	q := moadian.NewQueue(db, gw, moadian.NewSettings(db, gw))
	id, item := enqueue(t, ctx, db, tn, "12", "0012345678")
	_ = q.SetItemCode(ctx, tn, "service", item, "2153265989636")
	_ = q.SetUnitCode(ctx, tn, "مورد", "1627")
	res, err := q.SendSelected(ctx, tn, user, []uuid.UUID{id})
	if err != nil || res[0].Outcome != "sent" {
		t.Fatalf("ارسال: %v %+v", err, res)
	}
	h, body := invoice["header"].(map[string]any), invoice["body"].([]any)[0].(map[string]any)
	if h["ins"] != 1.0 || h["tins"] != "14001234567" || h["tob"] != 1.0 || h["setm"] != 1.0 || h["bid"] != "0012345678" || h["tbill"] != 1100.0 || h["cap"] != nil || h["insp"] != nil {
		t.Errorf("سرآمد صورتحساب: %v", h)
	}
	if body["sstid"] != "2153265989636" || body["mu"] != "1627" || body["prdis"] != 1000.0 || body["vam"] != 100.0 || body["tsstam"] != 1100.0 || body["vra"] != 10.0 {
		t.Errorf("ردیف صورتحساب: %v", body)
	}
	firstTaxID := h["taxid"].(string)
	_, _ = db.Exec(ctx, `UPDATE tax_submissions SET status='rejected' WHERE id=$1`, id)
	retryResult, retryErr := q.SendSelected(ctx, tn, user, []uuid.UUID{id})
	if retryErr != nil || retryResult[0].Outcome != "sent" || len(retryFlags) < 2 || retryFlags[len(retryFlags)-1] || sentTaxIDs[len(sentTaxIDs)-1] == firstTaxID || len(sentUIDs) < 2 || sentUIDs[0] == sentUIDs[1] {
		t.Fatalf("ارسال اصلاح‌شده باید با UID و شماره مالیاتی تازه و retry=false باشد: err=%v result=%+v flags=%v taxids=%v uids=%v", retryErr, retryResult, retryFlags, sentTaxIDs, sentUIDs)
	}
	sub, _ := q.Get(ctx, tn, id)
	if sub.Status != moadian.StatusSubmitted || sub.OfficialReference != "REF-77" || len(sub.OfficialTaxID) != 22 {
		t.Errorf("پس از ارسال: %+v", sub)
	}
	if r, _ := q.Inquire(ctx, tn, user, []uuid.UUID{id}); r[0].Status != moadian.StatusAccepted {
		t.Errorf("استعلام: %+v", r)
	}
	// خریدار نهایی بدون شناسه، در payload و رکورد داخلی باید نوع دوم باشد.
	idConsumer, consumerItem := enqueue(t, ctx, db, tn, "12-consumer", "")
	_ = q.SetLineCodes(ctx, tn, "service", consumerItem, "2153265989636", "مورد", "1627")
	invoice = nil
	consumerResult, consumerErr := q.SendSelected(ctx, tn, user, []uuid.UUID{idConsumer})
	if consumerErr != nil || consumerResult[0].Outcome != "sent" {
		t.Fatalf("ارسال نوع دوم: %v %+v", consumerErr, consumerResult)
	}
	consumerHeader := invoice["header"].(map[string]any)
	if consumerHeader["inty"] != 2.0 || consumerHeader["tob"] != 5.0 || consumerHeader["bid"] != nil || consumerHeader["tinb"] != nil || consumerHeader["setm"] != nil || consumerHeader["cap"] != nil || consumerHeader["insp"] != nil {
		t.Fatalf("payload نوع دوم نادرست است: %v", consumerHeader)
	}
	consumerSub, _ := q.Get(ctx, tn, idConsumer)
	if consumerSub.InvoiceType != 2 || consumerSub.InvoicePattern != 1 || consumerSub.InvoiceSubject != 1 {
		t.Fatalf("طبقه‌بندی ذخیره‌شده نوع دوم نادرست است: %+v", consumerSub)
	}
	// بدون قالب رسمی taxid: ارسال با خطای صریح، بدون ارسال به سامانه
	gp := moadian.NewOfficialGateway(db, client, srv.URL, official.PendingTaxID{})
	qp := moadian.NewQueue(db, gp, moadian.NewSettings(db, gp))
	id2, item2 := enqueue(t, ctx, db, tn, "13", "0012345678")
	_ = qp.SetItemCode(ctx, tn, "service", item2, "2153265989636")
	invoice = nil
	res, _ = qp.SendSelected(ctx, tn, user, []uuid.UUID{id2})
	if res[0].Outcome != "failed" || !strings.Contains(strings.Join(res[0].Messages, ""), "قالب شناسه یکتای حافظه مالیاتی") || invoice != nil {
		t.Errorf("taxid بدون قالب رسمی: %+v", res)
	}
	_ = errors.New
}

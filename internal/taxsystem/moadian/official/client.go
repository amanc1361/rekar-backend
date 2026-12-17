package official

import (
	"bytes"
	"context"
	"crypto"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// DefaultBaseURL — بند ۷-۱: پیشوند همه‌ی آدرس‌ها؛ مسیر self-tsp برای مودی‌ای که خودش ارسال می‌کند
const DefaultBaseURL = "https://tp.tax.gov.ir/req/"

// Packet — جدول ۵ و ۶ (data در همگام شی و در ارسال صورتحساب رشته‌ی Base64 رمز شده)
type Packet struct {
	UID             *string `json:"uid"`
	PacketType      string  `json:"packetType"`
	Retry           bool    `json:"retry"`
	Data            any     `json:"data"`
	EncryptionKeyID string  `json:"encryptionKeyId"`
	SymmetricKey    string  `json:"symmetricKey"`
	IV              string  `json:"iv"`
	FiscalID        string  `json:"fiscalId"`
	DataSignature   string  `json:"dataSignature"`
}

// Error — خطای لایه‌ی انتقال یا پاسخ رسمی (کد و جزئیات همان‌گونه که سامانه برگردانده)
type Error struct {
	HTTPStatus      int
	Code            string
	Detail          string
	RemoteResponse  string
	WWWAuthenticate string
	RequestTraceID  string
	RemoteTraceID   string
}

func (e *Error) Error() string {
	parts := []string{"سامانه مودیان"}
	if e.HTTPStatus != 0 {
		status := strings.TrimSpace(http.StatusText(e.HTTPStatus))
		if status == "" {
			parts = append(parts, fmt.Sprintf("پاسخ HTTP %d", e.HTTPStatus))
		} else {
			parts = append(parts, fmt.Sprintf("پاسخ HTTP %d %s", e.HTTPStatus, status))
		}
	}
	if e.Code != "" {
		parts = append(parts, "کد خطا: "+e.Code)
	}
	if e.Detail != "" {
		parts = append(parts, "متن خطا: "+e.Detail)
	}
	if e.RemoteResponse != "" {
		parts = append(parts, "پاسخ خام: "+e.RemoteResponse)
	} else if e.HTTPStatus >= 300 && e.Detail == "" {
		parts = append(parts, "بدنه پاسخ خالی است")
	}
	if e.WWWAuthenticate != "" {
		parts = append(parts, "WWW-Authenticate: "+e.WWWAuthenticate)
	}
	if e.RemoteTraceID != "" {
		parts = append(parts, "شناسه رهگیری سامانه: "+e.RemoteTraceID)
	}
	if e.RequestTraceID != "" {
		parts = append(parts, "requestTraceId: "+e.RequestTraceID)
	}
	return strings.Join(parts, " — ")
}

// remoteText keeps the authority's response useful for diagnosis while bounding what is
// returned to the UI. Request headers and the private key are never added to this text.
func remoteText(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return ""
	}
	const maxRunes = 2000
	r := []rune(s)
	if len(r) > maxRunes {
		s = string(r[:maxRunes]) + "…"
	}
	return s
}

func responseTraceID(h http.Header) string {
	for _, name := range []string{"requestTraceId", "X-Request-Id", "X-Correlation-Id", "Trace-Id"} {
		if value := strings.TrimSpace(h.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

// Client — فراخوانی متدهای زیرسامانه‌ی جمع‌آوری و پردازش (جدول ۲)؛ آدرس پایه از پیکربندی برنامه
type Client struct {
	base string
	http *http.Client
	now  func() time.Time
}

func NewClient(baseURL string, hc *http.Client) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	if hc == nil {
		hc = &http.Client{Timeout: 45 * time.Second}
	}
	return &Client{base: baseURL, http: hc, now: time.Now}
}

// call — سرآیندهای requestTraceId/timestamp/Authorization؛ امضا روی نرمال (سرآیندها + packet یا packets) — شکل ۲
func (c *Client) call(ctx context.Context, path string, bodyKey string, payload any, token string, key crypto.Signer, extra map[string]any) ([]byte, error) {
	headers := map[string]string{"requestTraceId": uuid.NewString(), "timestamp": strconv.FormatInt(c.now().UnixMilli(), 10)}
	if token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	body := map[string]any{bodyKey: payload}
	for k, v := range extra {
		body[k] = v
	}
	if key != nil {
		// normalJson در SDK رسمی خودِ packet را می‌گیرد؛ فقط اگر ورودی collection
		// باشد Normalize آن را زیر packets می‌برد. پیچیدن packet تکی داخل {packet: …}
		// ترتیب کلیدها (مثلاً retry نسبت به requestTraceId) و در نتیجه امضا را عوض می‌کند.
		part, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		signHeaders := make(map[string]string, len(headers))
		for k, v := range headers {
			signHeaders[k] = v
		}
		// مقدار Authorization در رشته‌ی نرمال بدون پیشوند Bearer وارد می‌شود.
		if authorization := signHeaders["Authorization"]; authorization != "" {
			signHeaders["Authorization"] = strings.TrimPrefix(authorization, "Bearer ")
		}
		norm, err := Normalize(part, signHeaders)
		if err != nil {
			return nil, err
		}
		if body["signature"], err = Sign(key, norm); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, &Error{Detail: "ارتباط با سامانه برقرار نشد: " + err.Error(), RequestTraceID: headers["requestTraceId"]}
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	var env struct {
		Errors []struct {
			ErrorCode   string `json:"errorCode"`
			ErrorDetail string `json:"errorDetail"`
			Code        string `json:"code"`
			Message     string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(out, &env)
	if len(env.Errors) > 0 {
		code, detail := env.Errors[0].ErrorCode, env.Errors[0].ErrorDetail
		if code == "" {
			code = env.Errors[0].Code
		}
		if detail == "" {
			detail = env.Errors[0].Message
		}
		return nil, &Error{
			HTTPStatus:      res.StatusCode,
			Code:            code,
			Detail:          detail,
			RemoteResponse:  remoteText(out),
			WWWAuthenticate: strings.TrimSpace(res.Header.Get("WWW-Authenticate")),
			RequestTraceID:  headers["requestTraceId"],
			RemoteTraceID:   responseTraceID(res.Header),
		}
	}
	if res.StatusCode >= 300 {
		return nil, &Error{
			HTTPStatus:      res.StatusCode,
			RemoteResponse:  remoteText(out),
			WWWAuthenticate: strings.TrimSpace(res.Header.Get("WWW-Authenticate")),
			RequestTraceID:  headers["requestTraceId"],
			RemoteTraceID:   responseTraceID(res.Header),
		}
	}
	return out, nil
}

// sync — متد همگام: {"time":1,"packet":{…},"signature":…}؛ خروجی result
func (c *Client) sync(ctx context.Context, method string, data any, fiscalID, token string, key crypto.Signer, out any) error {
	p := &Packet{PacketType: method, Data: data, FiscalID: fiscalID}
	raw, err := c.call(ctx, "api/self-tsp/sync/"+method, "packet", p, token, key, map[string]any{"time": 1})
	if err != nil {
		return err
	}
	var env struct {
		Result struct {
			Data json.RawMessage `json:"data"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return &Error{Detail: "پاسخ نامعتبر: " + err.Error()}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(env.Result.Data, out)
}

// ServerInformation — زمان سرور و کلیدهای عمومی سازمان (بدون احراز هویت و امضا)
type ServerInformation struct {
	ServerTime int64 `json:"serverTime"`
	PublicKeys []struct {
		Key       string `json:"key"`
		ID        string `json:"id"`
		Algorithm string `json:"algorithm"`
		Purpose   int    `json:"purpose"`
	} `json:"publicKeys"`
}

func (c *Client) ServerInformation(ctx context.Context) (*ServerInformation, *ServerKey, error) {
	var si ServerInformation
	if err := c.sync(ctx, "GET_SERVER_INFORMATION", nil, "", "", nil, &si); err != nil {
		return nil, nil, err
	}
	for _, k := range si.PublicKeys {
		if k.Purpose == 1 || len(si.PublicKeys) == 1 { // هدف ۱: رمزگشایی صورتحساب‌ها در جمع‌آوری
			sk, err := ParseServerKey(k.ID, k.Key)
			return &si, sk, err
		}
	}
	return &si, nil, &Error{Detail: "کلید عمومی سازمان در پاسخ سرور نیست"}
}

// GetToken — توکن JWT با امضای درخواست؛ username = شناسه‌ی یکتای حافظه‌ی مالیاتی
func (c *Client) GetToken(ctx context.Context, memoryID string, key crypto.Signer) (string, time.Time, error) {
	var t struct {
		Token     string `json:"token"`
		ExpiresIn int64  `json:"expiresIn"`
	}
	if err := c.sync(ctx, "GET_TOKEN", map[string]string{"username": memoryID}, "", "", key, &t); err != nil {
		return "", time.Time{}, err
	}
	if t.Token == "" {
		return "", time.Time{}, &Error{Detail: "توکن در پاسخ نیست"}
	}
	// نمونه‌ی پیوست ۲-۲: expiresIn زمان انقضا به میلی‌ثانیه است (متن جدول «ثانیه» گفته)؛ هر دو پذیرفته
	exp := time.UnixMilli(t.ExpiresIn)
	if t.ExpiresIn < 1e11 {
		exp = c.now().Add(time.Duration(t.ExpiresIn) * time.Second)
	}
	return t.Token, exp, nil
}

// FiscalInformation — اطلاعات حافظه‌ی مالیاتی و حد مجاز فروش
type FiscalInformation struct {
	NameTrade     string  `json:"nameTrade"`
	FiscalStatus  string  `json:"fiscalStatus"`
	SaleThreshold float64 `json:"saleThreshold"`
	EconomicCode  string  `json:"economicCode"`
}

func (c *Client) FiscalInformation(ctx context.Context, memoryID, token string, key crypto.Signer) (*FiscalInformation, error) {
	var f FiscalInformation
	err := c.sync(ctx, "GET_FISCAL_INFORMATION", nil, memoryID, token, key, &f)
	return &f, err
}

// InquiryItem — نتیجه‌ی استعالم یک بسته
type InquiryItem struct {
	ReferenceNumber string `json:"referenceNumber"`
	UID             string `json:"uid"`
	Status          string `json:"status"` // PENDING | SUCCESS | FAILED
	Data            struct {
		ConfirmationReferenceID string `json:"confirmationReferenceId"`
		TaxResult               string `json:"taxResult"`
	} `json:"data"`
	PacketType  string `json:"packetType"`
	RawResponse string `json:"-"`
}

func (c *Client) InquiryByReference(ctx context.Context, memoryID, token string, key crypto.Signer, refs []string) ([]InquiryItem, error) {
	var rawItems []json.RawMessage
	if err := c.sync(ctx, "INQUIRY_BY_REFERENCE_NUMBER", map[string]any{"referenceNumber": refs}, memoryID, token, key, &rawItems); err != nil {
		return nil, err
	}
	items := make([]InquiryItem, 0, len(rawItems))
	for _, raw := range rawItems {
		var item InquiryItem
		if err := json.Unmarshal(raw, &item); err != nil {
			return nil, err
		}
		item.RawResponse = remoteText(raw)
		items = append(items, item)
	}
	return items, nil
}

// SendInvoice — بند ۷-۳-۱: بسته‌ی INVOICE.V01 رمز شده و امضا شده؛ خروجی رسید یکتای دریافت (referenceNumber)
func (c *Client) SendInvoice(ctx context.Context, memoryID, token string, key crypto.Signer, server *ServerKey, uid string, invoice []byte, retry bool) (string, error) {
	norm, err := Normalize(invoice, nil)
	if err != nil {
		return "", err
	}
	dataSig, err := Sign(key, norm)
	if err != nil {
		return "", err
	}
	enc, err := Encrypt(invoice, server)
	if err != nil {
		return "", err
	}
	p := &Packet{UID: &uid, PacketType: "INVOICE.V01", Retry: retry, Data: enc.Data, EncryptionKeyID: server.ID,
		SymmetricKey: enc.SymmetricKey, IV: enc.IV, FiscalID: memoryID, DataSignature: dataSig}
	raw, err := c.call(ctx, "api/self-tsp/async/normal-enqueue", "packets", []*Packet{p}, token, key, map[string]any{"signatureKeyId": nil})
	if err != nil {
		return "", err
	}
	var env struct {
		Result []struct {
			UID             string  `json:"uid"`
			ReferenceNumber *string `json:"referenceNumber"`
			ErrorCode       *string `json:"errorCode"`
			ErrorDetail     *string `json:"errorDetail"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Result) == 0 {
		return "", &Error{Detail: "پاسخ ارسال نامعتبر است"}
	}
	r := env.Result[0]
	if r.ErrorCode != nil && *r.ErrorCode != "" {
		d := ""
		if r.ErrorDetail != nil {
			d = *r.ErrorDetail
		}
		return "", &Error{Code: *r.ErrorCode, Detail: d}
	}
	if r.ReferenceNumber == nil || *r.ReferenceNumber == "" {
		return "", &Error{Detail: "رسید یکتای دریافت در پاسخ نیست"}
	}
	return *r.ReferenceNumber, nil
}

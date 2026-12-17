package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	parsianHost        = "https://pec.shaparak.ir"
	parsianSalePath    = "/NewIPGServices/Sale/SaleService.asmx"
	parsianConfirmPath = "/NewIPGServices/Confirm/ConfirmService.asmx"
	parsianGateURL     = "https://pec.shaparak.ir/NewIPG/"
	parsianSOAPNS      = "https://pec.Shaparak.ir/NewIPGServices/Sale/SaleService"
	parsianConfirmNS   = "https://pec.Shaparak.ir/NewIPGServices/Confirm/ConfirmService"
)

// ParsianProvider implements Parsian PEC's SOAP purchase and confirmation flow.
// MerchantID stores the PEC LoginAccount (PIN); amounts are submitted in rials.
type ParsianProvider struct {
	client  *http.Client
	baseURL string
}

func NewParsian() *ParsianProvider {
	base := strings.TrimRight(os.Getenv("REKAR_PARSIAN_BASE_URL"), "/")
	if base == "" {
		base = parsianHost
	}
	return &ParsianProvider{client: &http.Client{Timeout: 20 * time.Second}, baseURL: base}
}

func (p *ParsianProvider) Name() string { return "parsian" }

func (p *ParsianProvider) Initiate(ctx context.Context, gw *domain.PaymentGateway, in *domain.InitiateInput) (*domain.InitiateResult, error) {
	amount := toRial(in.Amount)
	if amount < 1000 {
		return nil, apperror.New("INVALID_AMOUNT", "حداقل مبلغ پرداخت پارسیان ۱۰۰۰ ریال است", 400)
	}
	orderID := parsianOrderID(in.OrderID)
	body := fmt.Sprintf(`<requestData><LoginAccount>%s</LoginAccount><Amount>%d</Amount><OrderId>%d</OrderId><CallBackUrl>%s</CallBackUrl><AdditionalData></AdditionalData><Originator>%s</Originator></requestData>`, xmlEscape(gw.MerchantID), amount, orderID, xmlEscape(in.CallbackURL), xmlEscape(in.Mobile))
	raw, err := p.call(ctx, parsianSalePath, parsianSOAPNS+"/SalePaymentRequest", "SalePaymentRequest", body)
	if err != nil {
		return nil, err
	}
	status, _ := strconv.Atoi(raw["Status"])
	token := strings.TrimSpace(raw["Token"])
	if status != 0 || token == "" {
		return nil, apperror.New("GATEWAY_REJECTED", fmt.Sprintf("پارسیان درخواست پرداخت را نپذیرفت (کد %s): %s", raw["Status"], raw["Message"]), 502)
	}
	redirect := parsianGateURL + "?" + url.Values{"Token": []string{token}}.Encode()
	return &domain.InitiateResult{Authority: token, RedirectURL: redirect, RawResponse: rawJSON(raw["_raw"])}, nil
}

func (p *ParsianProvider) Verify(ctx context.Context, gw *domain.PaymentGateway, in *domain.VerifyInput) (*domain.VerifyResult, error) {
	status := strings.TrimSpace(in.CallbackParams["status"])
	if status == "" {
		status = strings.TrimSpace(in.CallbackParams["Status"])
	}
	if status != "" && status != "0" {
		return &domain.VerifyResult{FailureCode: "USER_CANCELLED", FailureReason: "پرداخت پارسیان ناموفق یا لغو شده است"}, nil
	}
	if in.Authority == "" {
		return &domain.VerifyResult{FailureCode: "MISSING_AUTHORITY", FailureReason: "توکن تراکنش پارسیان در callback موجود نیست"}, nil
	}
	body := fmt.Sprintf(`<requestData><LoginAccount>%s</LoginAccount><Token>%s</Token></requestData>`, xmlEscape(gw.MerchantID), xmlEscape(in.Authority))
	raw, err := p.call(ctx, parsianConfirmPath, parsianConfirmNS+"/ConfirmPayment", "ConfirmPayment", body)
	if err != nil {
		return nil, err
	}
	statusCode, _ := strconv.Atoi(raw["Status"])
	rrn, _ := strconv.ParseInt(raw["RRN"], 10, 64)
	if statusCode != 0 || rrn <= 0 {
		return &domain.VerifyResult{FailureCode: fmt.Sprintf("PARSIAN_%s", raw["Status"]), FailureReason: "تأیید پرداخت پارسیان ناموفق بود: " + raw["Message"], RawResponse: rawJSON(raw["_raw"])}, nil
	}
	return &domain.VerifyResult{Success: true, RefID: strconv.FormatInt(rrn, 10), RawResponse: rawJSON(raw["_raw"])}, nil
}

func rawJSON(xmlResponse string) []byte {
	b, _ := json.Marshal(map[string]string{"xml": xmlResponse})
	return b
}

func (p *ParsianProvider) call(ctx context.Context, path, action, method, requestData string) (map[string]string, error) {
	endpoint := p.baseURL + path
	if strings.HasSuffix(endpoint, "?wsdl") {
		endpoint = strings.TrimSuffix(endpoint, "?wsdl")
	}
	envelope := `<?xml version="1.0" encoding="utf-8"?><soap:Envelope xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/"><soap:Body><` + method + ` xmlns="` + action[:strings.LastIndex(action, "/")] + `">` + requestData + `</` + method + `></soap:Body></soap:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(envelope))
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	req.Header.Set("SOAPAction", `"`+action+`"`)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, apperror.New("GATEWAY_UNREACHABLE", "ارتباط با درگاه پارسیان برقرار نشد", 502).Wrap(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, apperror.New("GATEWAY_BAD_RESPONSE", "پاسخ درگاه پارسیان خوانده نشد", 502).Wrap(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apperror.New("GATEWAY_REJECTED", fmt.Sprintf("پاسخ ناموفق از پارسیان (HTTP %d)", resp.StatusCode), 502)
	}
	values := map[string]string{"_raw": string(data)}
	dec := xml.NewDecoder(bytes.NewReader(data))
	var current string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, apperror.New("GATEWAY_BAD_RESPONSE", "XML پاسخ پارسیان نامعتبر است", 502).Wrap(err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			current = t.Name.Local
		case xml.CharData:
			if current != "" {
				values[current] += string(t)
			}
		case xml.EndElement:
			if t.Name.Local == "Fault" {
				return nil, apperror.New("GATEWAY_REJECTED", "خطای SOAP از درگاه پارسیان دریافت شد", 502)
			}
			current = ""
		}
	}
	return values, nil
}

func xmlEscape(value string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(value))
	return b.String()
}

func parsianOrderID(value string) int64 {
	if n, err := strconv.ParseInt(value, 10, 32); err == nil && n > 0 {
		return n
	}
	sum := sha256.Sum256([]byte(value))
	// Keep the generated invoice reference positive and within a 9 digit range.
	n, _ := strconv.ParseInt(hex.EncodeToString(sum[:4]), 16, 64)
	return n%900000000 + 100000000
}

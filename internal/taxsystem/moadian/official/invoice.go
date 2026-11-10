package official

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// TaxIDGenerator — شماره‌ی منحصربه‌فرد مالیاتی (taxid، ۲۲ نویسه) و سریال صورتحساب (inno، ۱۰ نویسه).
// قالب آن در دستورالعمل اتصال نیامده و به سند جداگانه‌ی «قالب شناسه یکتای حافظه مالیاتی و شماره منحصر به
// فرد مالیاتی» ارجاع شده است؛ پیاده‌سازی فقط بر اساس همان سند.
type TaxIDGenerator interface {
	Generate(memoryID string, issued time.Time, serial int64) (taxID, inno string, err error)
}

// ErrTaxIDFormatMissing — تا دریافت سند قالب شماره‌ی منحصربه‌فرد مالیاتی
var ErrTaxIDFormatMissing = errors.New("شماره‌ی منحصربه‌فرد مالیاتی (taxid) باید طبق سند «قالب شناسه یکتای حافظه مالیاتی و شماره منحصر به فرد مالیاتی» ساخته شود؛ این قالب در دستورالعمل اتصال نیامده و هنوز پیاده‌سازی نشده است — صورتحساب ارسال نشد")

type PendingTaxID struct{}

func (PendingTaxID) Generate(string, time.Time, int64) (string, string, error) {
	return "", "", ErrTaxIDFormatMissing
}

// TaxID implements RC_DCPS.SN_V1.3: fiscal memory id (6), UTC days from
// 1970-01-01 in hexadecimal (5), internal serial in hexadecimal (10), and a
// Verhoeff check digit (1). The serial returned for inno is the same 10-char
// hexadecimal value embedded in taxid.
type TaxID struct{}

func (TaxID) Generate(memoryID string, issued time.Time, serial int64) (string, string, error) {
	memoryID = strings.ToUpper(strings.TrimSpace(memoryID))
	if len(memoryID) != 6 {
		return "", "", errors.New("شناسه‌ی حافظه‌ی مالیاتی باید دقیقاً ۶ کاراکتر باشد")
	}
	for _, c := range memoryID {
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return "", "", errors.New("شناسه‌ی حافظه‌ی مالیاتی فقط باید شامل حروف لاتین بزرگ و رقم باشد")
		}
	}
	if serial < 1 || serial > 0xffffffffff {
		return "", "", errors.New("سریال داخلی صورتحساب خارج از بازه‌ی ۱۰ رقم هگزادسیمال است")
	}
	utc := issued.UTC()
	days := int64(utc.Truncate(24*time.Hour).Sub(time.Unix(0, 0).UTC()) / (24 * time.Hour))
	if days < 0 || days > 0xfffff {
		return "", "", errors.New("تاریخ صورتحساب خارج از بازه‌ی قابل تولید شماره مالیاتی است")
	}
	hexDays := fmt.Sprintf("%05X", days)
	hexSerial := fmt.Sprintf("%010X", serial)

	var numeric strings.Builder
	for _, c := range memoryID {
		if c >= '0' && c <= '9' {
			numeric.WriteRune(c)
		} else {
			numeric.WriteString(strconv.Itoa(int(c)))
		}
	}
	numeric.WriteString(fmt.Sprintf("%06d%012d", days, serial))
	check, err := verhoeffDigit(numeric.String())
	if err != nil {
		return "", "", err
	}
	return memoryID + hexDays + hexSerial + strconv.Itoa(check), hexSerial, nil
}

func verhoeffDigit(s string) (int, error) {
	d := [10][10]int{{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, {1, 2, 3, 4, 0, 6, 7, 8, 9, 5}, {2, 3, 4, 0, 1, 7, 8, 9, 5, 6}, {3, 4, 0, 1, 2, 8, 9, 5, 6, 7}, {4, 0, 1, 2, 3, 9, 5, 6, 7, 8}, {5, 9, 8, 7, 6, 0, 4, 3, 2, 1}, {6, 5, 9, 8, 7, 1, 0, 4, 3, 2}, {7, 6, 5, 9, 8, 2, 1, 0, 4, 3}, {8, 7, 6, 5, 9, 3, 2, 1, 0, 4}, {9, 8, 7, 6, 5, 4, 3, 2, 1, 0}}
	p := [8][10]int{{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, {1, 5, 7, 6, 2, 8, 3, 0, 9, 4}, {5, 8, 0, 3, 7, 9, 6, 1, 4, 2}, {8, 9, 1, 6, 0, 4, 3, 5, 2, 7}, {9, 4, 5, 3, 1, 2, 6, 8, 7, 0}, {4, 2, 8, 6, 5, 7, 3, 9, 0, 1}, {2, 7, 9, 3, 8, 0, 6, 4, 1, 5}, {7, 0, 4, 6, 9, 1, 3, 2, 5, 8}}
	inv := [10]int{0, 4, 3, 2, 1, 5, 6, 7, 8, 9}
	c := 0
	for i := 0; i < len(s); i++ {
		digit := s[len(s)-1-i] - '0'
		if digit > 9 {
			return 0, errors.New("ورودی رقم کنترل شماره مالیاتی نامعتبر است")
		}
		c = d[c][p[(i+1)%8][digit]]
	}
	return inv[c], nil
}

// InvoiceLine — ردیف آماده‌ی بدنه (شناسه‌ها و واحد از نگاشت ماژول مالیاتی)
type InvoiceLine struct {
	ItemCode  string // sstid، ۱۳ رقم
	UnitCode  string // mu، از جدول پیوست ۸ دستورالعمل صدور صورتحساب الکترونیکی
	Name      string
	Quantity  decimal.Decimal
	UnitPrice decimal.Decimal
	Gross     decimal.Decimal // مقدار × فی
	Discount  decimal.Decimal
	Allocated decimal.Decimal // سهم اضافات منهای کسورات فاکتور
	VATRate   decimal.Decimal // درصد
	VATAmount decimal.Decimal
}

type InvoiceInput struct {
	TaxID, Serial      string
	Issued, Created    time.Time
	InvoiceType        int    // inty
	Pattern            int    // inp
	Subject            int    // ins: ۱ اصلی، ۴ برگشت از فروش
	ReferenceTaxID     string // irtaxid (برگشت)
	SellerEconomicCode string // tins
	BuyerType          int    // tob
	BuyerNationalID    string // bid
	BuyerEconomicCode  string // tinb
	BuyerPostalCode    string // bpc
	Settlement         int    // setm: ۱ نقد، ۲ نسیه، ۳ نقد/نسیه
	Lines              []InvoiceLine
}

func num(d decimal.Decimal) json.Number { return json.Number(d.String()) }
func opt(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// BuildInvoice — بسته‌ی صورتحساب طبق جدول ۷ (فیلدهای بی‌مقدار null). مبالغ ریال صحیح؛ اضافات/کسورات
// سرشکن‌شده‌ی هر ردیف در مبلغ ردیف (adis = prdis − dis؛ tsstam = adis + vam)؛ نرخ مالیات مانند نمونه‌ی بند ۶-۲-۲ (۰٫۰۹).
func BuildInvoice(in *InvoiceInput) ([]byte, error) {
	return buildInvoice(in, false)
}

// BuildInvoiceV79 emits the invoice JSON required by RC_IITP.IS v7.9. In this
// revision vra is the percentage itself (for example 10), not its decimal
// fraction. The registration timestamp is reserved for article 9 invoices and
// therefore omitted for ordinary invoices.
func BuildInvoiceV79(in *InvoiceInput) ([]byte, error) {
	return buildInvoice(in, true)
}

func buildInvoice(in *InvoiceInput, v79 bool) ([]byte, error) {
	var tprdis, tdis, tadis, tvam, tbill decimal.Decimal
	body := make([]map[string]any, 0, len(in.Lines))
	money := func(v decimal.Decimal) decimal.Decimal {
		if v79 {
			return v.Truncate(0)
		}
		return v.Round(0)
	}
	for _, l := range in.Lines {
		prdis, dis := money(l.Gross), money(l.Discount)
		adis := prdis.Sub(dis)
		vam := money(l.VATAmount)
		fee := l.UnitPrice
		if fee.IsZero() && !l.Quantity.IsZero() {
			fee = l.Gross.DivRound(l.Quantity, 8)
		}
		if v79 {
			fee = fee.Truncate(8)
		}
		tsstam := adis.Add(vam)
		tprdis, tdis, tadis, tvam, tbill = tprdis.Add(prdis), tdis.Add(dis), tadis.Add(adis), tvam.Add(vam), tbill.Add(tsstam)
		vatRate := l.VATRate.Div(decimal.NewFromInt(100))
		if v79 {
			vatRate = l.VATRate.Truncate(2)
		}
		body = append(body, map[string]any{
			"sstid": json.Number(l.ItemCode), "sstt": l.Name, "mu": json.Number(l.UnitCode), "am": num(l.Quantity), "fee": num(fee),
			"cfee": nil, "cut": nil, "exr": nil, "prdis": num(prdis), "dis": num(dis), "adis": num(adis),
			"vra": num(vatRate), "vam": num(vam), "odt": nil, "odr": nil, "odam": nil, "olt": nil, "olr": nil, "olam": nil,
			"consfee": nil, "spro": nil, "bros": nil, "tcpbs": nil, "cop": nil, "vop": nil, "bsrn": nil, "tsstam": num(tsstam),
		})
	}
	var cap, insp any
	switch in.Settlement {
	case 1:
		cap = num(tbill)
	case 2:
		insp = num(tbill)
	}
	inty := 1 // نوع اول: با مشخصات خریدار
	if in.BuyerNationalID == "" && in.BuyerEconomicCode == "" {
		inty = 2
	}
	if in.InvoiceType != 0 {
		inty = in.InvoiceType
	}
	pattern := in.Pattern
	if pattern == 0 {
		pattern = 1
	}
	registrationTime := any(in.Created.UnixMilli())
	if v79 && in.Created.IsZero() {
		registrationTime = nil
	}
	header := map[string]any{
		"taxid": in.TaxID, "indatim": in.Issued.UnixMilli(), "indati2m": registrationTime, "inty": inty, "inno": in.Serial,
		"irtaxid": opt(in.ReferenceTaxID), "inp": pattern, "ins": in.Subject, "tins": in.SellerEconomicCode, "tob": in.BuyerType,
		"bid": opt(in.BuyerNationalID), "tinb": opt(in.BuyerEconomicCode), "sbc": nil, "bpc": opt(in.BuyerPostalCode), "bbc": nil, "ft": nil,
		"bpn": nil, "scln": nil, "scc": nil, "crn": nil, "billid": nil, "tprdis": num(tprdis), "tdis": num(tdis), "tadis": num(tadis),
		"tvam": num(tvam), "todam": json.Number("0"), "tbill": num(tbill), "setm": in.Settlement, "cap": cap, "insp": insp,
		"tvop": nil, "dpvb": nil, "tax17": nil,
	}
	return json.Marshal(map[string]any{"header": header, "body": body, "payments": []any{}})
}

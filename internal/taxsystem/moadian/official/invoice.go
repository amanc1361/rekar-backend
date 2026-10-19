package official

import (
	"encoding/json"
	"errors"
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

// InvoiceLine — ردیف آماده‌ی بدنه (شناسه‌ها و واحد از نگاشت ماژول مالیاتی)
type InvoiceLine struct {
	ItemCode  string // sstid، ۱۳ رقم
	UnitCode  string // mu، از جدول پیوست ۸ دستورالعمل صدور صورتحساب الکترونیکی
	Name      string
	Quantity  decimal.Decimal
	Gross     decimal.Decimal // مقدار × فی
	Discount  decimal.Decimal
	Allocated decimal.Decimal // سهم اضافات منهای کسورات فاکتور
	VATRate   decimal.Decimal // درصد
	VATAmount decimal.Decimal
}

type InvoiceInput struct {
	TaxID, Serial      string
	Issued, Created    time.Time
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
	var tprdis, tdis, tadis, tvam, tbill decimal.Decimal
	body := make([]map[string]any, 0, len(in.Lines))
	for _, l := range in.Lines {
		prdis, dis := l.Gross.Round(0), l.Discount.Round(0)
		if l.Allocated.IsPositive() {
			prdis = prdis.Add(l.Allocated.Round(0))
		} else {
			dis = dis.Add(l.Allocated.Neg().Round(0))
		}
		adis := prdis.Sub(dis)
		vam := l.VATAmount.Round(0)
		fee := prdis
		if !l.Quantity.IsZero() {
			fee = prdis.DivRound(l.Quantity, 4)
		}
		tsstam := adis.Add(vam)
		tprdis, tdis, tadis, tvam, tbill = tprdis.Add(prdis), tdis.Add(dis), tadis.Add(adis), tvam.Add(vam), tbill.Add(tsstam)
		body = append(body, map[string]any{
			"sstid": json.Number(l.ItemCode), "sstt": l.Name, "mu": json.Number(l.UnitCode), "am": num(l.Quantity), "fee": num(fee),
			"cfee": nil, "cut": nil, "exr": nil, "prdis": num(prdis), "dis": num(dis), "adis": num(adis),
			"vra": num(l.VATRate.Div(decimal.NewFromInt(100))), "vam": num(vam), "odt": nil, "odr": nil, "odam": nil, "olt": nil, "olr": nil, "olam": nil,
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
	header := map[string]any{
		"taxid": in.TaxID, "indatim": in.Issued.UnixMilli(), "indati2m": in.Created.UnixMilli(), "inty": inty, "inno": in.Serial,
		"irtaxid": opt(in.ReferenceTaxID), "inp": 1, "ins": in.Subject, "tins": in.SellerEconomicCode, "tob": in.BuyerType,
		"bid": opt(in.BuyerNationalID), "tinb": opt(in.BuyerEconomicCode), "sbc": nil, "bpc": opt(in.BuyerPostalCode), "bbc": nil, "ft": nil,
		"bpn": nil, "scln": nil, "scc": nil, "crn": nil, "billid": nil, "tprdis": num(tprdis), "tdis": num(tdis), "tadis": num(tadis),
		"tvam": num(tvam), "todam": json.Number("0"), "tbill": num(tbill), "setm": in.Settlement, "cap": cap, "insp": insp,
		"tvop": nil, "dpvb": nil, "tax17": nil,
	}
	return json.Marshal(map[string]any{"header": header, "body": body})
}

package http

import (
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// ظرفیت ثابت ردیف در هر صفحه A4 افقی (کمی محافظه‌کارانه تا سرریز نشود).
const (
	jlFirstPageCap = 19
	jlOtherPageCap = 24
)

// JournalLedgerPrint — GET /accounting/reports/journal-ledger/print
// نسخه‌ی آماده‌ی چاپِ دفتر روزنامه که مستقیماً HTML را استریم می‌کند.
// صفحه‌بندی با ظرفیت ثابت و «نقل از/به صفحه» به‌صورت درجا محاسبه می‌شود؛
// حافظه‌ی سرور ثابت می‌ماند (یک سند در حافظه) و مناسب حجم بالاست.
func (h *Handler) JournalLedgerPrint(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	q := r.URL.Query()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	pr := &jlPrinter{
		w:         w,
		company:   q.Get("company"),
		period:    q.Get("period"),
		autoPrint: q.Get("auto") != "0",
	}
	if f, ok := w.(http.Flusher); ok {
		pr.flusher = f
	}

	pr.writeHead()
	streamErr := h.journalLedger.Stream(r.Context(), filter, func(doc *domain.JournalLedgerRow) error {
		pr.writeDoc(doc)
		return nil
	})
	pr.writeFoot(streamErr)
}

// FloatingSubLedgerPrint — GET /accounting/reports/floating-sub-ledger/{floatingSubId}/print
// نسخه‌ی چاپ کارت حساب یک تفصیل شناور. چون داده‌ی یک تفصیل کران‌دار است،
// جدول یکجا ساخته و صفحه‌بندی به موتور چاپ مرورگر سپرده می‌شود (سرصفحه تکرارشونده).
func (h *Handler) FloatingSubLedgerPrint(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	subID, err := uuid.Parse(chi.URLParam(r, "floatingSubId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	report, err := h.floatingSubLedger.Execute(r.Context(), filter, subID)
	if err != nil {
		response.Error(w, err)
		return
	}

	q := r.URL.Query()
	company := html.EscapeString(q.Get("company"))
	period := html.EscapeString(q.Get("period"))
	auto := ""
	if q.Get("auto") != "0" {
		auto = `<script>window.addEventListener('load',function(){setTimeout(function(){window.print();},250);});</script>`
	}

	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html dir="rtl" lang="fa"><head><meta charset="utf-8"><title>کارت حساب تفصیل</title>
<style>
  @page { size: A4 landscape; margin: 8mm; }
  * { box-sizing: border-box; }
  body { font-family: Tahoma, "Iranian Sans", Arial, sans-serif; font-size: 10px; color:#111; margin:0; }
  .toolbar { position: sticky; top:0; background:#f4f4f5; border-bottom:1px solid #ddd; padding:8px 12px; display:flex; gap:8px; }
  .toolbar button { font-family:inherit; font-size:13px; padding:6px 14px; cursor:pointer; border:1px solid #999; border-radius:6px; background:#fff; }
  .rpt-head { text-align:center; margin:8px 0; }
  .rpt-head .co { font-size:15px; font-weight:bold; }
  .rpt-head .rp { font-size:13px; margin-top:2px; }
  .rpt-head .sub { font-size:12px; margin-top:2px; }
  .rpt-head .pd { font-size:10px; color:#555; margin-top:2px; }
  table { width:100%; border-collapse:collapse; }
  thead { display: table-header-group; }
  th { border:1px solid #333; background:#eee; padding:3px 4px; font-size:9px; }
  td { border:1px solid #999; padding:2px 4px; }
  tr { break-inside: avoid; }
  td.num { text-align:left; direction:ltr; font-variant-numeric: tabular-nums; }
  td.c { text-align:center; }
  tr.open td, tr.total td { background:#efefef; font-weight:bold; }
  @media print { .toolbar { display:none; } }
` + vazirFontFaceCSS + `</style>` + auto + `</head><body>`)

	b.WriteString(`<div class="toolbar"><button onclick="window.print()">چاپ / ذخیره PDF</button><button onclick="window.close()">بستن</button></div>`)
	b.WriteString(`<div class="rpt-head">`)
	if company != "" {
		b.WriteString(`<div class="co">` + company + `</div>`)
	}
	b.WriteString(`<div class="rp">کارت حساب تفصیل</div>`)
	subLine := html.EscapeString(report.SubCode + " — " + report.SubName)
	if report.DimensionType != "" {
		subLine += " (" + html.EscapeString(report.DimensionType) + ")"
	}
	b.WriteString(`<div class="sub">` + subLine + `</div>`)
	if period != "" {
		b.WriteString(`<div class="pd">` + period + `</div>`)
	}
	b.WriteString(`</div>`)

	b.WriteString(`<table><thead><tr>
    <th style="width:3%">ردیف</th><th style="width:9%">تاریخ</th><th style="width:7%">شماره سند</th>
    <th style="width:9%">کد حساب</th><th style="width:18%">نام حساب</th><th style="width:23%">شرح</th>
    <th style="width:9%">بدهکار</th><th style="width:9%">بستانکار</th><th style="width:10%">مانده</th>
  </tr></thead><tbody>`)

	// مانده ابتدای دوره
	b.WriteString(`<tr class="open"><td colspan="6" class="c">مانده ابتدای دوره</td>` +
		`<td></td><td></td><td class="num">` + fmtMoneyForce(report.OpeningBalance) + `</td></tr>`)

	for i, row := range report.Rows {
		desc := row.LineDescription
		if desc == "" {
			desc = row.EntryDescription
		}
		b.WriteString(`<tr>`)
		b.WriteString(`<td class="c">` + toPersianDigits(fmt.Sprintf("%d", i+1)) + `</td>`)
		b.WriteString(`<td class="c">` + fmtJalali(row.EntryDate) + `</td>`)
		b.WriteString(`<td class="c">` + toPersianDigits(fmt.Sprintf("%d", row.DocumentNumber)) + `</td>`)
		b.WriteString(`<td class="c">` + html.EscapeString(row.AccountCode) + `</td>`)
		b.WriteString(`<td>` + html.EscapeString(row.AccountName) + `</td>`)
		b.WriteString(`<td>` + html.EscapeString(desc) + `</td>`)
		b.WriteString(`<td class="num">` + fmtMoney(row.Debit) + `</td>`)
		b.WriteString(`<td class="num">` + fmtMoney(row.Credit) + `</td>`)
		b.WriteString(`<td class="num">` + fmtMoneyForce(row.RunningBalance) + `</td>`)
		b.WriteString(`</tr>`)
	}

	b.WriteString(`<tr class="total"><td colspan="6" class="c">جمع کل / مانده پایان دوره</td>` +
		`<td class="num">` + fmtMoneyForce(report.TotalDebit) + `</td>` +
		`<td class="num">` + fmtMoneyForce(report.TotalCredit) + `</td>` +
		`<td class="num">` + fmtMoneyForce(report.ClosingBalance) + `</td></tr>`)

	b.WriteString(`</tbody></table></body></html>`)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(b.String()))
}

type jlPrinter struct {
	w         http.ResponseWriter
	flusher   http.Flusher
	company   string
	period    string
	autoPrint bool

	started    bool
	pageOpen   bool
	pageNo     int
	rowsOnPage int
	currentCap int
	seq        int
	cumDebit   decimal.Decimal
	cumCredit  decimal.Decimal
}

func (p *jlPrinter) flush(s string) {
	_, _ = p.w.Write([]byte(s))
	if p.flusher != nil {
		p.flusher.Flush()
	}
}

func (p *jlPrinter) writeHead() {
	company := html.EscapeString(p.company)
	if company == "" {
		company = "دفتر روزنامه"
	}
	period := html.EscapeString(p.period)
	auto := ""
	if p.autoPrint {
		auto = `<script>window.addEventListener('load',function(){setTimeout(function(){window.print();},250);});</script>`
	}
	p.flush(`<!DOCTYPE html>
<html dir="rtl" lang="fa">
<head>
<meta charset="utf-8">
<title>دفتر روزنامه</title>
<style>
  @page { size: A4 landscape; margin: 8mm 8mm 12mm 8mm; }
  * { box-sizing: border-box; }
  body { font-family: Tahoma, "Iranian Sans", Arial, sans-serif; font-size: 10px; color: #111; margin: 0; }
  .toolbar { position: sticky; top: 0; background:#f4f4f5; border-bottom:1px solid #ddd; padding:8px 12px; display:flex; gap:8px; align-items:center; }
  .toolbar button { font-family: inherit; font-size: 13px; padding: 6px 14px; cursor: pointer; border:1px solid #999; border-radius:6px; background:#fff; }
  .toolbar .title { font-weight: bold; margin-inline-start: 8px; color:#333; }
  .page { padding: 4px 2px; }
  .page + .page { break-before: page; page-break-before: always; }
  .rpt-head { text-align:center; margin-bottom:6px; }
  .rpt-head .co { font-size: 15px; font-weight: bold; }
  .rpt-head .rp { font-size: 13px; margin-top:2px; }
  .rpt-head .pd { font-size: 10px; color:#555; margin-top:2px; }
  table { width:100%; border-collapse: collapse; table-layout: fixed; }
  thead th { border:1px solid #333; background:#eee; padding:3px 2px; font-size:9px; text-align:center; }
  tbody td { border:1px solid #999; padding:2px 3px; height: 20px; overflow:hidden; white-space:nowrap; text-overflow:ellipsis; }
  td.num { text-align:left; direction:ltr; font-variant-numeric: tabular-nums; }
  td.c { text-align:center; }
  tr.carry td { background:#fafafa; font-weight:bold; }
  tr.total td { background:#efefef; font-weight:bold; border-top:2px solid #333; }
  .col-seq{width:3%} .col-date{width:8%} .col-doc{width:6%} .col-jn{width:6%}
  .col-code{width:8%} .col-acc{width:16%} .col-desc{width:23%} .col-dim{width:12%}
  .col-deb{width:9%} .col-cred{width:9%}
  @media print { .toolbar { display:none; } body { font-size: 9.5px; } }
` + vazirFontFaceCSS + `</style>
` + auto + `
</head>
<body>
<div class="toolbar">
  <button onclick="window.print()">چاپ / ذخیره PDF</button>
  <button onclick="window.close()">بستن</button>
  <span class="title">` + company + (func() string {
		if period != "" {
			return " — " + period
		}
		return ""
	}()) + `</span>
</div>
`)
}

func (p *jlPrinter) colHeaders() string {
	return `<thead><tr>
    <th class="col-seq">ردیف</th>
    <th class="col-date">تاریخ</th>
    <th class="col-doc">شماره سند</th>
    <th class="col-jn">شماره روزنامه</th>
    <th class="col-code">کد حساب</th>
    <th class="col-acc">نام حساب</th>
    <th class="col-desc">شرح</th>
    <th class="col-dim">تفصیل</th>
    <th class="col-deb">بدهکار</th>
    <th class="col-cred">بستانکار</th>
  </tr></thead>`
}

func (p *jlPrinter) openPage() {
	isFirst := p.pageNo == 0
	var b strings.Builder
	b.WriteString(`<section class="page">`)
	if isFirst {
		co := html.EscapeString(p.company)
		if co == "" {
			co = "شرکت"
		}
		b.WriteString(`<div class="rpt-head"><div class="co">` + co + `</div>`)
		b.WriteString(`<div class="rp">دفتر روزنامه</div>`)
		if p.period != "" {
			b.WriteString(`<div class="pd">` + html.EscapeString(p.period) + `</div>`)
		}
		b.WriteString(`</div>`)
		p.currentCap = jlFirstPageCap
	} else {
		p.currentCap = jlOtherPageCap
	}
	b.WriteString(`<table>` + p.colHeaders() + `<tbody>`)
	if !isFirst {
		// نقل از صفحه قبل
		b.WriteString(p.carryRow("نقل از صفحه قبل"))
	}
	p.flush(b.String())
	p.pageOpen = true
	p.rowsOnPage = 0
	p.pageNo++
	p.started = true
}

func (p *jlPrinter) carryRow(label string) string {
	return `<tr class="carry">
    <td colspan="8" class="c">` + label + `</td>
    <td class="num">` + fmtMoneyForce(p.cumDebit) + `</td>
    <td class="num">` + fmtMoneyForce(p.cumCredit) + `</td>
  </tr>`
}

func (p *jlPrinter) closePage(final bool) {
	var b strings.Builder
	if final {
		b.WriteString(`<tr class="total">
      <td colspan="8" class="c">جمع کل دوره</td>
      <td class="num">` + fmtMoneyForce(p.cumDebit) + `</td>
      <td class="num">` + fmtMoneyForce(p.cumCredit) + `</td>
    </tr>`)
	} else {
		b.WriteString(p.carryRow("نقل به صفحه بعد"))
	}
	b.WriteString(`</tbody></table></section>`)
	p.flush(b.String())
	p.pageOpen = false
}

func (p *jlPrinter) writeDoc(doc *domain.JournalLedgerRow) {
	dateStr := fmtJalali(doc.EntryDate)
	docNo := toPersianDigits(fmt.Sprintf("%d", doc.DocumentNumber))
	jn := ""
	if doc.JournalNumber != nil {
		jn = toPersianDigits(fmt.Sprintf("%d", *doc.JournalNumber))
	}
	for i, ln := range doc.Lines {
		if !p.pageOpen {
			p.openPage()
		} else if p.rowsOnPage >= p.currentCap {
			p.closePage(false)
			p.openPage()
		}
		p.seq++
		first := i == 0
		date, dn, jnum := "", "", ""
		if first {
			date, dn, jnum = dateStr, docNo, jn
		}
		p.cumDebit = p.cumDebit.Add(ln.Debit)
		p.cumCredit = p.cumCredit.Add(ln.Credit)

		var b strings.Builder
		b.WriteString(`<tr>`)
		b.WriteString(`<td class="c">` + toPersianDigits(fmt.Sprintf("%d", p.seq)) + `</td>`)
		b.WriteString(`<td class="c">` + date + `</td>`)
		b.WriteString(`<td class="c">` + dn + `</td>`)
		b.WriteString(`<td class="c">` + jnum + `</td>`)
		b.WriteString(`<td class="c">` + html.EscapeString(ln.AccountCode) + `</td>`)
		b.WriteString(`<td>` + html.EscapeString(ln.AccountName) + `</td>`)
		desc := ln.Description
		if desc == "" && first {
			desc = doc.Description
		}
		b.WriteString(`<td title="` + html.EscapeString(desc) + `">` + html.EscapeString(desc) + `</td>`)
		b.WriteString(`<td title="` + html.EscapeString(ln.DimensionsLabel) + `">` + html.EscapeString(ln.DimensionsLabel) + `</td>`)
		b.WriteString(`<td class="num">` + fmtMoney(ln.Debit) + `</td>`)
		b.WriteString(`<td class="num">` + fmtMoney(ln.Credit) + `</td>`)
		b.WriteString(`</tr>`)
		p.flush(b.String())
		p.rowsOnPage++
	}
}

func (p *jlPrinter) writeFoot(streamErr error) {
	if streamErr != nil {
		// خطای میانه‌ی استریم: هدر قبلاً ۲۰۰ فرستاده شده، فقط پیام قابل‌مشاهده اضافه می‌کنیم.
		if p.pageOpen {
			p.closePage(true)
		}
		p.flush(`<div style="color:#b00;padding:12px;font-size:12px">خطا در تولید گزارش: ` +
			html.EscapeString(streamErr.Error()) + `</div></body></html>`)
		return
	}
	if !p.started {
		p.flush(`<section class="page"><div class="rpt-head"><div class="co">` +
			html.EscapeString(p.company) + `</div><div class="rp">دفتر روزنامه</div></div>` +
			`<div style="text-align:center;padding:24px;color:#666">سندی در این بازه یافت نشد.</div></section>`)
	} else if p.pageOpen {
		p.closePage(true)
	}
	p.flush(`</body></html>`)
}

// ── Formatting helpers ───────────────────────────────────────────

// fmtMoney مبلغ را با جداکننده‌ی هزارگان و ارقام فارسی برمی‌گرداند؛ صفر → خالی.
func fmtMoney(d decimal.Decimal) string {
	if d.IsZero() {
		return ""
	}
	return fmtMoneyForce(d)
}

func fmtMoneyForce(d decimal.Decimal) string {
	neg := d.IsNegative()
	s := d.Abs().String()
	intPart := s
	frac := ""
	if idx := strings.IndexByte(s, '.'); idx >= 0 {
		intPart = s[:idx]
		frac = s[idx:]
	}
	grouped := groupThousands(intPart)
	out := grouped + frac
	if neg {
		out = "(" + out + ")"
	}
	return toPersianDigits(out)
}

func groupThousands(s string) string {
	n := len(s)
	if n <= 3 {
		return s
	}
	var b strings.Builder
	rem := n % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if n > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		b.WriteString(s[i : i+3])
		if i+3 < n {
			b.WriteByte(',')
		}
	}
	return b.String()
}

var persianDigits = []rune{'۰', '۱', '۲', '۳', '۴', '۵', '۶', '۷', '۸', '۹'}

func toPersianDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(persianDigits[r-'0'])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// fmtJalali تاریخ میلادی را به رشته‌ی شمسی «yyyy/mm/dd» با ارقام فارسی تبدیل می‌کند.
func fmtJalali(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	jy, jm, jd := gregorianToJalali(t.Year(), int(t.Month()), t.Day())
	return toPersianDigits(fmt.Sprintf("%04d/%02d/%02d", jy, jm, jd))
}

// gregorianToJalali تبدیل تقویم میلادی به جلالی (الگوریتم استاندارد jalaali).
func gregorianToJalali(gy, gm, gd int) (jy, jm, jd int) {
	gDaysInMonth := []int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 355666 + (365 * gy) + ((gy2 + 3) / 4) - ((gy2 + 99) / 100) +
		((gy2 + 399) / 400) + gd + gDaysInMonth[gm-1]
	jy = -1595 + (33 * (days / 12053))
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	if days < 186 {
		jm = 1 + days/31
		jd = 1 + days%31
	} else {
		jm = 7 + (days-186)/30
		jd = 1 + (days-186)%30
	}
	return jy, jm, jd
}

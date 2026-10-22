package partyreports

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/pdfrender"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/xlsxexport"
	"github.com/shopspring/decimal"
)

type Handler struct{ s *Service }

func NewHandler(s *Service) *Handler { return &Handler{s: s} }

// RegisterRoutes — بخش طرف حساب‌های فروشگاه (ماژول SAL و زیرمجموعه‌ی طرف حساب‌ها)
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SAL"), middleware.RequireFeature("sal.customers"))
		fin := middleware.RequirePermission("store:party_report:read")
		b := "/store/party-reports"
		r.With(fin).Get(b+"/balances/{nature:debtors|creditors|zero}", h.balances)
		r.With(fin).Get(b+"/ledger/{id}", h.ledger)
		r.With(fin).Get(b+"/statement/{id}/print", h.statementHTML)
		r.With(fin).Get(b+"/statement/{id}/pdf", h.statementPDF)
		r.With(fin).Get(b+"/last-transactions", h.last)
		r.With(fin).Get(b+"/aging/{direction:receivable|payable}", h.aging)
		r.With(middleware.RequirePermission("store:customer_analytics:read")).Get(b+"/customers", h.customers)
	})
}

func (h *Handler) aging(w http.ResponseWriter, r *http.Request) {
	direction := chi.URLParam(r, "direction")
	rows, totals, err := h.s.Aging(r.Context(), contextkey.TenantID(r.Context()), direction)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"as_of": today(), "direction": direction, "rows": rows, "totals": totals})
}

func xlsx(r *http.Request) bool { return r.URL.Query().Get("format") == "xlsx" }

func exportValues(r *http.Request) {
	if xlsx(r) {
		q := r.URL.Query()
		q.Set("export", "1")
		r.URL.RawQuery = q.Encode()
	}
}

func (h *Handler) company(ctx context.Context, tenantID uuid.UUID) string {
	var name string
	_ = h.s.db.QueryRow(ctx, `SELECT COALESCE(NULLIF(legal_name, ''), name) FROM tenants WHERE id = $1`, tenantID).Scan(&name)
	return name
}

func send(w http.ResponseWriter, name string, rep *xlsxexport.Report) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.xlsx"`)
	if err := xlsxexport.Write(w, rep); err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
	}
}

func nature(b decimal.Decimal) string {
	switch {
	case b.IsPositive():
		return "بدهکار"
	case b.IsNegative():
		return "بستانکار"
	}
	return "بی‌حساب"
}

var balanceTitle = map[string]string{"debtors": "اشخاص بدهکار", "creditors": "اشخاص بستانکار", "zero": "اشخاص بی‌حساب"}

func asOfLine(r *http.Request) string {
	if d, _ := dateParam(r.URL.Query(), "as_of"); d != nil {
		return "مانده تا پایان " + jalali.Format(*d)
	}
	return "مانده تا پایان " + jalali.Format(today())
}

func (h *Handler) balances(w http.ResponseWriter, r *http.Request) {
	tn := contextkey.TenantID(r.Context())
	nat := chi.URLParam(r, "nature")
	exportValues(r)
	rows, tot, q, err := h.s.Balances(r.Context(), tn, nat, r.URL.Query())
	if err != nil {
		response.Error(w, err)
		return
	}
	if !xlsx(r) {
		response.OKWithMeta(w, map[string]any{"rows": rows, "totals": tot}, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: tot.Count, TotalPages: q.TotalPages(tot.Count)})
		return
	}
	send(w, nat, &xlsxexport.Report{Company: h.company(r.Context(), tn), Title: balanceTitle[nat], Lines: []string{asOfLine(r)},
		Columns: []xlsxexport.Column{{Header: "کد"}, {Header: "نام"}, {Header: "نوع طرف حساب"}, {Header: "جمع بدهکار", Kind: xlsxexport.Number},
			{Header: "جمع بستانکار", Kind: xlsxexport.Number}, {Header: "مانده", Kind: xlsxexport.Number}, {Header: "نوع مانده"}},
		Rows: func(emit func([]any) error) error {
			for _, x := range rows {
				if err := emit([]any{x.Code, x.Name, PartyTypeLabel[x.Type], x.Debit, x.Credit, x.Balance.Abs(), nature(x.Balance)}); err != nil {
					return err
				}
			}
			return nil
		},
		Totals: []any{"جمع (" + strconv.FormatInt(tot.Count, 10) + " شخص)", nil, nil, tot.Debit, tot.Credit, tot.Balance.Abs(), nature(tot.Balance)}})
}

func (h *Handler) loadLedger(w http.ResponseWriter, r *http.Request, forceAll bool) (*Ledger, bool) {
	tn := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, bad("INVALID_ID", "شناسه نامعتبر است"))
		return nil, false
	}
	v := r.URL.Query()
	if forceAll {
		v.Set("export", "1")
	}
	f, err := LedgerFilter(v)
	if err != nil {
		response.Error(w, err)
		return nil, false
	}
	l, err := h.s.PartyLedger(r.Context(), tn, id, f)
	if err != nil {
		response.Error(w, err)
		return nil, false
	}
	return l, true
}

// ledger — گردش حساب شخص (JSON صفحه‌بندی‌شده؛ format=xlsx همه‌ی ردیف‌ها؛ statement=1 ← ستون‌های صورت‌حساب)
func (h *Handler) ledger(w http.ResponseWriter, r *http.Request) {
	l, ok := h.loadLedger(w, r, xlsx(r))
	if !ok {
		return
	}
	if !xlsx(r) {
		response.OK(w, map[string]any{"party": l.Party, "party_type_label": PartyTypeLabel[l.Party.Type], "from": l.From, "to": l.To,
			"opening_balance": l.Opening, "total_debit": l.TotalDebit, "total_credit": l.TotalCredit, "period_debit": l.PeriodDebit,
			"period_credit": l.PeriodCredit, "closing_balance": l.Closing, "closing_nature": nature(l.Closing), "total": l.Total, "rows": l.Rows})
		return
	}
	statement := r.URL.Query().Get("statement") == "1"
	title := "گردش حساب شخص"
	cols := []xlsxexport.Column{{Header: "ردیف"}, {Header: "تاریخ", Kind: xlsxexport.Date}, {Header: "شماره سند"}, {Header: "نوع / منبع سند"},
		{Header: "شماره سند مبنا"}, {Header: "حساب"}, {Header: "شرح", Width: 40}, {Header: "بدهکار", Kind: xlsxexport.Number},
		{Header: "بستانکار", Kind: xlsxexport.Number}, {Header: "مانده", Kind: xlsxexport.Number}, {Header: "نوع مانده"}}
	if statement {
		title = "صورت‌حساب شخص"
		cols = []xlsxexport.Column{{Header: "تاریخ", Kind: xlsxexport.Date}, {Header: "شرح", Width: 44}, {Header: "شماره سند"},
			{Header: "بدهکار", Kind: xlsxexport.Number}, {Header: "بستانکار", Kind: xlsxexport.Number}, {Header: "مانده", Kind: xlsxexport.Number}, {Header: "نوع مانده"}}
	}
	tot := []any{"جمع دوره و مانده‌ی پایان", nil, nil, nil, nil, nil, nil, l.TotalDebit, l.TotalCredit, l.Closing.Abs(), nature(l.Closing)}
	if statement {
		tot = []any{"جمع و مانده‌ی نهایی", nil, nil, l.TotalDebit, l.TotalCredit, l.Closing.Abs(), nature(l.Closing)}
	}
	send(w, "party-"+map[bool]string{true: "statement", false: "ledger"}[statement], &xlsxexport.Report{Company: h.company(r.Context(), contextkey.TenantID(r.Context())),
		Title: title + " — " + l.Party.Code + " " + l.Party.Name,
		Lines: []string{"نوع طرف حساب: " + PartyTypeLabel[l.Party.Type], "بازه: " + jalali.Format(l.From) + " تا " + jalali.Format(l.To),
			"مانده‌ی ابتدای دوره: " + l.Opening.Abs().StringFixed(0) + " (" + nature(l.Opening) + ")"},
		Columns: cols, Totals: tot,
		Rows: func(emit func([]any) error) error {
			for i := range l.Rows {
				x := &l.Rows[i]
				vals := []any{strconv.Itoa(i + 1), x.EntryDate, strconv.Itoa(x.DocumentNumber), OperationLabel(x), x.Reference, x.AccountCode + " " + x.AccountName,
					x.Description, x.Debit, x.Credit, x.Balance.Abs(), nature(x.Balance)}
				if statement {
					vals = []any{x.EntryDate, describe(x), strconv.Itoa(x.DocumentNumber), x.Debit, x.Credit, x.Balance.Abs(), nature(x.Balance)}
				}
				if err := emit(vals); err != nil {
					return err
				}
			}
			return nil
		}})
}

// OperationLabel — نوع/منبع سند: عنوان سند خودکار (ابطال برای معکوس)، یا منشأ سند
func OperationLabel(r *detailactivity.TurnoverRow) string {
	switch {
	case r.Source == "reversal" && r.DocTypeTitle != "":
		return "ابطال " + r.DocTypeTitle
	case r.DocTypeTitle != "":
		return r.DocTypeTitle
	case r.Source == "opening":
		return "سند افتتاحیه"
	case r.Source == "closing":
		return "سند اختتامیه"
	case r.Source == "reversal":
		return "سند معکوس"
	case r.Source != "manual":
		// سند خودکار بی‌نوع سند (مثلاً از ماژول‌های قدیمی): «دستی» نیست
		if m := sourceModuleLabel[r.SourceModule]; m != "" {
			return "سند خودکار " + m
		}
		return "سند خودکار"
	}
	return "سند دستی"
}

var sourceModuleLabel = map[string]string{"STORE": "فروشگاه", "TREASURY": "خزانه‌داری", "INVENTORY": "انبار", "SALES": "فروش", "PAYROLL": "حقوق", "FA": "دارایی ثابت", "PRD": "تولید"}

// describe — شرح صورت‌حساب: نوع سند و شماره‌ی مبنا، به‌علاوه‌ی شرح سند
func describe(r *detailactivity.TurnoverRow) string {
	s := OperationLabel(r)
	if r.Reference != "" {
		s += " " + r.Reference
	}
	if r.Description != "" && !strings.Contains(r.Description, OperationLabel(r)) {
		s += " — " + r.Description
	}
	return s
}

func money(d decimal.Decimal) string {
	s := d.Abs().Round(0).String()
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

var statementTpl = template.Must(template.New("st").Funcs(template.FuncMap{"money": money, "jdate": jalali.Format, "nature": nature, "inc": func(i int) int { return i + 1 }}).Parse(`<!doctype html>
<html lang="fa" dir="rtl"><head><meta charset="utf-8"><title>صورت‌حساب {{.Party.Name}}</title>
<style>
@page { size: A4; margin: 14mm 12mm; }
body { font-family: Vazirmatn, Tahoma, sans-serif; font-size: 11.5px; color: #111; margin: 0; }
.head { display: flex; justify-content: space-between; align-items: flex-end; border-bottom: 2px solid #111; padding-bottom: 8px; margin-bottom: 10px; }
.head h1 { font-size: 18px; margin: 0; } .muted { color: #555; }
.info { display: grid; grid-template-columns: repeat(3, 1fr); gap: 4px 16px; margin-bottom: 10px; }
table { width: 100%; border-collapse: collapse; } th, td { border: 1px solid #999; padding: 4px 6px; }
th { background: #eee; font-weight: 600; } td.n { text-align: left; direction: ltr; white-space: nowrap; }
tr.sum td { font-weight: 700; background: #f5f5f5; } thead { display: table-header-group; } tr { page-break-inside: avoid; }
.sign { display: flex; justify-content: space-around; margin-top: 40px; }
</style></head><body>
<div class="head"><div><div class="muted">{{.Company}}</div><h1>صورت‌حساب شخص</h1></div>
<div class="muted">تاریخ تهیه: {{jdate .Now}}</div></div>
<div class="info">
<div>طرف حساب: <b>{{.Party.Name}}</b></div><div>کد: <b>{{.Party.Code}}</b></div><div>نوع: {{.TypeLabel}}</div>
<div>بازه: <b>{{jdate .From}}</b> تا <b>{{jdate .To}}</b></div>{{if .Party.Mobile}}<div>تلفن: {{.Party.Mobile}}</div>{{end}}
<div>مانده‌ی ابتدای دوره: <b>{{money .Opening}}</b> {{nature .Opening}}</div></div>
<table><thead><tr><th>ردیف</th><th>تاریخ</th><th>شرح</th><th>شماره سند</th><th>بدهکار</th><th>بستانکار</th><th>مانده</th><th>تشخیص</th></tr></thead><tbody>
<tr><td></td><td>{{jdate .From}}</td><td>مانده‌ی ابتدای دوره</td><td></td><td></td><td></td><td class="n">{{money .Opening}}</td><td>{{nature .Opening}}</td></tr>
{{range $i, $r := .Rows}}<tr><td>{{inc $i}}</td><td>{{jdate $r.EntryDate}}</td><td>{{index $.Desc $i}}</td><td>{{$r.DocumentNumber}}</td>
<td class="n">{{if $r.Debit.IsPositive}}{{money $r.Debit}}{{end}}</td><td class="n">{{if $r.Credit.IsPositive}}{{money $r.Credit}}{{end}}</td>
<td class="n">{{money $r.Balance}}</td><td>{{nature $r.Balance}}</td></tr>{{end}}
<tr class="sum"><td colspan="4">جمع دوره</td><td class="n">{{money .TotalDebit}}</td><td class="n">{{money .TotalCredit}}</td><td class="n">{{money .Closing}}</td><td>{{nature .Closing}}</td></tr>
</tbody></table>
<p>مانده‌ی نهایی در {{jdate .To}}: <b>{{money .Closing}}</b> ریال — {{nature .Closing}}</p>
<div class="sign"><div>مهر و امضای شرکت</div><div>تأیید طرف حساب</div></div>
{{if .Auto}}<script>window.onload = () => window.print();</script>{{end}}
</body></html>`))

// statementHTML — نسخه‌ی رسمی چاپ صورت‌حساب (همه‌ی ردیف‌های دوره)؛ PDF همین صفحه را رندر می‌کند
func (h *Handler) statementHTML(w http.ResponseWriter, r *http.Request) {
	l, ok := h.loadLedger(w, r, true)
	if !ok {
		return
	}
	desc := make([]string, len(l.Rows))
	for i := range l.Rows {
		desc[i] = describe(&l.Rows[i])
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = statementTpl.Execute(w, map[string]any{"Company": h.company(r.Context(), contextkey.TenantID(r.Context())), "Party": l.Party,
		"TypeLabel": PartyTypeLabel[l.Party.Type], "From": l.From, "To": l.To, "Opening": l.Opening, "Rows": l.Rows, "Desc": desc,
		"TotalDebit": l.TotalDebit, "TotalCredit": l.TotalCredit, "Closing": l.Closing, "Now": time.Now(), "Auto": r.URL.Query().Get("auto") != "0"})
}

// statementPDF — همان نسخه‌ی چاپ، رندرشده با سرویس PDF مشترک پروژه (Headless Chrome)
func (h *Handler) statementPDF(w http.ResponseWriter, r *http.Request) {
	renderer := pdfrender.Get()
	if renderer == nil {
		response.Error(w, apperror.ErrInternal.Wrap(errors.New("سرویس تولید PDF پیکربندی نشده است (CHROME_REMOTE_URL)")))
		return
	}
	if _, err := LedgerFilter(r.URL.Query()); err != nil {
		response.Error(w, err)
		return
	}
	self := os.Getenv("APP_SELF_URL")
	if self == "" {
		self = "http://localhost:8080"
	}
	q := r.URL.Query()
	q.Set("auto", "0")
	target := self + "/api/v1/store/party-reports/statement/" + chi.URLParam(r, "id") + "/print?" + q.Encode()
	headers := map[string]interface{}{"Authorization": r.Header.Get("Authorization"), "X-Tenant-ID": r.Header.Get("X-Tenant-ID")}
	if err := renderer.RenderURLToPDF(r.Context(), target, headers, w, "party-statement.pdf"); err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
	}
}

func (h *Handler) customers(w http.ResponseWriter, r *http.Request) {
	tn := contextkey.TenantID(r.Context())
	exportValues(r)
	rows, tot, q, err := h.s.Customers(r.Context(), tn, r.URL.Query())
	if err != nil {
		response.Error(w, err)
		return
	}
	if !xlsx(r) {
		response.OKWithMeta(w, map[string]any{"rows": rows, "totals": tot}, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: tot.Count, TotalPages: q.TotalPages(tot.Count)})
		return
	}
	ranking := r.URL.Query().Get("ranking") == "1"
	title := "عملکرد مشتریان"
	if ranking {
		title = "رده‌بندی مشتریان"
	}
	f, _ := dateParam(r.URL.Query(), "from")
	t, _ := dateParam(r.URL.Query(), "to")
	opt := func(d *decimal.Decimal) any {
		if d == nil {
			return nil
		}
		return *d
	}
	send(w, "customers", &xlsxexport.Report{Company: h.company(r.Context(), tn), Title: title,
		Lines: []string{"بازه: " + jalali.Format(*f) + " تا " + jalali.Format(*t), "مبالغ بدون مالیات بر ارزش افزوده؛ فروش خالص = فروش − برگشت از فروش"},
		Columns: []xlsxexport.Column{{Header: "رتبه"}, {Header: "کد"}, {Header: "نام مشتری"}, {Header: "تعداد فاکتور"}, {Header: "روزهای خرید"},
			{Header: "فروش", Kind: xlsxexport.Number}, {Header: "تعداد برگشت"}, {Header: "برگشت از فروش", Kind: xlsxexport.Number},
			{Header: "فروش خالص", Kind: xlsxexport.Number}, {Header: "میانگین هر فاکتور", Kind: xlsxexport.Number},
			{Header: "سود ناخالص", Kind: xlsxexport.Number}, {Header: "حاشیه‌ی سود٪", Kind: xlsxexport.Number}, {Header: "آخرین خرید", Kind: xlsxexport.Date}},
		Rows: func(emit func([]any) error) error {
			for _, x := range rows {
				if err := emit([]any{x.Rank, x.Code, x.Name, x.InvoiceCount, x.PurchaseDays, x.Sales, x.ReturnCount, x.Returns, x.NetSales,
					opt(x.AvgInvoice), x.GrossProfit, opt(x.Margin), x.LastPurchase}); err != nil {
					return err
				}
			}
			return nil
		},
		Totals: []any{"جمع", nil, strconv.FormatInt(tot.Count, 10) + " مشتری", tot.InvoiceCount, nil, tot.Sales, nil, tot.Returns, tot.NetSales, nil, tot.GrossProfit, nil, nil}})
}

func (h *Handler) last(w http.ResponseWriter, r *http.Request) {
	tn := contextkey.TenantID(r.Context())
	exportValues(r)
	rows, total, q, err := h.s.LastTransactions(r.Context(), tn, r.URL.Query())
	if err != nil {
		response.Error(w, err)
		return
	}
	if !xlsx(r) {
		response.OKWithMeta(w, rows, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
		return
	}
	send(w, "last-transactions", &xlsxexport.Report{Company: h.company(r.Context(), tn), Title: "آخرین معامله‌ی اشخاص",
		Lines: []string{"معامله: فاکتور خرید/فروش، برگشت‌ها، قبض دریافت/پرداخت (اسناد ابطال‌شده، دستی و افتتاحیه حساب نمی‌شوند)"},
		Columns: []xlsxexport.Column{{Header: "کد"}, {Header: "نام"}, {Header: "نوع طرف حساب"}, {Header: "تاریخ آخرین معامله", Kind: xlsxexport.Date},
			{Header: "نوع معامله"}, {Header: "شماره سند"}, {Header: "مبلغ", Kind: xlsxexport.Number}},
		Rows: func(emit func([]any) error) error {
			for _, x := range rows {
				var amt any
				if x.Amount != nil {
					amt = *x.Amount
				}
				if err := emit([]any{x.Code, x.Name, PartyTypeLabel[x.Type], x.Date, x.Kind, x.Number, amt}); err != nil {
					return err
				}
			}
			return nil
		}})
}

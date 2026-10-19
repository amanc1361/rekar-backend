package treasury

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/xlsxexport"
	"github.com/shopspring/decimal"
)

// registerReports — مسیرهای گزارش (فقط خواندنی). ?format=xlsx ← خروجی Excel همه‌ی ردیف‌های منطبق با فیلتر.
func (h *Handler) registerReports(r chi.Router) {
	if h.rep == nil {
		return
	}
	feat := middleware.RequireFeature("tre.reports")
	read := chi.Chain(middleware.RequirePermission("treasury:report:read"), feat).Handler
	r.With(read).Get("/treasury/reports/cheques-status/summary", h.chequeSummary)
	r.With(read).Get("/treasury/reports/liquidity", h.liquidity)
	r.With(read).Get("/treasury/reports/cash-account-turnover/{id}", h.cashTurnover)
	r.With(feat).Get("/treasury/reports/party-turnover/{id}", h.partyTurnover) // دسترسی: گزارش خزانه یا گزارش حسابداری
	r.With(read).Get("/treasury/reports/{name}", h.tabularReport)
}

func (h *Handler) company(ctx context.Context, tenantID uuid.UUID) string {
	var name string
	_ = h.rep.db.QueryRow(ctx, `SELECT COALESCE(NULLIF(legal_name, ''), name) FROM tenants WHERE id = $1`, tenantID).Scan(&name)
	return name
}

func wantsXLSX(r *http.Request) bool { return r.URL.Query().Get("format") == "xlsx" }

func sendXLSX(w http.ResponseWriter, name string, rep *xlsxexport.Report) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.xlsx"`)
	if err := xlsxexport.Write(w, rep); err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
	}
}

// periodLine — بازه‌ی تاریخ انتخابی گزارش (از فیلتر نخستین ستون تاریخ)
func periodLine(def *tabular, v url.Values) string {
	for key, c := range def.Spec.Columns {
		if c.Kind != 0 && strings.HasSuffix(key, "date") {
			from, to := v.Get("f."+key+".min"), v.Get("f."+key+".max")
			if from == "" && to == "" {
				continue
			}
			label := key
			for _, rc := range def.Cols {
				if rc.Key == key {
					label = rc.Header
				}
			}
			return "بازه‌ی " + label + ": " + jdate(from, "ابتدا") + " تا " + jdate(to, "اکنون")
		}
	}
	return ""
}

func jdate(iso, empty string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return empty
	}
	return jalali.Format(t)
}

func (h *Handler) tabularReport(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	v := r.URL.Query()
	if wantsXLSX(r) {
		v.Set("export", "1")
	}
	res, err := h.rep.Tabular(r.Context(), tn, chi.URLParam(r, "name"), v)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !wantsXLSX(r) {
		q := res.Query
		response.OKWithMeta(w, map[string]any{"rows": res.Rows, "totals": res.Totals, "title": res.Def.Title},
			&response.Meta{Page: q.Page, PerPage: q.PageSize, Total: res.Total, TotalPages: q.TotalPages(res.Total)})
		return
	}
	var cols []rcol
	for _, c := range res.Def.Cols {
		if c.Type != tID {
			cols = append(cols, c)
		}
	}
	xc := make([]xlsxexport.Column, len(cols))
	for i, c := range cols {
		xc[i] = xlsxexport.Column{Header: c.Header, Kind: map[colType]xlsxexport.Kind{tNum: xlsxexport.Number, tDate: xlsxexport.Date}[c.Type]}
	}
	totals := make([]any, len(cols))
	totals[0] = "جمع (" + itoa(int(res.Total)) + " ردیف)"
	for i, c := range cols {
		for _, t := range res.Def.Totals {
			if t.Key == c.Key || (t.Key == "amount" && (c.Key == "amount" || c.Key == "total_amount")) {
				totals[i], _ = decimal.NewFromString(res.Totals[t.Key])
			}
		}
	}
	sendXLSX(w, chi.URLParam(r, "name"), &xlsxexport.Report{
		Company: h.company(r.Context(), tn), Title: res.Def.Title, Lines: []string{periodLine(res.Def, v)}, Columns: xc, Totals: totals,
		Rows: func(emit func([]any) error) error {
			for _, row := range res.Rows {
				vals := make([]any, len(cols))
				for i, c := range cols {
					switch c.Type {
					case tNum:
						vals[i], _ = decimal.NewFromString(row[c.Key].(string))
					case tDate:
						vals[i] = row[c.Key].(*time.Time)
					case tStatus:
						vals[i] = StatusLabel[row[c.Key].(string)]
					case tMethods:
						var ls []string
						for _, m := range strings.Split(row[c.Key].(string), ",") {
							if m != "" {
								ls = append(ls, MethodLabel[m])
							}
						}
						vals[i] = strings.Join(ls, "، ")
					default:
						if c.Key == "direction" {
							vals[i] = map[string]string{"received": "دریافتی", "issued": "صادره"}[row[c.Key].(string)]
						} else {
							vals[i] = row[c.Key]
						}
					}
				}
				if err := emit(vals); err != nil {
					return err
				}
			}
			return nil
		},
	})
}

func (h *Handler) chequeSummary(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	s, err := h.rep.ChequeStatusSummary(r.Context(), tn)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, s)
}

func (h *Handler) liquidity(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	asOf := tehranToday()
	if d, err := dateParam(r.URL.Query(), "as_of"); err != nil {
		response.Error(w, err)
		return
	} else if d != nil {
		asOf = *d
	}
	l, err := h.rep.Liquidity(r.Context(), tn, asOf)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !wantsXLSX(r) {
		response.OK(w, l)
		return
	}
	sendXLSX(w, "liquidity", &xlsxexport.Report{
		Company: h.company(r.Context(), tn), Title: "گزارش وضعیت نقدینگی", Lines: []string{"مانده تا پایان روز " + jalali.Format(asOf)},
		Columns: []xlsxexport.Column{{Header: "نوع"}, {Header: "کد"}, {Header: "عنوان"}, {Header: "بانک"}, {Header: "مسئول"}, {Header: "مانده", Kind: xlsxexport.Number}},
		Rows: func(emit func([]any) error) error {
			for _, x := range l.Rows {
				if err := emit([]any{kindLabel[x.Kind], x.Code, x.Title, x.BankName, x.Custodian, x.Balance}); err != nil {
					return err
				}
			}
			for _, k := range []AccountKind{KindBank, KindCash, KindPetty} {
				if err := emit([]any{"مجموع " + kindLabel[k], "", "", "", "", l.Totals[k]}); err != nil {
					return err
				}
			}
			return nil
		},
		Totals: []any{"مجموع نقدینگی", nil, nil, nil, nil, l.Total},
	})
}

func pathUUID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return id, apperror.New("INVALID_ID", "شناسه نامعتبر است", 400)
	}
	return id, nil
}

func (h *Handler) cashTurnover(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathUUID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	v := r.URL.Query()
	if wantsXLSX(r) {
		v.Set("export", "1")
	}
	t, err := h.rep.CashAccountTurnover(r.Context(), tn, id, v)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.sendTurnover(w, r, t, "گردش "+t.Subject["kind_label"]+" «"+t.Subject["title"]+"»", "دریافت", "پرداخت", false)
}

func (h *Handler) partyTurnover(w http.ResponseWriter, r *http.Request) {
	if !middleware.Allowed(r.Context(), "treasury:report:read") && !middleware.Allowed(r.Context(), "acc:report:read") {
		response.Error(w, apperror.New("PERMISSION_DENIED", "دسترسی به گزارش گردش حساب شخص ندارید", 403))
		return
	}
	tn, _ := ids(r)
	id, err := pathUUID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	v := r.URL.Query()
	if wantsXLSX(r) {
		v.Set("export", "1")
	}
	t, err := h.rep.PartyTurnover(r.Context(), tn, id, v)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.sendTurnover(w, r, t, "گزارش گردش حساب شخص — "+t.Subject["code"]+" "+t.Subject["name"]+" ("+t.Subject["party_type_label"]+")", "بدهکار", "بستانکار", true)
}

// sendTurnover — JSON (با نوع عملیات هر ردیف) یا Excel با مانده‌ی اول/پایان دوره
// party: گزارش گردش حساب شخص — بدون ستون‌های «شماره مرجع» و «حساب»
func (h *Handler) sendTurnover(w http.ResponseWriter, r *http.Request, t *TurnoverReport, title, debitH, creditH string, party bool) {
	type row struct {
		detailactivity.TurnoverRow
		Operation string `json:"operation"`
	}
	nature := func(b decimal.Decimal) string {
		switch {
		case b.IsPositive():
			return "بدهکار"
		case b.IsNegative():
			return "بستانکار"
		}
		return "بی‌مانده"
	}
	if !wantsXLSX(r) {
		rows := make([]row, len(t.Rows))
		for i := range t.Rows {
			rows[i] = row{t.Rows[i], OperationLabel(&t.Rows[i])}
		}
		response.OK(w, map[string]any{"subject": t.Subject, "from": t.From, "to": t.To, "opening_balance": t.Opening,
			"total_debit": t.TotalDebit, "total_credit": t.TotalCredit, "period_debit": t.PeriodDebit, "period_credit": t.PeriodCredit,
			"closing_balance": t.Closing, "closing_nature": nature(t.Closing), "total": t.Total, "rows": rows})
		return
	}
	tn, _ := ids(r)
	cols := []xlsxexport.Column{{Header: "تاریخ", Kind: xlsxexport.Date}, {Header: "شماره سند"}, {Header: "نوع عملیات"}}
	if !party {
		cols = append(cols, xlsxexport.Column{Header: "شماره مرجع"}, xlsxexport.Column{Header: "حساب"})
	}
	cols = append(cols, xlsxexport.Column{Header: "شرح", Width: 40}, xlsxexport.Column{Header: debitH, Kind: xlsxexport.Number},
		xlsxexport.Column{Header: creditH, Kind: xlsxexport.Number}, xlsxexport.Column{Header: "مانده", Kind: xlsxexport.Number})
	totals := []any{"جمع / مانده‌ی پایان دوره (" + nature(t.Closing) + ")", nil, nil}
	if !party {
		totals = append(totals, nil, nil)
	}
	totals = append(totals, nil, t.TotalDebit, t.TotalCredit, t.Closing)
	sendXLSX(w, "turnover", &xlsxexport.Report{
		Company: h.company(r.Context(), tn), Title: title,
		Lines:   []string{"بازه: " + jalali.Format(t.From) + " تا " + jalali.Format(t.To), "مانده‌ی اول دوره: " + t.Opening.StringFixed(0) + " (" + nature(t.Opening) + ")"},
		Columns: cols,
		Rows: func(emit func([]any) error) error {
			for i := range t.Rows {
				x := &t.Rows[i]
				row := []any{x.EntryDate, itoa(x.DocumentNumber), OperationLabel(x)}
				if !party {
					row = append(row, x.Reference, x.AccountCode+" "+x.AccountName)
				}
				row = append(row, x.Description, x.Debit, x.Credit, x.Balance)
				if err := emit(row); err != nil {
					return err
				}
			}
			return nil
		},
		Totals: totals,
	})
}

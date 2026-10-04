package salesreports

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/xlsxexport"
	"github.com/shopspring/decimal"
)

type Handler struct{ e *Engine }

func NewHandler(e *Engine) *Handler { return &Handler{e: e} }

// RegisterRoutes — ماژول فروشگاه و زیرمجموعه‌ی گزارش‌ها؛ دسترسی هر گزارش (و سود/زیان جدا) در خود مسیر بررسی می‌شود
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("SAL"), middleware.RequireFeature("sal.reports"))
		r.Get("/store/sales-reports", h.list)
		r.Get("/store/sales-reports/{key}", h.run)
	})
}

type colMeta struct {
	Key      string   `json:"key"`
	Header   string   `json:"header"`
	Kind     string   `json:"kind"`
	Total    bool     `json:"total"`
	NoFilter bool     `json:"no_filter,omitempty"`
	NoSort   bool     `json:"no_sort,omitempty"`
	Options  []Option `json:"options,omitempty"`
}

type reportMeta struct {
	Key         string    `json:"key"`
	Title       string    `json:"title"`
	Group       string    `json:"group"`
	Columns     []colMeta `json:"columns"`
	Filters     []Filter  `json:"filters"`
	Required    []Filter  `json:"required"`
	DefaultSort string    `json:"default_sort"`
	Desc        bool      `json:"desc"`
}

var kindName = map[ColKind]string{Text: "text", Number: "number", Date: "date", Enum: "enum"}

func meta(r *Report) reportMeta {
	m := reportMeta{Key: r.Key, Title: r.Title, Group: r.Group, Filters: r.Filters, Required: r.Required, DefaultSort: r.DefaultSort, Desc: r.Desc}
	if m.Required == nil {
		m.Required = []Filter{}
	}
	for _, c := range r.Cols {
		if c.Hidden {
			continue
		}
		m.Columns = append(m.Columns, colMeta{Key: c.Key, Header: c.Header, Kind: kindName[c.Kind], Total: c.Total, NoFilter: c.NoFilter, NoSort: c.NoSort, Options: c.Options})
	}
	return m
}

// list — گزارش‌هایی که کاربر دسترسی دارد، با ستون‌ها (Frontend جدول را از همین تعریف می‌سازد)
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	out := []reportMeta{}
	for _, rep := range Reports {
		if middleware.Allowed(r.Context(), rep.Perm) {
			out = append(out, meta(rep))
		}
	}
	response.OK(w, out)
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	rep := Find(chi.URLParam(r, "key"))
	if rep == nil {
		response.Error(w, apperror.New("REPORT_NOT_FOUND", "گزارش یافت نشد", 404))
		return
	}
	// بدون دسترسی همان گزارش (از جمله بهای واقعی در سود/زیان) هیچ داده‌ای برنمی‌گردد
	if !middleware.Allowed(r.Context(), rep.Perm) {
		response.Error(w, apperror.ErrForbidden)
		return
	}
	v := r.URL.Query()
	p, err := ParseParams(rep, v)
	if err != nil {
		response.Error(w, err)
		return
	}
	xlsx := v.Get("format") == "xlsx"
	if xlsx {
		v.Set("export", "1")
	}
	tn := contextkey.TenantID(r.Context())
	res, err := h.e.Run(r.Context(), tn, rep, p, v)
	if err != nil {
		response.Error(w, err)
		return
	}
	totals := map[string]any{}
	for k, d := range res.Totals {
		totals[k] = d
	}
	// حاشیه‌ی سود کل: سود ÷ فروش خالص (تقسیم بر صفر ← بی‌مقدار)؛ ردیف بی‌بهای قطعی ← سود کل ساخته نمی‌شود
	if rep.Group == "profit" {
		net := res.Totals["net_sales"]
		if rep.Key == "profit-detail" {
			net = res.Totals["net_amount"]
		}
		pk := "profit"
		if unresolved := countUnresolved(res, rep); unresolved > 0 {
			totals[pk], totals["margin"] = nil, nil
			totals["unresolved"] = unresolved
		} else if net.IsPositive() {
			totals["margin"] = res.Totals[pk].Mul(decimal.NewFromInt(100)).Div(net).Round(2)
		}
	}
	if !xlsx {
		response.OKWithMeta(w, map[string]any{"title": rep.Title, "rows": res.Rows, "totals": totals},
			&response.Meta{Page: res.Query.Page, PerPage: res.Query.PageSize, Total: res.Total, TotalPages: res.Query.TotalPages(res.Total)})
		return
	}
	h.excel(w, r.Context(), tn, rep, p, res, totals)
}

// countUnresolved — ردیف‌های بی‌بهای قطعی در کل نتیجه (جمع پایگاه داده؛ نه فقط صفحه‌ی جاری)
func countUnresolved(res *Result, _ *Report) int64 { return res.Totals["unresolved_lines"].IntPart() }

// excel — همه‌ی ردیف‌های منطبق با فیلتر؛ اعداد به‌صورت عدد (نه رشته‌ی قالب‌بندی‌شده)؛ سربرگ با شرکت، عنوان، بازه و فیلترها
func (h *Handler) excel(w http.ResponseWriter, ctx context.Context, tn uuid.UUID, rep *Report, p *Params, res *Result, totals map[string]any) {
	var company string
	_ = h.e.db.QueryRow(ctx, `SELECT COALESCE(NULLIF(legal_name, ''), name) FROM tenants WHERE id = $1`, tn).Scan(&company)
	lines := []string{"بازه: " + jalali.Format(p.From) + " تا " + jalali.Format(p.To)}
	lines = append(lines, h.filterLines(ctx, tn, p)...)
	visible := make([]Col, 0, len(rep.Cols))
	for _, c := range rep.Cols {
		if !c.Hidden {
			visible = append(visible, c)
		}
	}
	cols := make([]xlsxexport.Column, len(visible))
	for i, c := range visible {
		k := xlsxexport.Text
		if c.Kind == Number {
			k = xlsxexport.Number
		} else if c.Kind == Date {
			k = xlsxexport.Date
		}
		cols[i] = xlsxexport.Column{Header: c.Header, Kind: k}
	}
	label := func(c Col, v any) any {
		if c.Kind == Enum {
			for _, o := range c.Options {
				if o.Value == v {
					return o.Label
				}
			}
		}
		return v
	}
	tot := make([]any, len(visible))
	tot[0] = "جمع (" + strconv.FormatInt(res.Total, 10) + " ردیف)"
	for i, c := range visible {
		if c.Total && i > 0 {
			tot[i] = totals[c.Key]
		}
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+rep.Key+`.xlsx"`)
	if err := xlsxexport.Write(w, &xlsxexport.Report{Company: company, Title: rep.Title, Lines: lines, Columns: cols, Totals: tot,
		Rows: func(emit func([]any) error) error {
			for _, row := range res.Rows {
				vals := make([]any, len(visible))
				for i, c := range visible {
					vals[i] = label(c, row[c.Key])
				}
				if err := emit(vals); err != nil {
					return err
				}
			}
			return nil
		}}); err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
	}
}

// filterLines — نام فیلترهای مهم برای سربرگ خروجی
func (h *Handler) filterLines(ctx context.Context, tn uuid.UUID, p *Params) []string {
	var out []string
	q := map[Filter]string{
		FParty:     `SELECT code || ' — ' || name FROM parties WHERE id = $1 AND tenant_id = $2`,
		FEmployee:  `SELECT code || ' — ' || name FROM parties WHERE id = $1 AND tenant_id = $2`,
		FVariant:   `SELECT code || ' — ' || name FROM variant_catalog WHERE variant_id = $1 AND tenant_id = $2`,
		FService:   `SELECT code || ' — ' || description FROM services WHERE id = $1 AND tenant_id = $2`,
		FCategory:  `SELECT name FROM product_categories WHERE id = $1 AND tenant_id = $2`,
		FWarehouse: `SELECT name FROM warehouses WHERE id = $1 AND tenant_id = $2`,
	}
	for _, f := range []Filter{FParty, FEmployee, FService, FVariant, FCategory, FWarehouse} {
		if v := p.Values[f]; v != "" {
			var name string
			if h.e.db.QueryRow(ctx, q[f], v, tn).Scan(&name) == nil {
				out = append(out, filterLabel[f]+": "+name)
			}
		}
	}
	if v := p.Values[FPartyType]; v != "" {
		out = append(out, "نوع طرف حساب: "+map[string]string{"buyer_seller": "خریدار / فروشنده", "marketer": "بازاریاب", "employee": "کارکن"}[v])
	}
	if len(out) == 0 {
		return nil
	}
	return []string{strings.Join(out, " — ")}
}

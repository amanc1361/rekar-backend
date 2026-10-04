package costreport

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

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

// Permission — مجوز مستقل گزارش‌های حسابداری انبار (دسترسی معمولی انبار کافی نیست)
const Permission = "inv:accounting_report:read"

type Handler struct{ c *Core }

func NewHandler(c *Core) *Handler { return &Handler{c: c} }

// RegisterRoutes — همه‌ی مسیرها (گزارش، Drill-down، Excel) ماژول انبار و مجوز مالی را در Backend می‌خواهند
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireModule("INV"), middleware.RequirePermission(Permission))
		b := "/inventory/accounting-reports"
		r.Get(b+"/stock-card", h.stockCard)
		r.Get(b+"/kardex", h.kardex)
		r.Get(b+"/fifo/issues/{id}", h.fifoIssue)
		r.Get(b+"/fifo/layers", h.fifoLayers)
	})
}

func bad(msg string) error { return apperror.New("REPORT_PARAM_INVALID", msg, 400) }

func parseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	return t, err == nil
}

func optUUID(s string) (*uuid.UUID, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return nil, bad("شناسه نامعتبر است")
	}
	return &id, nil
}

// parse — روش ارزش‌گذاری و فیلترهای مشترک
func parse(r *http.Request) (Method, *Filter, error) {
	q := r.URL.Query()
	m := Method(q.Get("method"))
	if !m.Valid() {
		return "", nil, bad("روش ارزش‌گذاری را مشخص کنید (weighted-average یا fifo)")
	}
	f := &Filter{Query: q.Get("q"), ProductType: q.Get("product_type"), TrackingType: q.Get("tracking_type")}
	var ok1, ok2 bool
	f.From, ok1 = parseDate(q.Get("from"))
	f.To, ok2 = parseDate(q.Get("to"))
	if !ok1 || !ok2 {
		return "", nil, bad("بازه‌ی تاریخ گزارش را وارد کنید")
	}
	if f.To.Before(f.From) {
		return "", nil, bad("تاریخ پایان پیش از تاریخ شروع است")
	}
	for _, s := range strings.Split(q.Get("warehouse_id"), ",") {
		if id, err := optUUID(s); err != nil {
			return "", nil, err
		} else if id != nil {
			f.WarehouseIDs = append(f.WarehouseIDs, *id)
		}
	}
	var err error
	if f.VariantID, err = optUUID(q.Get("variant_id")); err != nil {
		return "", nil, err
	}
	if f.CategoryID, err = optUUID(q.Get("category_id")); err != nil {
		return "", nil, err
	}
	if f.TypeID, err = optUUID(q.Get("type_id")); err != nil {
		return "", nil, err
	}
	return m, f, nil
}

func page(r *http.Request) (int, int) {
	p, _ := strconv.Atoi(r.URL.Query().Get("page"))
	s, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if p < 1 {
		p = 1
	}
	if s < 1 || s > 200 {
		s = 50
	}
	return p, s
}

func pages(total, size int) int {
	if total == 0 {
		return 0
	}
	return (total + size - 1) / size
}

func xlsx(r *http.Request) bool { return r.URL.Query().Get("format") == "xlsx" }

// header — سربرگ خروجی: شرکت، روش، بازه، انبار، فیلترها
func (h *Handler) header(ctx context.Context, tenantID uuid.UUID, m Method, f *Filter) (string, []string) {
	var company string
	_ = h.c.db.QueryRow(ctx, `SELECT COALESCE(NULLIF(legal_name, ''), name) FROM tenants WHERE id = $1`, tenantID).Scan(&company)
	wh := "همه‌ی انبارها"
	if len(f.WarehouseIDs) > 0 {
		var names []string
		rows, err := h.c.db.Query(ctx, `SELECT name FROM warehouses WHERE tenant_id = $1 AND id = ANY($2) ORDER BY name`, tenantID, f.WarehouseIDs)
		if err == nil {
			for rows.Next() {
				var n string
				if rows.Scan(&n) == nil {
					names = append(names, n)
				}
			}
			rows.Close()
		}
		wh = strings.Join(names, "، ")
	}
	lines := []string{"روش ارزش‌گذاری: " + m.Title(), "بازه: " + jalali.Format(f.From) + " تا " + jalali.Format(f.To), "انبار: " + wh}
	var extra []string
	lookup := func(sql string, id *uuid.UUID, label string) {
		if id == nil {
			return
		}
		var n string
		if h.c.db.QueryRow(ctx, sql, *id, tenantID).Scan(&n) == nil {
			extra = append(extra, label+n)
		}
	}
	lookup(`SELECT code || ' — ' || name || COALESCE(' (' || NULLIF(label, '') || ')', '') FROM variant_catalog WHERE variant_id = $1 AND tenant_id = $2`, f.VariantID, "کالا: ")
	lookup(`SELECT name FROM product_categories WHERE id = $1 AND tenant_id = $2`, f.CategoryID, "دسته‌بندی: ")
	lookup(`SELECT title FROM inventory_transaction_types WHERE id = $1 AND $2::uuid IS NOT NULL`, f.TypeID, "نوع عملیات: ")
	if f.Query != "" {
		extra = append(extra, "جست‌وجو: "+f.Query)
	}
	if len(extra) > 0 {
		lines = append(lines, strings.Join(extra, " — "))
	}
	return company, lines
}

func sendXLSX(w http.ResponseWriter, name string, rep *xlsxexport.Report) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.xlsx"`)
	if err := xlsxexport.Write(w, rep); err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
	}
}

var cardTitle = map[Method]string{WeightedAverage: "کارت حسابداری موجودی کالا (میانگین موزون)", FIFO: "کارت حسابداری موجودی کالا (FIFO)"}
var kardexTitle = map[Method]string{WeightedAverage: "گردش مقدار و کاردکس کالاها (میانگین موزون)", FIFO: "گردش مقدار و کاردکس کالاها (FIFO)"}

type cardJSON struct {
	VariantID       uuid.UUID       `json:"variant_id"`
	Code            string          `json:"code"`
	Name            string          `json:"name"`
	Label           string          `json:"variant_label"`
	Unit            string          `json:"unit"`
	OpeningQty      decimal.Decimal `json:"opening_qty"`
	OpeningUnitCost decimal.Decimal `json:"opening_unit_cost"`
	OpeningAmount   decimal.Decimal `json:"opening_amount"`
	InQty           decimal.Decimal `json:"in_qty"`
	InUnitCost      decimal.Decimal `json:"in_unit_cost"`
	InAmount        decimal.Decimal `json:"in_amount"`
	OutQty          decimal.Decimal `json:"out_qty"`
	OutUnitCost     decimal.Decimal `json:"out_unit_cost"`
	OutAmount       decimal.Decimal `json:"out_amount"`
	EndingQty       decimal.Decimal `json:"ending_qty"`
	EndingUnitCost  decimal.Decimal `json:"ending_unit_cost"`
	EndingAmount    decimal.Decimal `json:"ending_amount"`
}

func toCard(r *CardRow) cardJSON {
	return cardJSON{VariantID: r.ID, Code: r.Code, Name: r.Name, Label: r.Label, Unit: r.BaseUnit,
		OpeningQty: r.OpeningQty, OpeningUnitCost: unit(r.OpeningAmount, r.OpeningQty), OpeningAmount: r.OpeningAmount,
		InQty: r.InQty, InUnitCost: unit(r.InAmount, r.InQty), InAmount: r.InAmount,
		OutQty: r.OutQty, OutUnitCost: unit(r.OutAmount, r.OutQty), OutAmount: r.OutAmount,
		EndingQty: r.EndingQty, EndingUnitCost: unit(r.EndingAmount, r.EndingQty), EndingAmount: r.EndingAmount}
}

func (h *Handler) stockCard(w http.ResponseWriter, r *http.Request) {
	tn := contextkey.TenantID(r.Context())
	m, f, err := parse(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, tot, err := h.c.StockCard(r.Context(), tn, m, f)
	if err != nil {
		response.Error(w, err)
		return
	}
	totals := map[string]any{"count": tot.Count, "opening_amount": tot.OpeningAmount, "in_amount": tot.InAmount, "out_amount": tot.OutAmount,
		"ending_amount": tot.EndAmt}
	if !xlsx(r) {
		p, s := page(r)
		out := []cardJSON{}
		for i := (p - 1) * s; i < len(rows) && i < p*s; i++ {
			out = append(out, toCard(rows[i]))
		}
		response.OKWithMeta(w, map[string]any{"method": m, "method_title": m.Title(), "title": cardTitle[m], "rows": out, "totals": totals},
			&response.Meta{Page: p, PerPage: s, Total: int64(len(rows)), TotalPages: pages(len(rows), s)})
		return
	}
	company, lines := h.header(r.Context(), tn, m, f)
	fiLabel := "فی"
	if m == FIFO {
		fiLabel = "فی متوسط" // مانده‌ی FIFO از چند لایه با فی متفاوت؛ لایه‌ها در Drill-down
	}
	cols := []xlsxexport.Column{{Header: "کد کالا"}, {Header: "نام کالا", Width: 30}, {Header: "گونه"}, {Header: "واحد"},
		{Header: "موجودی اول دوره", Kind: xlsxexport.Number}, {Header: fiLabel + " اول دوره", Kind: xlsxexport.Number}, {Header: "مبلغ اول دوره", Kind: xlsxexport.Number},
		{Header: "مقدار ورود", Kind: xlsxexport.Number}, {Header: fiLabel + " ورود", Kind: xlsxexport.Number}, {Header: "مبلغ ورود", Kind: xlsxexport.Number},
		{Header: "مقدار خروج", Kind: xlsxexport.Number}, {Header: fiLabel + " خروج", Kind: xlsxexport.Number}, {Header: "مبلغ خروج", Kind: xlsxexport.Number},
		{Header: "موجودی پایان دوره", Kind: xlsxexport.Number}, {Header: fiLabel + " پایان دوره", Kind: xlsxexport.Number}, {Header: "مبلغ پایان دوره", Kind: xlsxexport.Number}}
	sendXLSX(w, "inventory-stock-card", &xlsxexport.Report{Company: company, Title: cardTitle[m], Lines: lines, Columns: cols,
		Rows: func(emit func([]any) error) error {
			for _, x := range rows {
				c := toCard(x)
				if err := emit([]any{c.Code, c.Name, c.Label, c.Unit, c.OpeningQty, c.OpeningUnitCost, c.OpeningAmount, c.InQty, c.InUnitCost, c.InAmount,
					c.OutQty, c.OutUnitCost, c.OutAmount, c.EndingQty, c.EndingUnitCost, c.EndingAmount}); err != nil {
					return err
				}
			}
			return nil
		},
		// فی جمع زده نمی‌شود؛ فقط مبلغ (جمع مقدار کالاهای مختلف هم معنادار نیست)
		Totals: []any{"جمع (" + strconv.Itoa(tot.Count) + " کالا)", nil, nil, nil, nil, nil, tot.OpeningAmount, nil, nil, tot.InAmount, nil, nil, tot.OutAmount, nil, nil, tot.EndAmt}})
}

type kardexJSON struct {
	MovementID    uuid.UUID       `json:"movement_id"`
	Date          time.Time       `json:"date"`
	TransactionID uuid.UUID       `json:"transaction_id"`
	Number        int             `json:"transaction_number"`
	TypeTitle     string          `json:"operation"`
	TypeCode      string          `json:"operation_code"`
	WarehouseID   uuid.UUID       `json:"warehouse_id"`
	WarehouseName string          `json:"warehouse_name"`
	Batch         string          `json:"batch_number,omitempty"`
	VariantID     uuid.UUID       `json:"variant_id"`
	Code          string          `json:"code"`
	Name          string          `json:"name"`
	Label         string          `json:"variant_label"`
	Unit          string          `json:"unit"`
	InQty         decimal.Decimal `json:"in_qty"`
	InUnitCost    decimal.Decimal `json:"in_unit_cost"`
	InAmount      decimal.Decimal `json:"in_amount"`
	OutQty        decimal.Decimal `json:"out_qty"`
	OutUnitCost   decimal.Decimal `json:"out_unit_cost"`
	OutAmount     decimal.Decimal `json:"out_amount"`
	BalanceQty    decimal.Decimal `json:"balance_qty"`
	BalanceUnit   decimal.Decimal `json:"balance_unit_cost"`
	BalanceAmount decimal.Decimal `json:"balance_amount"`
	Layers        int             `json:"fifo_layers"`
}

func toKardex(k *KardexRow) kardexJSON {
	j := kardexJSON{MovementID: k.MovementID, Date: k.Date, TransactionID: k.TransactionID, Number: k.Number, TypeTitle: k.TypeTitle, TypeCode: k.TypeCode,
		WarehouseID: k.WarehouseID, WarehouseName: k.WarehouseName, Batch: k.Batch, VariantID: k.ID, Code: k.Code, Name: k.Name, Label: k.Label, Unit: k.BaseUnit,
		InQty: k.InQty, InAmount: k.InAmount, OutQty: k.OutQty, OutAmount: k.OutAmount, BalanceQty: k.BalanceQty, BalanceAmount: k.BalanceAmount,
		BalanceUnit: unit(k.BalanceAmount, k.BalanceQty), Layers: k.Layers}
	if k.InQty.IsPositive() {
		j.InUnitCost = k.UnitCost
	} else {
		j.OutUnitCost = k.UnitCost
	}
	return j
}

func (h *Handler) kardex(w http.ResponseWriter, r *http.Request) {
	tn := contextkey.TenantID(r.Context())
	m, f, err := parse(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if xlsx(r) {
		h.kardexXLSX(w, r, tn, m, f)
		return
	}
	p, s := page(r)
	from, to := (p-1)*s, p*s
	n := 0
	out := []kardexJSON{}
	openings, tot, err := h.c.Kardex(r.Context(), tn, m, f, func(k *KardexRow) error {
		if n >= from && n < to {
			out = append(out, toKardex(k))
		}
		n++
		return nil
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	// مانده‌ی اول دوره‌ی گونه‌های همین صفحه (برای ردیف «مانده از قبل» هر کالا)
	inPage := map[uuid.UUID]bool{}
	for _, x := range out {
		inPage[x.VariantID] = true
	}
	ops := []map[string]any{}
	for _, o := range openings {
		if inPage[o.ID] {
			ops = append(ops, map[string]any{"variant_id": o.ID, "qty": o.Qty, "amount": o.Amount, "unit_cost": unit(o.Amount, o.Qty)})
		}
	}
	response.OKWithMeta(w, map[string]any{"method": m, "method_title": m.Title(), "title": kardexTitle[m], "rows": out, "openings": ops,
		"totals": map[string]any{"rows": tot.Rows, "in_amount": tot.InAmount, "out_amount": tot.OutAmount, "opening_amount": tot.OpeningAmount, "ending_amount": tot.EndingAmount}},
		&response.Meta{Page: p, PerPage: s, Total: int64(tot.Rows), TotalPages: pages(tot.Rows, s)})
}

// kardexXLSX — همه‌ی ردیف‌ها به‌صورت جریانی (بدون نگه‌داشتن در حافظه)
func (h *Handler) kardexXLSX(w http.ResponseWriter, r *http.Request, tn uuid.UUID, m Method, f *Filter) {
	company, lines := h.header(r.Context(), tn, m, f)
	balanceFi := "فی مانده"
	if m == FIFO {
		balanceFi = "فی متوسط مانده"
	}
	cols := []xlsxexport.Column{{Header: "تاریخ", Kind: xlsxexport.Date}, {Header: "شماره سند"}, {Header: "نوع عملیات", Width: 20}, {Header: "انبار"},
		{Header: "کد کالا"}, {Header: "نام کالا", Width: 26}, {Header: "گونه"}, {Header: "واحد"},
		{Header: "ورود — مقدار", Kind: xlsxexport.Number}, {Header: "ورود — فی", Kind: xlsxexport.Number}, {Header: "ورود — مبلغ", Kind: xlsxexport.Number},
		{Header: "خروج — مقدار", Kind: xlsxexport.Number}, {Header: "خروج — فی", Kind: xlsxexport.Number}, {Header: "خروج — مبلغ", Kind: xlsxexport.Number},
		{Header: "مانده — مقدار", Kind: xlsxexport.Number}, {Header: "مانده — " + balanceFi, Kind: xlsxexport.Number}, {Header: "مانده — مبلغ", Kind: xlsxexport.Number}}
	rep := &xlsxexport.Report{Company: company, Title: kardexTitle[m], Lines: lines, Columns: cols}
	rep.Rows = func(emit func([]any) error) error {
		_, tot, err := h.c.Kardex(r.Context(), tn, m, f, func(k *KardexRow) error {
			j := toKardex(k)
			opt := func(d decimal.Decimal) any {
				if d.IsZero() {
					return nil
				}
				return d
			}
			return emit([]any{j.Date, strconv.Itoa(j.Number), j.TypeTitle, j.WarehouseName, j.Code, j.Name, j.Label, j.Unit,
				opt(j.InQty), opt(j.InUnitCost), opt(j.InAmount), opt(j.OutQty), opt(j.OutUnitCost), opt(j.OutAmount), j.BalanceQty, j.BalanceUnit, j.BalanceAmount})
		})
		if err != nil {
			return err
		}
		// جمع مبلغ ورود و خروج بازه؛ فی و مانده جمع زده نمی‌شوند
		rep.Totals = []any{"جمع بازه (" + strconv.Itoa(tot.Rows) + " ردیف)", nil, nil, nil, nil, nil, nil, nil, nil, nil, tot.InAmount, nil, nil, tot.OutAmount, nil, nil, nil}
		return nil
	}
	sendXLSX(w, "inventory-kardex", rep)
}

func (h *Handler) fifoIssue(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, bad("شناسه نامعتبر است"))
		return
	}
	pieces, err := h.c.FifoIssue(r.Context(), contextkey.TenantID(r.Context()), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, pieces)
}

func (h *Handler) fifoLayers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	vid, err := optUUID(q.Get("variant_id"))
	if err != nil || vid == nil {
		response.Error(w, bad("کالا را مشخص کنید"))
		return
	}
	asOf, ok := parseDate(q.Get("as_of"))
	if !ok {
		response.Error(w, bad("تاریخ را مشخص کنید"))
		return
	}
	var whs []uuid.UUID
	for _, s := range strings.Split(q.Get("warehouse_id"), ",") {
		if id, err := optUUID(s); err != nil {
			response.Error(w, err)
			return
		} else if id != nil {
			whs = append(whs, *id)
		}
	}
	layers, dq, dv, err := h.c.FifoLayers(r.Context(), contextkey.TenantID(r.Context()), *vid, whs, asOf)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"layers": layers, "deficit_qty": dq, "deficit_value": dv})
}

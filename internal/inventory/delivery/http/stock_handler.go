package http

import (
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"strconv"
	"github.com/shopspring/decimal"
	"github.com/saas-accounting/backend/pkg/xlsxreport"
	invreports "github.com/saas-accounting/backend/internal/inventory/usecase/reports"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/delivery/dto"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// GET /inventory/stock?warehouse_id=...
func (h *Handler) ListStock(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	var warehouseID *uuid.UUID
	if v := r.URL.Query().Get("warehouse_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			warehouseID = &id
		}
	}
	rows, err := h.stock.ListAll(r.Context(), tenantID, warehouseID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.StockBalanceResponse, 0, len(rows))
	hide := hideMoney(r)
	for _, row := range rows {
		x := dto.ToStockBalanceResponse(row)
		if hide {
			x.HideMoney()
		}
		out = append(out, x)
	}
	response.OK(w, out)
}

// GET /inventory/stock/products/{id}
func (h *Handler) ProductStock(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	items, err := h.stock.ProductStock(r.Context(), tenantID, productID)
	if err != nil {
		response.Error(w, err)
		return
	}

	type itemResp struct {
		VariantID   uuid.UUID `json:\"variant_id\"`
		WarehouseID uuid.UUID `json:"warehouse_id"`
		Quantity    string    `json:"quantity"`
		AvgCost     string    `json:"avg_cost"`
		TotalValue  string    `json:"total_value"`
	}
	out := make([]itemResp, 0, len(items))
	for _, i := range items {
		out = append(out, itemResp{
			VariantID: i.VariantID, WarehouseID: i.WarehouseID,
			Quantity: i.Quantity.String(), AvgCost: i.AvgCost.String(),
			TotalValue: i.TotalValue.String(),
		})
	}
	response.OK(w, out)
}

// GET /inventory/products/{id}/last-purchase-price
// آخرین قیمت واحد ورودی یک کالا — راهنما هنگام ثبت رسید/خرید.
func (h *Handler) LastPurchasePrice(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	res, err := h.stock.LastPurchasePrice(r.Context(), tenantID, productID)
	if err != nil {
		response.Error(w, err)
		return
	}

	type resp struct {
		Found    bool    `json:"found"`
		UnitCost string  `json:"unit_cost"`
		Date     *string `json:"date"`
	}
	out := resp{Found: res.Found, UnitCost: res.UnitCost.String()}
	if res.Date != nil {
		d := res.Date.Format("2006-01-02")
		out.Date = &d
	}
	response.OK(w, out)
}

// GET /inventory/reports/kardex/{productID}?warehouse=...&from=...&to=...
func (h *Handler) Kardex(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	productID, err := uuid.Parse(chi.URLParam(r, "productId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	var warehouseID *uuid.UUID
	if v := r.URL.Query().Get("warehouse_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			warehouseID = &id
		}
	}
	var fromDate, toDate *time.Time
	if v := r.URL.Query().Get("from_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			fromDate = &t
		}
	}
	if v := r.URL.Query().Get("to_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			toDate = &t
		}
	}

	moves, err := h.reports.Kardex(r.Context(), tenantID, productID, warehouseID, fromDate, toDate)
	if err != nil {
		response.Error(w, err)
		return
	}
	// خروجی Excel — با مانده‌ی ابتدای دوره (بدون آن کاردکس بازه‌ای گمراه‌کننده است)
	if r.URL.Query().Get("format") == "xlsx" {
		openQty, openVal := decimal.Zero, decimal.Zero
		if fromDate != nil {
			if q, v, err := h.reports.KardexOpening(r.Context(), tenantID, productID, warehouseID, fromDate); err == nil {
				openQty, openVal = q, v
			}
		}
		in := invreports.KardexExcelInput{
			HideMoney:     hideMoney(r),
			WarehouseName: r.URL.Query().Get("warehouse_name"),
			PeriodLabel:   r.URL.Query().Get("period_label"),
			OpeningQty:    openQty,
			OpeningValue:  openVal,
			Movements:     moves,
		}
		if v, err := h.variants.GetVariant(r.Context(), tenantID, productID); err == nil {
			in.ProductCode, in.ProductName, in.BaseUnit = v.Code, v.DisplayName, v.BaseUnit
		}
		in.DateLabels = make([]string, len(moves))
		for i, m := range moves {
			in.DateLabels[i] = m.MovementDate.Format("2006-01-02")
		}
		buf, err := invreports.ExportKardex(in)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		xlsxreport.WriteHTTP(w, "kardex.xlsx", buf)
		return
	}

	// خروجی JSON — همراه مانده‌ی ابتدای دوره تا نمایش و چاپ هم مثل Excel درست باشد
	lines := make([]*dto.StockMovementResponse, 0, len(moves))
	hide := hideMoney(r)
	for _, m := range moves {
		x := dto.ToStockMovementResponse(m)
		if hide {
			x.HideMoney()
		}
		lines = append(lines, x)
	}
	openQty, openVal := decimal.Zero, decimal.Zero
	if fromDate != nil {
		if q, v, oerr := h.reports.KardexOpening(r.Context(), tenantID, productID, warehouseID, fromDate); oerr == nil {
			openQty, openVal = q, v
		}
	}
	resp := map[string]any{"opening_qty": openQty.String(), "movements": lines}
	if !hide {
		resp["opening_value"] = openVal.String()
	}
	response.OK(w, resp)
}

// GET /inventory/reports/goods-movement?warehouse_id=&from_date=&to_date=&product_ids=id1,id2
// گزارش گردش کالا — خلاصه‌ی حرکات کالاها در یک بازه (اول دوره، ورود، خروج، پایان دوره).
func (h *Handler) GoodsMovement(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	filter, empty, err := h.movementFilter(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows := []*invdomain.GoodsMovementRow{}
	if !empty {
		rows, err = h.reports.GoodsMovement(r.Context(), tenantID, filter)
	}
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := invreports.ExportGoodsMovement(rows,
			r.URL.Query().Get("period_label"), r.URL.Query().Get("warehouse_name"), hideMoney(r))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "goods-movement.xlsx", buf)
		return
	}

	type rowResp struct {
		VariantID    string `json:\"variant_id\"`
		ProductCode  string `json:"product_code"`
		ProductName  string `json:"product_name"`
		BaseUnit     string `json:"base_unit"`
		OpeningQty   string `json:"opening_qty"`
		OpeningValue string `json:"opening_value,omitempty"`
		InQty        string `json:"in_qty"`
		InValue      string `json:"in_value,omitempty"`
		OutQty       string `json:"out_qty"`
		OutValue     string `json:"out_value,omitempty"`
		ClosingQty   string `json:"closing_qty"`
		ClosingValue string `json:"closing_value,omitempty"`
	}
	out := make([]rowResp, 0, len(rows))
	hide := hideMoney(r) // پیش از حلقه: متغیر حلقه نامش r است
	for _, r := range rows {
		out = append(out, rowResp{
			VariantID:    r.VariantID.String(),
			ProductCode:  r.ProductCode,
			ProductName:  r.ProductName,
			BaseUnit:     r.BaseUnit,
			OpeningQty:   r.OpeningQty.String(),
			OpeningValue: r.OpeningValue.String(),
			InQty:        r.InQty.String(),
			InValue:      r.InValue.String(),
			OutQty:       r.OutQty.String(),
			OutValue:     r.OutValue.String(),
			ClosingQty:   r.ClosingQty.String(),
			ClosingValue: r.ClosingValue.String(),
		})
		if hide {
			l := &out[len(out)-1]
			l.OpeningValue, l.InValue, l.OutValue, l.ClosingValue = "", "", "", ""
		}
	}
	response.OK(w, out)
}

// GET /inventory/reports/low-stock
func (h *Handler) LowStock(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	rows, err := h.reports.LowStock(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := invreports.ExportLowStock(rows, r.URL.Query().Get("warehouse_name"), hideMoney(r))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "low-stock.xlsx", buf)
		return
	}
	out := make([]*dto.StockBalanceResponse, 0, len(rows))
	hide := hideMoney(r)
	for _, row := range rows {
		x := dto.ToStockBalanceResponse(row)
		if hide {
			x.HideMoney()
		}
		out = append(out, x)
	}
	response.OK(w, out)
}

// GET /inventory/reports/valuation
func (h *Handler) Valuation(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	rows, err := h.reports.Valuation(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := invreports.ExportValuationSummary(rows, false)
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "valuation.xlsx", buf)
		return
	}

	type item struct {
		WarehouseID   string `json:"warehouse_id"`
		WarehouseName string `json:"warehouse_name"`
		ItemCount     int    `json:"item_count"`
		TotalQuantity string `json:"total_quantity"`
		TotalValue    string `json:"total_value"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			WarehouseID:   r.WarehouseID.String(),
			WarehouseName: r.WarehouseName,
			ItemCount:     r.ItemCount,
			TotalQuantity: r.TotalQuantity.String(),
			TotalValue:    r.TotalValue.String(),
		})
	}
	response.OK(w, out)
}

// ReorderSuggestions — GET /inventory/reports/reorder-suggestions
//
// «چه چیزی و چقدر سفارش بدهم؟» بر اساس سرعت فروش واقعی، نه فقط نقطه‌ی سفارش.
// پارامترها: warehouse_id، lookback_days (پیش‌فرض ۳۰)، coverage_days (پیش‌فرض ۱۴)
func (h *Handler) ReorderSuggestions(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	f := invdomain.ReorderFilter{
		LookbackDays: atoiDefault(r.URL.Query().Get("lookback_days"), 30),
		CoverageDays: atoiDefault(r.URL.Query().Get("coverage_days"), 14),
	}
	if v := r.URL.Query().Get("warehouse_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			f.WarehouseID = &id
		}
	}

	rows, err := h.reports.ReorderSuggestions(r.Context(), tenantID, f)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := invreports.ExportReorderSuggestions(rows, f.LookbackDays, f.CoverageDays, hideMoney(r))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "reorder-suggestions.xlsx", buf)
		return
	}

	type item struct {
		VariantID       string  `json:\"variant_id\"`
		ProductCode     string  `json:"product_code"`
		ProductName     string  `json:"product_name"`
		BaseUnit        string  `json:"base_unit"`
		OnHand          string  `json:"on_hand"`
		SoldQty         string  `json:"sold_qty"`
		DailyRate       string  `json:"daily_rate"`
		DaysLeft        string  `json:"days_left"`
		SuggestedQty    string  `json:"suggested_qty"`
		SupplierID      *string `json:"supplier_id"`
		SupplierName    string  `json:"supplier_name"`
		LastPrice       string  `json:"last_price,omitempty"`
		EstimatedAmount string  `json:"estimated_amount,omitempty"`
		Urgency         string  `json:"urgency"`
	}
	out := make([]item, 0, len(rows))
	hide := hideMoney(r)
	for _, x := range rows {
		var sid *string
		if x.SupplierID != nil {
			s := x.SupplierID.String()
			sid = &s
		}
		out = append(out, item{
			VariantID: x.VariantID.String(), ProductCode: x.ProductCode, ProductName: x.ProductName,
			BaseUnit: x.BaseUnit, OnHand: x.OnHand.String(), SoldQty: x.SoldQty.String(),
			DailyRate: x.DailyRate.Round(2).String(), DaysLeft: x.DaysLeft.String(),
			SuggestedQty: x.SuggestedQty.String(), SupplierID: sid, SupplierName: x.SupplierName,
			LastPrice: x.LastPrice.String(), EstimatedAmount: x.EstimatedAmount.String(),
			Urgency: x.Urgency,
		})
		if hide {
			out[len(out)-1].LastPrice, out[len(out)-1].EstimatedAmount = "", ""
		}
	}
	response.OK(w, out)
}

func atoiDefault(s string, def int) int {
	if s == "" {
		return def
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return def
	}
	return n
}

// movementFilter — فیلترهای مشترک گزارش‌های حرکت کالا:
//
//	warehouse_ids=a,b (یا warehouse_id قدیمی)  خالی = همه‌ی انبارها
//	category_id                                  کالاهای دسته و زیرشاخه‌هایش
//	product_ids=a,b                              کالاهای مشخص
//	from_date, to_date                           YYYY-MM-DD
//
// empty=true یعنی فیلتر هیچ کالایی را نمی‌گیرد (مثلاً دسته‌ی بدون کالا) —
// فهرست خالیِ کالاها در repository معنای «همه» دارد، پس اینجا جدا می‌شود.
func (h *Handler) movementFilter(r *http.Request) (f invdomain.GoodsMovementFilter, empty bool, err error) {
	q := r.URL.Query()
	parseIDs := func(raw string) ([]uuid.UUID, error) {
		var out []uuid.UUID
		for _, part := range strings.Split(raw, ",") {
			if part = strings.TrimSpace(part); part == "" {
				continue
			}
			id, err := uuid.Parse(part)
			if err != nil {
				return nil, apperror.ErrInvalidID
			}
			out = append(out, id)
		}
		return out, nil
	}
	if f.WarehouseIDs, err = parseIDs(q.Get("warehouse_ids") + "," + q.Get("warehouse_id")); err != nil {
		return f, false, err
	}
	if f.ProductIDs, err = parseIDs(q.Get("product_ids")); err != nil {
		return f, false, err
	}
	for key, dst := range map[string]**time.Time{"from_date": &f.From, "to_date": &f.To} {
		if v := q.Get(key); v != "" {
			t, perr := time.Parse("2006-01-02", v)
			if perr != nil {
				return f, false, apperror.New("INVALID_DATE", "تاریخ نامعتبر است", 400)
			}
			*dst = &t
		}
	}
	if v := q.Get("category_id"); v != "" {
		catID, perr := uuid.Parse(v)
		if perr != nil {
			return f, false, apperror.ErrInvalidID
		}
		inCat, cerr := h.catalog.Repo().IDsInCategoryTree(r.Context(), contextkey.TenantID(r.Context()), catID)
		if cerr != nil {
			return f, false, cerr
		}
		if len(f.ProductIDs) > 0 { // اشتراک با کالاهای مشخص
			want := map[uuid.UUID]bool{}
			for _, id := range inCat {
				want[id] = true
			}
			keep := f.ProductIDs[:0]
			for _, id := range f.ProductIDs {
				if want[id] {
					keep = append(keep, id)
				}
			}
			f.ProductIDs = keep
		} else {
			f.ProductIDs = inCat
		}
		if len(f.ProductIDs) == 0 {
			return f, true, nil
		}
	}
	return f, false, nil
}

// AccountingKardex GET /inventory/reports/accounting-kardex — کارت حسابداری
// موجودی کالا: کاردکس ریالی کالاها با مانده‌ی اول دوره و مانده‌ی جاری.
// فقط با مجوز حسابداری (در مسیر).
func (h *Handler) AccountingKardex(w http.ResponseWriter, r *http.Request) {
	filter, empty, err := h.movementFilter(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	type lineResp struct {
		Date         string `json:"date"`
		MovementType string `json:"movement_type"`
		DocumentID   string `json:"document_id"`
		WarehouseID  string `json:"warehouse_id"`
		InQty        string `json:"in_qty"`
		OutQty       string `json:"out_qty"`
		UnitCost     string `json:"unit_cost"`
		InValue      string `json:"in_value"`
		OutValue     string `json:"out_value"`
		BalanceQty   string `json:"balance_qty"`
		BalanceValue string `json:"balance_value"`
	}
	type groupResp struct {
		VariantID    string     `json:\"variant_id\"`
		ProductCode  string     `json:"product_code"`
		ProductName  string     `json:"product_name"`
		BaseUnit     string     `json:"base_unit"`
		OpeningQty   string     `json:"opening_qty"`
		OpeningValue string     `json:"opening_value"`
		InQty        string     `json:"in_qty"`
		InValue      string     `json:"in_value"`
		OutQty       string     `json:"out_qty"`
		OutValue     string     `json:"out_value"`
		ClosingQty   string     `json:"closing_qty"`
		ClosingValue string     `json:"closing_value"`
		Lines        []lineResp `json:"lines"`
	}
	out := []groupResp{}
	if !empty {
		groups, err := h.reports.AccountingKardex(r.Context(), contextkey.TenantID(r.Context()), filter)
		if err != nil {
			response.Error(w, err)
			return
		}
		for _, g := range groups {
			s := g.Summary
			gr := groupResp{VariantID: s.VariantID.String(), ProductCode: s.ProductCode, ProductName: s.ProductName, BaseUnit: s.BaseUnit,
				OpeningQty: s.OpeningQty.String(), OpeningValue: s.OpeningValue.String(), InQty: s.InQty.String(), InValue: s.InValue.String(),
				OutQty: s.OutQty.String(), OutValue: s.OutValue.String(), ClosingQty: s.ClosingQty.String(), ClosingValue: s.ClosingValue.String(),
				Lines: make([]lineResp, 0, len(g.Lines))}
			for _, l := range g.Lines {
				gr.Lines = append(gr.Lines, lineResp{l.Date.Format("2006-01-02"), l.MovementType, l.DocumentID.String(), l.WarehouseID.String(),
					l.InQty.String(), l.OutQty.String(), l.UnitCost.String(), l.InValue.String(), l.OutValue.String(),
					l.BalanceQty.String(), l.BalanceValue.String()})
			}
			out = append(out, gr)
		}
	}
	response.OK(w, out)
}

// hideMoney — کاربر بدون مجوز حسابداری ارزش ریالی کالا را در گزارش‌های انبار
// نمی‌بیند؛ نه در صفحه، نه در پاسخ API، نه در خروجی اکسل.
func hideMoney(r *http.Request) bool {
	return !middleware.Allowed(r.Context(), "acc:report:read") // مالک هم شامل است
}

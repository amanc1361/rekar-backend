package costreport

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// Variant — مشخصات نمایشی گونه (variant_catalog)
type Variant struct {
	ID       uuid.UUID `json:"variant_id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Label    string    `json:"variant_label"`
	BaseUnit string    `json:"unit"`
}

// variants — گونه‌های منطبق با فیلتر که تا پایان بازه حرکتی در انبارهای انتخابی دارند (یک Query)
func (c *Core) variants(ctx context.Context, tenantID uuid.UUID, f *Filter) ([]Variant, error) {
	args := []any{tenantID, f.To}
	cond := ""
	add := func(sql string, v any) {
		args = append(args, v)
		cond += " AND " + strings.ReplaceAll(sql, "$?", fmt.Sprintf("$%d", len(args)))
	}
	if len(f.WarehouseIDs) > 0 {
		add("EXISTS (SELECT 1 FROM stock_movements m WHERE m.tenant_id = $1 AND m.variant_id = v.variant_id AND m.movement_date <= $2 AND m.warehouse_id = ANY($?))", f.WarehouseIDs)
	} else {
		cond += " AND EXISTS (SELECT 1 FROM stock_movements m WHERE m.tenant_id = $1 AND m.variant_id = v.variant_id AND m.movement_date <= $2)"
	}
	if f.VariantID != nil {
		add("v.variant_id = $?", *f.VariantID)
	}
	if f.CategoryID != nil {
		add("v.category_id IN (SELECT c.id FROM product_categories c JOIN product_categories root ON root.id = $? AND root.tenant_id = $1 "+
			"WHERE c.tenant_id = $1 AND (c.id = root.id OR c.path LIKE root.path || '%'))", *f.CategoryID)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		add("(v.code ILIKE '%' || $? || '%' OR v.name ILIKE '%' || $"+fmt.Sprint(len(args)+1)+" || '%' OR v.sku ILIKE '%' || $"+fmt.Sprint(len(args)+1)+
			" || '%' OR EXISTS (SELECT 1 FROM product_barcodes pb WHERE pb.product_id = v.product_id AND pb.barcode = $"+fmt.Sprint(len(args)+1)+"))", q)
	}
	if f.ProductType != "" {
		add("v.product_type::text = $?", f.ProductType)
	}
	if f.TrackingType != "" {
		add("v.tracking_type::text = $?", f.TrackingType)
	}
	rows, err := c.db.Query(ctx, `SELECT v.variant_id, v.code, v.name, COALESCE(v.label, ''), COALESCE(v.base_unit, '')
		FROM variant_catalog v WHERE v.tenant_id = $1`+cond+` ORDER BY v.code, v.label, v.variant_id`, args...)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	var out []Variant
	for rows.Next() {
		var v Variant
		if err := rows.Scan(&v.ID, &v.Code, &v.Name, &v.Label, &v.BaseUnit); err != nil {
			return nil, wrap(err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func ids(vs []Variant) []uuid.UUID {
	out := make([]uuid.UUID, len(vs))
	for i, v := range vs {
		out[i] = v.ID
	}
	return out
}

func inScope(scope map[uuid.UUID]bool, wh uuid.UUID) bool { return len(scope) == 0 || scope[wh] }

// streamWarehouses — FIFO همه‌ی انبارها را پردازش می‌کند؛ میانگین موزون فقط انبارهای انتخابی
func streamWarehouses(method Method, f *Filter) []uuid.UUID {
	if method == FIFO {
		return nil
	}
	return f.WarehouseIDs
}

// internalTransfer — انتقال میان دو انبار داخل محدوده (در جمع ورود/خروج کارت دیده نمی‌شود؛ خالص صفر است)
func internalTransfer(scope map[uuid.UUID]bool, m *Movement) bool {
	if !m.isTransfer() {
		return false
	}
	other := m.DestWH
	if m.In() {
		other = m.PairedSourceWH
	}
	return inScope(scope, m.WarehouseID) && inScope(scope, *other)
}

// ═══ کارت حسابداری موجودی کالا ═══

type CardRow struct {
	Variant
	OpeningQty, OpeningAmount decimal.Decimal
	InQty, InAmount           decimal.Decimal
	OutQty, OutAmount         decimal.Decimal
	EndingQty, EndingAmount   decimal.Decimal
}

func unit(amount, qty decimal.Decimal) decimal.Decimal {
	if qty.IsZero() {
		return decimal.Zero
	}
	return amount.Div(qty).Round(6)
}

type CardTotals struct {
	Count                                      int
	OpeningAmount, InAmount, OutAmount, EndAmt decimal.Decimal
	OpeningQty, InQty, OutQty, EndQty          decimal.Decimal // معنادار فقط برای یک گونه/واحد یکسان؛ در خروجی به‌صورت جمع مقدار
}

// StockCard — کارت حسابداری موجودی کالا (یک ردیف برای هر گونه، تجمیع روی انبارهای انتخابی)
func (c *Core) StockCard(ctx context.Context, tenantID uuid.UUID, method Method, f *Filter) ([]*CardRow, *CardTotals, error) {
	vs, err := c.variants(ctx, tenantID, f)
	if err != nil {
		return nil, nil, err
	}
	scope := map[uuid.UUID]bool{}
	for _, w := range f.WarehouseIDs {
		scope[w] = true
	}
	byID := map[uuid.UUID]*CardRow{}
	out := make([]*CardRow, 0, len(vs))
	for _, v := range vs {
		r := &CardRow{Variant: v}
		byID[v.ID] = r
		out = append(out, r)
	}
	err = c.stream(ctx, tenantID, ids(vs), streamWarehouses(method, f), f.To, func(vid uuid.UUID, moves []*Movement) error {
		r := byID[vid]
		val := newValuer(method)
		qty, amt := decimal.Zero, decimal.Zero
		for _, m := range moves {
			v := val.value(m)
			if !inScope(scope, m.WarehouseID) {
				continue
			}
			inRange := !m.Date.Before(f.From)
			typeOK := f.TypeID == nil || *f.TypeID == m.TxTypeID
			if m.In() {
				qty, amt = qty.Add(v.Qty), amt.Add(v.Amount)
				if inRange && typeOK && !internalTransfer(scope, m) {
					r.InQty, r.InAmount = r.InQty.Add(v.Qty), r.InAmount.Add(v.Amount)
				}
			} else {
				qty, amt = qty.Sub(v.Qty), amt.Sub(v.Amount)
				if inRange && typeOK && !internalTransfer(scope, m) {
					r.OutQty, r.OutAmount = r.OutQty.Add(v.Qty), r.OutAmount.Add(v.Amount)
				}
			}
			if !inRange {
				r.OpeningQty, r.OpeningAmount = qty, amt
			}
		}
		r.EndingQty, r.EndingAmount = qty, amt
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	t := &CardTotals{}
	kept := out[:0]
	for _, r := range out {
		// گونه‌ای که در محدوده‌ی انبارها هیچ اثری ندارد (فقط حرکت در انبار دیگر برای FIFO) حذف می‌شود
		if r.OpeningQty.IsZero() && r.OpeningAmount.IsZero() && r.InQty.IsZero() && r.OutQty.IsZero() && r.EndingQty.IsZero() && r.EndingAmount.IsZero() {
			continue
		}
		kept = append(kept, r)
		t.Count++
		t.OpeningAmount, t.InAmount, t.OutAmount, t.EndAmt = t.OpeningAmount.Add(r.OpeningAmount), t.InAmount.Add(r.InAmount), t.OutAmount.Add(r.OutAmount), t.EndAmt.Add(r.EndingAmount)
		t.OpeningQty, t.InQty, t.OutQty, t.EndQty = t.OpeningQty.Add(r.OpeningQty), t.InQty.Add(r.InQty), t.OutQty.Add(r.OutQty), t.EndQty.Add(r.EndingQty)
	}
	return kept, t, nil
}

// ═══ گردش مقدار و کاردکس ═══

type KardexRow struct {
	Variant
	MovementID        uuid.UUID
	Date              time.Time
	TransactionID     uuid.UUID
	Number            int
	TypeTitle         string
	TypeCode          string
	WarehouseID       uuid.UUID
	WarehouseName     string
	Batch             string
	InQty, InAmount   decimal.Decimal
	OutQty, OutAmount decimal.Decimal
	UnitCost          decimal.Decimal // فی ورود یا خروج (خروج چندلایه FIFO: فی مؤثر)
	BalanceQty        decimal.Decimal
	BalanceAmount     decimal.Decimal
	Layers            int // FIFO: تعداد لایه‌های مصرف‌شده (برای نمایش Drill-down)
}

type KardexOpening struct {
	Variant
	Qty, Amount decimal.Decimal
}

type KardexTotals struct {
	Rows                               int
	InQty, InAmount, OutQty, OutAmount decimal.Decimal
	OpeningAmount, EndingAmount        decimal.Decimal
}

// Kardex — ریزگردش؛ مانده‌ی جاری برای هر گونه روی انبارهای انتخابی (تاریخچه‌ی پیش از بازه در مانده‌ی اول دوره).
// emit برای هر ردیف بازه به ترتیب فراخوانده می‌شود (صفحه‌بندی یا خروجی Excel بدون نگه‌داشتن همه‌ی ردیف‌ها).
func (c *Core) Kardex(ctx context.Context, tenantID uuid.UUID, method Method, f *Filter, emit func(*KardexRow) error) ([]KardexOpening, *KardexTotals, error) {
	vs, err := c.variants(ctx, tenantID, f)
	if err != nil {
		return nil, nil, err
	}
	byID := map[uuid.UUID]Variant{}
	for _, v := range vs {
		byID[v.ID] = v
	}
	scope := map[uuid.UUID]bool{}
	for _, w := range f.WarehouseIDs {
		scope[w] = true
	}
	t := &KardexTotals{}
	var openings []KardexOpening
	err = c.stream(ctx, tenantID, ids(vs), streamWarehouses(method, f), f.To, func(vid uuid.UUID, moves []*Movement) error {
		v := byID[vid]
		val := newValuer(method)
		qty, amt := decimal.Zero, decimal.Zero
		opened := false
		open := func() {
			if !opened {
				opened = true
				openings = append(openings, KardexOpening{Variant: v, Qty: qty, Amount: amt})
				t.OpeningAmount = t.OpeningAmount.Add(amt)
			}
		}
		for _, m := range moves {
			vv := val.value(m)
			if !inScope(scope, m.WarehouseID) {
				continue
			}
			inRange := !m.Date.Before(f.From)
			if inRange {
				open()
			}
			if m.In() {
				qty, amt = qty.Add(vv.Qty), amt.Add(vv.Amount)
			} else {
				qty, amt = qty.Sub(vv.Qty), amt.Sub(vv.Amount)
			}
			if !inRange || (f.TypeID != nil && *f.TypeID != m.TxTypeID) {
				continue
			}
			r := &KardexRow{Variant: v, MovementID: m.ID, Date: m.Date, TransactionID: m.TxID, Number: m.TxNumber, TypeTitle: m.TxTypeTitle,
				TypeCode: m.TxTypeCode, WarehouseID: m.WarehouseID, WarehouseName: m.WarehouseName, Batch: m.Batch,
				UnitCost: vv.UnitCost(), BalanceQty: qty, BalanceAmount: amt, Layers: len(vv.Pieces)}
			if m.In() {
				r.InQty, r.InAmount = vv.Qty, vv.Amount
				t.InQty, t.InAmount = t.InQty.Add(vv.Qty), t.InAmount.Add(vv.Amount)
			} else {
				r.OutQty, r.OutAmount = vv.Qty, vv.Amount
				t.OutQty, t.OutAmount = t.OutQty.Add(vv.Qty), t.OutAmount.Add(vv.Amount)
			}
			t.Rows++
			if err := emit(r); err != nil {
				return err
			}
		}
		open() // گونه‌ی بی‌حرکت در بازه: مانده‌ی اول = مانده‌ی پایان
		t.EndingAmount = t.EndingAmount.Add(amt)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return openings, t, nil
}

// ═══ Drill-down FIFO ═══

// FifoIssue — لایه‌های واقعی مصرف‌شده‌ی یک حرکت خروج (FIFO)
func (c *Core) FifoIssue(ctx context.Context, tenantID, movementID uuid.UUID) ([]Piece, error) {
	var vid uuid.UUID
	var date time.Time
	if err := c.db.QueryRow(ctx, `SELECT variant_id, movement_date FROM stock_movements WHERE id = $1 AND tenant_id = $2`, movementID, tenantID).Scan(&vid, &date); err != nil {
		return nil, apperror.New("MOVEMENT_NOT_FOUND", "حرکت انبار یافت نشد", 404)
	}
	var found []Piece
	ok := false
	err := c.stream(ctx, tenantID, []uuid.UUID{vid}, nil, date, func(_ uuid.UUID, moves []*Movement) error {
		val := newFifo()
		for _, m := range moves {
			v := val.value(m)
			if m.ID == movementID {
				found, ok = v.Pieces, true
				return nil
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, apperror.New("MOVEMENT_NOT_FOUND", "حرکت انبار یافت نشد", 404)
	}
	if found == nil {
		found = []Piece{}
	}
	return found, nil
}

// Layer — لایه‌ی FIFO باقی‌مانده
type Layer struct {
	WarehouseName  string          `json:"warehouse_name"`
	LayerDate      time.Time       `json:"layer_date"`
	SourceTxID     uuid.UUID       `json:"source_transaction_id"`
	SourceNumber   int             `json:"source_number"`
	SourceType     string          `json:"source_type"`
	OriginalQty    decimal.Decimal `json:"original_qty"`
	ConsumedQty    decimal.Decimal `json:"consumed_qty"`
	RemainingQty   decimal.Decimal `json:"remaining_qty"`
	UnitCost       decimal.Decimal `json:"unit_cost"`
	RemainingValue decimal.Decimal `json:"remaining_value"`
}

// FifoLayers — لایه‌های باقی‌مانده‌ی یک گونه در پایان تاریخ asOf روی انبارهای انتخابی (موجودی پایان)
func (c *Core) FifoLayers(ctx context.Context, tenantID, variantID uuid.UUID, warehouses []uuid.UUID, asOf time.Time) ([]Layer, decimal.Decimal, decimal.Decimal, error) {
	scope := map[uuid.UUID]bool{}
	for _, w := range warehouses {
		scope[w] = true
	}
	out := []Layer{}
	defQty, defVal := decimal.Zero, decimal.Zero
	err := c.stream(ctx, tenantID, []uuid.UUID{variantID}, nil, asOf, func(_ uuid.UUID, moves []*Movement) error {
		val := newFifo()
		for _, m := range moves {
			val.value(m)
		}
		for _, wh := range sortedKeys(val.wh) {
			if !inScope(scope, wh) {
				continue
			}
			ls, dq, dv := val.remaining(wh)
			defQty, defVal = defQty.Add(dq), defVal.Add(dv)
			for _, l := range ls {
				out = append(out, Layer{WarehouseName: l.whName, LayerDate: l.date, SourceTxID: l.txID, SourceNumber: l.number, SourceType: l.typeTitle,
					OriginalQty: l.origQty, ConsumedQty: l.origQty.Sub(l.remQty), RemainingQty: l.remQty, UnitCost: l.unitCost(), RemainingValue: l.remValue})
			}
		}
		return nil
	})
	return out, defQty, defVal, err
}

func sortedKeys(m map[uuid.UUID]*whState) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

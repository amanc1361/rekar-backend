package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/shopspring/decimal"
)

type UseCase struct {
	stock     domain.StockRepository
	movements domain.MovementRepository
	reorder   domain.ReorderRepository // nil-safe — SetReorderRepo
}

// SetReorderRepo — تزریق repository پیشنهاد سفارش خرید
func (uc *UseCase) SetReorderRepo(r domain.ReorderRepository) { uc.reorder = r }

// ReorderSuggestions — پیشنهاد سفارش خرید بر اساس سرعت فروش واقعی
func (uc *UseCase) ReorderSuggestions(
	ctx context.Context, tenantID uuid.UUID, f domain.ReorderFilter,
) ([]*domain.ReorderRow, error) {
	if uc.reorder == nil {
		return []*domain.ReorderRow{}, nil
	}
	return uc.reorder.Suggestions(ctx, tenantID, f)
}

func NewUseCase(s domain.StockRepository, m domain.MovementRepository) *UseCase {
	return &UseCase{stock: s, movements: m}
}

// Kardex — همه حرکت‌های یک کالا در یک انبار (اختیاری) در یک بازه‌ی زمانی.
//
// نکته‌ی مهم درباره‌ی ستون مانده:
// balance_after_qty که هنگام ثبت هر حرکت ذخیره می‌شود، مانده‌ی **همان انبار** است.
// پس وقتی کاردکس بدون فیلتر انبار دیده می‌شود، حرکات چند انبار به ترتیب تاریخ
// کنار هم می‌آیند ولی مانده‌ی هر سطر مانده‌ی انبار خودش را نشان می‌دهد — که با
// ترتیب نمایش نمی‌خواند و ستون مانده بی‌معنا می‌شود.
//
// راه‌حل: مانده را از روی مانده‌ی ابتدای دوره به‌صورت تجمعی بازمحاسبه می‌کنیم.
// در حالت تک‌انبار نتیجه دقیقاً همان مقدار ذخیره‌شده است؛ در حالت چندانباری
// مانده‌ی واقعی کل کالا به دست می‌آید.
func (uc *UseCase) Kardex(
	ctx context.Context,
	tenantID, productID uuid.UUID,
	warehouseID *uuid.UUID,
	from, to *time.Time,
) ([]*domain.StockMovement, error) {
	moves, err := uc.movements.Kardex(ctx, tenantID, productID, warehouseID, from, to)
	if err != nil {
		return nil, err
	}
	openQty, openVal, err := uc.KardexOpening(ctx, tenantID, productID, warehouseID, from)
	if err != nil {
		openQty, openVal = decimal.Zero, decimal.Zero
	}
	recalcRunningBalance(moves, openQty, openVal)
	return moves, nil
}

// recalcRunningBalance — مانده‌ی تجمعی را روی حرکات بازنویسی می‌کند.
// ورودی‌ها (in/transfer_in/adjustment_in/opening) اضافه و بقیه کم می‌شوند.
// مقادیر منفی (حرکات معکوسِ ابطال) علامت خودشان را دارند، پس همان‌طور جمع می‌شوند.
func recalcRunningBalance(moves []*domain.StockMovement, openQty, openVal decimal.Decimal) {
	qty, val := openQty, openVal
	for _, m := range moves {
		// quantity علامت‌دار ذخیره می‌شود (ورود +، خروج −، معکوس‌ها برعکسِ اصل)،
		// پس فقط جمع می‌شود. اعمال دوباره‌ی جهت از روی نوع حرکت باعث می‌شد
		// ابطال یک رسید به‌جای کم‌کردن، موجودی را اضافه کند.
		qty = qty.Add(m.Quantity)
		val = val.Add(m.TotalCost)
		m.BalanceAfterQty = qty
		m.BalanceAfterValue = val
	}
}

// GoodsMovement — گزارش گردش کالا (خلاصه‌ی حرکات همه/چند کالا در یک بازه)
func (uc *UseCase) GoodsMovement(
	ctx context.Context,
	tenantID uuid.UUID,
	filter domain.GoodsMovementFilter,
) ([]*domain.GoodsMovementRow, error) {
	return uc.movements.GoodsMovementReport(ctx, tenantID, filter)
}

// LowStock — کالاهای رسیده به نقطه سفارش (موجودی ≤ نقطه سفارش)
func (uc *UseCase) LowStock(ctx context.Context, tenantID uuid.UUID) ([]*domain.StockBalanceRow, error) {
	all, err := uc.stock.ListAll(ctx, tenantID, nil)
	if err != nil {
		return nil, err
	}
	result := []*domain.StockBalanceRow{}
	for _, row := range all {
		if row.ReorderPoint != nil && row.ReorderPoint.IsPositive() && row.Quantity.LessThanOrEqual(*row.ReorderPoint) {
			result = append(result, row)
		}
	}
	return result, nil
}

// InventoryValuationRow — ارزش موجودی per warehouse
type InventoryValuationRow struct {
	WarehouseID   uuid.UUID
	WarehouseName string
	ItemCount     int             // تعداد ردیف‌های موجودی
	TotalQuantity decimal.Decimal // مجموع تعداد (تنها برای information)
	TotalValue    decimal.Decimal // ارزش کل به ریال
}

// Valuation — ارزش موجودی به تفکیک انبار
func (uc *UseCase) Valuation(ctx context.Context, tenantID uuid.UUID) ([]*InventoryValuationRow, error) {
	all, err := uc.stock.ListAll(ctx, tenantID, nil)
	if err != nil {
		return nil, err
	}

	type aggr struct {
		name  string
		count int
		qty   decimal.Decimal
		value decimal.Decimal
	}
	m := map[uuid.UUID]*aggr{}
	for _, row := range all {
		a, ok := m[row.WarehouseID]
		if !ok {
			a = &aggr{name: row.WarehouseName}
			m[row.WarehouseID] = a
		}
		a.count++
		a.qty = a.qty.Add(row.Quantity)
		a.value = a.value.Add(row.TotalValue)
	}

	result := make([]*InventoryValuationRow, 0, len(m))
	for whID, a := range m {
		result = append(result, &InventoryValuationRow{
			WarehouseID:   whID,
			WarehouseName: a.name,
			ItemCount:     a.count,
			TotalQuantity: a.qty,
			TotalValue:    a.value,
		})
	}
	return result, nil
}

// KardexOpening — مانده‌ی مقدار و ارزش درست قبل از شروع بازه.
// کاردکس بدون این از صفر شروع می‌شود که از نظر حسابداری اشتباه است.
func (uc *UseCase) KardexOpening(
	ctx context.Context, tenantID, productID uuid.UUID,
	warehouseID *uuid.UUID, before *time.Time,
) (decimal.Decimal, decimal.Decimal, error) {
	type openinger interface {
		OpeningBalanceAt(ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID, before *time.Time) (decimal.Decimal, decimal.Decimal, error)
	}
	if o, ok := uc.movements.(openinger); ok {
		return o.OpeningBalanceAt(ctx, tenantID, productID, warehouseID, before)
	}
	return decimal.Zero, decimal.Zero, nil
}

// ── کارت حسابداری موجودی کالا ────────────────────────────────────

// AccountingKardexLine — یک حرکت با مانده‌ی جاری مقدار و ریال
type AccountingKardexLine struct {
	Date         time.Time
	MovementType string
	DocumentID   uuid.UUID
	WarehouseID  uuid.UUID
	InQty        decimal.Decimal
	OutQty       decimal.Decimal
	UnitCost     decimal.Decimal
	InValue      decimal.Decimal
	OutValue     decimal.Decimal
	BalanceQty   decimal.Decimal
	BalanceValue decimal.Decimal
}

// AccountingKardexGroup — کاردکس ریالی یک کالا در بازه
type AccountingKardexGroup struct {
	Summary *domain.GoodsMovementRow // اول دوره، ورود، خروج، پایان
	Lines   []*AccountingKardexLine
}

// maxKardexMovements — سقف حرکات کارت حسابداری در یک درخواست
const maxKardexMovements = 20000

var inMovementTypes = map[string]bool{"in": true, "opening": true, "transfer_in": true, "adjustment_in": true}

// AccountingKardex — کاردکس ریالی چند کالا: مانده‌ی اول دوره، هر حرکت با
// بها، و مانده‌ی جاری. ارزش همان بهای ثبت‌شده روی هر حرکت است (میانگین
// موزون متحرک در زمان حرکت).
func (uc *UseCase) AccountingKardex(ctx context.Context, tenantID uuid.UUID, filter domain.GoodsMovementFilter) ([]*AccountingKardexGroup, error) {
	summary, err := uc.movements.GoodsMovementReport(ctx, tenantID, filter)
	if err != nil {
		return nil, err
	}
	moves, err := uc.movements.KardexMulti(ctx, tenantID, filter.ProductIDs, filter.WarehouseIDs, filter.From, filter.To, maxKardexMovements)
	if err != nil {
		return nil, err
	}
	byProduct := map[uuid.UUID][]*domain.StockMovement{}
	for _, m := range moves {
		byProduct[m.VariantID] = append(byProduct[m.VariantID], m)
	}
	out := make([]*AccountingKardexGroup, 0, len(summary))
	for _, s := range summary {
		g := &AccountingKardexGroup{Summary: s, Lines: []*AccountingKardexLine{}}
		qty, val := s.OpeningQty, s.OpeningValue
		for _, m := range byProduct[s.VariantID] {
			l := &AccountingKardexLine{Date: m.MovementDate, MovementType: string(m.MovementType), DocumentID: m.TransactionID,
				WarehouseID: m.WarehouseID, UnitCost: m.UnitCost}
			if inMovementTypes[string(m.MovementType)] {
				l.InQty, l.InValue = m.Quantity, m.TotalCost
				qty, val = qty.Add(m.Quantity), val.Add(m.TotalCost)
			} else {
				l.OutQty, l.OutValue = m.Quantity.Neg(), m.TotalCost
				qty, val = qty.Add(m.Quantity), val.Sub(m.TotalCost)
			}
			l.BalanceQty, l.BalanceValue = qty, val
			g.Lines = append(g.Lines, l)
		}
		out = append(out, g)
	}
	return out, nil
}

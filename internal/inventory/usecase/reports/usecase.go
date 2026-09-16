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
}

func NewUseCase(s domain.StockRepository, m domain.MovementRepository) *UseCase {
	return &UseCase{stock: s, movements: m}
}

// Kardex — همه حرکت‌های یک کالا در یک انبار (اختیاری) در یک بازه‌ی زمانی
func (uc *UseCase) Kardex(
	ctx context.Context,
	tenantID, productID uuid.UUID,
	warehouseID *uuid.UUID,
	from, to *time.Time,
) ([]*domain.StockMovement, error) {
	return uc.movements.Kardex(ctx, tenantID, productID, warehouseID, from, to)
}

// GoodsMovement — گزارش گردش کالا (خلاصه‌ی حرکات همه/چند کالا در یک بازه)
func (uc *UseCase) GoodsMovement(
	ctx context.Context,
	tenantID uuid.UUID,
	filter domain.GoodsMovementFilter,
) ([]*domain.GoodsMovementRow, error) {
	return uc.movements.GoodsMovementReport(ctx, tenantID, filter)
}

// LowStock — کالاهایی که موجودی‌شان زیر min_stock_level است
func (uc *UseCase) LowStock(ctx context.Context, tenantID uuid.UUID) ([]*domain.StockBalanceRow, error) {
	all, err := uc.stock.ListAll(ctx, tenantID, nil)
	if err != nil {
		return nil, err
	}
	result := []*domain.StockBalanceRow{}
	for _, row := range all {
		if row.Quantity.LessThan(row.MinStockLevel) {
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

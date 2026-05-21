package reports

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/shopspring/decimal"
)

// ReportsUseCase
type ReportsUseCase struct {
	stock     domain.StockRepository
	movements domain.MovementRepository
	products  domain.ProductRepository
}

func NewReportsUseCase(
	stock domain.StockRepository,
	movements domain.MovementRepository,
	products domain.ProductRepository,
) *ReportsUseCase {
	return &ReportsUseCase{stock: stock, movements: movements, products: products}
}

// Kardex — کاردکس یک محصول (همه‌ی حرکات به ترتیب تاریخ)
func (uc *ReportsUseCase) Kardex(
	ctx context.Context,
	tenantID, productID uuid.UUID,
	warehouseID *uuid.UUID,
	fromDate, toDate *time.Time,
) ([]*domain.StockMovement, error) {
	return uc.movements.Kardex(ctx, tenantID, productID, warehouseID, fromDate, toDate)
}

// LowStockRow — محصولات با موجودی پایین‌تر از حد سفارش‌گذاری
type LowStockRow struct {
	ProductID     uuid.UUID
	ProductCode   string
	ProductName   string
	BaseUnit      string
	WarehouseID   uuid.UUID
	WarehouseName string
	Quantity      decimal.Decimal
	MinStockLevel decimal.Decimal
	ReorderPoint  *decimal.Decimal
	NeedQuantity  decimal.Decimal
}

// LowStock — لیست محصولات با موجودی پایین
func (uc *ReportsUseCase) LowStock(
	ctx context.Context,
	tenantID uuid.UUID,
	warehouseID *uuid.UUID,
) ([]*LowStockRow, error) {
	rows, err := uc.stock.ListAll(ctx, tenantID, warehouseID)
	if err != nil {
		return nil, err
	}

	result := []*LowStockRow{}
	for _, r := range rows {
		// reorder point یا min stock level
		threshold := r.MinStockLevel
		if r.ReorderPoint != nil && r.ReorderPoint.GreaterThan(threshold) {
			threshold = *r.ReorderPoint
		}
		if threshold.IsZero() {
			continue
		}
		if r.Quantity.LessThan(threshold) {
			result = append(result, &LowStockRow{
				ProductID:     r.ProductID,
				ProductCode:   r.ProductCode,
				ProductName:   r.ProductName,
				BaseUnit:      r.BaseUnit,
				WarehouseID:   r.WarehouseID,
				WarehouseName: r.WarehouseName,
				Quantity:      r.Quantity,
				MinStockLevel: r.MinStockLevel,
				ReorderPoint:  r.ReorderPoint,
				NeedQuantity:  threshold.Sub(r.Quantity),
			})
		}
	}
	return result, nil
}

// ValuationSummary — ارزش کل موجودی
type ValuationSummaryRow struct {
	WarehouseID   uuid.UUID
	WarehouseName string
	ProductCount  int
	TotalQuantity decimal.Decimal
	TotalValue    decimal.Decimal
}

func (uc *ReportsUseCase) ValuationSummary(
	ctx context.Context,
	tenantID uuid.UUID,
) ([]*ValuationSummaryRow, error) {
	rows, err := uc.stock.ListAll(ctx, tenantID, nil)
	if err != nil {
		return nil, err
	}

	byWarehouse := map[uuid.UUID]*ValuationSummaryRow{}
	for _, r := range rows {
		w, ok := byWarehouse[r.WarehouseID]
		if !ok {
			w = &ValuationSummaryRow{
				WarehouseID:   r.WarehouseID,
				WarehouseName: r.WarehouseName,
			}
			byWarehouse[r.WarehouseID] = w
		}
		w.ProductCount++
		w.TotalQuantity = w.TotalQuantity.Add(r.Quantity)
		w.TotalValue = w.TotalValue.Add(r.TotalValue)
	}

	result := make([]*ValuationSummaryRow, 0, len(byWarehouse))
	for _, w := range byWarehouse {
		result = append(result, w)
	}
	return result, nil
}

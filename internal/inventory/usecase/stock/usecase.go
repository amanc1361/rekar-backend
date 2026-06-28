package stock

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

func (uc *UseCase) ListAll(ctx context.Context, tenantID uuid.UUID, warehouseID *uuid.UUID) ([]*domain.StockBalanceRow, error) {
	return uc.stock.ListAll(ctx, tenantID, warehouseID)
}

func (uc *UseCase) ProductStock(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.StockItem, error) {
	return uc.stock.ListByProduct(ctx, tenantID, productID)
}

func (uc *UseCase) GetItem(ctx context.Context, tenantID, productID, warehouseID uuid.UUID) (*domain.StockItem, error) {
	return uc.stock.GetItem(ctx, tenantID, productID, warehouseID)
}

// LastPurchasePriceResult — نتیجه‌ی آخرین قیمت خرید
type LastPurchasePriceResult struct {
	UnitCost decimal.Decimal
	Date     *time.Time
	Found    bool
}

// LastPurchasePrice — آخرین قیمت واحد ورودی یک کالا (راهنما هنگام رسید/خرید)
func (uc *UseCase) LastPurchasePrice(ctx context.Context, tenantID, productID uuid.UUID) (*LastPurchasePriceResult, error) {
	cost, date, found, err := uc.movements.LastPurchasePrice(ctx, tenantID, productID)
	if err != nil {
		return nil, err
	}
	return &LastPurchasePriceResult{UnitCost: cost, Date: date, Found: found}, nil
}

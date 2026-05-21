package stock

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
)

// QueryUseCase — کوئری‌های موجودی
type QueryUseCase struct {
	stock     domain.StockRepository
	movements domain.MovementRepository
}

func NewQueryUseCase(
	stock domain.StockRepository,
	movements domain.MovementRepository,
) *QueryUseCase {
	return &QueryUseCase{stock: stock, movements: movements}
}

// CurrentStock — موجودی فعلی همه‌ی محصولات (با فیلتر اختیاری انبار)
func (uc *QueryUseCase) CurrentStock(
	ctx context.Context,
	tenantID uuid.UUID,
	warehouseID *uuid.UUID,
) ([]*domain.StockBalanceRow, error) {
	return uc.stock.ListAll(ctx, tenantID, warehouseID)
}

// ProductStock — موجودی یک محصول در همه‌ی انبارها
func (uc *QueryUseCase) ProductStock(
	ctx context.Context,
	tenantID, productID uuid.UUID,
) ([]*domain.StockItem, error) {
	return uc.stock.ListByProduct(ctx, tenantID, productID)
}

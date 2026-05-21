package stock

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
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

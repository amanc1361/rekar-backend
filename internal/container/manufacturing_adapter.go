package container

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// mfgStockAdapter — StockReader را برای ماژول تولید پیاده می‌کند.
// موجودی محصول را از جدول stock_items می‌خواند (مجموع همه‌ی انبارها یا یک انبار خاص).
type mfgStockAdapter struct {
	db *pgxpool.Pool
}

func newMfgStockAdapter(db *pgxpool.Pool) *mfgStockAdapter {
	return &mfgStockAdapter{db: db}
}

func (a *mfgStockAdapter) AvailableQty(
	ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID,
) (decimal.Decimal, error) {
	var qty decimal.Decimal
	if warehouseID != nil {
		err := a.db.QueryRow(ctx, `
			SELECT COALESCE(SUM(quantity), 0)
			FROM stock_items
			WHERE tenant_id = $1 AND product_id = $2 AND warehouse_id = $3`,
			tenantID, productID, *warehouseID).Scan(&qty)
		return qty, err
	}
	err := a.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(quantity), 0)
		FROM stock_items
		WHERE tenant_id = $1 AND product_id = $2`,
		tenantID, productID).Scan(&qty)
	return qty, err
}

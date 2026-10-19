package container

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// mfgStockAdapter — StockReader تولید از موجودی انبار: جمع موجودی گونه‌های کالا در stock_items
// (انبار موجودی را به ازای گونه نگه می‌دارد؛ فرمول ساخت در سطح کالا است)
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
	err := a.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(si.quantity), 0)
		  FROM stock_items si JOIN product_variants v ON v.id = si.variant_id
		 WHERE si.tenant_id = $1 AND v.product_id = $2 AND ($3::uuid IS NULL OR si.warehouse_id = $3)`,
		tenantID, productID, warehouseID).Scan(&qty)
	return qty, err
}

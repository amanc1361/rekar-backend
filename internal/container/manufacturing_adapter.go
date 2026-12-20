package container

import (
	"context"
	mfguc "github.com/saas-accounting/backend/internal/manufacturing/usecase"
	salesdocs "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	storeparty "github.com/saas-accounting/backend/internal/store/party"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	storesale "github.com/saas-accounting/backend/internal/store/sale"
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

type storeStockReservations struct{}

func (storeStockReservations) ReservedInTx(ctx context.Context, tx pgx.Tx, tenantID, warehouseID, variantID uuid.UUID) (decimal.Decimal, error) {
	return storesale.OnlineReservedStockInTx(ctx, tx, tenantID, warehouseID, variantID)
}

type manufacturingDemands struct{}

func (manufacturingDemands) ReadInTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, kind string, line uuid.UUID) (mfguc.DemandSource, error) {
	if kind == "sales_order" {
		s, err := salesdocs.ReadProductionOrderLine(ctx, tx, tenant, line)
		return mfguc.DemandSource{Kind: kind, OrderID: s.OrderID, LineID: s.LineID, ProductID: s.ProductID, Number: s.Number, Customer: s.Customer, Status: s.Status, Quantity: s.Quantity}, err
	}
	if kind == "shop_order" {
		s, err := storesale.ReadProductionOrderLine(ctx, tx, tenant, line)
		return mfguc.DemandSource{Kind: kind, OrderID: s.OrderID, LineID: s.LineID, ProductID: s.ProductID, VariantID: &s.VariantID, Number: s.Number, Customer: s.Customer, Status: s.Status, Quantity: s.Quantity, Delivered: &s.Delivered}, err
	}
	return mfguc.DemandSource{}, apperror.New("INVALID_DEMAND_SOURCE", "نوع مرجع تقاضا معتبر نیست", 400)
}
func (manufacturingDemands) ListInTx(ctx context.Context, tx pgx.Tx, tenant uuid.UUID, kind string, product uuid.UUID, page int) ([]mfguc.DemandSource, int64, error) {
	out := []mfguc.DemandSource{}
	if kind == "sales_order" {
		rows, total, err := salesdocs.ListProductionOrderLines(ctx, tx, tenant, product, page)
		for _, s := range rows {
			out = append(out, mfguc.DemandSource{Kind: kind, OrderID: s.OrderID, LineID: s.LineID, ProductID: s.ProductID, Number: s.Number, Customer: s.Customer, Status: s.Status, Quantity: s.Quantity})
		}
		return out, total, err
	}
	if kind == "shop_order" {
		rows, total, err := storesale.ListProductionOrderLines(ctx, tx, tenant, product, page)
		for _, s := range rows {
			id, delivered := s.VariantID, s.Delivered
			out = append(out, mfguc.DemandSource{Kind: kind, OrderID: s.OrderID, LineID: s.LineID, ProductID: s.ProductID, VariantID: &id, Number: s.Number, Customer: s.Customer, Status: s.Status, Quantity: s.Quantity, Delivered: &delivered})
		}
		return out, total, err
	}
	return nil, 0, apperror.New("INVALID_DEMAND_SOURCE", "نوع مرجع تقاضا معتبر نیست", 400)
}

func manufacturingContractor(ctx context.Context, tx pgx.Tx, tenant, id uuid.UUID) (string, error) {
	return storeparty.ContractorNameInTx(ctx, tx, tenant, id)
}

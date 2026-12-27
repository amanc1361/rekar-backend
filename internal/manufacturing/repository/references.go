package repository

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// Table names are compile-time constants; identifiers supplied by clients are
// always parameters. Lock referenced rows to serialize concurrent mutations.
func requireTenantReference(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, table string, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	var found uuid.UUID
	err := tx.QueryRow(ctx, fmt.Sprintf(`SELECT id FROM %s WHERE tenant_id=$1 AND id=$2 FOR KEY SHARE`, table), tenantID, *id).Scan(&found)
	if err == pgx.ErrNoRows {
		return apperror.New("INVALID_REFERENCE", "یکی از ارجاع‌ها متعلق به شرکت فعال نیست یا وجود ندارد", 400)
	}
	return err
}
func requireOrderReferences(ctx context.Context, tx pgx.Tx, o *domain.ProductionOrder) error {
	for _, ref := range []struct {
		table string
		id    *uuid.UUID
	}{
		{"products", &o.ProductID}, {"bills_of_materials", &o.BOMID}, {"fiscal_years", o.FiscalYearID},
		{"warehouses", o.SourceWarehouseID}, {"warehouses", o.DestinationWarehouseID}, {"cost_centers", o.CostCenterID},
		{"sales_documents", o.SalesDocumentID},
	} {
		if err := requireTenantReference(ctx, tx, o.TenantID, ref.table, ref.id); err != nil {
			return err
		}
	}
	var compatible bool
	if err := tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM production_rework_links l JOIN production_receipts r ON r.id=l.source_receipt_id WHERE l.tenant_id=$1 AND l.rework_order_id=$2 AND (l.quantity<>$3 OR (CASE WHEN r.defective_quantity>0 THEN r.defective_warehouse_id ELSE r.warehouse_id END) IS DISTINCT FROM $4::uuid))`, o.TenantID, o.ID, o.PlannedQuantity, o.SourceWarehouseID).Scan(&compatible); err != nil {
		return err
	}
	if !compatible {
		return apperror.New("REWORK_ORDER_FIXED", "مقدار و انبار مواد دستور مرتبط با دوباره‌کاری قابل تغییر نیست", 400)
	}
	if o.SalesLineID != nil {
		if o.SalesDocumentID == nil {
			return apperror.New("INVALID_SALES_LINE", "ردیف فروش باید به سند فروش مشخص‌شده تعلق داشته باشد", 400)
		}
		var valid bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sales_document_lines l JOIN sales_documents d ON d.id=l.document_id
    WHERE d.tenant_id=$1 AND d.id=$2 AND l.id=$3 AND l.product_id=$4)`, o.TenantID, o.SalesDocumentID, o.SalesLineID, o.ProductID).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return apperror.New("INVALID_SALES_LINE", "ردیف فروش با شرکت، سند یا محصول دستور سازگار نیست", 400)
		}
	}
	return nil
}
func lockOperationalOrder(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID) error {
	var status, cost string
	err := tx.QueryRow(ctx, `SELECT status,cost_status FROM production_orders WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, orderID).Scan(&status, &cost)
	if err == pgx.ErrNoRows {
		return apperror.New("ORDER_NOT_FOUND", "دستور تولید یافت نشد", 404)
	}
	if err != nil {
		return err
	}
	if status == "cancelled" || status == "closed" || status == "completed" || cost == "final" {
		return apperror.New("ORDER_CLOSED", "دستور بسته یا تکمیل شده است", 400)
	}
	return nil
}

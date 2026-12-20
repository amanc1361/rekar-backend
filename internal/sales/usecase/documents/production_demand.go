package documents

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// ProductionOrderLine is the sales module's price-free production demand view.
type ProductionOrderLine struct {
	OrderID, LineID, ProductID uuid.UUID
	Number, Customer, Status   string
	Quantity                   decimal.Decimal
}

func ReadProductionOrderLine(ctx context.Context, tx pgx.Tx, tenant, line uuid.UUID) (ProductionOrderLine, error) {
	var out ProductionOrderLine
	err := tx.QueryRow(ctx, `SELECT d.id,l.id,l.product_id,d.document_number::text,COALESCE(c.name,''),d.status,l.quantity FROM sales_document_lines l JOIN sales_documents d ON d.id=l.document_id LEFT JOIN parties c ON c.id=d.customer_id AND c.tenant_id=d.tenant_id WHERE d.tenant_id=$1 AND l.id=$2 AND d.document_type='order'`, tenant, line).Scan(&out.OrderID, &out.LineID, &out.ProductID, &out.Number, &out.Customer, &out.Status, &out.Quantity)
	return out, err
}
func ListProductionOrderLines(ctx context.Context, tx pgx.Tx, tenant, product uuid.UUID, page int) ([]ProductionOrderLine, int64, error) {
	var total int64
	const where = ` FROM sales_document_lines l JOIN sales_documents d ON d.id=l.document_id LEFT JOIN parties c ON c.id=d.customer_id AND c.tenant_id=d.tenant_id WHERE d.tenant_id=$1 AND l.product_id=$2 AND d.document_type='order'AND d.status IN('confirmed','invoiced')`
	if err := tx.QueryRow(ctx, `SELECT count(*)`+where, tenant, product).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT d.id,l.id,l.product_id,d.document_number::text,COALESCE(c.name,''),d.status,l.quantity`+where+` ORDER BY d.document_date DESC,l.id LIMIT 50 OFFSET $3`, tenant, product, (page-1)*50)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ProductionOrderLine{}
	for rows.Next() {
		var r ProductionOrderLine
		if err := rows.Scan(&r.OrderID, &r.LineID, &r.ProductID, &r.Number, &r.Customer, &r.Status, &r.Quantity); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

package sale

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

type ProductionOrderLine struct {
	OrderID, LineID, ProductID, VariantID uuid.UUID
	Number, Customer, Status              string
	Quantity, Delivered                   decimal.Decimal
}

func ReadProductionOrderLine(ctx context.Context, tx pgx.Tx, tenant, line uuid.UUID) (ProductionOrderLine, error) {
	var out ProductionOrderLine
	err := tx.QueryRow(ctx, `SELECT o.id,l.id,v.product_id,l.variant_id,o.order_number::text,o.customer_name,o.status,l.quantity,CASE WHEN o.status='delivered' THEN l.quantity ELSE 0 END FROM shop_order_lines l JOIN shop_orders o ON o.id=l.order_id AND o.tenant_id=l.tenant_id JOIN product_variants v ON v.id=l.variant_id AND v.tenant_id=l.tenant_id WHERE o.tenant_id=$1 AND l.id=$2 `, tenant, line).Scan(&out.OrderID, &out.LineID, &out.ProductID, &out.VariantID, &out.Number, &out.Customer, &out.Status, &out.Quantity, &out.Delivered)
	return out, err
}
func ListProductionOrderLines(ctx context.Context, tx pgx.Tx, tenant, product uuid.UUID, page int) ([]ProductionOrderLine, int64, error) {
	var total int64
	const where = ` FROM shop_order_lines l JOIN shop_orders o ON o.id=l.order_id AND o.tenant_id=l.tenant_id JOIN product_variants v ON v.id=l.variant_id AND v.tenant_id=l.tenant_id WHERE o.tenant_id=$1 AND v.product_id=$2 AND o.status IN('paid','processing','shipped','delivered')`
	if err := tx.QueryRow(ctx, `SELECT count(*)`+where, tenant, product).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT o.id,l.id,v.product_id,l.variant_id,o.order_number::text,o.customer_name,o.status,l.quantity,CASE WHEN o.status='delivered' THEN l.quantity ELSE 0 END`+where+` ORDER BY o.created_at DESC,l.id LIMIT 50 OFFSET $3`, tenant, product, (page-1)*50)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []ProductionOrderLine{}
	for rows.Next() {
		var r ProductionOrderLine
		if err := rows.Scan(&r.OrderID, &r.LineID, &r.ProductID, &r.VariantID, &r.Number, &r.Customer, &r.Status, &r.Quantity, &r.Delivered); err != nil {
			return nil, 0, err
		}
		out = append(out, r)
	}
	return out, total, rows.Err()
}

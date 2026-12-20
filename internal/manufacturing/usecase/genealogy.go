package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"strings"
)

// Genealogy is a price-free view of official Inventory documents. A shared order
// establishes a production relationship, not an asserted physical one-to-one pairing.
const genealogyCTE = `WITH documents AS(
 SELECT m.tenant_id,m.production_order_id,m.operation_id,'material'::text kind,m.issue_no document_no,m.issue_date document_date,m.inventory_transaction_id inventory_id,ii.inventory_line_id line_id FROM material_issues m JOIN material_issue_items ii ON ii.issue_id=m.id AND ii.tenant_id=$1 WHERE m.tenant_id=$1 AND m.status='posted'
 UNION ALL SELECT r.tenant_id,r.production_order_id,NULL::uuid,'product',r.receipt_no,r.receipt_date,r.inventory_transaction_id,l.id FROM production_receipts r JOIN inventory_transaction_lines l ON l.transaction_id=r.inventory_transaction_id WHERE r.tenant_id=$1 AND r.status='posted'
 UNION ALL SELECT r.tenant_id,r.production_order_id,m.operation_id,'return',r.return_no,r.return_date,r.inventory_transaction_id,ri.inventory_line_id FROM material_returns r JOIN material_return_items ri ON ri.return_id=r.id JOIN material_issue_items ii ON ii.id=ri.issue_item_id JOIN material_issues m ON m.id=ii.issue_id AND m.tenant_id=$1 WHERE r.tenant_id=$1 AND r.status='posted'
), links AS(
 SELECT DISTINCT d.production_order_id,d.operation_id,d.kind,d.document_no,d.document_date,d.inventory_id,l.id line_id,l.variant_id,l.base_quantity quantity,t.warehouse_id,w.name warehouse_name,b.id batch_id,b.batch_number,b.production_date,b.expiration_date,
 COALESCE(c.display_name,'')product_name,COALESCE(c.code,'')product_code,COALESCE(op.specification->>'name','')operation_name,
 ARRAY(SELECT s.serial_number FROM inventory_transaction_line_serials s WHERE s.line_id=l.id ORDER BY s.serial_number)serials
 FROM documents d JOIN inventory_transactions t ON t.id=d.inventory_id AND t.tenant_id=$1 AND t.status='finalized' JOIN inventory_transaction_lines l ON l.id=d.line_id AND l.transaction_id=t.id
 JOIN warehouses w ON w.id=t.warehouse_id AND w.tenant_id=$1 LEFT JOIN inventory_batches b ON b.id=l.batch_id AND b.tenant_id=$1 LEFT JOIN variant_catalog c ON c.variant_id=l.variant_id AND c.tenant_id=$1
 LEFT JOIN production_operations op ON op.id=d.operation_id AND op.tenant_id=$1
), matching_orders AS(SELECT DISTINCT production_order_id FROM links WHERE ($2::uuid IS NULL OR variant_id=$2)AND ($3::uuid IS NULL OR batch_id=$3)AND ($4::text='' OR $4=ANY(serials))AND($5::text=''OR batch_number=$5)) `

func (f *CostFlow) Genealogy(ctx context.Context, tenant uuid.UUID, variant, batch *uuid.UUID, serial, batchNumber string, page int) ([]json.RawMessage, int64, error) {
	serial = strings.TrimSpace(serial)
	batchNumber = strings.TrimSpace(batchNumber)
	if page < 1 {
		page = 1
	}
	if len(batchNumber) > 200 || len(serial) > 200 || variant == nil && batch == nil {
		return nil, 0, bad("TRACKING_FILTER_REQUIRED", "گونه کالا یا بچ را مشخص کنید")
	}
	// Validate even filters with no results; foreign identifiers must not be usable.
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		if variant != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_variants WHERE tenant_id=$1 AND id=$2)`, tenant, variant).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return apperror.New("INVALID_TRACKING_REFERENCE", "گونه متعلق به شرکت فعال نیست", 400)
			}
		}
		if batch != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_batches WHERE tenant_id=$1 AND id=$2 AND ($3::uuid IS NULL OR variant_id=$3))`, tenant, batch, variant).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return bad("INVALID_TRACKING_REFERENCE", "بچ متعلق به شرکت و گونه انتخابی نیست")
			}
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	var count int64
	if err := f.db.QueryRow(ctx, genealogyCTE+`SELECT count(*)FROM matching_orders`, tenant, variant, batch, serial, batchNumber).Scan(&count); err != nil {
		return nil, 0, err
	}
	rows, err := f.db.Query(ctx, genealogyCTE+`SELECT jsonb_build_object('id',o.id,'order_no',o.order_no,'status',o.status,
 'links',COALESCE((SELECT jsonb_agg(to_jsonb(l)ORDER BY l.document_date,l.document_no,l.line_id)FROM links l WHERE l.production_order_id=o.id),'[]'::jsonb))
 FROM production_orders o JOIN matching_orders m ON m.production_order_id=o.id WHERE o.tenant_id=$1 ORDER BY o.order_no,o.id LIMIT 25 OFFSET $6`, tenant, variant, batch, serial, batchNumber, (page-1)*25)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var raw json.RawMessage
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		out = append(out, raw)
	}
	return out, count, rows.Err()
}

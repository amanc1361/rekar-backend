package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
	"strings"
)

type ReworkInput struct {
	SourceReceiptID uuid.UUID       `json:"source_receipt_id"`
	Quantity        decimal.Decimal `json:"quantity"`
	Reason          string          `json:"reason"`
	RequestKey      string          `json:"request_key"`
}

func (f *CostFlow) LinkRework(ctx context.Context, tenant, user, order uuid.UUID, in ReworkInput) (uuid.UUID, error) {
	var id uuid.UUID
	in.Reason = strings.TrimSpace(in.Reason)
	in.RequestKey = strings.TrimSpace(in.RequestKey)
	if in.Reason == "" || len(in.Reason) > 4000 || in.RequestKey == "" || len(in.RequestKey) > 200 || !in.Quantity.IsPositive() || !in.Quantity.Equal(in.Quantity.Round(4)) {
		return id, bad("INVALID_REWORK_INPUT", "مقدار مثبت، علت و کلید یکتای دوباره‌کاری الزامی است")
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return id, err
	}
	err = f.inTx(ctx, func(tx pgx.Tx) error {
		// One company lock serializes linking; order rows are locked by stable UUID order.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('production-rework:'||$1::text,0))`, tenant); err != nil {
			return err
		}
		var equal bool
		err := tx.QueryRow(ctx, `SELECT id,payload=$3::jsonb AND rework_order_id=$4 FROM production_rework_links WHERE tenant_id=$1 AND request_key=$2`, tenant, in.RequestKey, payload, order).Scan(&id, &equal)
		if err == nil {
			if !equal {
				return apperror.New("IDEMPOTENCY_CONFLICT", "این کلید دوباره‌کاری قبلاً با داده دیگری ثبت شده است", 409)
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		var sourceOrder uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT production_order_id FROM production_receipts WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, in.SourceReceiptID).Scan(&sourceOrder); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("NOT_FOUND", "رسید مبدأ یافت نشد", 404)
			}
			return err
		}
		if sourceOrder == order {
			return bad("REWORK_CYCLE", "دستور نمی‌تواند دوباره‌کاری خودش باشد")
		}
		locks, err := tx.Query(ctx, `SELECT id FROM production_orders WHERE tenant_id=$1 AND id=ANY($2) ORDER BY id FOR UPDATE`, tenant, []uuid.UUID{order, sourceOrder})
		if err != nil {
			return err
		}
		n := 0
		for locks.Next() {
			n++
		}
		err = locks.Err()
		locks.Close()
		if err != nil {
			return err
		}
		if n != 2 {
			return apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
		}
		var cycle bool
		if err := tx.QueryRow(ctx, `WITH RECURSIVE ancestors AS(SELECT source_order_id FROM production_rework_links WHERE tenant_id=$1 AND rework_order_id=$2 UNION SELECT r.source_order_id FROM production_rework_links r JOIN ancestors a ON r.rework_order_id=a.source_order_id WHERE r.tenant_id=$1)SELECT EXISTS(SELECT 1 FROM ancestors WHERE source_order_id=$3)`, tenant, sourceOrder, order).Scan(&cycle); err != nil {
			return err
		}
		if cycle {
			return bad("REWORK_CYCLE", "ارتباط دوباره‌کاری حلقه ایجاد می‌کند")
		}
		var product, variant, warehouse uuid.UUID
		var sourceQty decimal.Decimal
		var sourceStatus, kind, defect string
		if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT product_id FROM product_variants WHERE tenant_id=$1 AND id=r.variant_id),o.product_id),COALESCE(r.variant_id,'00000000-0000-0000-0000-000000000000'::uuid),COALESCE(CASE WHEN r.defective_quantity>0 THEN r.defective_warehouse_id ELSE r.warehouse_id END,'00000000-0000-0000-0000-000000000000'::uuid),CASE WHEN r.defective_quantity>0 THEN r.defective_quantity ELSE r.quantity END,r.status,r.output_kind,r.defect_type FROM production_receipts r JOIN production_orders o ON o.id=r.production_order_id AND o.tenant_id=r.tenant_id WHERE r.tenant_id=$1 AND r.id=$2`, tenant, in.SourceReceiptID).Scan(&product, &variant, &warehouse, &sourceQty, &sourceStatus, &kind, &defect); err != nil {
			return err
		}
		if sourceStatus != "posted" || kind != "defective" && !sourceQty.IsPositive() || defect != "reworkable" {
			return bad("REWORK_SOURCE_NOT_ELIGIBLE", "مبدأ باید رسید قطعی محصول معیوب قابل اصلاح باشد")
		}
		var targetProduct uuid.UUID
		var targetWarehouse *uuid.UUID
		var planned decimal.Decimal
		var status string
		if err := tx.QueryRow(ctx, `SELECT product_id,source_warehouse_id,planned_quantity,status FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenant, order).Scan(&targetProduct, &targetWarehouse, &planned, &status); err != nil {
			return err
		}
		if status != "draft" || targetProduct != product || targetWarehouse == nil || *targetWarehouse != warehouse || !planned.Equal(in.Quantity) {
			return bad("INVALID_REWORK_ORDER", "دستور مقصد باید پیش‌نویس همین محصول، با مقدار برابر و انبار مواد برابر انبار معیوب باشد")
		}
		var linked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_rework_links WHERE tenant_id=$1 AND rework_order_id=$2)`, tenant, order).Scan(&linked); err != nil {
			return err
		}
		if linked {
			return apperror.New("REWORK_ALREADY_LINKED", "دستور قبلاً به مبدأ دوباره‌کاری مرتبط شده است", 409)
		}
		var used decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(r.quantity),0)FROM production_rework_links r JOIN production_orders o ON o.id=r.rework_order_id AND o.tenant_id=r.tenant_id WHERE r.tenant_id=$1 AND r.source_receipt_id=$2 AND o.status<>'cancelled'`, tenant, in.SourceReceiptID).Scan(&used); err != nil {
			return err
		}
		if used.Add(in.Quantity).GreaterThan(sourceQty) {
			return bad("REWORK_EXCEEDS_SOURCE", "مقدار دوباره‌کاری از باقی‌مانده رسید معیوب بیشتر است")
		}
		// Original defective output is a distinct, immutable input requirement.
		// The selected ordinary BOM describes additional repair materials; self-referential BOMs remain forbidden.

		if err := tx.QueryRow(ctx, `INSERT INTO production_rework_links(tenant_id,source_order_id,source_receipt_id,rework_order_id,quantity,reason,request_key,payload,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)RETURNING id`, tenant, sourceOrder, in.SourceReceiptID, order, in.Quantity, in.Reason, in.RequestKey, payload, user).Scan(&id); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, order, "production_order", "rework_linked", nil, in)
	})
	return id, err
}
func (f *CostFlow) Rework(ctx context.Context, tenant, order uuid.UUID) (json.RawMessage, error) {
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenant, order).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
	}
	var raw json.RawMessage
	err := f.db.QueryRow(ctx, `SELECT jsonb_build_object('incoming',(SELECT to_jsonb(x)FROM(SELECT r.id,r.source_order_id,r.source_receipt_id,r.quantity,r.reason,s.receipt_no,o.order_no FROM production_rework_links r JOIN production_receipts s ON s.id=r.source_receipt_id JOIN production_orders o ON o.id=r.source_order_id WHERE r.tenant_id=$1 AND r.rework_order_id=$2)x),'outgoing',COALESCE((SELECT jsonb_agg(to_jsonb(x))FROM(SELECT r.rework_order_id,r.source_receipt_id,r.quantity,r.reason,o.order_no,o.status,o.produced_quantity,o.wasted_quantity FROM production_rework_links r JOIN production_orders o ON o.id=r.rework_order_id AND o.tenant_id=r.tenant_id WHERE r.tenant_id=$1 AND r.source_order_id=$2 ORDER BY r.created_at,r.id)x),'[]'::jsonb))`, tenant, order).Scan(&raw)
	return raw, err
}

// Check the original official lot/serials, not merely a product aggregate.
func validateReworkConsumption(ctx context.Context, tx pgx.Tx, tenant, order uuid.UUID, needed ...decimal.Decimal) error {
	var source, variant, warehouse uuid.UUID
	var required decimal.Decimal
	err := tx.QueryRow(ctx, `SELECT r.source_receipt_id,COALESCE(s.variant_id,'00000000-0000-0000-0000-000000000000'::uuid),COALESCE(CASE WHEN s.defective_quantity>0 THEN s.defective_warehouse_id ELSE s.warehouse_id END,'00000000-0000-0000-0000-000000000000'::uuid),r.quantity FROM production_rework_links r JOIN production_receipts s ON s.id=r.source_receipt_id WHERE r.tenant_id=$1 AND r.rework_order_id=$2`, tenant, order).Scan(&source, &variant, &warehouse, &required)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if len(needed) > 0 {
		required = needed[0]
	}
	var consumed decimal.Decimal
	err = tx.QueryRow(ctx, `WITH origin AS(SELECT l.batch_id,ARRAY(SELECT sn.serial_number FROM inventory_transaction_line_serials sn WHERE sn.line_id=l.id)serials FROM production_receipts r JOIN inventory_transaction_lines l ON l.transaction_id=r.inventory_transaction_id WHERE r.tenant_id=$1 AND r.id=$3),events AS(
 SELECT il.base_quantity qty FROM material_issue_items i JOIN material_issues m ON m.id=i.issue_id JOIN inventory_transaction_lines il ON il.id=i.inventory_line_id JOIN inventory_transactions t ON t.id=il.transaction_id,origin o WHERE m.tenant_id=$1 AND m.production_order_id=$2 AND m.status='posted'AND il.variant_id=$4 AND t.warehouse_id=$5 AND(o.batch_id IS NULL OR il.batch_id=o.batch_id)AND(cardinality(o.serials)=0 OR ARRAY(SELECT s.serial_number FROM inventory_transaction_line_serials s WHERE s.line_id=il.id)<@o.serials)
 UNION ALL SELECT -il.base_quantity FROM material_return_items ri JOIN material_returns r ON r.id=ri.return_id JOIN inventory_transaction_lines il ON il.id=ri.inventory_line_id JOIN inventory_transactions t ON t.id=il.transaction_id,origin o WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND r.status='posted'AND il.variant_id=$4 AND t.warehouse_id=$5 AND(o.batch_id IS NULL OR il.batch_id=o.batch_id)AND(cardinality(o.serials)=0 OR ARRAY(SELECT s.serial_number FROM inventory_transaction_line_serials s WHERE s.line_id=il.id)<@o.serials))SELECT COALESCE(SUM(qty),0)FROM events`, tenant, order, source, variant, warehouse).Scan(&consumed)
	if err != nil {
		return err
	}
	if consumed.LessThan(required) {
		return bad("REWORK_INPUT_PENDING", "ابتدا مقدار معیوب مبدأ را با بچ یا سریال اصلی از انبار مصرف و ثبت قطعی کنید")
	}
	return nil
}

func (f *CostFlow) ReworkSources(ctx context.Context, tenant, order uuid.UUID, page int) ([]json.RawMessage, int64, error) {
	if page < 1 {
		page = 1
	}
	var product uuid.UUID
	if err := f.db.QueryRow(ctx, `SELECT product_id FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenant, order).Scan(&product); err != nil {
		if err == pgx.ErrNoRows {
			return nil, 0, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
		}
		return nil, 0, err
	}
	const filter = ` FROM production_receipts r JOIN production_orders o ON o.id=r.production_order_id AND o.tenant_id=r.tenant_id WHERE r.tenant_id=$1 AND COALESCE((SELECT product_id FROM product_variants WHERE tenant_id=$1 AND id=r.variant_id),o.product_id)=$2 AND o.id<>$3 AND r.status='posted'AND(r.output_kind='defective' OR r.defective_quantity>0)AND r.defect_type='reworkable'`
	var total int64
	if err := f.db.QueryRow(ctx, `SELECT count(*)`+filter, tenant, product, order).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := f.db.Query(ctx, `SELECT jsonb_build_object('id',r.id,'order_no',o.order_no,'receipt_no',r.receipt_no,'quantity',CASE WHEN r.defective_quantity>0 THEN r.defective_quantity ELSE r.quantity END,'warehouse_id',CASE WHEN r.defective_quantity>0 THEN r.defective_warehouse_id ELSE r.warehouse_id END,'warehouse_name',(SELECT name FROM warehouses WHERE tenant_id=$1 AND id=CASE WHEN r.defective_quantity>0 THEN r.defective_warehouse_id ELSE r.warehouse_id END),'batch_number',CASE WHEN r.defective_quantity>0 THEN r.defective_batch_number ELSE r.batch_number END,'serials',CASE WHEN r.defective_quantity>0 THEN r.defective_serials ELSE r.serials END,'reason',r.defect_reason,'allocated_quantity',COALESCE((SELECT SUM(l.quantity)FROM production_rework_links l JOIN production_orders x ON x.id=l.rework_order_id AND x.tenant_id=l.tenant_id WHERE l.tenant_id=$1 AND l.source_receipt_id=r.id AND x.status<>'cancelled'),0))`+filter+` ORDER BY r.receipt_date DESC,r.id LIMIT 50 OFFSET $4`, tenant, product, order, (page-1)*50)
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
	return out, total, rows.Err()
}

func reworkSerials(ctx context.Context, tx pgx.Tx, tenant, order, variant uuid.UUID, serials []string) (bool, error) {
	if len(serials) == 0 {
		return false, nil
	}
	var linked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_rework_links WHERE tenant_id=$1 AND rework_order_id=$2)`, tenant, order).Scan(&linked); err != nil || !linked {
		return false, err
	}
	// New serials are allowed; every reused serial must come from the original
	// defective receipt and a still-net-consumed line of this rework order.
	var invalid bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM unnest($4::text[])sn JOIN inventory_serials existing ON existing.tenant_id=$1 AND existing.serial_number=sn WHERE NOT EXISTS(
 SELECT 1 FROM production_rework_links rw JOIN production_receipts r ON r.id=rw.source_receipt_id JOIN inventory_transaction_lines origin ON origin.transaction_id=COALESCE(r.defective_inventory_transaction_id,r.inventory_transaction_id) JOIN inventory_transaction_line_serials os ON os.line_id=origin.id AND os.serial_number=sn
 JOIN material_issues m ON m.tenant_id=rw.tenant_id AND m.production_order_id=rw.rework_order_id AND m.status='posted' JOIN material_issue_items ii ON ii.issue_id=m.id AND ii.variant_id=$3 JOIN inventory_transaction_line_serials used ON used.line_id=ii.inventory_line_id AND used.serial_number=sn
 WHERE rw.tenant_id=$1 AND rw.rework_order_id=$2 AND NOT EXISTS(SELECT 1 FROM material_return_items ri JOIN material_returns ret ON ret.id=ri.return_id WHERE ri.issue_item_id=ii.id AND ret.status='posted'AND sn=ANY(ri.serials))))`, tenant, order, variant, serials).Scan(&invalid)
	if err != nil {
		return false, err
	}
	if invalid {
		return false, bad("INVALID_REWORK_SERIAL", "سریال تکراری باید از رسید معیوب مبدأ و مصرف خالص همین دستور باشد")
	}
	return true, nil
}

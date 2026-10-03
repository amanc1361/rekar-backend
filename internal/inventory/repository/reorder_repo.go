package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type reorderRepo struct{ db *pgxpool.Pool }

func NewReorderRepo(db *pgxpool.Pool) domain.ReorderRepository { return &reorderRepo{db: db} }

// Suggestions — پیشنهاد سفارش خرید.
//
// منطق: برای هر کالای ردیابی‌شونده، سرعت فروش روزانه‌ی N روز اخیر محاسبه می‌شود.
// «روز باقی‌مانده» = موجودی ÷ سرعت روزانه. اگر این عدد از افق پوشش (lead time +
// حاشیه) کمتر باشد، کالا نیاز به سفارش دارد.
//
// مقدار پیشنهادی = نیاز افق پوشش − موجودی فعلی، ولی حداقل تا نقطه‌ی سفارش.
// تأمین‌کننده‌ی آخرین خرید هم برمی‌گردد تا کاربر سریع سفارش بزند.
func (r *reorderRepo) Suggestions(
	ctx context.Context, tenantID uuid.UUID, f domain.ReorderFilter,
) ([]*domain.ReorderRow, error) {
	days := f.LookbackDays
	if days <= 0 {
		days = 30
	}
	horizon := f.CoverageDays
	if horizon <= 0 {
		horizon = 14
	}

	q := `
WITH sold AS (
  -- فروش دوره: فروش صندوق/فروشگاه آنلاین (اسناد فروش) + فاکتورهای فروش فروشگاه (به واحد اصلی)
  SELECT x.product_id, SUM(x.qty)::numeric AS qty FROM (
    SELECT sl.product_id, sl.quantity AS qty
      FROM sales_document_lines sl
      JOIN sales_documents sd ON sd.id = sl.document_id
     WHERE sd.tenant_id = $1 AND sd.status = 'confirmed' AND sd.document_type = 'invoice'
       AND sd.document_date >= CURRENT_DATE - ($2 || ' days')::interval
    UNION ALL
    SELECT l.variant_id, l.quantity * COALESCE(pu.conversion_factor, 1)
      FROM sale_invoice_lines l
      JOIN sale_invoices si ON si.id = l.invoice_id
      JOIN product_variants v ON v.id = l.variant_id
      LEFT JOIN product_units pu ON pu.product_id = v.product_id AND pu.unit_id = l.unit_id
     WHERE si.tenant_id = $1 AND l.line_type = 'goods' AND si.invoice_date >= CURRENT_DATE - ($2 || ' days')::interval
  ) x
  GROUP BY x.product_id
),
stock AS (
  SELECT si.variant_id, SUM(si.quantity)::numeric AS qty
  FROM stock_items si
  WHERE si.tenant_id = $1
    AND ($3::uuid IS NULL OR si.warehouse_id = $3)
  GROUP BY si.variant_id
),
last_supplier AS (
  -- آخرین خرید هر کالا از فاکتورهای خرید فروشگاه (Inventory نام طرف حساب Store را نمی‌خواند)
  SELECT DISTINCT ON (l.variant_id)
         l.variant_id AS product_id, pi.party_id AS supplier_id, ''::text AS supplier_name, l.unit_price
  FROM purchase_invoice_lines l
  JOIN purchase_invoices pi ON pi.id = l.invoice_id
  WHERE pi.tenant_id = $1 AND l.line_type = 'goods'
  ORDER BY l.variant_id, pi.invoice_date DESC, pi.invoice_number DESC
)
SELECT
  p.variant_id, p.code, p.name, p.label, p.base_unit,
  COALESCE(st.qty, 0)                                   AS on_hand,
  COALESCE(sd.qty, 0)                                   AS sold_qty,
  (COALESCE(sd.qty, 0) / $2::numeric)                   AS daily_rate,
  COALESCE(p.reorder_point, 0)                          AS reorder_point,
  ls.supplier_id,
  COALESCE(ls.supplier_name, '')                        AS supplier_name,
  COALESCE(ls.unit_price, 0)                            AS last_price
FROM variant_catalog p
-- ردیف‌های فاکتور فروش و خرید (product_id) پس از بازنویسی آن ماژول‌ها
-- شناسه‌ی گونه را نگه می‌دارند
LEFT JOIN stock st ON st.variant_id = p.variant_id
LEFT JOIN sold  sd ON sd.product_id = p.variant_id
LEFT JOIN last_supplier ls ON ls.product_id = p.variant_id
WHERE p.tenant_id = $1
  AND p.is_active = TRUE
  AND (
    -- یا زیر نقطه‌ی سفارش است
    (COALESCE(p.reorder_point, 0) > 0 AND COALESCE(st.qty, 0) <= p.reorder_point)
    -- یا با سرعت فروش فعلی، تا افق پوشش تمام می‌شود
    OR (COALESCE(sd.qty, 0) > 0
        AND COALESCE(st.qty, 0) < (COALESCE(sd.qty, 0) / $2::numeric) * $4::numeric)
  )
ORDER BY
  CASE WHEN COALESCE(sd.qty,0) > 0
       THEN COALESCE(st.qty,0) / NULLIF(COALESCE(sd.qty,0) / $2::numeric, 0)
       ELSE 9999 END ASC,
  p.name`

	rows, err := r.db.Query(ctx, q, tenantID, days, f.WarehouseID, horizon)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []*domain.ReorderRow{}
	for rows.Next() {
		x := &domain.ReorderRow{}
		if err := rows.Scan(
			&x.VariantID, &x.ProductCode, &x.ProductName, &x.VariantLabel, &x.BaseUnit,
			&x.OnHand, &x.SoldQty, &x.DailyRate, &x.ReorderPoint,
			&x.SupplierID, &x.SupplierName, &x.LastPrice,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		x.ComputeSuggestion(horizon)
		out = append(out, x)
	}
	return out, nil
}

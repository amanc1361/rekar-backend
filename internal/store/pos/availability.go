package pos

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/shopspring/decimal"
)

// applyOnlineAvailability موجودی نمایشی صندوق را برای انبار متصل به سایت به
// «موجودی فیزیکی منهای سفارش های آنلاین باز» تبدیل می کند. TotalStock عمداً
// فیزیکی می ماند چون جمع همه انبارهاست.
func (s *Service) applyOnlineAvailability(ctx context.Context, tenantID, warehouseID uuid.UUID, items ...*invoicing.GoodsItem) error {
	if len(items) == 0 {
		return nil
	}
	var linked bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM storefront_settings WHERE tenant_id = $1 AND warehouse_id = $2
	)`, tenantID, warehouseID).Scan(&linked); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !linked {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(items))
	byID := make(map[uuid.UUID]*invoicing.GoodsItem, len(items))
	for _, item := range items {
		if item != nil {
			ids = append(ids, item.VariantID)
			byID[item.VariantID] = item
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.db.Query(ctx, `
		SELECT ol.variant_id, COALESCE(SUM(ol.quantity), 0)
		  FROM shop_order_lines ol
		  JOIN shop_orders o ON o.id = ol.order_id
		 WHERE o.tenant_id = $1 AND ol.variant_id = ANY($2::uuid[]) AND o.invoice_id IS NULL
		   AND o.status IN ('pending_payment', 'paid', 'processing')
		   AND (o.status <> 'pending_payment' OR o.expires_at IS NULL OR o.expires_at > NOW())
		 GROUP BY ol.variant_id`, tenantID, ids)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var reserved decimal.Decimal
		if err := rows.Scan(&id, &reserved); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if item := byID[id]; item != nil {
			item.Stock = item.Stock.Sub(reserved)
			if item.Stock.IsNegative() {
				item.Stock = decimal.Zero
			}
		}
	}
	if err := rows.Err(); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

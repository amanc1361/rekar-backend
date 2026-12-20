package sale

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/shopspring/decimal"
)

type stockReservationKey struct {
	variantID   uuid.UUID
	warehouseID uuid.UUID
}

// guardOnlineReservations موجودی انباری را که به فروشگاه آنلاین متصل است با
// رزرو سفارش های باز یکجا کنترل می کند. همان advisory lock ثبت سفارش آنلاین
// باعث می شود ثبت سفارش سایت و فروش ریکار نتوانند هم زمان یک موجودی را بگیرند.
// انبارهای غیرمتصل به سایت همان رفتار قبلی فروش (امکان موجودی منفی) را دارند.
func (m *Manager) guardOnlineReservations(
	ctx context.Context,
	tx pgx.Tx,
	tenantID uuid.UUID,
	resolved *invoicing.Resolved,
	currentInvoiceID, reservationOrderID *uuid.UUID,
) error {
	var onlineWarehouseID *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT warehouse_id FROM storefront_settings WHERE tenant_id = $1`, tenantID).Scan(&onlineWarehouseID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if onlineWarehouseID == nil {
		return nil
	}

	wanted := make(map[stockReservationKey]decimal.Decimal)
	names := make(map[stockReservationKey]string)
	for _, line := range resolved.Lines {
		if line.In.LineType != invoicing.LineGoods || line.In.VariantID == nil || line.In.WarehouseID == nil || *line.In.WarehouseID != *onlineWarehouseID {
			continue
		}
		var factor decimal.Decimal
		if err := tx.QueryRow(ctx, `
			SELECT pu.conversion_factor
			  FROM product_variants v
			  JOIN product_units pu ON pu.product_id = v.product_id AND pu.unit_id = $3 AND pu.is_active
			 WHERE v.tenant_id = $1 AND v.id = $2`, tenantID, *line.In.VariantID, *line.In.UnitID).Scan(&factor); err != nil {
			return err
		}
		key := stockReservationKey{variantID: *line.In.VariantID, warehouseID: *onlineWarehouseID}
		wanted[key] = wanted[key].Add(line.In.Quantity.Mul(factor).Round(4))
		names[key] = line.Name
	}
	if len(wanted) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('shop-order:' || $1::text))`, tenantID); err != nil {
		return err
	}

	previous := make(map[stockReservationKey]decimal.Decimal)
	if currentInvoiceID != nil {
		rows, err := tx.Query(ctx, `
			SELECT l.variant_id, l.warehouse_id, SUM(l.quantity * pu.conversion_factor)
			  FROM sale_invoice_lines l
			  JOIN product_variants v ON v.id = l.variant_id
			  JOIN product_units pu ON pu.product_id = v.product_id AND pu.unit_id = l.unit_id
			 WHERE l.invoice_id = $1 AND l.line_type = 'goods' AND l.warehouse_id = $2
			 GROUP BY l.variant_id, l.warehouse_id`, *currentInvoiceID, *onlineWarehouseID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var key stockReservationKey
			var quantity decimal.Decimal
			if err := rows.Scan(&key.variantID, &key.warehouseID, &quantity); err != nil {
				return err
			}
			previous[key] = quantity
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	for key, quantity := range wanted {
		var stock decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(quantity), 0) FROM stock_items WHERE tenant_id = $1 AND variant_id = $2 AND warehouse_id = $3`,
			tenantID, key.variantID, key.warehouseID).Scan(&stock); err != nil {
			return err
		}
		reserved, err := reservedOnlineVariant(ctx, tx, tenantID, key.variantID, reservationOrderID)
		if err != nil {
			return err
		}

		available := stock.Add(previous[key]).Sub(reserved)
		if quantity.GreaterThan(available) {
			if available.IsNegative() {
				available = decimal.Zero
			}
			return apperror.New("SALE_STOCK_RESERVED",
				fmt.Sprintf("موجودی قابل فروش «%s» کافی نیست؛ %s واحد پس از کسر سفارش های آنلاین قابل فروش است", names[key], available.String()), 409)
		}
	}
	return nil
}

// OnlineReservedStockInTx exposes the existing reservation source semantics to
// Inventory through an adapter, including the same checkout advisory lock.
func OnlineReservedStockInTx(ctx context.Context, tx pgx.Tx, tenantID, warehouseID, variantID uuid.UUID) (decimal.Decimal, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('shop-order:' || $1::text))`, tenantID); err != nil {
		return decimal.Zero, err
	}
	var linked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM storefront_settings WHERE tenant_id=$1 AND warehouse_id=$2)`, tenantID, warehouseID).Scan(&linked); err != nil {
		return decimal.Zero, err
	}
	if !linked {
		return decimal.Zero, nil
	}
	return reservedOnlineVariant(ctx, tx, tenantID, variantID, nil)
}
func reservedOnlineVariant(ctx context.Context, tx pgx.Tx, tenantID, variantID uuid.UUID, excluded *uuid.UUID) (decimal.Decimal, error) {
	var reserved decimal.Decimal
	err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(ol.quantity),0)FROM shop_order_lines ol JOIN shop_orders o ON o.id=ol.order_id
 WHERE o.tenant_id=$1 AND ol.variant_id=$2 AND o.invoice_id IS NULL AND o.status IN('pending_payment','paid','processing')
 AND(o.status<>'pending_payment' OR o.expires_at IS NULL OR o.expires_at>now())AND($3::uuid IS NULL OR o.id<>$3)`, tenantID, variantID, excluded).Scan(&reserved)
	return reserved, err
}

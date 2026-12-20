package transactions

import (
	"context"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// StockReservationReader is supplied by the owning source module. Inventory
// remains the single stock reader; no manufacturing reservation table is built.
type StockReservationReader interface {
	ReservedInTx(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, uuid.UUID) (decimal.Decimal, error)
}
type StockBalance struct {
	OnHand    decimal.Decimal `json:"on_hand"`
	Reserved  decimal.Decimal `json:"reserved"`
	Available decimal.Decimal `json:"available"`
}

func (s *Service) WithStockReservations(r StockReservationReader) *Service {
	s.reservations = r
	return s
}
func (s *Service) StockBalanceInTx(ctx context.Context, tx pgx.Tx, tenantID, warehouseID, variantID uuid.UUID) (StockBalance, error) {
	var b StockBalance
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_variants v JOIN warehouses w ON w.tenant_id=v.tenant_id WHERE v.tenant_id=$1 AND v.id=$2 AND w.id=$3 AND v.is_active AND w.is_active)`, tenantID, variantID, warehouseID).Scan(&valid); err != nil {
		return b, err
	}
	if !valid {
		return b, bad("INVALID_STOCK_REFERENCE", "کالا یا انبار فعال متعلق به این شرکت نیست")
	}
	var err error
	if s.reservations != nil {
		b.Reserved, err = s.reservations.ReservedInTx(ctx, tx, tenantID, warehouseID, variantID)
		if err != nil {
			return b, err
		}
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(quantity),0)FROM stock_items WHERE tenant_id=$1 AND warehouse_id=$2 AND variant_id=$3`, tenantID, warehouseID, variantID).Scan(&b.OnHand); err != nil {
		return b, err
	}
	b.Available = decimal.Max(b.OnHand.Sub(b.Reserved), decimal.Zero)
	return b, nil
}
func (s *Service) guardReservations(ctx context.Context, tx pgx.Tx, tenantID, warehouseID uuid.UUID, lines []*domain.TransactionLine) error {
	if s.reservations == nil {
		return nil
	}
	needs := map[uuid.UUID]decimal.Decimal{}
	for _, l := range lines {
		needs[l.VariantID] = needs[l.VariantID].Add(l.BaseQuantity)
	}
	for id, need := range needs {
		b, err := s.StockBalanceInTx(ctx, tx, tenantID, warehouseID, id)
		if err != nil {
			return err
		}
		if b.Reserved.IsPositive() && need.GreaterThan(b.Available) {
			return apperror.New("STOCK_RESERVED", fmt.Sprintf("پس از کسر رزروهای موجود، فقط %s واحد قابل مصرف است", b.Available.String()), 409)
		}
	}
	return nil
}

type TrackingInfo struct {
	VariantID    uuid.UUID           `json:"variant_id"`
	ProductID    uuid.UUID           `json:"product_id"`
	Code         string              `json:"code"`
	Name         string              `json:"name"`
	TrackingType domain.TrackingType `json:"tracking_type"`
	Batches      []AvailableBatch    `json:"batches"`
}

func (s *Service) TrackingInfo(ctx context.Context, tenantID, variantID uuid.UUID, warehouseID *uuid.UUID) (*TrackingInfo, error) {
	out := &TrackingInfo{Batches: []AvailableBatch{}}
	err := s.db.QueryRow(ctx, `SELECT v.id,p.id,p.code,p.name,p.tracking_type FROM product_variants v JOIN products p ON p.id=v.product_id AND p.tenant_id=v.tenant_id WHERE v.tenant_id=$1 AND v.id=$2 AND v.is_active AND p.is_active AND($3::uuid IS NULL OR EXISTS(SELECT 1 FROM warehouses WHERE tenant_id=$1 AND id=$3 AND is_active))`, tenantID, variantID, warehouseID).Scan(&out.VariantID, &out.ProductID, &out.Code, &out.Name, &out.TrackingType)
	if err == pgx.ErrNoRows {
		return nil, apperror.New("INVALID_TRACKING_REFERENCE", "گونه یا انبار فعال همین شرکت را انتخاب کنید", 400)
	}
	if err != nil {
		return nil, err
	}
	if warehouseID != nil && out.TrackingType == domain.TrackingBatch {
		out.Batches, err = s.AvailableBatches(ctx, tenantID, variantID, *warehouseID)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Package tracking — مدیریت بچ/سری ساخت و شماره سریال کالا.
package tracking

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type UseCase struct {
	batches  domain.BatchRepository
	serials  domain.SerialRepository
	products domain.ProductRepository
}

func NewUseCase(
	batches domain.BatchRepository,
	serials domain.SerialRepository,
	products domain.ProductRepository,
) *UseCase {
	return &UseCase{batches: batches, serials: serials, products: products}
}

// ── Batch ─────────────────────────────────────────────────────────

func (uc *UseCase) CreateBatch(ctx context.Context, in *domain.CreateBatchInput) (*domain.Batch, error) {
	if strings.TrimSpace(in.BatchNumber) == "" {
		return nil, apperror.New("INVALID_BATCH", "شماره بچ الزامی است", 400)
	}
	// اعتبارسنجی: تاریخ انقضا بعد از تولید
	if in.ManufactureDate != nil && in.ExpiryDate != nil && in.ExpiryDate.Before(*in.ManufactureDate) {
		return nil, apperror.New("INVALID_EXPIRY", "تاریخ انقضا نمی‌تواند قبل از تاریخ تولید باشد", 400)
	}
	return uc.batches.FindOrCreate(ctx, in)
}

func (uc *UseCase) ListBatches(ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID) ([]*domain.Batch, error) {
	return uc.batches.ListByProduct(ctx, tenantID, productID, warehouseID)
}

// ListExpiring — بچ‌های در حال انقضا (پیش‌فرض ۹۰ روز)
func (uc *UseCase) ListExpiring(ctx context.Context, tenantID uuid.UUID, withinDays int) ([]*domain.Batch, error) {
	if withinDays <= 0 {
		withinDays = 90
	}
	return uc.batches.ListExpiring(ctx, tenantID, withinDays)
}

// ── Serial ────────────────────────────────────────────────────────

func (uc *UseCase) CreateSerial(ctx context.Context, in *domain.CreateSerialInput) (*domain.Serial, error) {
	if strings.TrimSpace(in.SerialNumber) == "" {
		return nil, apperror.New("INVALID_SERIAL", "شماره سریال الزامی است", 400)
	}
	return uc.serials.Create(ctx, in)
}

// BulkCreateSerials — ثبت چند سریال هم‌زمان (مثلاً هنگام رسید انبار)
func (uc *UseCase) BulkCreateSerials(
	ctx context.Context, tenantID, productID uuid.UUID, warehouseID *uuid.UUID,
	serialNumbers []string, unitCost decimal.Decimal, batchID *uuid.UUID,
) ([]*domain.Serial, error) {
	var out []*domain.Serial
	for _, sn := range serialNumbers {
		sn = strings.TrimSpace(sn)
		if sn == "" {
			continue
		}
		s, err := uc.serials.Create(ctx, &domain.CreateSerialInput{
			TenantID:     tenantID,
			ProductID:    productID,
			WarehouseID:  warehouseID,
			SerialNumber: sn,
			BatchID:      batchID,
			UnitCost:     unitCost,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func (uc *UseCase) ListSerials(ctx context.Context, tenantID, productID uuid.UUID, status *domain.SerialStatus) ([]*domain.Serial, error) {
	return uc.serials.List(ctx, tenantID, productID, status)
}

// MarkSold — یک سریال را به‌عنوان فروخته‌شده علامت می‌زند
func (uc *UseCase) MarkSold(ctx context.Context, tenantID, serialID uuid.UUID) error {
	s, err := uc.serials.GetByID(ctx, tenantID, serialID)
	if err != nil {
		return err
	}
	if s.Status == domain.SerialSold {
		return apperror.New("ALREADY_SOLD", "این سریال قبلاً فروخته شده است", 409)
	}
	return uc.serials.UpdateStatus(ctx, tenantID, serialID, domain.SerialSold, nil)
}

// UpdateSerialStatus — تغییر وضعیت عمومی (برگشت، معیوب و...)
func (uc *UseCase) UpdateSerialStatus(
	ctx context.Context, tenantID, serialID uuid.UUID,
	status domain.SerialStatus, warehouseID *uuid.UUID,
) error {
	switch status {
	case domain.SerialInStock, domain.SerialSold, domain.SerialReturned,
		domain.SerialDefective, domain.SerialReserved:
	default:
		return apperror.New("INVALID_STATUS", "وضعیت سریال نامعتبر است", 400)
	}
	return uc.serials.UpdateStatus(ctx, tenantID, serialID, status, warehouseID)
}

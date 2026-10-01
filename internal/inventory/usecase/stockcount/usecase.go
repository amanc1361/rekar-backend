// Package stockcount — انبارگردانی (شمارش فیزیکی و تولید سند تعدیل).
package stockcount

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/documents"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// repo — زیرمجموعه‌ی متدهای مورد نیاز از stockCountRepo
type repo interface {
	Create(ctx context.Context, in *domain.CreateStockCountInput) (*domain.StockCount, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.StockCount, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]*domain.StockCount, error)
	SetCountedQuantity(ctx context.Context, tenantID, countID, productID uuid.UUID, qty decimal.Decimal, note string) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.StockCountStatus) error
	MarkCompleted(ctx context.Context, tenantID, id uuid.UUID, inDoc, outDoc *uuid.UUID) error
}

// fiscalYearResolver — برای یافتن سال مالی جاری هنگام ساخت سند تعدیل
type fiscalYearResolver func(ctx context.Context, tenantID uuid.UUID, date time.Time) (uuid.UUID, error)

// settingsReader — برای بررسی پیش‌نیاز حساب‌های تعدیل قبل از نهایی‌سازی
type settingsReader interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*domain.InventorySettings, error)
}

type UseCase struct {
	repo      repo
	docs      *documents.CRUDUseCase
	settings  settingsReader
	resolveFY fiscalYearResolver
}

func NewUseCase(r repo, docs *documents.CRUDUseCase, settings settingsReader, resolveFY fiscalYearResolver) *UseCase {
	return &UseCase{repo: r, docs: docs, settings: settings, resolveFY: resolveFY}
}

func (uc *UseCase) Start(ctx context.Context, in *domain.CreateStockCountInput) (*domain.StockCount, error) {
	return uc.repo.Create(ctx, in)
}

func (uc *UseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.StockCount, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *UseCase) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.StockCount, error) {
	return uc.repo.List(ctx, tenantID)
}

// RecordCount — ثبت موجودی شمارش‌شده برای چند کالا
func (uc *UseCase) RecordCount(ctx context.Context, tenantID, countID uuid.UUID, lines []domain.CountLineInput) error {
	c, err := uc.repo.GetByID(ctx, tenantID, countID)
	if err != nil {
		return err
	}
	if c.Status != domain.CountCounting {
		return apperror.New("INVALID_STATUS", "فقط انبارگردانی در حال شمارش قابل ویرایش است", 409)
	}
	for _, l := range lines {
		if err := uc.repo.SetCountedQuantity(ctx, tenantID, countID, l.VariantID, l.CountedQuantity, l.Note); err != nil {
			return err
		}
	}
	return nil
}

func (uc *UseCase) Cancel(ctx context.Context, tenantID, id uuid.UUID) error {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if c.Status == domain.CountCompleted {
		return apperror.New("ALREADY_COMPLETED", "انبارگردانی نهایی‌شده قابل لغو نیست", 409)
	}
	return uc.repo.UpdateStatus(ctx, tenantID, id, domain.CountCancelled)
}

// Finalize — انبارگردانی را نهایی می‌کند:
//  ۱. مغایرت هر کالا محاسبه می‌شود (شمارش − سیستم)
//  ۲. کالاهای با مغایرت مثبت → سند تعدیل ورودی (adjustment_in)
//  ۳. کالاهای با مغایرت منفی → سند تعدیل خروجی (adjustment_out)
//  ۴. اسناد ساخته و تأیید (post) می‌شوند تا موجودی اصلاح شود.
func (uc *UseCase) Finalize(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) (*domain.StockCount, error) {
	c, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CountCounting {
		return nil, apperror.New("INVALID_STATUS", "این انبارگردانی قابل نهایی‌سازی نیست", 409)
	}

	var inLines, outLines []domain.DocumentLineInput
	for _, l := range c.Lines {
		v := l.Variance()
		if v.IsZero() || l.CountedQuantity == nil {
			continue
		}
		line := domain.DocumentLineInput{
			VariantID:   l.VariantID,
			UnitCost:    l.UnitCost,
			Description: "تعدیل انبارگردانی " + c.CountNumber,
		}
		if v.IsPositive() {
			line.Quantity = v
			inLines = append(inLines, line)
		} else {
			line.Quantity = v.Abs()
			outLines = append(outLines, line)
		}
	}

	fyID, err := uc.resolveFY(ctx, tenantID, time.Now())
	if err != nil {
		return nil, err
	}

	// pre-flight: حساب‌های تعدیل لازم را قبل از هر تغییری بررسی کن
	// تا اگر پیکربندی ناقص است، هیچ موجودی نیمه‌تغییر نکند.
	if len(inLines) > 0 || len(outLines) > 0 {
		settings, err := uc.settings.Get(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		if len(inLines) > 0 && settings.DefaultInventoryGainAccountID == nil {
			return nil, apperror.New("MISSING_GAIN_ACCOUNT",
				"برای ثبت اضافات انبارگردانی، ابتدا «حساب اضافات انبار» را در تنظیمات انبار تعریف کنید", 400)
		}
		if len(outLines) > 0 && settings.DefaultInventoryLossAccountID == nil {
			return nil, apperror.New("MISSING_LOSS_ACCOUNT",
				"برای ثبت کسری انبارگردانی، ابتدا «حساب کسری انبار» را در تنظیمات انبار تعریف کنید", 400)
		}
	}

	var inDocID, outDocID *uuid.UUID

	// سند تعدیل ورودی (اضافات)
	if len(inLines) > 0 {
		whID := c.WarehouseID
		doc, err := uc.docs.Create(ctx, &domain.CreateDocumentInput{
			TenantID:               tenantID,
			FiscalYearID:           fyID,
			DocumentType:           domain.DocTypeAdjustmentIn,
			DocumentDate:           time.Now(),
			DestinationWarehouseID: &whID,
			Reference:              c.CountNumber,
			Description:            "تعدیل اضافات انبارگردانی " + c.CountNumber,
			Lines:                  inLines,
			CreatedBy:              userID,
		}, userID)
		if err != nil {
			return nil, err
		}
		if _, err := uc.docs.Confirm(ctx, tenantID, doc.ID, userID); err != nil {
			return nil, err
		}
		inDocID = &doc.ID
	}

	// سند تعدیل خروجی (کسورات)
	if len(outLines) > 0 {
		whID := c.WarehouseID
		doc, err := uc.docs.Create(ctx, &domain.CreateDocumentInput{
			TenantID:          tenantID,
			FiscalYearID:      fyID,
			DocumentType:      domain.DocTypeAdjustmentOut,
			DocumentDate:      time.Now(),
			SourceWarehouseID: &whID,
			Reference:         c.CountNumber,
			Description:       "تعدیل کسورات انبارگردانی " + c.CountNumber,
			Lines:             outLines,
			CreatedBy:         userID,
		}, userID)
		if err != nil {
			return nil, err
		}
		if _, err := uc.docs.Confirm(ctx, tenantID, doc.ID, userID); err != nil {
			return nil, err
		}
		outDocID = &doc.ID
	}

	if err := uc.repo.MarkCompleted(ctx, tenantID, id, inDocID, outDocID); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

package fiscal_year

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CRUDUseCase مدیریت سال مالی
type CRUDUseCase struct {
	fiscalYears domain.FiscalYearRepository
	audit       domain.AuditLogRepository
}

func NewCRUDUseCase(
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *CRUDUseCase {
	return &CRUDUseCase{fiscalYears: fiscalYears, audit: audit}
}

// Create
func (uc *CRUDUseCase) Create(
	ctx context.Context,
	in *domain.CreateFiscalYearInput,
	userID uuid.UUID,
) (*domain.FiscalYear, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام سال مالی الزامی است", 400)
	}
	if !in.StartDate.Before(in.EndDate) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ شروع باید قبل از تاریخ پایان باشد", 400)
	}

	created, err := uc.fiscalYears.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "fiscal_year",
		EntityID:   created.ID,
		Action:     "create",
		UserID:     userID,
		After:      map[string]any{"name": created.Name},
	})

	return created, nil
}

// List
func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.FiscalYear, error) {
	return uc.fiscalYears.List(ctx, tenantID)
}

// GetActive — اولین سال مالی open
func (uc *CRUDUseCase) GetActive(ctx context.Context, tenantID uuid.UUID) (*domain.FiscalYear, error) {
	return uc.fiscalYears.GetActive(ctx, tenantID)
}

// Get
func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.FiscalYear, error) {
	return uc.fiscalYears.GetByID(ctx, tenantID, id)
}

// Update — فقط سال مالی open قابل ویرایش است
func (uc *CRUDUseCase) Update(
	ctx context.Context,
	tenantID, id uuid.UUID,
	name string,
	startDate, endDate time.Time,
	description *string,
	userID uuid.UUID,
) (*domain.FiscalYear, error) {
	before, err := uc.fiscalYears.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}

	if before.Status != domain.FYOpen {
		return nil, apperror.New("FISCAL_YEAR_NOT_OPEN",
			"فقط سال‌های مالی باز قابل ویرایش هستند", 400)
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام سال مالی الزامی است", 400)
	}
	if !startDate.Before(endDate) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ شروع باید قبل از تاریخ پایان باشد", 400)
	}

	// اگر سال سند دارد، تغییر تاریخ‌ها فقط اجازه‌ی گسترش می‌دهد (نه کوتاه کردن)
	hasEntries, err := uc.fiscalYears.HasEntries(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if hasEntries {
		if startDate.After(before.StartDate) || endDate.Before(before.EndDate) {
			return nil, apperror.New("FISCAL_YEAR_HAS_ENTRIES",
				"وقتی اسناد ثبت شده‌اند، بازه‌ی سال مالی قابل کاهش نیست", 400)
		}
	}

	updated, err := uc.fiscalYears.Update(ctx, tenantID, id, name, startDate, endDate, description)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "fiscal_year",
		EntityID:   id,
		Action:     "update",
		UserID:     userID,
		Before:     map[string]any{"name": before.Name, "start": before.StartDate, "end": before.EndDate},
		After:      map[string]any{"name": updated.Name, "start": updated.StartDate, "end": updated.EndDate},
	})

	return updated, nil
}

// Delete — فقط وقتی هیچ سندی نداشته باشد
func (uc *CRUDUseCase) Delete(
	ctx context.Context,
	tenantID, id uuid.UUID,
	userID uuid.UUID,
) error {
	before, err := uc.fiscalYears.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}

	if before.Status == domain.FYClosed || before.Status == domain.FYArchived {
		return apperror.New("FISCAL_YEAR_CLOSED",
			"سال مالی بسته یا آرشیوشده قابل حذف نیست", 400)
	}

	hasEntries, err := uc.fiscalYears.HasEntries(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if hasEntries {
		return apperror.New("FISCAL_YEAR_HAS_ENTRIES",
			"این سال مالی دارای اسناد حسابداری است — قابل حذف نیست", 400)
	}

	if err := uc.fiscalYears.Delete(ctx, tenantID, id); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "fiscal_year",
		EntityID:   id,
		Action:     "delete",
		UserID:     userID,
		Before:     map[string]any{"name": before.Name},
	})

	return nil
}

// Close — بستن سال مالی (status → closed)
// در فاز فعلی منطق پیچیده‌ی closing entries را پیاده نمی‌کنیم،
// فقط status را تغییر می‌دهیم. در فازهای بعد می‌توانیم سود/زیان را
// به حساب انباشته منتقل کنیم
func (uc *CRUDUseCase) Close(
	ctx context.Context,
	tenantID, id uuid.UUID,
	userID uuid.UUID,
) error {
	before, err := uc.fiscalYears.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if before.Status != domain.FYOpen {
		return apperror.New("FISCAL_YEAR_NOT_OPEN",
			"فقط سال‌های مالی باز قابل بستن هستند", 400)
	}

	if err := uc.fiscalYears.UpdateStatus(ctx, tenantID, id, domain.FYClosed, userID); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "fiscal_year",
		EntityID:   id,
		Action:     "close",
		UserID:     userID,
		Before:     map[string]any{"status": "open"},
		After:      map[string]any{"status": "closed"},
	})

	return nil
}

// Reopen — بازکردن یک سال بسته (فقط در صورت اجازه‌ی owner)
func (uc *CRUDUseCase) Reopen(
	ctx context.Context,
	tenantID, id uuid.UUID,
	userID uuid.UUID,
) error {
	before, err := uc.fiscalYears.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if before.Status != domain.FYClosed {
		return apperror.New("FISCAL_YEAR_NOT_CLOSED",
			"فقط سال‌های مالی بسته قابل بازگشایی هستند", 400)
	}

	if err := uc.fiscalYears.UpdateStatus(ctx, tenantID, id, domain.FYOpen, userID); err != nil {
		return err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "fiscal_year",
		EntityID:   id,
		Action:     "reopen",
		UserID:     userID,
	})

	return nil
}

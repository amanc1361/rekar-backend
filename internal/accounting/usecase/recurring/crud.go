package recurring

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// CRUDUseCase
type CRUDUseCase struct {
	recurring domain.RecurringRepository
	templates domain.TemplateRepository
	audit     domain.AuditLogRepository
}

func NewCRUDUseCase(
	recurring domain.RecurringRepository,
	templates domain.TemplateRepository,
	audit domain.AuditLogRepository,
) *CRUDUseCase {
	return &CRUDUseCase{recurring: recurring, templates: templates, audit: audit}
}

// Create
func (uc *CRUDUseCase) Create(
	ctx context.Context,
	in *domain.CreateRecurringInput,
	userID uuid.UUID,
) (*domain.RecurringEntry, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام الزامی است", 400)
	}

	// validate template exists
	if _, err := uc.templates.GetByID(ctx, in.TenantID, in.TemplateID); err != nil {
		return nil, apperror.New("TEMPLATE_NOT_FOUND", "قالب یافت نشد", 400)
	}

	// validate frequency-specific fields
	switch in.Frequency {
	case domain.FreqMonthly:
		if in.DayOfMonth == nil || *in.DayOfMonth < 1 || *in.DayOfMonth > 31 {
			return nil, apperror.New("INVALID_DAY_OF_MONTH",
				"روز ماه باید بین ۱ تا ۳۱ باشد (برای دوره‌ی ماهانه)", 400)
		}
	case domain.FreqWeekly:
		if in.DayOfWeek == nil || *in.DayOfWeek < 0 || *in.DayOfWeek > 6 {
			return nil, apperror.New("INVALID_DAY_OF_WEEK",
				"روز هفته باید بین ۰ تا ۶ باشد (برای دوره‌ی هفتگی)", 400)
		}
	}

	created, err := uc.recurring.Create(ctx, in, userID)
	if err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "recurring_entry",
		EntityID:   created.ID,
		Action:     "create",
		UserID:     userID,
		After:      map[string]any{"name": created.Name},
	})

	return created, nil
}

// List
func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*domain.RecurringEntry, error) {
	return uc.recurring.List(ctx, tenantID, activeOnly)
}

// Delete
func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	if err := uc.recurring.Delete(ctx, tenantID, id); err != nil {
		return err
	}
	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "recurring_entry",
		EntityID:   id,
		Action:     "delete",
		UserID:     userID,
	})
	return nil
}

// silence import
var _ = time.Now

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// Get یک سند دوره‌ای
func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.RecurringEntry, error) {
	return uc.recurring.GetByID(ctx, tenantID, id)
}

// Update ویرایش سند دوره‌ای
func (uc *CRUDUseCase) Update(
	ctx context.Context,
	tenantID, id uuid.UUID,
	in *domain.CreateRecurringInput,
	userID uuid.UUID,
) (*domain.RecurringEntry, error) {
	in.TenantID = tenantID
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, apperror.New("INVALID_INPUT", "نام الزامی است", 400)
	}

	// validate template exists
	if _, err := uc.templates.GetByID(ctx, tenantID, in.TemplateID); err != nil {
		return nil, apperror.New("TEMPLATE_NOT_FOUND", "قالب یافت نشد", 400)
	}

	// validate frequency-specific fields
	switch in.Frequency {
	case domain.FreqMonthly:
		if in.DayOfMonth == nil || *in.DayOfMonth < 1 || *in.DayOfMonth > 31 {
			return nil, apperror.New("INVALID_DAY_OF_MONTH",
				"روز ماه باید بین ۱ تا ۳۱ باشد (برای دوره‌ی ماهانه)", 400)
		}
	case domain.FreqWeekly:
		if in.DayOfWeek == nil || *in.DayOfWeek < 0 || *in.DayOfWeek > 6 {
			return nil, apperror.New("INVALID_DAY_OF_WEEK",
				"روز هفته باید بین ۰ تا ۶ باشد (برای دوره‌ی هفتگی)", 400)
		}
	}

	updated, err := uc.recurring.Update(ctx, tenantID, id, in)
	if err != nil {
		return nil, err
	}

	// اگر هنوز اجرا نشده، اجرای بعدی را با تاریخ شروع جدید هم‌راستا می‌کنیم
	if updated.LastRunDate == nil {
		start := in.StartDate
		if err := uc.recurring.UpdateRunStatus(ctx, tenantID, id, nil, &start); err == nil {
			updated.NextRunDate = &start
		}
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   tenantID,
		EntityType: "recurring_entry",
		EntityID:   id,
		Action:     "update",
		UserID:     userID,
	})

	return updated, nil
}

package usecase

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/payroll/usecase/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type PeriodUseCase struct {
	repo    domain.PeriodRepository
	slips   domain.SlipRepository
	posting *posting.PostingEngine // optional — اگر nil، بدون صدور سند
}

func NewPeriodUseCase(
	repo domain.PeriodRepository,
	slips domain.SlipRepository,
	postingEngine *posting.PostingEngine,
) *PeriodUseCase {
	return &PeriodUseCase{repo: repo, slips: slips, posting: postingEngine}
}

func (uc *PeriodUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreatePeriodInput) (*domain.PayrollPeriod, error) {
	if in.YearJalali < 1300 || in.YearJalali > 1500 {
		return nil, apperror.New("INVALID_YEAR", "سال نامعتبر است", 400)
	}
	if in.MonthJalali < 1 || in.MonthJalali > 12 {
		return nil, apperror.New("INVALID_MONTH", "ماه نامعتبر است", 400)
	}
	if in.StartDate.IsZero() || in.EndDate.IsZero() {
		return nil, apperror.New("INVALID_DATES", "تاریخ شروع و پایان دوره الزامی است", 400)
	}
	if in.EndDate.Before(in.StartDate) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ پایان نمی‌تواند قبل از تاریخ شروع باشد", 400)
	}

	// چک یکتایی year+month
	existing, err := uc.repo.GetByYearMonth(ctx, tenantID, in.YearJalali, in.MonthJalali)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("PERIOD_EXISTS",
			"دوره حقوقی برای این ماه قبلاً ایجاد شده است", 409)
	}

	p := &domain.PayrollPeriod{
		TenantID:    tenantID,
		YearJalali:  in.YearJalali,
		MonthJalali: in.MonthJalali,
		StartDate:   in.StartDate,
		EndDate:     in.EndDate,
		Status:      domain.PeriodOpen,
		Notes:       in.Notes,
	}
	if err := uc.repo.Create(ctx, p); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, p.ID)
}

func (uc *PeriodUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in domain.UpdatePeriodInput) (*domain.PayrollPeriod, error) {
	p, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if p.Status == domain.PeriodFinalized {
		return nil, apperror.New("PERIOD_FINALIZED",
			"دوره قطعی‌شده قابل ویرایش نیست", 409)
	}
	if in.EndDate.Before(in.StartDate) {
		return nil, apperror.New("INVALID_DATES",
			"تاریخ پایان نمی‌تواند قبل از تاریخ شروع باشد", 400)
	}
	p.StartDate = in.StartDate
	p.EndDate = in.EndDate
	p.Notes = in.Notes
	if err := uc.repo.Update(ctx, p); err != nil {
		return nil, err
	}
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *PeriodUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.repo.Delete(ctx, tenantID, id)
}

func (uc *PeriodUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.PayrollPeriod, error) {
	return uc.repo.GetByID(ctx, tenantID, id)
}

func (uc *PeriodUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.PeriodListFilter) ([]*domain.PayrollPeriod, int64, error) {
	return uc.repo.List(ctx, tenantID, filter)
}

// Finalize — قطعی‌سازی دوره + صدور سند حسابداری aggregated
func (uc *PeriodUseCase) Finalize(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	p, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if p.Status == domain.PeriodFinalized {
		return apperror.New("ALREADY_FINALIZED", "این دوره قبلاً قطعی شده است", 400)
	}
	if p.SlipCount == 0 {
		return apperror.New("NO_SLIPS",
			"دوره فاقد فیش حقوقی است — ابتدا محاسبه را انجام دهید", 400)
	}

	// تمام فیش‌های draft → finalized
	slips, err := uc.slips.ListByPeriod(ctx, tenantID, id)
	if err != nil {
		return err
	}
	for _, s := range slips {
		if s.Status == domain.SlipDraft {
			if err := uc.slips.UpdateStatus(ctx, tenantID, s.ID, domain.SlipFinalized); err != nil {
				return err
			}
		}
	}

	// صدور سند Aggregated (اگر PostingEngine موجود است)
	if uc.posting != nil {
		// لیست تازه با وضعیت‌های جدید
		freshSlips, err := uc.slips.ListByPeriod(ctx, tenantID, id)
		if err != nil {
			return err
		}
		jeID, err := uc.posting.PostPeriod(ctx, p, freshSlips, userID)
		if err != nil {
			return err
		}
		if jeID != nil {
			if err := uc.repo.SetJournalEntry(ctx, tenantID, id, jeID); err != nil {
				return err
			}
		}
	}

	return uc.repo.UpdateStatus(ctx, tenantID, id, domain.PeriodFinalized)
}

// Reopen — برگرداندن دوره از finalized به calculated + معکوس‌سازی سند
func (uc *PeriodUseCase) Reopen(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	p, err := uc.repo.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if p.Status != domain.PeriodFinalized {
		return apperror.New("NOT_FINALIZED", "این دوره قطعی نیست", 400)
	}

	// معکوس‌سازی سند مرتبط (اگر PostingEngine موجود است و سندی صادر شده)
	if uc.posting != nil && p.JournalEntryID != nil {
		if _, err := uc.posting.ReversePeriod(ctx, p, userID); err != nil {
			return err
		}
		// پاک کردن لینک سند از دوره (سند معکوس بماند برای حسابداری)
		if err := uc.repo.SetJournalEntry(ctx, tenantID, id, nil); err != nil {
			return err
		}
	}

	return uc.repo.UpdateStatus(ctx, tenantID, id, domain.PeriodCalculated)
}

// QuickCreateForMonth — کمک‌تابع برای ایجاد سریع دوره با start_date اول ماه
func (uc *PeriodUseCase) QuickCreateForMonth(ctx context.Context, tenantID uuid.UUID, year, month int, notes string) (*domain.PayrollPeriod, error) {
	// تخمین ساده تاریخ‌ها — کاربر می‌تواند بعداً ویرایش کند
	// (در نسخه واقعی، با تبدیل جلالی→میلادی محاسبه می‌شود)
	now := time.Now()
	return uc.Create(ctx, tenantID, domain.CreatePeriodInput{
		YearJalali:  year,
		MonthJalali: month,
		StartDate:   now, // placeholder
		EndDate:     now, // placeholder
		Notes:       notes,
	})
}

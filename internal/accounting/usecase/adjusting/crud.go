// Package adjusting — تعدیلات پایان دوره
//
// این ماژول مدیریت تعدیلات پایان دوره (پیش‌پرداخت، پیش‌دریافت، معوقات، ذخایر)
// را برعهده دارد. هر تعدیل می‌تواند:
//   - یک‌بار اجرا شود (مثلاً یک هزینه معوق ثابت)
//   - تقسیمی باشد (مثلاً پیش‌پرداخت ۱۲ماهه که هر ماه ۱/۱۲ آن شناسایی شود)
//
// چرخه حیات:
//   pending → executed → reversed
//
// در صورت auto_reverse=true، در ابتدای دوره بعد سند معکوس به‌صورت خودکار
// قابل ایجاد است.

package adjusting

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type CRUDUseCase struct {
	adjRepo     domain.AdjustingEntryRepository
	accounts    domain.AccountRepository
	fiscalYears domain.FiscalYearRepository
}

func NewCRUDUseCase(
	adj domain.AdjustingEntryRepository,
	accounts domain.AccountRepository,
	fy domain.FiscalYearRepository,
) *CRUDUseCase {
	return &CRUDUseCase{adjRepo: adj, accounts: accounts, fiscalYears: fy}
}

// ── Create ───────────────────────────────────────────────────────

func (uc *CRUDUseCase) Create(
	ctx context.Context, in *domain.CreateAdjustingEntryInput,
) (*domain.AdjustingEntry, error) {
	// 1) Validation
	if strings.TrimSpace(in.Title) == "" {
		return nil, apperror.New("TITLE_REQUIRED", "عنوان تعدیل الزامی است", 400)
	}
	if !in.TotalAmount.IsPositive() {
		return nil, apperror.New("AMOUNT_INVALID", "مبلغ باید بزرگ‌تر از صفر باشد", 400)
	}
	if in.DebitAccountID == in.CreditAccountID {
		return nil, apperror.New("SAME_ACCOUNT", "حساب بدهکار و بستانکار یکسان نمی‌توانند باشند", 400)
	}

	// 2) چک FY باز
	fy, err := uc.fiscalYears.GetByID(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}
	if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
		return nil, apperror.New("FY_CLOSED",
			"ساخت تعدیل در سال مالی بسته/بایگانی مجاز نیست", 400)
	}

	// 3) چک تاریخ adjustment_date در بازه سال مالی
	if in.AdjustmentDate.Before(fy.StartDate) || in.AdjustmentDate.After(fy.EndDate) {
		return nil, apperror.New("DATE_OUT_OF_RANGE",
			"تاریخ تعدیل باید در بازه سال مالی باشد", 400)
	}

	// 4) چک حساب‌ها
	debitAcc, err := uc.accounts.GetByID(ctx, in.TenantID, in.DebitAccountID)
	if err != nil {
		return nil, apperror.New("DEBIT_ACC_NOT_FOUND", "حساب بدهکار یافت نشد", 400)
	}
	if !debitAcc.IsPostable {
		return nil, apperror.New("ACC_NOT_POSTABLE", "حساب بدهکار قابل ثبت نیست", 400)
	}
	creditAcc, err := uc.accounts.GetByID(ctx, in.TenantID, in.CreditAccountID)
	if err != nil {
		return nil, apperror.New("CREDIT_ACC_NOT_FOUND", "حساب بستانکار یافت نشد", 400)
	}
	if !creditAcc.IsPostable {
		return nil, apperror.New("ACC_NOT_POSTABLE", "حساب بستانکار قابل ثبت نیست", 400)
	}

	// 5) Create entry
	entry, err := uc.adjRepo.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	// 6) اگر تقسیمی (NumPeriods > 1)، schedule بساز
	if in.NumPeriods > 1 {
		periodAmount := in.TotalAmount.Div(decimal.NewFromInt(int64(in.NumPeriods)))
		schedules := make([]*domain.AdjustmentSchedule, 0, in.NumPeriods)
		// از adjustment_date به‌صورت ماهانه پیش می‌رود
		curDate := in.AdjustmentDate
		for i := 1; i <= in.NumPeriods; i++ {
			schedules = append(schedules, &domain.AdjustmentSchedule{
				TenantID:         in.TenantID,
				AdjustingEntryID: entry.ID,
				PeriodNo:         i,
				PeriodDate:       curDate,
				Amount:           periodAmount,
			})
			curDate = curDate.AddDate(0, 1, 0)
		}
		if err := uc.adjRepo.CreateSchedules(ctx, schedules); err != nil {
			// rollback entry
			_ = uc.adjRepo.Delete(ctx, in.TenantID, entry.ID)
			return nil, err
		}
	}

	return entry, nil
}

// ── Update / Delete / Get / List / Cancel ────────────────────────

func (uc *CRUDUseCase) Update(
	ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAdjustingEntryInput,
) (*domain.AdjustingEntry, error) {
	if strings.TrimSpace(in.Title) == "" {
		return nil, apperror.New("TITLE_REQUIRED", "عنوان الزامی است", 400)
	}
	if !in.TotalAmount.IsPositive() {
		return nil, apperror.New("AMOUNT_INVALID", "مبلغ باید بزرگ‌تر از صفر باشد", 400)
	}
	if in.DebitAccountID == in.CreditAccountID {
		return nil, apperror.New("SAME_ACCOUNT", "حساب بدهکار و بستانکار یکسان نمی‌توانند باشند", 400)
	}
	return uc.adjRepo.Update(ctx, tenantID, id, in)
}

func (uc *CRUDUseCase) Delete(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	return uc.adjRepo.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.AdjustingEntry, error) {
	return uc.adjRepo.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(
	ctx context.Context, tenantID, fyID uuid.UUID, status *domain.AdjustmentStatus,
) ([]*domain.AdjustingEntry, error) {
	return uc.adjRepo.ListByFy(ctx, tenantID, fyID, status)
}

func (uc *CRUDUseCase) Cancel(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	return uc.adjRepo.SetCancelled(ctx, tenantID, id)
}

func (uc *CRUDUseCase) ListSchedules(
	ctx context.Context, tenantID, adjID uuid.UUID,
) ([]*domain.AdjustmentSchedule, error) {
	return uc.adjRepo.ListSchedules(ctx, tenantID, adjID)
}

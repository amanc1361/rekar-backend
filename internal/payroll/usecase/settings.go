package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type SettingsUseCase struct {
	repo domain.PayrollSettingsRepository
}

func NewSettingsUseCase(repo domain.PayrollSettingsRepository) *SettingsUseCase {
	return &SettingsUseCase{repo: repo}
}

// GetOrInit — اگر تنظیمات سال موجود نباشد، defaults را برگردان (بدون ذخیره)
func (uc *SettingsUseCase) GetOrInit(ctx context.Context, tenantID uuid.UUID, year int) (*domain.PayrollSettings, error) {
	s, err := uc.repo.GetByYear(ctx, tenantID, year)
	if err != nil {
		return nil, err
	}
	if s != nil {
		return s, nil
	}
	// پیش‌فرض ۱۴۰۴ — اگر سال متفاوت بود، فقط year را تغییر می‌دهیم
	def := domain.DefaultSettings1404()
	def.YearJalali = year
	def.TenantID = tenantID
	return def, nil
}

// Save — درج/به‌روزرسانی تنظیمات سال
func (uc *SettingsUseCase) Save(ctx context.Context, tenantID uuid.UUID, year int, in domain.UpdatePayrollSettingsInput) (*domain.PayrollSettings, error) {
	if year < 1300 || year > 1500 {
		return nil, apperror.New("INVALID_YEAR", "سال نامعتبر است", 400)
	}
	if in.InsuranceEmployeeRate.IsNegative() || in.InsuranceEmployeeRate.GreaterThan(decimal.NewFromInt(100)) {
		return nil, apperror.New("INVALID_RATE", "نرخ بیمه کارمند باید بین ۰ تا ۱۰۰ باشد", 400)
	}
	if in.InsuranceEmployerRate.IsNegative() || in.InsuranceEmployerRate.GreaterThan(decimal.NewFromInt(100)) {
		return nil, apperror.New("INVALID_RATE", "نرخ بیمه کارفرما باید بین ۰ تا ۱۰۰ باشد", 400)
	}
	if in.UnemploymentRate.IsNegative() || in.UnemploymentRate.GreaterThan(decimal.NewFromInt(100)) {
		return nil, apperror.New("INVALID_RATE", "نرخ بیمه بیکاری باید بین ۰ تا ۱۰۰ باشد", 400)
	}
	if in.OvertimeRateMultiplier.IsNegative() {
		return nil, apperror.New("INVALID_OVERTIME", "ضریب اضافه‌کاری نمی‌تواند منفی باشد", 400)
	}

	// چک پلکان مالیات: درصدها بین ۰ تا ۱۰۰
	for i, b := range in.TaxBrackets {
		if b.Rate.IsNegative() || b.Rate.GreaterThan(decimal.NewFromInt(100)) {
			return nil, apperror.New("INVALID_TAX_RATE",
				"نرخ مالیات در پله نامعتبر است", 400)
		}
		_ = i
	}

	// لود از قبلی اگر موجود است (برای حفظ ID)
	existing, err := uc.repo.GetByYear(ctx, tenantID, year)
	if err != nil {
		return nil, err
	}
	s := &domain.PayrollSettings{
		TenantID:                   tenantID,
		YearJalali:                 year,
		MinimumWageMonthly:         in.MinimumWageMonthly,
		MinimumHousing:             in.MinimumHousing,
		MinimumFood:                in.MinimumFood,
		ChildAllowanceDefault:      in.ChildAllowanceDefault,
		InsuranceEmployeeRate:      in.InsuranceEmployeeRate,
		InsuranceEmployerRate:      in.InsuranceEmployerRate,
		UnemploymentRate:           in.UnemploymentRate,
		TaxExemptionMonthly:        in.TaxExemptionMonthly,
		TaxBrackets:                in.TaxBrackets,
		OvertimeRateMultiplier:     in.OvertimeRateMultiplier,
		SalaryExpenseAccountID:     in.SalaryExpenseAccountID,
		EmployerInsuranceAccountID: in.EmployerInsuranceAccountID,
		SalaryPayableAccountID:     in.SalaryPayableAccountID,
		InsurancePayableAccountID:  in.InsurancePayableAccountID,
		TaxPayableAccountID:        in.TaxPayableAccountID,
		LoanReceivableAccountID:    in.LoanReceivableAccountID,
	}
	if existing != nil {
		s.ID = existing.ID
	}
	if s.TaxBrackets == nil {
		s.TaxBrackets = []domain.TaxBracket{}
	}
	if err := uc.repo.Upsert(ctx, s); err != nil {
		return nil, err
	}
	return uc.repo.GetByYear(ctx, tenantID, year)
}

func (uc *SettingsUseCase) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.PayrollSettings, error) {
	return uc.repo.List(ctx, tenantID)
}

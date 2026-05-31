package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/fixedassets/usecase/depreciation"
	"github.com/saas-accounting/backend/internal/fixedassets/usecase/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type DepPeriodUseCase struct {
	periods domain.DepPeriodRepository
	lines   domain.DepLineRepository
	assets  domain.AssetRepository
	posting *posting.PostingEngine // optional
}

func NewDepPeriodUseCase(
	periods domain.DepPeriodRepository,
	lines domain.DepLineRepository,
	assets domain.AssetRepository,
	postingEngine *posting.PostingEngine,
) *DepPeriodUseCase {
	return &DepPeriodUseCase{
		periods: periods, lines: lines, assets: assets,
		posting: postingEngine,
	}
}

func (uc *DepPeriodUseCase) Create(ctx context.Context, tenantID uuid.UUID, in domain.CreateDepPeriodInput) (*domain.DepreciationPeriod, error) {
	if in.YearJalali < 1300 || in.YearJalali > 1500 {
		return nil, apperror.New("INVALID_YEAR", "سال نامعتبر است", 400)
	}
	if in.MonthJalali < 1 || in.MonthJalali > 12 {
		return nil, apperror.New("INVALID_MONTH", "ماه نامعتبر است", 400)
	}
	if in.EndDate.IsZero() {
		return nil, apperror.New("INVALID_END_DATE", "تاریخ پایان دوره الزامی است", 400)
	}

	existing, err := uc.periods.GetByYearMonth(ctx, tenantID, in.YearJalali, in.MonthJalali)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, apperror.New("DEP_PERIOD_EXISTS",
			"دوره استهلاک برای این ماه قبلاً ایجاد شده است", 409)
	}

	p := &domain.DepreciationPeriod{
		TenantID:    tenantID,
		YearJalali:  in.YearJalali,
		MonthJalali: in.MonthJalali,
		EndDate:     in.EndDate,
		Status:      domain.DepPeriodOpen,
		Notes:       in.Notes,
	}
	if err := uc.periods.Create(ctx, p); err != nil {
		return nil, err
	}
	return uc.periods.GetByID(ctx, tenantID, p.ID)
}

func (uc *DepPeriodUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.periods.Delete(ctx, tenantID, id)
}

func (uc *DepPeriodUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.DepreciationPeriod, error) {
	return uc.periods.GetByID(ctx, tenantID, id)
}

func (uc *DepPeriodUseCase) List(ctx context.Context, tenantID uuid.UUID, filter domain.DepPeriodListFilter) ([]*domain.DepreciationPeriod, int64, error) {
	return uc.periods.List(ctx, tenantID, filter)
}

// ── Batch Calculate ──────────────────────────────────────────────

type BatchCalcResult struct {
	PeriodID         uuid.UUID `json:"period_id"`
	Calculated       int       `json:"calculated"`        // تعداد دارایی استهلاک‌شده
	Skipped          int       `json:"skipped"`           // تعداد رد شده (مثلاً قبل از بهره‌برداری)
	TotalDep         decimal.Decimal `json:"total_dep"`   // مجموع استهلاک ماه
	Errors           []string  `json:"errors"`
}

// BatchCalculate — محاسبه ماهانه برای همه دارایی‌های واجد شرایط
//
// رفتار:
//   • تمام lines قبلی این دوره پاک می‌شوند (اگر calculated بود)
//   • همه assetها از ListActiveForDepreciation گرفته می‌شوند
//   • برای هر یک، depreciation محاسبه و در fa_depreciation_lines ذخیره می‌شود
//   • accumulated_depreciation و last_depreciated_date روی هر asset به‌روز می‌شود
//   • وضعیت دوره به calculated می‌رود
func (uc *DepPeriodUseCase) BatchCalculate(ctx context.Context, tenantID, periodID uuid.UUID) (*BatchCalcResult, error) {
	period, err := uc.periods.GetByID(ctx, tenantID, periodID)
	if err != nil {
		return nil, err
	}
	if period.Status == domain.DepPeriodFinalized {
		return nil, apperror.New("DEP_PERIOD_FINALIZED",
			"دوره قطعی شده — محاسبه مجدد ممکن نیست", 409)
	}

	// ابتدا linesهای قبلی این دوره را پاک کن
	// و accumulated_depreciation روی هر دارایی را عقب برگردان
	if period.Status == domain.DepPeriodCalculated {
		previousLines, err := uc.lines.ListByPeriod(ctx, tenantID, periodID)
		if err != nil {
			return nil, err
		}
		// rollback accumulated_depreciation روی هر دارایی
		for _, l := range previousLines {
			if l.DepreciationAmount.IsPositive() {
				negated := l.DepreciationAmount.Neg().String()
				_ = uc.assets.UpdateAccumulatedDep(ctx, tenantID, l.AssetID, negated, period.EndDate.Format("2006-01-02"))
			}
		}
		if err := uc.lines.DeleteByPeriod(ctx, tenantID, periodID); err != nil {
			return nil, err
		}
	}

	// لیست دارایی‌های فعال
	assets, err := uc.assets.ListActiveForDepreciation(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	result := &BatchCalcResult{
		PeriodID: periodID,
		TotalDep: decimal.Zero,
		Errors:   []string{},
	}

	endDateStr := period.EndDate.Format("2006-01-02")

	for _, a := range assets {
		// محاسبه (با units=0 برای روش‌های غیر-units)
		// برای روش units می‌توان بعداً ورودی دستی اضافه کرد
		res := depreciation.Calculate(depreciation.Input{
			Asset:           a,
			PeriodEndDate:   period.EndDate,
			UnitsThisPeriod: decimal.Zero,
		})

		if res.Skipped {
			result.Skipped++
			continue
		}

		if res.DepreciationAmount.IsZero() {
			result.Skipped++
			continue
		}

		// ثبت سطر
		line := &domain.DepreciationLine{
			TenantID:           tenantID,
			PeriodID:           periodID,
			AssetID:            a.ID,
			CategoryID:         a.CategoryID,
			OpeningBookValue:   res.OpeningBookValue,
			DepreciationAmount: res.DepreciationAmount,
			ClosingBookValue:   res.ClosingBookValue,
			MethodUsed:         res.MethodUsed,
		}
		if err := uc.lines.Create(ctx, line); err != nil {
			result.Errors = append(result.Errors, a.AssetNo+": "+err.Error())
			continue
		}

		// به‌روزرسانی accumulated و last_dep
		if err := uc.assets.UpdateAccumulatedDep(ctx, tenantID, a.ID,
			res.DepreciationAmount.String(), endDateStr); err != nil {
			result.Errors = append(result.Errors, a.AssetNo+": "+err.Error())
			continue
		}

		result.Calculated++
		result.TotalDep = result.TotalDep.Add(res.DepreciationAmount)
	}

	// تغییر وضعیت دوره
	if result.Calculated > 0 {
		_ = uc.periods.UpdateStatus(ctx, tenantID, periodID, domain.DepPeriodCalculated)
	}

	return result, nil
}

// Finalize — قطعی‌سازی دوره + صدور سند
func (uc *DepPeriodUseCase) Finalize(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	p, err := uc.periods.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if p.Status == domain.DepPeriodFinalized {
		return apperror.New("ALREADY_FINALIZED", "این دوره قبلاً قطعی شده است", 400)
	}
	if p.LineCount == 0 {
		return apperror.New("NO_LINES",
			"دوره فاقد سطر استهلاک است — ابتدا محاسبه را انجام دهید", 400)
	}

	// صدور سند (در صورت وجود posting)
	if uc.posting != nil {
		lines, err := uc.lines.ListByPeriod(ctx, tenantID, id)
		if err != nil {
			return err
		}
		jeID, err := uc.posting.PostPeriod(ctx, p, lines, userID)
		if err != nil {
			return err
		}
		if jeID != nil {
			if err := uc.periods.SetJournalEntry(ctx, tenantID, id, jeID); err != nil {
				return err
			}
		}
	}

	return uc.periods.UpdateStatus(ctx, tenantID, id, domain.DepPeriodFinalized)
}

// Reopen — برگرداندن از finalized + معکوس‌سازی سند
func (uc *DepPeriodUseCase) Reopen(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	p, err := uc.periods.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if p.Status != domain.DepPeriodFinalized {
		return apperror.New("NOT_FINALIZED", "این دوره قطعی نیست", 400)
	}

	if uc.posting != nil && p.JournalEntryID != nil {
		if _, err := uc.posting.ReversePeriod(ctx, p, userID); err != nil {
			return err
		}
		if err := uc.periods.SetJournalEntry(ctx, tenantID, id, nil); err != nil {
			return err
		}
	}

	return uc.periods.UpdateStatus(ctx, tenantID, id, domain.DepPeriodCalculated)
}

// ── Lines ────────────────────────────────────────────────────────

func (uc *DepPeriodUseCase) GetLines(ctx context.Context, tenantID, periodID uuid.UUID) ([]*domain.DepreciationLine, error) {
	return uc.lines.ListByPeriod(ctx, tenantID, periodID)
}

func (uc *DepPeriodUseCase) GetAssetHistory(ctx context.Context, tenantID, assetID uuid.UUID) ([]*domain.DepreciationLine, error) {
	return uc.lines.ListByAsset(ctx, tenantID, assetID)
}

// ── Schedule (forecast) ──────────────────────────────────────────

type AssetSchedule struct {
	AssetID  uuid.UUID                          `json:"asset_id"`
	AssetNo  string                             `json:"asset_no"`
	Forecast []depreciation.MonthlyForecast     `json:"forecast"`
}

// AnnualSchedule — تخمین استهلاک ۱۲ ماه آینده برای همه دارایی‌های فعال
func (uc *DepPeriodUseCase) AnnualSchedule(ctx context.Context, tenantID uuid.UUID, months int) ([]*AssetSchedule, error) {
	if months <= 0 {
		months = 12
	}
	assets, err := uc.assets.ListActiveForDepreciation(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*AssetSchedule, 0, len(assets))
	for _, a := range assets {
		out = append(out, &AssetSchedule{
			AssetID:  a.ID,
			AssetNo:  a.AssetNo,
			Forecast: depreciation.EstimateAnnualForecast(a, months),
		})
	}
	return out, nil
}

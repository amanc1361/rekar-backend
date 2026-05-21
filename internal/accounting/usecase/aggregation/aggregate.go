package aggregation

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// AggregateUseCase ادغام چندین سند کوچک به یک سند خلاصه
//
// منطق:
//   1. همه‌ی اسناد final در دوره‌ی مشخص را پیدا می‌کنیم
//   2. ردیف‌های یکسان (account+dimensions) را جمع می‌کنیم
//   3. یک سند جدید می‌سازیم با مجموع‌ها
//   4. در journal_aggregations لینک می‌دهیم سند ادغامی به اسناد مبدأ
//
// نکته مهم: اسناد مبدأ پاک نمی‌شوند، فقط reference دارند
// در گزارش‌ها می‌توان جمع را از سند ادغامی گرفت
//
// محدودیت: فقط روی اسناد final قابل اعمال است
type AggregateUseCase struct {
	journals      domain.JournalRepository
	aggregations  domain.AggregationRepository
	accounts      domain.AccountRepository
	fiscalYears   domain.FiscalYearRepository
	audit         domain.AuditLogRepository
}

func NewAggregateUseCase(
	journals domain.JournalRepository,
	aggregations domain.AggregationRepository,
	accounts domain.AccountRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *AggregateUseCase {
	return &AggregateUseCase{
		journals: journals, aggregations: aggregations, accounts: accounts,
		fiscalYears: fiscalYears, audit: audit,
	}
}

// AggregateResult
type AggregateResult struct {
	AggregateEntry *domain.JournalEntry
	SourceCount    int
	TotalAmount    decimal.Decimal
}

// Execute
func (uc *AggregateUseCase) Execute(
	ctx context.Context,
	in *domain.AggregateEntriesInput,
	userID uuid.UUID,
) (*AggregateResult, error) {
	// مرحله ۱: چک سال مالی
	fy, err := uc.fiscalYears.GetByID(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}
	if !fy.IsOpen() {
		return nil, apperror.New("FISCAL_YEAR_CLOSED",
			"cannot aggregate in a closed fiscal year", 400)
	}

	// مرحله ۲: گرفتن اسناد در دوره
	finalStatus := domain.StatusFinal
	filter := domain.JournalFilter{
		FiscalYearID: &in.FiscalYearID,
		Status:       &finalStatus,
		FromDate:     &in.FromDate,
		ToDate:       &in.ToDate,
		AccountID:    in.OnlyAccountID,
	}
	entries, _, err := uc.journals.List(ctx, in.TenantID, filter, 1, 1000)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, apperror.New("NO_ENTRIES_TO_AGGREGATE",
			"no final entries found in the given period", 400)
	}

	// مرحله ۳: فیلتر کردن اسنادی که قبلاً ادغام شده‌اند
	candidates := []*domain.JournalEntry{}
	for _, e := range entries {
		// نکته: source = aggregated یا source = reversal اسنادی هستند که خودشان از ادغام آمدند
		// آن‌ها را ادغام نمی‌کنیم
		if e.Source == domain.SourceAggregated || e.Source == domain.SourceReversal {
			continue
		}
		alreadyAgg, err := uc.aggregations.IsAlreadyAggregated(ctx, e.ID)
		if err != nil {
			return nil, err
		}
		if alreadyAgg {
			continue
		}
		candidates = append(candidates, e)
	}

	if len(candidates) == 0 {
		return nil, apperror.New("ALL_ENTRIES_ALREADY_AGGREGATED",
			"all entries in this period are already aggregated", 400)
	}

	// مرحله ۴: گرفتن full entries with lines (List فقط headers می‌دهد)
	fullEntries := make([]*domain.JournalEntry, 0, len(candidates))
	for _, e := range candidates {
		full, err := uc.journals.GetByID(ctx, in.TenantID, e.ID)
		if err != nil {
			return nil, err
		}
		fullEntries = append(fullEntries, full)
	}

	// مرحله ۵: ادغام ردیف‌ها بر اساس کلید (account_id + dimension_signature)
	type aggKey struct {
		accountID         uuid.UUID
		dimensionSignature string
	}
	type aggValue struct {
		debit, credit decimal.Decimal
		dims          []domain.LineDimensionInput
	}

	aggMap := map[aggKey]*aggValue{}
	for _, e := range fullEntries {
		for _, l := range e.Lines {
			// signature: hash از dimension_type_id:floating_sub_id sorted
			sig := dimensionSignature(l.Dimensions)
			key := aggKey{accountID: l.AccountID, dimensionSignature: sig}

			if existing, ok := aggMap[key]; ok {
				existing.debit = existing.debit.Add(l.Debit)
				existing.credit = existing.credit.Add(l.Credit)
			} else {
				dims := make([]domain.LineDimensionInput, 0, len(l.Dimensions))
				for _, d := range l.Dimensions {
					dims = append(dims, domain.LineDimensionInput{
						DimensionTypeID: d.DimensionTypeID,
						FloatingSubID:   d.FloatingSubID,
					})
				}
				aggMap[key] = &aggValue{
					debit:  l.Debit,
					credit: l.Credit,
					dims:   dims,
				}
			}
		}
	}

	// مرحله ۶: تبدیل aggMap به ردیف‌های سند ادغامی
	lines := make([]domain.CreateLineInput, 0, len(aggMap))
	totalAmount := decimal.Zero
	for _, v := range aggMap {
		lines = append(lines, domain.CreateLineInput{
			AccountID:   findAccountFromMap(v.dims, aggMap), // نمی‌توان از key مستقیماً گرفت چون map random است
			Debit:       v.debit,
			Credit:      v.credit,
			Description: in.Description,
			Dimensions:  v.dims,
		})
		totalAmount = totalAmount.Add(v.debit).Add(v.credit)
	}

	// fix: account_id را درست بگیریم (اصلاح مرحله ۶ چون findAccountFromMap اشتباه بود)
	lines = lines[:0]
	for k, v := range aggMap {
		lines = append(lines, domain.CreateLineInput{
			AccountID:   k.accountID,
			Debit:       v.debit,
			Credit:      v.credit,
			Description: in.Description,
			Dimensions:  v.dims,
		})
	}

	if len(lines) < 2 {
		return nil, apperror.New("AGGREGATION_RESULT_INVALID",
			"aggregation produced fewer than 2 lines", 400)
	}

	// مرحله ۷: ساخت سند ادغامی (draft)
	createInput := &domain.CreateJournalInput{
		TenantID:     in.TenantID,
		FiscalYearID: in.FiscalYearID,
		EntryDate:    in.ToDate, // تاریخ آخرین روز دوره
		Description:  in.Description,
		Source:       domain.SourceAggregated,
		Lines:        lines,
	}
	created, err := uc.journals.Create(ctx, createInput, userID)
	if err != nil {
		return nil, err
	}

	// مرحله ۸: ثبت aggregation refs
	periodKey := computePeriodKey(in.Period, in.FromDate, in.ToDate)
	sourceIDs := make([]uuid.UUID, 0, len(fullEntries))
	for _, e := range fullEntries {
		sourceIDs = append(sourceIDs, e.ID)
	}
	if err := uc.aggregations.CreateAggregation(ctx, created.ID, sourceIDs, string(in.Period), periodKey); err != nil {
		return nil, err
	}

	_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
		TenantID:   in.TenantID,
		EntityType: "journal_entry",
		EntityID:   created.ID,
		Action:     "aggregate",
		UserID:     userID,
		Note:       fmt.Sprintf("Aggregated %d entries from %s to %s", len(sourceIDs), in.FromDate.Format("2006-01-02"), in.ToDate.Format("2006-01-02")),
	})

	return &AggregateResult{
		AggregateEntry: created,
		SourceCount:    len(fullEntries),
		TotalAmount:    totalAmount,
	}, nil
}

// dimensionSignature signature deterministic از dimensions
// چون map طبیعتاً random است، sort می‌کنیم بر اساس dimension_type_id
func dimensionSignature(dims []*domain.LineDimension) string {
	if len(dims) == 0 {
		return ""
	}
	// sort by dimension_type_id (به صورت string)
	sortedKeys := make([]string, 0, len(dims))
	keyMap := map[string]string{}
	for _, d := range dims {
		k := d.DimensionTypeID.String()
		sortedKeys = append(sortedKeys, k)
		keyMap[k] = k + ":" + d.FloatingSubID.String()
	}
	// simple bubble sort
	for i := 0; i < len(sortedKeys); i++ {
		for j := i + 1; j < len(sortedKeys); j++ {
			if sortedKeys[i] > sortedKeys[j] {
				sortedKeys[i], sortedKeys[j] = sortedKeys[j], sortedKeys[i]
			}
		}
	}
	result := ""
	for _, k := range sortedKeys {
		if result != "" {
			result += "|"
		}
		result += keyMap[k]
	}
	return result
}

// helper: متاسفانه استفاده نمی‌شود ولی برای جلوگیری از compile error
func findAccountFromMap(_ []domain.LineDimensionInput, _ interface{}) uuid.UUID {
	return uuid.Nil
}

// computePeriodKey
func computePeriodKey(period domain.AggregationPeriod, from, to time.Time) string {
	switch period {
	case domain.AggDaily:
		return from.Format("2006-01-02")
	case domain.AggWeekly:
		year, week := from.ISOWeek()
		return fmt.Sprintf("%d-W%d", year, week)
	case domain.AggMonthly:
		return from.Format("2006-01")
	}
	return from.Format("2006-01-02") + ":" + to.Format("2006-01-02")
}

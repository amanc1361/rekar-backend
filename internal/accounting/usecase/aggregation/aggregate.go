package aggregation

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// AggregateUseCase ادغام چندین سند کوچک به یک سند خلاصه
//
// منطق:
//  1. همه‌ی اسناد final در دوره‌ی مشخص را پیدا می‌کنیم
//  2. ردیف‌های یکسان (account+dimensions) را جمع می‌کنیم
//  3. یک سند جدید می‌سازیم با مجموع‌ها
//  4. در journal_aggregations لینک می‌دهیم سند ادغامی به اسناد مبدأ
//
// نکته مهم: اسناد مبدأ پاک نمی‌شوند، فقط reference دارند
// در گزارش‌ها می‌توان جمع را از سند ادغامی گرفت
//
// محدودیت: فقط روی اسناد final قابل اعمال است
type AggregateUseCase struct {
	journals     domain.JournalRepository
	aggregations domain.AggregationRepository
	accounts     domain.AccountRepository
	fiscalYears  domain.FiscalYearRepository
	audit        domain.AuditLogRepository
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
			"در سال مالی بسته نمی‌توان اسناد را ادغام کرد", 400)
	}

	// مرحله ۲: گرفتن اسناد در دوره
	finalStatus := domain.StatusFinal
	var entries []*domain.JournalEntry
	switch {
	case len(in.EntryIDs) > 0:
		// اسناد دلخواه انتخاب‌شده در فهرست
		for _, id := range in.EntryIDs {
			e, err := uc.journals.GetByID(ctx, in.TenantID, id)
			if err != nil {
				return nil, err
			}
			if e.FiscalYearID != in.FiscalYearID || e.DeletedAt != nil {
				return nil, apperror.New("ENTRY_OUT_OF_SCOPE",
					fmt.Sprintf("سند %d در این سال مالی نیست یا حذف شده است", e.DocumentNumber), 400)
			}
			if e.Status != domain.StatusFinal {
				return nil, apperror.New("ENTRY_NOT_FINAL",
					fmt.Sprintf("سند %d دائم نیست؛ فقط اسناد دائم ادغام می‌شوند", e.DocumentNumber), 400)
			}
			entries = append(entries, e)
		}
	default:
		// بازه‌ی تاریخ یا بازه‌ی شماره
		filter := domain.JournalFilter{FiscalYearID: &in.FiscalYearID, Status: &finalStatus, AccountID: in.OnlyAccountID}
		if !in.FromDate.IsZero() {
			filter.FromDate = &in.FromDate
		}
		if !in.ToDate.IsZero() {
			filter.ToDate = &in.ToDate
		}
		list, _, err := uc.journals.List(ctx, in.TenantID, filter, 1, 1000)
		if err != nil {
			return nil, err
		}
		for _, e := range list {
			if in.FromNumber != nil && e.DocumentNumber < *in.FromNumber {
				continue
			}
			if in.ToNumber != nil && e.DocumentNumber > *in.ToNumber {
				continue
			}
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 {
		return nil, apperror.New("NO_ENTRIES_TO_AGGREGATE",
			"سند دائمی با این انتخاب یافت نشد", 400)
	}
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
			"تمام اسناد این بازه قبلاً ادغام شده‌اند", 400)
	}

	// مرحله ۴: گرفتن full entries with lines (List فقط headers می‌دهد)
	// در حالت شماره یا دلخواه، بازه‌ی تاریخ (برای تاریخ سند ادغامی و کلید
	// دوره) از کمترین و بیشترین تاریخ اسناد انتخاب‌شده گرفته می‌شود
	if in.FromDate.IsZero() || in.ToDate.IsZero() {
		for _, e := range candidates {
			if in.FromDate.IsZero() || e.EntryDate.Before(in.FromDate) {
				in.FromDate = e.EntryDate
			}
			if in.ToDate.IsZero() || e.EntryDate.After(in.ToDate) {
				in.ToDate = e.EntryDate
			}
		}
	}
	fullEntries := make([]*domain.JournalEntry, 0, len(candidates))
	for _, e := range candidates {
		full, err := uc.journals.GetByID(ctx, in.TenantID, e.ID)
		if err != nil {
			return nil, err
		}
		fullEntries = append(fullEntries, full)
	}

	// مرحله ۵: ادغام ردیف‌ها بر اساس کلید (حساب + ترکیب تفصیلی‌ها)
	type aggKey struct {
		accountID uuid.UUID
		tafsilis  string // امضای مرتب‌شده‌ی شناسه‌های تفصیلی
	}
	type aggValue struct {
		debit, credit decimal.Decimal
		tafsiliIDs    []uuid.UUID
	}
	aggMap := map[aggKey]*aggValue{}
	for _, e := range fullEntries {
		for _, l := range e.Lines {
			ids := make([]uuid.UUID, 0, len(l.Tafsilis))
			for _, t := range l.Tafsilis {
				ids = append(ids, t.TafsiliID)
			}
			key := aggKey{accountID: l.AccountID, tafsilis: tafsiliSignature(ids)}
			if v, ok := aggMap[key]; ok {
				v.debit = v.debit.Add(l.Debit)
				v.credit = v.credit.Add(l.Credit)
			} else {
				aggMap[key] = &aggValue{debit: l.Debit, credit: l.Credit, tafsiliIDs: ids}
			}
		}
	}

	// مرحله ۶: تبدیل به ردیف‌های سند ادغامی
	lines := make([]domain.CreateLineInput, 0, len(aggMap))
	totalAmount := decimal.Zero
	for k, v := range aggMap {
		lines = append(lines, domain.CreateLineInput{
			AccountID:   k.accountID,
			Debit:       v.debit,
			Credit:      v.credit,
			Description: in.Description,
			TafsiliIDs:  v.tafsiliIDs,
		})
		totalAmount = totalAmount.Add(v.debit).Add(v.credit)
	}

	if len(lines) < 2 {
		return nil, apperror.New("AGGREGATION_RESULT_INVALID",
			"ادغام منجر به کمتر از ۲ ردیف شد", 400)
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

// tafsiliSignature — امضای ترتیب‌ناپذیر از ترکیب تفصیلی‌های یک ردیف، تا
// ردیف‌هایی با همان حساب و همان مجموعه تفصیلی در یک ردیف ادغام شوند.
func tafsiliSignature(ids []uuid.UUID) string {
	if len(ids) == 0 {
		return ""
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = id.String()
	}
	sort.Strings(keys)
	return strings.Join(keys, "|")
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

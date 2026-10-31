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

// AggregateUseCase replaces source entries atomically and keeps them for undo.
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

	// Keep the replacement inside the selected fiscal year, even for a wider date filter.
	if !in.ToDate.IsZero() && in.ToDate.After(fy.EndDate) {
		in.ToDate = fy.EndDate
	}
	var result *AggregateResult
	err = uc.aggregations.WithTransaction(ctx, in.TenantID, in.FiscalYearID, func(j domain.JournalRepository, a domain.AggregationRepository) error {
		worker := *uc
		worker.journals, worker.aggregations = j, a
		var err error
		result, err = worker.execute(ctx, in, userID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (uc *AggregateUseCase) Undo(ctx context.Context, tenantID, entryID, userID uuid.UUID) (int, error) {
	return uc.aggregations.UndoAggregation(ctx, tenantID, entryID, userID)
}

func (uc *AggregateUseCase) execute(ctx context.Context, in *domain.AggregateEntriesInput, userID uuid.UUID) (*AggregateResult, error) {

	// مرحله ۲: گرفتن اسناد در دوره
	selectedStatus := in.Status
	if selectedStatus == "" {
		selectedStatus = domain.StatusFinal
	}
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
			if e.Status != domain.StatusDraft && e.Status != domain.StatusTemp && e.Status != domain.StatusFinal {
				return nil, apperror.New("ENTRY_NOT_MERGEABLE",
					fmt.Sprintf("سند %d قابل ادغام نیست", e.DocumentNumber), 400)
			}
			entries = append(entries, e)
		}
	default:
		// بازه‌ی تاریخ یا بازه‌ی شماره
		filter := domain.JournalFilter{FiscalYearID: &in.FiscalYearID, Status: &selectedStatus, AccountID: in.OnlyAccountID}
		if !in.FromDate.IsZero() {
			filter.FromDate = &in.FromDate
		}
		if !in.ToDate.IsZero() {
			filter.ToDate = &in.ToDate
		}
		var list []*domain.JournalEntry
		for page := 1; ; page++ {
			batch, total, err := uc.journals.List(ctx, in.TenantID, filter, page, 500)
			if err != nil {
				return nil, err
			}
			list = append(list, batch...)
			if int64(len(list)) >= total || len(batch) == 0 {
				break
			}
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
			"سندی با این انتخاب یافت نشد", 400)
	}
	candidates := []*domain.JournalEntry{}
	seen := map[uuid.UUID]bool{}
	for _, e := range entries {
		// نکته: source = aggregated یا source = reversal اسنادی هستند که خودشان از ادغام آمدند
		// آن‌ها را ادغام نمی‌کنیم
		if seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		if e.Source == domain.SourceClosing || e.Source == domain.SourceOpening || e.Source == domain.SourceAggregated || e.Source == domain.SourceReversal {
			if len(in.EntryIDs) > 0 {
				return nil, apperror.New("ENTRY_NOT_MERGEABLE", "اسناد سیستمی، ادغامی و معکوس قابل ادغام نیستند", 400)
			}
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

	if len(candidates) < 2 {
		return nil, apperror.New("ALL_ENTRIES_ALREADY_AGGREGATED",
			"حداقل دو سند قابل ادغام انتخاب کنید؛ اسناد سیستمی، برگشتی و ادغامی قابل انتخاب نیستند", 400)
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
		if len(fullEntries) > 0 && full.Status != fullEntries[0].Status {
			return nil, apperror.New("MIXED_ENTRY_STATUS", "اسناد انتخاب‌شده باید هم‌وضعیت باشند (پیش‌نویس، موقت یا دائم)", 400)
		}
		fullEntries = append(fullEntries, full)
	}

	// مرحله ۵: ادغام ردیف‌ها بر اساس کلید (حساب + ترکیب تفصیلی‌ها)
	type aggKey struct {
		accountID      uuid.UUID
		side           bool
		currency, rate string
		tafsilis       string // امضای مرتب‌شده‌ی شناسه‌های تفصیلی
	}
	type aggValue struct {
		debit, credit, fcAmount decimal.Decimal
		exchangeRate            decimal.Decimal
		tafsiliIDs              []uuid.UUID
	}
	aggMap := map[aggKey]*aggValue{}
	for _, e := range fullEntries {
		for _, l := range e.Lines {
			ids := make([]uuid.UUID, 0, len(l.Tafsilis))
			for _, t := range l.Tafsilis {
				ids = append(ids, t.TafsiliID)
			}
			key := aggKey{accountID: l.AccountID, tafsilis: tafsiliSignature(ids), side: l.Debit.IsPositive(), currency: l.CurrencyCode, rate: l.ExchangeRate.String()}
			if v, ok := aggMap[key]; ok {
				v.debit = v.debit.Add(l.Debit)
				v.credit = v.credit.Add(l.Credit)
				v.fcAmount = v.fcAmount.Add(l.FCAmount)
			} else {
				aggMap[key] = &aggValue{debit: l.Debit, credit: l.Credit, tafsiliIDs: ids, fcAmount: l.FCAmount, exchangeRate: l.ExchangeRate}
			}
		}
	}

	// مرحله ۶: تبدیل به ردیف‌های سند ادغامی
	lines := make([]domain.CreateLineInput, 0, len(aggMap))
	totalAmount := decimal.Zero
	for k, v := range aggMap {
		lines = append(lines, domain.CreateLineInput{
			AccountID:    k.accountID,
			Debit:        v.debit,
			Credit:       v.credit,
			Description:  in.Description,
			TafsiliIDs:   v.tafsiliIDs,
			CurrencyCode: k.currency, FCAmount: v.fcAmount, ExchangeRate: v.exchangeRate,
		})
		totalAmount = totalAmount.Add(v.debit)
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

	created, err = uc.journals.GetByID(ctx, in.TenantID, created.ID)
	if err != nil {
		return nil, err
	}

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

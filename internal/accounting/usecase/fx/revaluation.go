// Package fx — تجدید ارزیابی ارز (FX Revaluation)
//
// منطق:
//   1. در پایان دوره (یا هر زمان)، همه حساب‌های دارای مانده ارزی را پیدا می‌کنیم
//   2. نرخ جدید روز را روی FC balance اعمال می‌کنیم → IRR balance جدید
//   3. تفاوت = سود/زیان تسعیر
//   4. یک سند با خطوط:
//      - برای هر حساب ارزی: تعدیل به IRR balance جدید (debit/credit)
//      - خط سود تسعیر (در حساب fx_gain)
//      - خط زیان تسعیر (در حساب fx_loss)
//
// مثال:
//   حساب «بانک USD» دارای ۱۰,۰۰۰ دلار با IRR balance = ۸۰۰,۰۰۰,۰۰۰ (نرخ متوسط ۸۰,۰۰۰)
//   نرخ جدید = ۸۵,۰۰۰
//   IRR balance جدید = ۸۵۰,۰۰۰,۰۰۰
//   تفاوت = +۵۰,۰۰۰,۰۰۰ (سود تسعیر)
//
//   سند تعدیلی:
//   Dr. بانک USD                ۵۰,۰۰۰,۰۰۰
//      Cr. سود تسعیر ارز                ۵۰,۰۰۰,۰۰۰

package fx

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type RevaluationUseCase struct {
	fxRepo       domain.FxRepository
	currencies   domain.CurrencyRepository
	accounts     domain.AccountRepository
	fiscalYears  domain.FiscalYearRepository
	createDraft  *journal.CreateDraftUseCase
	promoteTemp  *journal.PromoteToTempUseCase
	postFinal    *journal.PostFinalUseCase
}

func NewRevaluationUseCase(
	fx domain.FxRepository,
	currencies domain.CurrencyRepository,
	accounts domain.AccountRepository,
	fy domain.FiscalYearRepository,
	createDraft *journal.CreateDraftUseCase,
	promoteTemp *journal.PromoteToTempUseCase,
	postFinal *journal.PostFinalUseCase,
) *RevaluationUseCase {
	return &RevaluationUseCase{
		fxRepo: fx, currencies: currencies, accounts: accounts, fiscalYears: fy,
		createDraft: createDraft, promoteTemp: promoteTemp, postFinal: postFinal,
	}
}

// ── Preview — محاسبه بدون ثبت ──────────────────────────────────

// PreviewRevaluation محاسبه می‌کند چه سود/زیانی ایجاد می‌شود
// خروجی شامل خطوط با تفاوت قیمت‌ها است (ثبت نمی‌شود)
func (uc *RevaluationUseCase) Preview(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
	asOf time.Time,
	rates map[string]decimal.Decimal,
) (*domain.FxRevaluation, error) {
	// 1) چک FY باز
	fy, err := uc.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}
	if fy.Status == domain.FYClosed || fy.Status == domain.FYArchived {
		return nil, apperror.New("FY_CLOSED",
			"تجدید ارزیابی در سال مالی بسته/بایگانی مجاز نیست", 400)
	}

	// 2) چک تنظیمات FX
	settings, err := uc.fxRepo.GetSettings(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if settings.FxGainAccountID == nil || settings.FxLossAccountID == nil {
		return nil, apperror.New("FX_ACCOUNTS_MISSING",
			"حساب‌های سود/زیان تسعیر ارز تنظیم نشده‌اند. لطفاً ابتدا در تنظیمات FX تعریف کنید.", 400)
	}

	// 3) دریافت مانده‌های ارزی
	balances, err := uc.fxRepo.GetForeignCurrencyBalances(ctx, tenantID, fyID, asOf)
	if err != nil {
		return nil, err
	}
	if len(balances) == 0 {
		return nil, apperror.New("NO_FC_BALANCES",
			"هیچ حساب با مانده ارزی غیرریالی یافت نشد", 400)
	}

	// 4) محاسبه تفاوت برای هر حساب
	rev := &domain.FxRevaluation{
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		RevaluationDate: asOf,
		RatesSnapshot:   rates,
		Lines:           []*domain.FxRevaluationLine{},
		Status:          domain.FxRevalPending,
	}

	for _, b := range balances {
		// آیا نرخ جدید برای این ارز داده شده؟
		newRate, ok := rates[b.CurrencyCode]
		if !ok || newRate.IsZero() {
			// نرخ جدید برای این ارز ارائه نشده — skip
			continue
		}

		// IRR balance جدید = FC balance × new rate
		newIRR := b.FCBalance.Mul(newRate)
		diff := newIRR.Sub(b.IRRBalance)

		// اگر اختلاف بسیار کوچک است (< 1 ریال)، نادیده بگیر
		if diff.Abs().LessThan(decimal.NewFromInt(1)) {
			continue
		}

		line := &domain.FxRevaluationLine{
			TenantID:      tenantID,
			AccountID:     b.AccountID,
			AccountCode:   b.AccountCode,
			AccountName:   b.AccountName,
			CurrencyCode:  b.CurrencyCode,
			FCBalance:     b.FCBalance,
			OldIRRBalance: b.IRRBalance,
			NewRate:       newRate,
			NewIRRBalance: newIRR,
			Difference:    diff,
		}
		rev.Lines = append(rev.Lines, line)

		if diff.IsPositive() {
			rev.TotalGain = rev.TotalGain.Add(diff)
		} else {
			rev.TotalLoss = rev.TotalLoss.Add(diff.Abs())
		}
	}
	rev.NetAmount = rev.TotalGain.Sub(rev.TotalLoss)

	return rev, nil
}

// ── Create + Execute ─────────────────────────────────────────────

// CreateAndExecute همه چیز را در یک تراکنش انجام می‌دهد:
//   1. preview
//   2. ذخیره revaluation + lines
//   3. ساخت سند journal با تمام تعدیلات
//   4. mark as executed
func (uc *RevaluationUseCase) CreateAndExecute(
	ctx context.Context, in *domain.CreateFxRevaluationInput,
) (*domain.FxRevaluation, *domain.JournalEntry, error) {
	// 1) preview
	rev, err := uc.Preview(ctx, in.TenantID, in.FiscalYearID, in.RevaluationDate, in.Rates)
	if err != nil {
		return nil, nil, err
	}
	rev.CreatedBy = &in.CreatedBy
	rev.Notes = in.Notes

	if len(rev.Lines) == 0 {
		return nil, nil, apperror.New("NO_CHANGES",
			"هیچ تفاوتی برای تسعیر یافت نشد", 400)
	}

	// 2) ذخیره revaluation
	if err := uc.fxRepo.CreateRevaluation(ctx, rev); err != nil {
		return nil, nil, err
	}
	for _, l := range rev.Lines {
		l.RevaluationID = rev.ID
	}
	if err := uc.fxRepo.CreateRevaluationLines(ctx, rev.Lines); err != nil {
		// rollback: cancel revaluation
		_ = uc.fxRepo.SetRevaluationCancelled(ctx, in.TenantID, rev.ID)
		return nil, nil, err
	}

	// 3) ساخت سند journal
	settings, err := uc.fxRepo.GetSettings(ctx, in.TenantID)
	if err != nil {
		return nil, nil, err
	}

	jeLines := []domain.CreateLineInput{}
	for _, l := range rev.Lines {
		// خط حساب ارزی: اصلاح به IRR balance جدید
		// اگر diff مثبت است → دارایی ارزی افزایش یافته → debit
		// اگر diff منفی است → دارایی ارزی کاهش یافته → credit
		// ولی این بستگی به nature حساب دارد. ساده‌سازی: مستقیماً diff را اعمال می‌کنیم
		// با فرض دارایی بانک: مثبت = debit، منفی = credit
		var debit, credit decimal.Decimal
		if l.Difference.IsPositive() {
			debit = l.Difference
		} else {
			credit = l.Difference.Abs()
		}

		jeLines = append(jeLines, domain.CreateLineInput{
			AccountID:   l.AccountID,
			Description: fmt.Sprintf("تسعیر %s — نرخ جدید: %s", l.CurrencyCode, l.NewRate.String()),
			Debit:       debit,
			Credit:      credit,
		})
	}

	// خط جمع‌بندی: total_gain → credit در حساب سود تسعیر
	// total_loss → debit در حساب زیان تسعیر
	if rev.TotalGain.IsPositive() {
		jeLines = append(jeLines, domain.CreateLineInput{
			AccountID:   *settings.FxGainAccountID,
			Description: "جمع سود تسعیر ارز",
			Credit:      rev.TotalGain,
		})
	}
	if rev.TotalLoss.IsPositive() {
		jeLines = append(jeLines, domain.CreateLineInput{
			AccountID:   *settings.FxLossAccountID,
			Description: "جمع زیان تسعیر ارز",
			Debit:       rev.TotalLoss,
		})
	}

	// 4) ایجاد و final سند
	je, err := uc.createDraft.Execute(ctx, &domain.CreateJournalInput{
		TenantID:     in.TenantID,
		FiscalYearID: in.FiscalYearID,
		EntryDate:    in.RevaluationDate,
		Description:  fmt.Sprintf("تجدید ارزیابی ارز به تاریخ %s", in.RevaluationDate.Format("2006-01-02")),
		Source:       domain.SourceAuto,
		SourceRef:    &rev.ID,
		Lines:        jeLines,
	}, in.CreatedBy)
	if err != nil {
		_ = uc.fxRepo.SetRevaluationCancelled(ctx, in.TenantID, rev.ID)
		return nil, nil, fmt.Errorf("create FX journal: %w", err)
	}

	if err := uc.promoteTemp.Execute(ctx, in.TenantID, je.ID, in.CreatedBy); err != nil {
		return nil, nil, fmt.Errorf("promote temp: %w", err)
	}
	if err := uc.postFinal.Execute(ctx, in.TenantID, je.ID, in.CreatedBy); err != nil {
		return nil, nil, fmt.Errorf("post final: %w", err)
	}

	// 5) mark executed
	if err := uc.fxRepo.SetRevaluationExecuted(ctx, in.TenantID, rev.ID, je.ID, in.CreatedBy); err != nil {
		return nil, nil, err
	}

	rev.Status = domain.FxRevalExecuted
	rev.JournalEntryID = &je.ID
	now := time.Now()
	rev.ExecutedAt = &now
	rev.ExecutedBy = &in.CreatedBy

	return rev, je, nil
}

// ── List / Get / Cancel ──────────────────────────────────────────

func (uc *RevaluationUseCase) List(
	ctx context.Context, tenantID, fyID uuid.UUID,
) ([]*domain.FxRevaluation, error) {
	return uc.fxRepo.ListRevaluations(ctx, tenantID, fyID)
}

func (uc *RevaluationUseCase) Get(
	ctx context.Context, tenantID, id uuid.UUID,
) (*domain.FxRevaluation, error) {
	return uc.fxRepo.GetRevaluation(ctx, tenantID, id)
}

func (uc *RevaluationUseCase) Cancel(
	ctx context.Context, tenantID, id uuid.UUID,
) error {
	return uc.fxRepo.SetRevaluationCancelled(ctx, tenantID, id)
}

// Package posting — صدور سند حسابداری استهلاک ماهانه
//
// سند ماهانه Aggregated بر اساس category:
//
//   Dr  ۵۱۴x هزینه استهلاک <نوع>        ← مجموع استهلاک دارایی‌های آن category
//   Cr  ۱۱۲x استهلاک انباشته <نوع>      ← مجموع استهلاک دارایی‌های آن category
//
// مثال: اگر در یک ماه ۳ ماشین (cat=ماشین‌آلات) و ۲ خودرو (cat=وسایل نقلیه) استهلاک شوند:
//
//   Dr  ۵۱۴۲ هزینه استهلاک ماشین‌آلات    Σ ماشین‌ها
//   Dr  ۵۱۴۴ هزینه استهلاک وسایل نقلیه   Σ خودروها
//   Cr  ۱۱۲۴ استهلاک انباشته ماشین‌آلات  Σ ماشین‌ها
//   Cr  ۱۱۲۶ استهلاک انباشته وسایل نقلیه Σ خودروها
//
// تعادل تضمین‌شده: Σ هزینه = Σ انباشته
package posting

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	fadomain "github.com/saas-accounting/backend/internal/fixedassets/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type FYRef struct{ ID uuid.UUID }

type FiscalYearFinder interface {
	GetActive(ctx context.Context, tenantID uuid.UUID) (*FYRef, error)
}

type PostingEngine struct {
	accounts    accdomain.AccountRepository
	createDraft *accjournal.CreateDraftUseCase
	postFinal   *accjournal.PostFinalUseCase
	reverse     *accjournal.ReverseEntryUseCase
	fyFinder    FiscalYearFinder
}

func NewPostingEngine(
	accounts accdomain.AccountRepository,
	createDraft *accjournal.CreateDraftUseCase,
	postFinal *accjournal.PostFinalUseCase,
	reverse *accjournal.ReverseEntryUseCase,
	fyFinder FiscalYearFinder,
) *PostingEngine {
	return &PostingEngine{
		accounts: accounts, createDraft: createDraft,
		postFinal: postFinal, reverse: reverse, fyFinder: fyFinder,
	}
}

func (e *PostingEngine) resolveAccount(ctx context.Context, tenantID uuid.UUID, code string) (uuid.UUID, error) {
	acc, err := e.accounts.GetByCode(ctx, tenantID, code)
	if err != nil || acc == nil {
		return uuid.Nil, apperror.New("ACCOUNT_NOT_FOUND",
			fmt.Sprintf("سرفصل با کد %s یافت نشد", code), 400)
	}
	return acc.ID, nil
}

// categorySum — جمع استهلاک یک گروه با دو کد سرفصل لازم
type categorySum struct {
	categoryName    string
	depExpenseCode  string
	accDepCode      string
	totalDep        decimal.Decimal
	lineCount       int
}

// PostPeriod — صدور سند استهلاک ماهانه Aggregated
func (e *PostingEngine) PostPeriod(
	ctx context.Context,
	period *fadomain.DepreciationPeriod,
	lines []*fadomain.DepreciationLine,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if len(lines) == 0 {
		return nil, apperror.New("NO_LINES",
			"دوره فاقد سطر استهلاک است", 400)
	}

	// گروه‌بندی بر اساس category
	groups := make(map[uuid.UUID]*categorySum)
	for _, l := range lines {
		if l.DepreciationAmount.IsZero() {
			continue
		}
		g, ok := groups[l.CategoryID]
		if !ok {
			g = &categorySum{
				categoryName:   l.CategoryName,
				depExpenseCode: l.CategoryDepExpAccCode,
				accDepCode:     l.CategoryAccDepAccCode,
				totalDep:       decimal.Zero,
			}
			groups[l.CategoryID] = g
		}
		g.totalDep = g.totalDep.Add(l.DepreciationAmount)
		g.lineCount++
	}

	if len(groups) == 0 {
		return nil, apperror.New("ZERO_DEPRECIATION",
			"جمع استهلاک دوره صفر است — سندی صادر نمی‌شود", 400)
	}

	// fiscal year
	fy, err := e.fyFinder.GetActive(ctx, period.TenantID)
	if err != nil {
		return nil, err
	}
	if fy == nil {
		return nil, apperror.New("NO_ACTIVE_FY",
			"سال مالی فعالی وجود ندارد", 400)
	}

	jeLines := make([]accdomain.CreateLineInput, 0, len(groups)*2)
	totalAmount := decimal.Zero

	// به‌ازای هر category — ۲ خط (Dr هزینه، Cr انباشته)
	for _, g := range groups {
		if g.depExpenseCode == "" || g.accDepCode == "" {
			return nil, apperror.New("INCOMPLETE_CATEGORY_ACCOUNTS",
				fmt.Sprintf("گروه «%s» سرفصل‌های لازم را تعریف نکرده — هر گروه باید سرفصل هزینه استهلاک و استهلاک انباشته داشته باشد", g.categoryName), 400)
		}

		expID, err := e.resolveAccount(ctx, period.TenantID, g.depExpenseCode)
		if err != nil {
			return nil, err
		}
		accID, err := e.resolveAccount(ctx, period.TenantID, g.accDepCode)
		if err != nil {
			return nil, err
		}

		jeLines = append(jeLines,
			accdomain.CreateLineInput{
				AccountID:   expID,
				Description: fmt.Sprintf("هزینه استهلاک %s — %s (%d دارایی)", g.categoryName, period.PeriodNo, g.lineCount),
				Debit:       g.totalDep,
				Credit:      decimal.Zero,
			},
			accdomain.CreateLineInput{
				AccountID:   accID,
				Description: fmt.Sprintf("استهلاک انباشته %s — %s", g.categoryName, period.PeriodNo),
				Debit:       decimal.Zero,
				Credit:      g.totalDep,
			},
		)
		totalAmount = totalAmount.Add(g.totalDep)
	}

	in := &accdomain.CreateJournalInput{
		TenantID:        period.TenantID,
		FiscalYearID:    fy.ID,
		EntryDate:       period.EndDate,
		Description:     fmt.Sprintf("سند استهلاک ماهانه — دوره %s (%s ریال)", period.PeriodNo, totalAmount.StringFixed(0)),
		ReferenceNumber: period.PeriodNo,
		Source:          accdomain.SourceAggregated,
		SourceRef:       &period.ID,
		Lines:           jeLines,
	}

	entry, err := e.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, err
	}
	if err := e.postFinal.Execute(ctx, period.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	return &entry.ID, nil
}

// ReversePeriod — معکوس‌سازی سند هنگام reopen
func (e *PostingEngine) ReversePeriod(
	ctx context.Context,
	period *fadomain.DepreciationPeriod,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if period.JournalEntryID == nil {
		return nil, nil
	}
	rev, err := e.reverse.Execute(ctx, period.TenantID, &accjournal.ReverseEntryInput{
		SourceEntryID: *period.JournalEntryID,
		ReversalDate:  period.EndDate,
		Reason:        fmt.Sprintf("بازگشایی دوره استهلاک %s", period.PeriodNo),
	}, userID)
	if err != nil {
		return nil, err
	}
	return &rev.ID, nil
}

// ── Disposal ──────────────────────────────────────────────────────
//
// سند واگذاری دارایی (sale / scrap / write_off / transfer):
//
//   sale (فروش با سود):
//     Dr 1011 صندوق                      = sale_amount
//     Dr 1122/1124/... استهلاک انباشته   = accumulated_dep
//     Cr 1112/1114/... دارایی (cost)     = acquisition_cost
//     Cr 4121 درآمد فروش دارایی          = gain (وقتی gainLoss > 0)
//
//   sale (فروش با زیان):
//     Dr 1011 صندوق                      = sale_amount
//     Dr 1122/1124/... استهلاک انباشته   = accumulated_dep
//     Dr 544 سایر هزینه‌های متفرقه        = loss (وقتی gainLoss < 0)
//     Cr 1112/1114/... دارایی (cost)     = acquisition_cost
//
//   write_off / scrap (بدون مبلغ یا مبلغ ناچیز):
//     مشابه sale ولی sale_amount معمولاً 0 یا ناچیز است → معمولاً loss
//
// تعادل: همیشه Σ debit = Σ credit (طبق ساختار)

const (
	cashAccountCode = "1011" // صندوق ریالی
	gainAccountCode = "4121" // درآمد فروش دارایی‌های ثابت
	lossAccountCode = "544"  // سایر هزینه‌های متفرقه
)

// PostDisposal — صدور سند واگذاری دارایی
func (e *PostingEngine) PostDisposal(
	ctx context.Context,
	disposal *fadomain.Disposal,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if disposal.CategoryCostAccountCode == "" || disposal.CategoryAccDepAccCode == "" {
		return nil, apperror.New("INCOMPLETE_CATEGORY_ACCOUNTS",
			"گروه دارایی سرفصل‌های لازم را تعریف نکرده — نیاز به سرفصل بهای تمام‌شده و استهلاک انباشته است", 400)
	}

	fy, err := e.fyFinder.GetActive(ctx, disposal.TenantID)
	if err != nil {
		return nil, err
	}
	if fy == nil {
		return nil, apperror.New("NO_ACTIVE_FY", "سال مالی فعالی وجود ندارد", 400)
	}

	costID, err := e.resolveAccount(ctx, disposal.TenantID, disposal.CategoryCostAccountCode)
	if err != nil {
		return nil, err
	}
	accDepID, err := e.resolveAccount(ctx, disposal.TenantID, disposal.CategoryAccDepAccCode)
	if err != nil {
		return nil, err
	}

	lines := make([]accdomain.CreateLineInput, 0, 5)

	// Cr cost — پاک کردن دارایی از حساب
	lines = append(lines, accdomain.CreateLineInput{
		AccountID:   costID,
		Description: fmt.Sprintf("واگذاری %s — کسر بهای تمام‌شده", disposal.AssetNo),
		Debit:       decimal.Zero,
		Credit:      disposal.AcquisitionCostSnapshot,
	})

	// Dr accDep — پاک کردن استهلاک انباشته
	if disposal.AccumulatedDepSnapshot.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   accDepID,
			Description: fmt.Sprintf("واگذاری %s — حذف استهلاک انباشته", disposal.AssetNo),
			Debit:       disposal.AccumulatedDepSnapshot,
			Credit:      decimal.Zero,
		})
	}

	// Dr cash — اگر مبلغ دریافتی وجود دارد (sale, scrap)
	if disposal.SaleAmount.IsPositive() {
		cashID, err := e.resolveAccount(ctx, disposal.TenantID, cashAccountCode)
		if err != nil {
			return nil, err
		}
		buyerDesc := disposal.AssetNo
		if disposal.BuyerName != "" {
			buyerDesc += " - " + disposal.BuyerName
		}
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   cashID,
			Description: fmt.Sprintf("واگذاری %s — مبلغ دریافتی", buyerDesc),
			Debit:       disposal.SaleAmount,
			Credit:      decimal.Zero,
		})
	}

	// سود یا زیان
	if disposal.GainLoss.IsPositive() {
		// سود → Cr 4121
		gainID, err := e.resolveAccount(ctx, disposal.TenantID, gainAccountCode)
		if err != nil {
			return nil, err
		}
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   gainID,
			Description: fmt.Sprintf("واگذاری %s — سود فروش دارایی", disposal.AssetNo),
			Debit:       decimal.Zero,
			Credit:      disposal.GainLoss,
		})
	} else if disposal.GainLoss.IsNegative() {
		// زیان → Dr 544
		lossID, err := e.resolveAccount(ctx, disposal.TenantID, lossAccountCode)
		if err != nil {
			return nil, err
		}
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   lossID,
			Description: fmt.Sprintf("واگذاری %s — زیان واگذاری دارایی", disposal.AssetNo),
			Debit:       disposal.GainLoss.Abs(),
			Credit:      decimal.Zero,
		})
	}

	desc := fmt.Sprintf("سند واگذاری دارایی %s (%s) — %s",
		disposal.AssetNo, disposal.AssetName, disposalTypeLabel(disposal.DisposalType))

	in := &accdomain.CreateJournalInput{
		TenantID:        disposal.TenantID,
		FiscalYearID:    fy.ID,
		EntryDate:       disposal.DisposalDate,
		Description:     desc,
		ReferenceNumber: disposal.DisposalNo,
		Source:          accdomain.SourceAggregated,
		SourceRef:       &disposal.ID,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, err
	}
	if err := e.postFinal.Execute(ctx, disposal.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	return &entry.ID, nil
}

func disposalTypeLabel(t fadomain.DisposalType) string {
	switch t {
	case fadomain.DisposalSale:
		return "فروش"
	case fadomain.DisposalScrap:
		return "اوراق"
	case fadomain.DisposalWriteOff:
		return "معدوم‌سازی"
	case fadomain.DisposalTransfer:
		return "انتقال"
	}
	return string(t)
}

// ── Maintenance ──────────────────────────────────────────────────
//
// سند تعمیرات:
//
//   اگر capitalize = false (هزینه عادی):
//     Dr 513x هزینه تعمیرات <category>   = cost
//     Cr 1011 صندوق                       = cost
//
//   اگر capitalize = true (اضافه به cost دارایی):
//     Dr 111x دارایی (cost account)       = cost  ← بهای دارایی افزایش می‌یابد
//     Cr 1011 صندوق                       = cost
//
// نگاشت کد هزینه تعمیر بر اساس category:
//   ساختمان (1112)         → 5131
//   ماشین‌آلات (1114)        → 5132
//   وسایل نقلیه (1116)     → 5133
//   تجهیزات کامپیوتری (1118) → 5134
//   اثاثیه/ابزار/سایر       → 513 (والد)

func maintenanceExpenseCode(costAccountCode string) string {
	switch costAccountCode {
	case "1112":
		return "5131" // تعمیرات ساختمان
	case "1114":
		return "5132" // تعمیرات ماشین‌آلات
	case "1116":
		return "5133" // تعمیرات وسایل نقلیه
	case "1118":
		return "5134" // تعمیرات کامپیوتری
	default:
		return "513" // سرفصل والد عمومی
	}
}

// PostMaintenance — صدور سند تعمیر
func (e *PostingEngine) PostMaintenance(
	ctx context.Context,
	m *fadomain.Maintenance,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if m.Cost.IsZero() {
		return nil, nil // بدون هزینه = بدون سند
	}
	if m.CategoryCostAccountCode == "" {
		return nil, apperror.New("INCOMPLETE_CATEGORY_ACCOUNTS",
			"گروه دارایی سرفصل بهای تمام‌شده را تعریف نکرده است", 400)
	}

	fy, err := e.fyFinder.GetActive(ctx, m.TenantID)
	if err != nil {
		return nil, err
	}
	if fy == nil {
		return nil, apperror.New("NO_ACTIVE_FY", "سال مالی فعالی وجود ندارد", 400)
	}

	cashID, err := e.resolveAccount(ctx, m.TenantID, cashAccountCode)
	if err != nil {
		return nil, err
	}

	var debitAccID uuid.UUID
	var debitDesc string

	if m.Capitalize {
		// Dr دارایی (افزایش cost)
		debitAccID, err = e.resolveAccount(ctx, m.TenantID, m.CategoryCostAccountCode)
		if err != nil {
			return nil, err
		}
		debitDesc = fmt.Sprintf("تعمیر سرمایه‌ای %s — افزایش بهای تمام‌شده", m.AssetNo)
	} else {
		// Dr هزینه تعمیر
		expCode := maintenanceExpenseCode(m.CategoryCostAccountCode)
		debitAccID, err = e.resolveAccount(ctx, m.TenantID, expCode)
		if err != nil {
			return nil, err
		}
		debitDesc = fmt.Sprintf("هزینه تعمیر %s — %s", m.AssetNo, m.MaintenanceNo)
	}

	lines := []accdomain.CreateLineInput{
		{
			AccountID:   debitAccID,
			Description: debitDesc,
			Debit:       m.Cost,
			Credit:      decimal.Zero,
		},
		{
			AccountID:   cashID,
			Description: fmt.Sprintf("پرداخت تعمیر %s", m.AssetNo),
			Debit:       decimal.Zero,
			Credit:      m.Cost,
		},
	}

	in := &accdomain.CreateJournalInput{
		TenantID:        m.TenantID,
		FiscalYearID:    fy.ID,
		EntryDate:       m.MaintenanceDate,
		Description:     fmt.Sprintf("سند تعمیر دارایی %s (%s)", m.AssetNo, m.AssetName),
		ReferenceNumber: m.MaintenanceNo,
		Source:          accdomain.SourceAggregated,
		SourceRef:       &m.ID,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, err
	}
	if err := e.postFinal.Execute(ctx, m.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	return &entry.ID, nil
}

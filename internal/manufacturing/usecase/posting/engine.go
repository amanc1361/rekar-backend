// Package posting — تولید سند حسابداری از حواله مصرف و رسید تولید
//
// منطق:
//
//	حواله مصرف (Material Issue) — هنگام Post:
//	  Dr  ۱۰۳۳ موجودی کالای در جریان ساخت     TotalCost
//	  Cr  ۱۰۳۲ موجودی مواد اولیه               TotalCost
//
//	رسید تولید (Production Receipt) — هنگام Post:
//	  Dr  ۱۰۳۴ موجودی کالای ساخته‌شده          TotalCost (محصول سالم)
//	  Dr  ۱۰۳۷ موجودی ضایعات                  WastedCost (در صورت ضایعات)
//	  Cr  ۱۰۳۳ موجودی کالای در جریان ساخت     TotalCost + WastedCost
//
//	نکته: WastedCost = unit_cost * wasted_quantity (تخصیص نسبتی)
package posting

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	mfgdomain "github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// کدهای سرفصل پیش‌فرض برای تولید
const (
	AccWIP      = "1033" // موجودی کالای در جریان ساخت
	AccRawMat   = "1032" // موجودی مواد اولیه
	AccFinished = "1034" // موجودی کالای ساخته‌شده
	AccScrap    = "1037" // موجودی ضایعات
	AccOverhead = "1035" // سربار جذب‌شده (پیش‌فرض اگر حساب منبع تعیین نشود)
	AccLabor    = "1036" // دستمزد مستقیم (پیش‌فرض اگر حساب منبع تعیین نشود)
)

// FiscalYearFinder — یافتن سال مالی فعال
type FiscalYearFinder interface {
	GetActive(ctx context.Context, tenantID uuid.UUID) (*FYRef, error)
}

type FYRef struct {
	ID uuid.UUID
}

// PostingEngine — موتور صدور سند حسابداری برای manufacturing
type PostingEngine struct {
	accounts    accdomain.AccountRepository
	createDraft *accjournal.CreateDraftUseCase
	promoteTemp *accjournal.PromoteToTempUseCase
	postFinal   *accjournal.PostFinalUseCase
	fyFinder    FiscalYearFinder
}

func NewPostingEngine(
	accounts accdomain.AccountRepository,
	createDraft *accjournal.CreateDraftUseCase,
	promoteTemp *accjournal.PromoteToTempUseCase,
	postFinal *accjournal.PostFinalUseCase,
	fyFinder FiscalYearFinder,
) *PostingEngine {
	return &PostingEngine{
		accounts:    accounts,
		createDraft: createDraft,
		promoteTemp: promoteTemp,
		postFinal:   postFinal,
		fyFinder:    fyFinder,
	}
}

// postEntry — توالی صحیح ثبت سند: draft → temp → final
func (e *PostingEngine) postEntry(ctx context.Context, tenantID, entryID, userID uuid.UUID) error {
	if err := e.promoteTemp.Execute(ctx, tenantID, entryID, userID); err != nil {
		return err
	}
	return e.postFinal.Execute(ctx, tenantID, entryID, userID)
}

// resolveAccount — یافتن سرفصل با کد و خطای واضح اگر نباشد
func (e *PostingEngine) resolveAccount(ctx context.Context, tenantID uuid.UUID, code string) (uuid.UUID, error) {
	acc, err := e.accounts.GetByCode(ctx, tenantID, code)
	if err != nil || acc == nil {
		return uuid.Nil, apperror.New("ACCOUNT_NOT_FOUND",
			fmt.Sprintf("سرفصل پیش‌فرض با کد %s یافت نشد — لطفاً سرفصل‌های پیش‌فرض را بارگذاری کنید", code), 400)
	}
	return acc.ID, nil
}

// resolveFY — یافتن سال مالی فعال
func (e *PostingEngine) resolveFY(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, error) {
	fy, err := e.fyFinder.GetActive(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	if fy == nil {
		return uuid.Nil, apperror.New("NO_ACTIVE_FY",
			"سال مالی فعالی وجود ندارد — ابتدا یک سال مالی فعال ایجاد کنید", 400)
	}
	return fy.ID, nil
}

// PostMaterialIssue — صدور سند برای حواله مصرف
//
// Dr  ۱۰۳۳ موجودی کالای در جریان ساخت     TotalCost
// Cr  ۱۰۳۲ موجودی مواد اولیه               TotalCost
func (e *PostingEngine) PostMaterialIssue(
	ctx context.Context, m *mfgdomain.MaterialIssue, userID uuid.UUID,
) (*uuid.UUID, error) {
	if m.TotalCost.IsZero() {
		// بدون هزینه → بدون سند
		return nil, nil
	}

	fyID, err := e.resolveFY(ctx, m.TenantID)
	if err != nil {
		return nil, err
	}
	wipID, err := e.resolveAccount(ctx, m.TenantID, AccWIP)
	if err != nil {
		return nil, err
	}
	rawID, err := e.resolveAccount(ctx, m.TenantID, AccRawMat)
	if err != nil {
		return nil, err
	}

	desc := fmt.Sprintf("حواله مصرف %s برای سفارش %s", m.IssueNo, m.OrderNo)

	in := &accdomain.CreateJournalInput{
		TenantID:        m.TenantID,
		FiscalYearID:    fyID,
		EntryDate:       m.IssueDate,
		Description:     desc,
		ReferenceNumber: m.IssueNo,
		Source:          accdomain.SourceAuto,
		SourceRef:       &m.ID,
		Lines: []accdomain.CreateLineInput{
			{
				AccountID:   wipID,
				Description: desc,
				Debit:       m.TotalCost,
				Credit:      decimal.Zero,
			},
			{
				AccountID:   rawID,
				Description: desc,
				Debit:       decimal.Zero,
				Credit:      m.TotalCost,
			},
		},
	}

	entry, err := e.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, err
	}

	// قطعی کردن سند
	if err := e.postEntry(ctx, m.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}

	return &entry.ID, nil
}

// PostProductionReceipt — صدور سند برای رسید تولید
//
// محصول سالم: Dr ۱۰۳۴ کالای ساخته‌شده  TotalCost
// ضایعات:    Dr ۱۰۳۷ موجودی ضایعات    WastedCost
//
//	Cr ۱۰۳۳ کالای در جریان ساخت (TotalCost + WastedCost)
//
// WastedCost با همان نرخ unit_cost محاسبه می‌شود.
func (e *PostingEngine) PostProductionReceipt(
	ctx context.Context, r *mfgdomain.ProductionReceipt, userID uuid.UUID,
) (*uuid.UUID, error) {
	if r.TotalCost.IsZero() && r.WastedQuantity.IsZero() {
		return nil, nil
	}

	fyID, err := e.resolveFY(ctx, r.TenantID)
	if err != nil {
		return nil, err
	}
	wipID, err := e.resolveAccount(ctx, r.TenantID, AccWIP)
	if err != nil {
		return nil, err
	}
	finishedID, err := e.resolveAccount(ctx, r.TenantID, AccFinished)
	if err != nil {
		return nil, err
	}

	desc := fmt.Sprintf("رسید تولید %s — %s", r.ReceiptNo, r.ProductName)

	// محاسبه هزینه ضایعات بر اساس unit_cost
	wastedCost := r.UnitCost.Mul(r.WastedQuantity).Round(2)
	totalWIPCredit := r.TotalCost.Add(wastedCost)

	lines := []accdomain.CreateLineInput{
		{
			AccountID:   finishedID,
			Description: desc,
			Debit:       r.TotalCost,
			Credit:      decimal.Zero,
		},
	}

	// اگر ضایعات داشتیم، خط جداگانه برای آن
	if !wastedCost.IsZero() {
		scrapID, err := e.resolveAccount(ctx, r.TenantID, AccScrap)
		if err != nil {
			return nil, err
		}
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   scrapID,
			Description: desc + " (ضایعات)",
			Debit:       wastedCost,
			Credit:      decimal.Zero,
		})
	}

	// خط CR (کالای در جریان ساخت)
	lines = append(lines, accdomain.CreateLineInput{
		AccountID:   wipID,
		Description: desc,
		Debit:       decimal.Zero,
		Credit:      totalWIPCredit,
	})

	in := &accdomain.CreateJournalInput{
		TenantID:        r.TenantID,
		FiscalYearID:    fyID,
		EntryDate:       r.ReceiptDate,
		Description:     desc,
		ReferenceNumber: r.ReceiptNo,
		Source:          accdomain.SourceAuto,
		SourceRef:       &r.ID,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, err
	}

	if err := e.postEntry(ctx, r.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}

	return &entry.ID, nil
}

// ApplyOverheadLabor — سند جذب سربار و دستمزد به کالای در جریان ساخت.
// برای هر ردیف هزینه: Dr WIP / Cr حساب منبع (یا حساب پیش‌فرض سربار/دستمزد).
// این سند قبل از رسید نهایی صادر می‌شود تا WIP کل بهای تبدیل را در خود داشته باشد.
func (e *PostingEngine) ApplyOverheadLabor(
	ctx context.Context,
	tenantID uuid.UUID,
	orderNo string,
	entryDate time.Time,
	sourceRef *uuid.UUID,
	costs []*mfgdomain.ProductionOrderCost,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if len(costs) == 0 {
		return nil, nil
	}
	fyID, err := e.resolveFY(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	wipID, err := e.resolveAccount(ctx, tenantID, AccWIP)
	if err != nil {
		return nil, err
	}

	desc := fmt.Sprintf("جذب سربار و دستمزد سفارش %s", orderNo)
	var lines []accdomain.CreateLineInput
	totalApplied := decimal.Zero

	for _, c := range costs {
		if c.Amount.IsZero() {
			continue
		}
		// حساب منبع: اگر تعیین شده از آن، وگرنه حساب پیش‌فرض بر اساس نوع
		var srcID uuid.UUID
		if c.SourceAccountID != nil {
			srcID = *c.SourceAccountID
		} else {
			code := AccOverhead
			if c.CostType == mfgdomain.CostTypeLabor {
				code = AccLabor
			}
			srcID, err = e.resolveAccount(ctx, tenantID, code)
			if err != nil {
				return nil, err
			}
		}
		label := desc
		if c.Description != "" {
			label = desc + " — " + c.Description
		}
		// Cr حساب منبع (سربار/دستمزد یا حساب تعیین‌شده مثل حقوق پرداختنی)
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   srcID,
			Description: label,
			Debit:       decimal.Zero,
			Credit:      c.Amount,
		})
		totalApplied = totalApplied.Add(c.Amount)
	}

	if totalApplied.IsZero() {
		return nil, nil
	}

	// Dr WIP (جمع کل جذب‌شده)
	lines = append([]accdomain.CreateLineInput{{
		AccountID:   wipID,
		Description: desc,
		Debit:       totalApplied,
		Credit:      decimal.Zero,
	}}, lines...)

	in := &accdomain.CreateJournalInput{
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		EntryDate:       entryDate,
		Description:     desc,
		ReferenceNumber: orderNo,
		Source:          accdomain.SourceAuto,
		SourceRef:       sourceRef,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, err
	}
	if err := e.postEntry(ctx, tenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	return &entry.ID, nil
}

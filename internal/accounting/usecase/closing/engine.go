// Package closing — منطق بستن سال مالی
//
// چرخه‌ی بستن یک سال مالی:
//
//   1. CloseRevenueExpense — بستن حساب‌های موقت (درآمد/هزینه)
//      → یک سند می‌سازد که همه‌ی حساب‌های درآمد را بدهکار و هزینه‌ها را بستانکار می‌کند
//      → تراز این سند = (درآمد − هزینه) به حساب «سود/زیان جاری»
//
//   2. TransferProfitLoss — انتقال سود/زیان به سود انباشته
//      → سند: Dr "سود/زیان جاری"  Cr "سود انباشته" (یا برعکس برای زیان)
//
//   3. CloseBalanceSheet — صدور سند اختتامیه
//      → همه مانده حساب‌های ترازنامه‌ای به حساب «اختتامیه» منتقل می‌شود
//      → بعد از این، تمام سرفصل‌های postable مانده‌ی صفر دارند (در آن سال مالی)
//
//   4. CreateOpeningEntry — صدور سند افتتاحیه‌ی سال بعد
//      → سند خودکار در سال مالی بعدی ایجاد می‌شود
//      → معکوس سند اختتامیه — همان مانده‌ها به‌عنوان مانده ابتدای دوره ثبت می‌شوند
//
// همه‌ی این سندها به صورت Final ثبت می‌شوند و قابل ویرایش نیستند.
// قابلیت Reverse هم محدود است — فقط با reopen کردن سال مالی.

package closing

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type Engine struct {
	fiscalYears accdomain.FiscalYearRepository
	accounts    accdomain.AccountRepository
	reports     accdomain.ReportRepository
	journals    accdomain.JournalRepository
	createDraft *accjournal.CreateDraftUseCase
	promoteTemp *accjournal.PromoteToTempUseCase
	postFinal   *accjournal.PostFinalUseCase
}

func NewEngine(
	fy accdomain.FiscalYearRepository,
	acc accdomain.AccountRepository,
	rep accdomain.ReportRepository,
	je accdomain.JournalRepository,
	createDraft *accjournal.CreateDraftUseCase,
	promoteTemp *accjournal.PromoteToTempUseCase,
	postFinal *accjournal.PostFinalUseCase,
) *Engine {
	return &Engine{
		fiscalYears: fy, accounts: acc, reports: rep, journals: je,
		createDraft: createDraft, promoteTemp: promoteTemp, postFinal: postFinal,
	}
}

// ── Required Accounts Codes ──────────────────────────────────────
// این حساب‌ها باید در chart of accounts موجود باشند

const (
	// کدینگ چهارسطحی (migration 098): کل ۵۰۲ «سود (زیان) انباشته»
	AccCodeCurrentProfitLoss = "50202" // سود(زیان) دوره جاری
	AccCodeRetainedEarnings  = "50201" // سود(زیان) سنواتی
	// کل ۸۰۹ «حساب‌های تراز افتتاحیه و اختتامیه» (گروه ۸، کنترلی) — migration 101
	AccCodeOpeningBalance = "80901" // تراز افتتاحیه
	AccCodeClosingBalance = "80902" // تراز اختتامیه
)

// ── Step 1: Close Revenue & Expense Accounts ──────────────────────
//
// همه‌ی حساب‌های موقت (revenue, expense, contra_revenue) با مانده‌شون به حساب
// «سود/زیان جاری» (Current P/L) بسته می‌شن.
//
// منطق:
//   حساب درآمد: ماهیت credit → مانده credit دارد → برای بستن باید debit شه
//   حساب هزینه: ماهیت debit → مانده debit دارد → برای بستن باید credit شه
//
// سند نهایی:
//   Dr Revenue Account  X (به اندازه مانده credit آن)
//   Cr Expense Account  Y (به اندازه مانده debit آن)
//   Dr/Cr Current P/L   (تفاضل = سود یا زیان)
//
// اگر درآمد > هزینه: مانده‌ی نهایی Current P/L، credit می‌شه (سود)
// اگر هزینه > درآمد: مانده‌ی نهایی Current P/L، debit می‌شه (زیان)

func (e *Engine) CloseRevenueExpense(
	ctx context.Context,
	tenantID, fyID, userID uuid.UUID,
) (*accdomain.JournalEntry, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}
	if !fy.IsOpen() && !fy.IsClosing() {
		return nil, apperror.New("INVALID_STATE",
			"سال مالی باید در حالت باز یا در حال بستن باشد", 400)
	}
	if fy.IsRevenueExpenseClosed() {
		return nil, apperror.New("ALREADY_CLOSED_RE",
			"حساب‌های درآمد و هزینه قبلاً بسته شده‌اند", 409)
	}

	// Get or resolve required system account: Current P/L
	currentPL, err := e.resolveAccount(ctx, tenantID, AccCodeCurrentProfitLoss, "سود/زیان جاری")
	if err != nil {
		return nil, err
	}

	// Get all account balances at end of fiscal year
	endDate := fy.EndDate
	rows, err := e.reports.AccountBalances(ctx, accdomain.ReportFilter{
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		ToDate:          &endDate,
		IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	// Build closing lines: reverse the balance of each revenue/expense account
	var lines []accdomain.CreateLineInput
	totalRev := decimal.Zero
	totalExp := decimal.Zero

	for _, row := range rows {
		if !row.AccountType.IsIncomeStatement() {
			continue
		}
		// Closing balance after period
		debit := row.OpeningDebit.Add(row.PeriodDebit)
		credit := row.OpeningCredit.Add(row.PeriodCredit)
		net := debit.Sub(credit) // مثبت = حساب debit balance دارد (مثل expense)

		if net.IsZero() {
			continue
		}

		desc := "بستن حساب " + row.AccountName + " — پایان سال " + fy.Name

		if net.IsPositive() {
			// حساب debit balance (مثل هزینه) → برای بستن باید credit شه
			lines = append(lines, accdomain.CreateLineInput{
				AccountID: row.AccountID, Description: desc,
				Debit: decimal.Zero, Credit: net,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
			})
			totalExp = totalExp.Add(net)
		} else {
			// حساب credit balance (مثل درآمد) → برای بستن باید debit شه
			amt := net.Neg()
			lines = append(lines, accdomain.CreateLineInput{
				AccountID: row.AccountID, Description: desc,
				Debit: amt, Credit: decimal.Zero,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
			})
			totalRev = totalRev.Add(amt)
		}
	}

	if len(lines) == 0 {
		// هیچ حساب درآمد/هزینه‌ای برای بستن نیست — مرحله را انجام‌شده علامت بزن
		// تا کاربر بتواند به مرحله‌ی بعد (انتقال سود/زیان) برود.
		if err := e.fiscalYears.MarkRevenueExpenseClosedEmpty(ctx, tenantID, fyID); err != nil {
			return nil, err
		}
		if fy.IsOpen() {
			if err := e.fiscalYears.UpdateStatus(ctx, tenantID, fyID, accdomain.FYClosing, userID); err != nil {
				return nil, err
			}
		}
		return nil, nil // سند ساخته نشد، ولی مرحله انجام شد
	}

	// محاسبه‌ی plug — تفاوت می‌ره به Current P/L
	netProfit := totalRev.Sub(totalExp) // مثبت = سود، منفی = زیان

	if netProfit.IsPositive() {
		// سود — Current P/L، credit
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: currentPL.ID, Description: "سود سال — انتقال به سود/زیان جاری",
			Debit: decimal.Zero, Credit: netProfit,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	} else if netProfit.IsNegative() {
		// زیان — Current P/L، debit
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: currentPL.ID, Description: "زیان سال — انتقال به سود/زیان جاری",
			Debit: netProfit.Neg(), Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	}

	// Create journal entry
	entry, err := e.postEntry(ctx, tenantID, fy, userID, lines,
		"سند بستن حساب‌های موقت — پایان سال "+fy.Name,
		"CLOSING-RE-"+fy.Name,
	)
	if err != nil {
		return nil, err
	}

	// Link to fiscal year
	if err := e.fiscalYears.SetClosingRevenueExpenseEntry(ctx, tenantID, fyID, entry.ID); err != nil {
		return nil, err
	}

	// Move FY to "closing" status if it was "open"
	if fy.IsOpen() {
		if err := e.fiscalYears.UpdateStatus(ctx, tenantID, fyID, accdomain.FYClosing, userID); err != nil {
			return nil, err
		}
	}

	return entry, nil
}

// ── Step 2: Transfer Profit/Loss to Retained Earnings ───────────────
//
// منطق:
//   Dr Current P/L         X    (مساوی balance حساب)
//   Cr Retained Earnings   X
//
// (یا برعکس برای زیان)

func (e *Engine) TransferProfitLoss(
	ctx context.Context,
	tenantID, fyID, userID uuid.UUID,
) (*accdomain.JournalEntry, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}
	if !fy.IsRevenueExpenseClosed() {
		return nil, apperror.New("PRECONDITION_FAILED",
			"ابتدا باید حساب‌های درآمد و هزینه بسته شوند", 400)
	}
	if fy.IsProfitLossTransferred() {
		return nil, apperror.New("ALREADY_TRANSFERRED",
			"سود/زیان قبلاً منتقل شده است", 409)
	}

	currentPL, err := e.resolveAccount(ctx, tenantID, AccCodeCurrentProfitLoss, "سود/زیان جاری")
	if err != nil {
		return nil, err
	}
	retained, err := e.resolveAccount(ctx, tenantID, AccCodeRetainedEarnings, "سود/زیان انباشته")
	if err != nil {
		return nil, err
	}

	// Get balance of Current P/L
	endDate := fy.EndDate
	rows, err := e.reports.AccountBalances(ctx, accdomain.ReportFilter{
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		ToDate:          &endDate,
		IncludeNonFinal: false,
	}, &currentPL.ID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if len(rows) == 0 {
		return nil, apperror.New("NO_BALANCE", "حساب سود/زیان جاری مانده ندارد", 400)
	}

	row := rows[0]
	debit := row.OpeningDebit.Add(row.PeriodDebit)
	credit := row.OpeningCredit.Add(row.PeriodCredit)
	net := credit.Sub(debit) // credit balance = profit

	if net.IsZero() {
		return nil, apperror.New("ZERO_PL", "حساب سود/زیان جاری مانده ندارد", 400)
	}

	var lines []accdomain.CreateLineInput

	if net.IsPositive() {
		// سود: Dr Current P/L  Cr Retained
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: currentPL.ID, Description: "بستن سود سال " + fy.Name,
			Debit: net, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: retained.ID, Description: "انتقال به سود انباشته — سال " + fy.Name,
			Debit: decimal.Zero, Credit: net,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	} else {
		// زیان: Dr Retained  Cr Current P/L
		amt := net.Neg()
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: retained.ID, Description: "ثبت زیان سال " + fy.Name + " در حساب انباشته",
			Debit: amt, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: currentPL.ID, Description: "بستن زیان سال " + fy.Name,
			Debit: decimal.Zero, Credit: amt,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	}

	entry, err := e.postEntry(ctx, tenantID, fy, userID, lines,
		"انتقال سود/زیان به انباشته — سال "+fy.Name,
		"CLOSING-PL-"+fy.Name,
	)
	if err != nil {
		return nil, err
	}

	if err := e.fiscalYears.SetClosingProfitLossEntry(ctx, tenantID, fyID, entry.ID); err != nil {
		return nil, err
	}

	return entry, nil
}

// ── Step 3: Close Balance Sheet Accounts ────────────────────────────
//
// بستن همه‌ی حساب‌های ترازنامه‌ای (asset, liability, equity) به حساب «اختتامیه»
//
// منطق:
//   هر حساب asset (debit balance): Cr Asset، Dr Closing
//   هر حساب liability/equity (credit balance): Dr L/E، Cr Closing
//
// نتیجه:
//   حساب Closing با مانده‌ی debit و credit برابر (به دلیل معادله حسابداری)

func (e *Engine) CloseBalanceSheet(
	ctx context.Context,
	tenantID, fyID, userID uuid.UUID,
) (*accdomain.JournalEntry, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}
	if !fy.IsProfitLossTransferred() {
		return nil, apperror.New("PRECONDITION_FAILED",
			"ابتدا باید سود/زیان به انباشته منتقل شود", 400)
	}
	if fy.IsBalanceSheetClosed() {
		return nil, apperror.New("ALREADY_CLOSED_BS",
			"سند اختتامیه قبلاً صادر شده", 409)
	}

	closing, err := e.resolveAccount(ctx, tenantID, AccCodeClosingBalance, "حساب اختتامیه")
	if err != nil {
		return nil, err
	}
	opening, err := e.resolveAccount(ctx, tenantID, AccCodeOpeningBalance, "تراز افتتاحیه")
	if err != nil {
		return nil, err
	}

	endDate := fy.EndDate
	rows, err := e.reports.AccountBalances(ctx, accdomain.ReportFilter{
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		ToDate:          &endDate,
		IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	var lines []accdomain.CreateLineInput
	totalDebit := decimal.Zero
	totalCredit := decimal.Zero

	for _, row := range rows {
		// حساب‌های منتقل‌شونده (ترازنامه‌ای، کنترلی، انتظامی)، و خود حساب‌های
		// تراز اختتامیه/افتتاحیه نه
		if !row.AccountType.IsCarriedForward() || row.AccountID == opening.ID {
			continue
		}
		if row.AccountID == closing.ID {
			continue
		}

		debit := row.OpeningDebit.Add(row.PeriodDebit)
		credit := row.OpeningCredit.Add(row.PeriodCredit)
		net := debit.Sub(credit)

		if net.IsZero() {
			continue
		}

		desc := "بستن حساب " + row.AccountName + " — اختتامیه " + fy.Name

		if net.IsPositive() {
			// مانده debit (asset) → برای بستن، Cr account و Dr closing
			lines = append(lines, accdomain.CreateLineInput{
				AccountID: row.AccountID, Description: desc,
				Debit: decimal.Zero, Credit: net,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
			})
			totalDebit = totalDebit.Add(net)
		} else {
			amt := net.Neg()
			lines = append(lines, accdomain.CreateLineInput{
				AccountID: row.AccountID, Description: desc,
				Debit: amt, Credit: decimal.Zero,
				CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
			})
			totalCredit = totalCredit.Add(amt)
		}
	}

	if len(lines) == 0 {
		return nil, apperror.New("NO_BS_BALANCES",
			"هیچ حساب ترازنامه‌ای مانده ندارد", 400)
	}

	// Closing account
	if totalDebit.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: closing.ID, Description: "حساب اختتامیه — جمع مانده‌های بدهکار",
			Debit: totalDebit, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	}
	if totalCredit.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: closing.ID, Description: "حساب اختتامیه — جمع مانده‌های بستانکار",
			Debit: decimal.Zero, Credit: totalCredit,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	}

	entry, err := e.postEntry(ctx, tenantID, fy, userID, lines,
		"سند اختتامیه — سال "+fy.Name,
		"CLOSING-BS-"+fy.Name,
	)
	if err != nil {
		return nil, err
	}

	if err := e.fiscalYears.SetClosingBalanceSheetEntry(ctx, tenantID, fyID, entry.ID); err != nil {
		return nil, err
	}

	// Now mark FY as fully closed
	if err := e.fiscalYears.UpdateStatus(ctx, tenantID, fyID, accdomain.FYClosed, userID); err != nil {
		return nil, err
	}

	return entry, nil
}

// ── Step 4: Create Opening Entry for Next Fiscal Year ───────────────
//
// منطق:
//   معکوس سند اختتامیه — همان مانده‌ها به‌عنوان مانده ابتدای دوره ثبت می‌شوند
//   ولی در «سال مالی بعد»، در تاریخ شروع آن سال
//
//   Dr Asset (مساوی مانده‌ی پایان سال قبل)
//   Cr Liability/Equity (مساوی مانده‌ی پایان سال قبل)
//   Cr/Dr Opening Account (به‌جای closing) برای موازنه

func (e *Engine) CreateOpeningEntry(
	ctx context.Context,
	tenantID, closedFYID, nextFYID, userID uuid.UUID,
) (*accdomain.JournalEntry, error) {
	closedFY, err := e.fiscalYears.GetByID(ctx, tenantID, closedFYID)
	if err != nil {
		return nil, err
	}
	if !closedFY.IsBalanceSheetClosed() {
		return nil, apperror.New("PRECONDITION_FAILED",
			"سال مالی منبع باید سند اختتامیه داشته باشد", 400)
	}

	nextFY, err := e.fiscalYears.GetByID(ctx, tenantID, nextFYID)
	if err != nil {
		return nil, err
	}
	if !nextFY.IsOpen() {
		return nil, apperror.New("INVALID_STATE",
			"سال مالی مقصد باید در حالت باز باشد", 400)
	}
	if nextFY.OpeningEntryID != nil {
		return nil, apperror.New("ALREADY_HAS_OPENING",
			"سال مالی مقصد قبلاً سند افتتاحیه دارد", 409)
	}

	opening, err := e.resolveAccount(ctx, tenantID, AccCodeOpeningBalance, "حساب افتتاحیه")
	if err != nil {
		return nil, err
	}
	closingAcc, _ := e.accounts.GetByCode(ctx, tenantID, AccCodeClosingBalance)

	// سند افتتاحیه = قرینه‌ی سند اختتامیه (همان کاری که سپیدار می‌کند).
	//
	// قبلاً مانده‌ها از گزارش مانده‌ی حساب‌های سال بسته‌شده خوانده می‌شد — ولی
	// پیش‌شرط همین تابع وجود سند اختتامیه است و آن سند همه‌ی مانده‌ها را صفر
	// کرده؛ پس نتیجه همیشه «هیچ مانده‌ای برای انتقال نیست» بود. قرینه‌ی سند
	// اختتامیه دقیقاً همان مانده‌های پیش از بستن است، و اگر اختتامیه روزی به
	// تفکیک تفصیلی ثبت شود، افتتاحیه هم خودکار همان را دنبال می‌کند.
	if closedFY.ClosingBalanceSheetEntryID == nil {
		return nil, apperror.New("PRECONDITION_FAILED", "سند اختتامیه‌ی سال مالی منبع پیدا نشد", 400)
	}
	closingEntry, err := e.journals.GetByID(ctx, tenantID, *closedFY.ClosingBalanceSheetEntryID)
	if err != nil {
		return nil, err
	}

	var lines []accdomain.CreateLineInput
	totalDebit := decimal.Zero
	totalCredit := decimal.Zero

	for _, l := range closingEntry.Lines {
		// خود حساب‌های تراز اختتامیه/افتتاحیه منتقل نمی‌شوند
		if l.AccountID == opening.ID || (closingAcc != nil && l.AccountID == closingAcc.ID) {
			continue
		}
		if l.Debit.IsZero() && l.Credit.IsZero() {
			continue
		}
		tafIDs := make([]uuid.UUID, 0, len(l.Tafsilis))
		for _, t := range l.Tafsilis {
			tafIDs = append(tafIDs, t.TafsiliID)
		}
		// قرینه: بستانکارِ اختتامیه → بدهکارِ افتتاحیه، و برعکس
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   l.AccountID,
			Description: "افتتاحیه — سال " + nextFY.Name,
			Debit:       l.Credit, Credit: l.Debit,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
			TafsiliIDs: tafIDs,
		})
		totalDebit = totalDebit.Add(l.Credit)
		totalCredit = totalCredit.Add(l.Debit)
	}

	if len(lines) == 0 {
		return nil, apperror.New("NO_BALANCES",
			"هیچ مانده‌ای برای انتقال نیست", 400)
	}

	// Opening account — موازنه
	if totalDebit.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: opening.ID, Description: "حساب افتتاحیه — جمع بستانکار",
			Debit: decimal.Zero, Credit: totalDebit,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	}
	if totalCredit.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID: opening.ID, Description: "حساب افتتاحیه — جمع بدهکار",
			Debit: totalCredit, Credit: decimal.Zero,
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
	}

	// Post in NEXT fiscal year at its start date
	entry, err := e.postEntryWithDate(ctx, tenantID, nextFY, userID, lines,
		"سند افتتاحیه — سال "+nextFY.Name+" (مانده‌های سال "+closedFY.Name+")",
		"OPENING-"+nextFY.Name,
		nextFY.StartDate,
	)
	if err != nil {
		return nil, err
	}

	if err := e.fiscalYears.SetOpeningEntry(ctx, tenantID, nextFYID, entry.ID); err != nil {
		return nil, err
	}

	return entry, nil
}

// ── Helpers ────────────────────────────────────────────────────────

func (e *Engine) postEntry(
	ctx context.Context,
	tenantID uuid.UUID, fy *accdomain.FiscalYear,
	userID uuid.UUID,
	lines []accdomain.CreateLineInput,
	description, reference string,
) (*accdomain.JournalEntry, error) {
	return e.postEntryWithDate(ctx, tenantID, fy, userID, lines, description, reference, fy.EndDate)
}

func (e *Engine) postEntryWithDate(
	ctx context.Context,
	tenantID uuid.UUID, fy *accdomain.FiscalYear,
	userID uuid.UUID,
	lines []accdomain.CreateLineInput,
	description, reference string,
	entryDate time.Time,
) (*accdomain.JournalEntry, error) {
	source := accdomain.SourceClosing
	if entryDate.Equal(fy.StartDate) {
		source = accdomain.SourceOpening
	}
	input := &accdomain.CreateJournalInput{
		TenantID:        tenantID,
		FiscalYearID:    fy.ID,
		EntryDate:       entryDate,
		Description:     description,
		ReferenceNumber: reference,
		Source:          source,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"خطا در ایجاد سند: "+err.Error(), 500)
	}

	// Auto-promote and post final
	if err := e.promoteTemp.Execute(ctx, tenantID, entry.ID, userID); err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"خطا در ارتقا به موقت: "+err.Error(), 500)
	}
	if err := e.postFinal.Execute(ctx, tenantID, entry.ID, userID); err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"خطا در قطعی‌سازی: "+err.Error(), 500)
	}

	// Reload to get final status
	finalEntry, err := e.journals.GetByID(ctx, tenantID, entry.ID)
	if err != nil {
		return entry, nil // fallback
	}
	return finalEntry, nil
}

// resolveAccount — جستجو یا ایجاد یک system account
func (e *Engine) resolveAccount(
	ctx context.Context,
	tenantID uuid.UUID,
	code, name string,
) (*accdomain.LedgerAccount, error) {
	// ساخت خودکار عمداً حذف شد: حسابی که اینجا ساخته می‌شد ریشه‌ای و بیرون از
	// کدینگ چهارسطحی بود. این حساب‌ها در کدینگ پیش‌فرض (rsv) هستند؛ اگر کاربر
	// حذفشان کرده باشد، باید آگاهانه دوباره تعریفشان کند.
	acc, err := e.accounts.GetByCode(ctx, tenantID, code)
	if err != nil || acc == nil {
		return nil, apperror.New("MISSING_SYSTEM_ACCOUNT",
			fmt.Sprintf("معین «%s» با کد %s در سرفصل‌ها نیست. آن را در سرفصل‌های حسابداری با همین کد تعریف کنید و دوباره تلاش کنید", name, code), 400)
	}
	if !acc.IsPostable {
		return nil, apperror.New("SYSTEM_ACCOUNT_NOT_POSTABLE",
			fmt.Sprintf("سرفصل %s (%s) معین قابل ثبت نیست", name, code), 400)
	}
	return acc, nil
}

// ── Preview Methods ────────────────────────────────────────────
// نمایش پیش‌نمایش سند بدون ثبت آن — برای تأیید کاربر قبل از اجرا

type ClosingPreviewLine struct {
	AccountID   uuid.UUID
	AccountCode string
	AccountName string
	Description string
	Debit       decimal.Decimal
	Credit      decimal.Decimal
}

type ClosingPreview struct {
	Step        string // re | pl | bs | opening
	Description string
	Lines       []*ClosingPreviewLine
	TotalDebit  decimal.Decimal
	TotalCredit decimal.Decimal
	NetEffect   string // توضیح اضافه (مثلاً "سود سال: 1,000,000")
}

// PreviewCloseRevenueExpense — پیش‌نمایش سند بستن درآمد/هزینه
func (e *Engine) PreviewCloseRevenueExpense(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
) (*ClosingPreview, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}

	currentPL, err := e.resolveAccount(ctx, tenantID, AccCodeCurrentProfitLoss, "سود/زیان جاری")
	if err != nil {
		return nil, err
	}

	endDate := fy.EndDate
	rows, err := e.reports.AccountBalances(ctx, accdomain.ReportFilter{
		TenantID: tenantID, FiscalYearID: fyID, ToDate: &endDate, IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	preview := &ClosingPreview{Step: "re", Description: "سند بستن حساب‌های موقت — " + fy.Name}
	totalRev := decimal.Zero
	totalExp := decimal.Zero

	for _, row := range rows {
		if !row.AccountType.IsIncomeStatement() {
			continue
		}
		debit := row.OpeningDebit.Add(row.PeriodDebit)
		credit := row.OpeningCredit.Add(row.PeriodCredit)
		net := debit.Sub(credit)
		if net.IsZero() {
			continue
		}

		line := &ClosingPreviewLine{
			AccountID: row.AccountID, AccountCode: row.AccountCode, AccountName: row.AccountName,
		}

		if net.IsPositive() {
			line.Description = "بستن مانده بدهکار " + row.AccountName
			line.Credit = net
			totalExp = totalExp.Add(net)
		} else {
			line.Description = "بستن مانده بستانکار " + row.AccountName
			line.Debit = net.Neg()
			totalRev = totalRev.Add(net.Neg())
		}
		preview.Lines = append(preview.Lines, line)
	}

	netProfit := totalRev.Sub(totalExp)
	plLine := &ClosingPreviewLine{
		AccountID: currentPL.ID, AccountCode: currentPL.Code, AccountName: currentPL.Name,
	}
	if netProfit.IsPositive() {
		plLine.Description = "سود سال — ثبت در حساب سود/زیان جاری"
		plLine.Credit = netProfit
		preview.NetEffect = "سود سال: " + netProfit.StringFixed(0)
	} else if netProfit.IsNegative() {
		plLine.Description = "زیان سال — ثبت در حساب سود/زیان جاری"
		plLine.Debit = netProfit.Neg()
		preview.NetEffect = "زیان سال: " + netProfit.Neg().StringFixed(0)
	} else {
		preview.NetEffect = "سود/زیان صفر"
	}
	if !netProfit.IsZero() {
		preview.Lines = append(preview.Lines, plLine)
	}

	for _, l := range preview.Lines {
		preview.TotalDebit = preview.TotalDebit.Add(l.Debit)
		preview.TotalCredit = preview.TotalCredit.Add(l.Credit)
	}

	return preview, nil
}

// PreviewTransferProfitLoss
func (e *Engine) PreviewTransferProfitLoss(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
) (*ClosingPreview, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}

	currentPL, _ := e.accounts.GetByCode(ctx, tenantID, AccCodeCurrentProfitLoss)
	retained, _ := e.accounts.GetByCode(ctx, tenantID, AccCodeRetainedEarnings)
	if currentPL == nil || retained == nil {
		return nil, apperror.New("MISSING_SYSTEM_ACCOUNT", "حساب‌های سیستمی سود/زیان جاری یا انباشته یافت نشد", 400)
	}

	endDate := fy.EndDate
	rows, err := e.reports.AccountBalances(ctx, accdomain.ReportFilter{
		TenantID: tenantID, FiscalYearID: fyID, ToDate: &endDate, IncludeNonFinal: false,
	}, &currentPL.ID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	preview := &ClosingPreview{Step: "pl", Description: "انتقال سود/زیان به انباشته — " + fy.Name}

	if len(rows) == 0 {
		preview.NetEffect = "حساب سود/زیان جاری مانده ندارد"
		return preview, nil
	}
	row := rows[0]
	net := row.OpeningCredit.Add(row.PeriodCredit).Sub(row.OpeningDebit.Add(row.PeriodDebit))

	if net.IsPositive() {
		preview.Lines = []*ClosingPreviewLine{
			{AccountID: currentPL.ID, AccountCode: currentPL.Code, AccountName: currentPL.Name, Description: "بستن سود جاری", Debit: net},
			{AccountID: retained.ID, AccountCode: retained.Code, AccountName: retained.Name, Description: "افزایش سود انباشته", Credit: net},
		}
		preview.NetEffect = "افزایش سود انباشته: " + net.StringFixed(0)
	} else if net.IsNegative() {
		amt := net.Neg()
		preview.Lines = []*ClosingPreviewLine{
			{AccountID: retained.ID, AccountCode: retained.Code, AccountName: retained.Name, Description: "کاهش سود انباشته (ثبت زیان)", Debit: amt},
			{AccountID: currentPL.ID, AccountCode: currentPL.Code, AccountName: currentPL.Name, Description: "بستن زیان جاری", Credit: amt},
		}
		preview.NetEffect = "کاهش سود انباشته (زیان): " + amt.StringFixed(0)
	} else {
		preview.NetEffect = "حساب سود/زیان جاری مانده ندارد"
	}

	for _, l := range preview.Lines {
		preview.TotalDebit = preview.TotalDebit.Add(l.Debit)
		preview.TotalCredit = preview.TotalCredit.Add(l.Credit)
	}
	return preview, nil
}

// PreviewCloseBalanceSheet
func (e *Engine) PreviewCloseBalanceSheet(
	ctx context.Context,
	tenantID, fyID uuid.UUID,
) (*ClosingPreview, error) {
	fy, err := e.fiscalYears.GetByID(ctx, tenantID, fyID)
	if err != nil {
		return nil, err
	}

	closing, _ := e.accounts.GetByCode(ctx, tenantID, AccCodeClosingBalance)
	opening, _ := e.accounts.GetByCode(ctx, tenantID, AccCodeOpeningBalance)
	if closing == nil {
		return nil, apperror.New("MISSING_SYSTEM_ACCOUNT", "حساب اختتامیه یافت نشد", 400)
	}

	endDate := fy.EndDate
	rows, err := e.reports.AccountBalances(ctx, accdomain.ReportFilter{
		TenantID: tenantID, FiscalYearID: fyID, ToDate: &endDate, IncludeNonFinal: false,
	}, nil)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	preview := &ClosingPreview{Step: "bs", Description: "سند اختتامیه — " + fy.Name}
	totalD := decimal.Zero
	totalC := decimal.Zero

	for _, row := range rows {
		if !row.AccountType.IsCarriedForward() {
			continue
		}
		if row.AccountID == closing.ID || (opening != nil && row.AccountID == opening.ID) {
			continue
		}
		debit := row.OpeningDebit.Add(row.PeriodDebit)
		credit := row.OpeningCredit.Add(row.PeriodCredit)
		net := debit.Sub(credit)
		if net.IsZero() {
			continue
		}
		line := &ClosingPreviewLine{
			AccountID: row.AccountID, AccountCode: row.AccountCode, AccountName: row.AccountName,
		}
		if net.IsPositive() {
			line.Description = "بستن مانده بدهکار " + row.AccountName
			line.Credit = net
			totalD = totalD.Add(net)
		} else {
			line.Description = "بستن مانده بستانکار " + row.AccountName
			line.Debit = net.Neg()
			totalC = totalC.Add(net.Neg())
		}
		preview.Lines = append(preview.Lines, line)
	}
	if totalD.IsPositive() {
		preview.Lines = append(preview.Lines, &ClosingPreviewLine{
			AccountID: closing.ID, AccountCode: closing.Code, AccountName: closing.Name,
			Description: "حساب اختتامیه — مجموع مانده‌های بدهکار",
			Debit:       totalD,
		})
	}
	if totalC.IsPositive() {
		preview.Lines = append(preview.Lines, &ClosingPreviewLine{
			AccountID: closing.ID, AccountCode: closing.Code, AccountName: closing.Name,
			Description: "حساب اختتامیه — مجموع مانده‌های بستانکار",
			Credit:      totalC,
		})
	}
	for _, l := range preview.Lines {
		preview.TotalDebit = preview.TotalDebit.Add(l.Debit)
		preview.TotalCredit = preview.TotalCredit.Add(l.Credit)
	}
	preview.NetEffect = "تعداد حساب‌های دارای مانده: " + fmt.Sprint(len(preview.Lines))
	return preview, nil
}

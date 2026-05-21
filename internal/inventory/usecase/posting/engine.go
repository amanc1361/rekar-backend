// Package posting — اتصال خودکار سند انبار به سند حسابداری
//
// منطق کلی:
// هر سند انبار که "قطعی" می‌شود، یک سند حسابداری متناظر تولید می‌کند که
// به صورت خودکار بدهکار/بستانکار حساب‌ها را با مبالغ درست تنظیم می‌کند.
//
// نگاشت سند انبار → ردیف‌های حسابداری (Posting Rules):
//
//   1. رسید خرید (receipt):
//      Dr  موجودی کالا       (qty × unit_cost)
//      Cr  حساب‌های پرداختنی / صندوق
//
//   2. حواله فروش (issue):
//      Dr  بهای تمام‌شده کالای فروش‌رفته  (qty × avg_cost)
//      Dr  حساب‌های دریافتنی / صندوق     (qty × sale_price) — در آینده
//      Cr  موجودی کالا
//      Cr  درآمد فروش                  — در آینده
//      (نکته: در فاز فعلی فقط COGS سمت موجودی را ثبت می‌کنیم.
//       درآمد فروش در ماژول فروش که فاکتور دارد ثبت خواهد شد.)
//
//   3. انتقال بین انبار (transfer):
//      هیچ سند حسابداری ندارد (همان کالا، همان مبلغ، حساب موجودی نمی‌تغییرد)
//      اگر بخواهیم دقیق‌تر باشیم: Dr/Cr موجودی (به دو بُعد انبار)
//
//   4. تعدیل افزایشی (adjustment_in):
//      Dr  موجودی کالا
//      Cr  مازاد انبارگردانی (درآمد)
//
//   5. تعدیل کاهشی (adjustment_out):
//      Dr  کسری انبارگردانی (هزینه)
//      Cr  موجودی کالا
//
//   6. برگشت از فروش (return_in):
//      عکس issue
//
//   7. برگشت به تأمین‌کننده (return_out):
//      عکس receipt
//
//   8. موجودی آغازین (opening):
//      Dr  موجودی کالا
//      Cr  حقوق صاحبان سرمایه (سرمایه آغازین) — یا حساب پیش‌فرض
package posting

import (
	"context"
	"strings"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// PostingEngine — ساخت سند حسابداری از یک سند انبار قطعی‌شده
type PostingEngine struct {
	settings     invdomain.SettingsRepository
	products     invdomain.ProductRepository
	createDraft  *accjournal.CreateDraftUseCase
	promoteTemp  *accjournal.PromoteToTempUseCase
	postFinal    *accjournal.PostFinalUseCase
	reverseEntry *accjournal.ReverseEntryUseCase
}

func NewPostingEngine(
	settings invdomain.SettingsRepository,
	products invdomain.ProductRepository,
	createDraft *accjournal.CreateDraftUseCase,
	promoteTemp *accjournal.PromoteToTempUseCase,
	postFinal *accjournal.PostFinalUseCase,
	reverseEntry *accjournal.ReverseEntryUseCase,
) *PostingEngine {
	return &PostingEngine{
		settings: settings, products: products,
		createDraft: createDraft, promoteTemp: promoteTemp,
		postFinal: postFinal, reverseEntry: reverseEntry,
	}
}

// PostDocument — تولید سند حسابداری برای سند انبار قطعی
//
// خروجی: ID سند حسابداری ساخته‌شده (بعداً به document.journal_entry_id اختصاص می‌یابد)
// اگر سند هیچ posting لازم نداشته باشد (مثل transfer)، nil برمی‌گرداند بدون خطا
func (e *PostingEngine) PostDocument(
	ctx context.Context,
	doc *invdomain.InventoryDocument,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	// Transfer هیچ سند مالی نمی‌سازد
	if doc.DocumentType == invdomain.InvDocTransfer {
		return nil, nil
	}

	// خواندن تنظیمات
	settings, err := e.settings.Get(ctx, doc.TenantID)
	if err != nil {
		return nil, err
	}

	// ساخت ردیف‌ها بسته به نوع سند
	lines, err := e.buildLines(ctx, doc, settings)
	if err != nil {
		return nil, err
	}
	if len(lines) == 0 {
		// سندی که هیچ line valid ندارد، posting لازم نیست
		return nil, nil
	}

	// ساخت description
	description := buildDescription(doc)

	// reference number — از سند انبار
	reference := doc.Reference
	if reference == "" {
		reference = "INV-" + doc.DocumentType.String() + "-" + intToStr(doc.DocumentNumber)
	}

	input := &accdomain.CreateJournalInput{
		TenantID:        doc.TenantID,
		FiscalYearID:    doc.FiscalYearID,
		EntryDate:       doc.DocumentDate,
		Description:     description,
		ReferenceNumber: reference,
		Source:          accdomain.SourceEvent,
		SourceRef:       &doc.ID,
		Lines:           lines,
	}

	// ۱. ساخت draft
	entry, err := e.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"failed to create journal entry: "+err.Error(), 500)
	}

	// ۲. در صورت AutoPostJournal: ارتقا به temp و سپس final
	if settings.AutoPostJournal {
		if err := e.promoteTemp.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
			return nil, apperror.New("POSTING_FAILED",
				"failed to promote journal to temp: "+err.Error(), 500)
		}
		if err := e.postFinal.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
			return nil, apperror.New("POSTING_FAILED",
				"failed to post journal as final: "+err.Error(), 500)
		}
	}

	return &entry.ID, nil
}

// ReverseDocument — معکوس کردن سند مالی هنگام void سند انبار
func (e *PostingEngine) ReverseDocument(
	ctx context.Context,
	doc *invdomain.InventoryDocument,
	userID uuid.UUID,
	reason string,
) (*uuid.UUID, error) {
	// اگر سند مالی نداشته باشد، چیزی برای معکوس کردن نیست
	if doc.JournalEntryID == nil {
		return nil, nil
	}

	reasonText := "ابطال سند انبار شماره " + intToStr(doc.DocumentNumber)
	if reason != "" {
		reasonText += " — " + reason
	}

	entry, err := e.reverseEntry.Execute(ctx, doc.TenantID, &accjournal.ReverseEntryInput{
		SourceEntryID: *doc.JournalEntryID,
		ReversalDate:  doc.DocumentDate, // یا time.Now() — ولی same-date عاقلانه‌تر است
		Reason:        reasonText,
	}, userID)
	if err != nil {
		return nil, apperror.New("REVERSAL_FAILED",
			"failed to create reversal journal entry: "+err.Error(), 500)
	}

	// سند معکوس را به temp و سپس final ارتقا می‌دهیم
	if err := e.promoteTemp.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
		return nil, apperror.New("REVERSAL_FAILED",
			"failed to promote reversal journal: "+err.Error(), 500)
	}
	if err := e.postFinal.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
		return nil, apperror.New("REVERSAL_FAILED",
			"failed to post reversal journal: "+err.Error(), 500)
	}

	return &entry.ID, nil
}

// ── Internal helpers ──────────────────────────────────────────────────

// buildLines — ساخت ردیف‌های journal بسته به نوع سند
func (e *PostingEngine) buildLines(
	ctx context.Context,
	doc *invdomain.InventoryDocument,
	settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	// محاسبه total و گروه‌بندی بر اساس حساب موجودی
	// (چون هر کالا می‌تواند حساب موجودی متفاوت داشته باشد)
	type accountTotal struct {
		AccountID uuid.UUID
		Amount    decimal.Decimal
	}

	switch doc.DocumentType {
	case invdomain.InvDocReceipt:
		return e.buildReceiptLines(ctx, doc, settings)
	case invdomain.InvDocIssue:
		return e.buildIssueLines(ctx, doc, settings)
	case invdomain.InvDocAdjustmentIn:
		return e.buildAdjustmentInLines(ctx, doc, settings)
	case invdomain.InvDocAdjustmentOut:
		return e.buildAdjustmentOutLines(ctx, doc, settings)
	case invdomain.InvDocReturnIn:
		// برگشت از فروش — عکس issue (موجودی Dr، COGS Cr)
		return e.buildReturnInLines(ctx, doc, settings)
	case invdomain.InvDocReturnOut:
		// برگشت به تأمین‌کننده — عکس receipt
		return e.buildReturnOutLines(ctx, doc, settings)
	case invdomain.InvDocOpening:
		return e.buildOpeningLines(ctx, doc, settings)
	}
	return nil, nil
}

// ── Receipt: Dr Inventory / Cr A/P (or Cash) ─────────────────────

func (e *PostingEngine) buildReceiptLines(
	ctx context.Context, doc *invdomain.InventoryDocument, settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	// تجمیع per inventory_account
	totals := map[uuid.UUID]decimal.Decimal{}
	for _, line := range doc.Lines {
		invAcc, err := e.resolveInventoryAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		totals[invAcc] = totals[invAcc].Add(line.TotalCost)
	}

	// طرف Dr
	result := make([]accdomain.CreateLineInput, 0, len(totals)+1)
	totalAmount := decimal.Zero
	for accID, amount := range totals {
		result = append(result, accdomain.CreateLineInput{
			AccountID:    accID,
			Description:  "ورود کالا — رسید #" + intToStr(doc.DocumentNumber),
			Debit:        amount,
			Credit:       decimal.Zero,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		})
		totalAmount = totalAmount.Add(amount)
	}

	// طرف Cr — A/P یا Cash
	counterpartyAcc := e.resolveCounterpartyAccount(doc, settings,
		settings.DefaultPurchasePayableAccountID, settings.DefaultCashAccountID)
	if counterpartyAcc == nil {
		return nil, apperror.New("MISSING_COUNTERPARTY_ACCOUNT",
			"no counterparty account: please set counterparty_account_id on document or configure default purchase payable / cash account in inventory settings", 400)
	}
	result = append(result, accdomain.CreateLineInput{
		AccountID:    *counterpartyAcc,
		Description:  "بدهی خرید — رسید #" + intToStr(doc.DocumentNumber),
		Debit:        decimal.Zero,
		Credit:       totalAmount,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	return result, nil
}

// ── Issue: Dr COGS / Cr Inventory ─────────────────────────────────

func (e *PostingEngine) buildIssueLines(
	ctx context.Context, doc *invdomain.InventoryDocument, settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	// per product, COGS account و inventory account ممکن است متفاوت باشد
	type pair struct {
		cogs, inv uuid.UUID
	}
	totals := map[pair]decimal.Decimal{}
	for _, line := range doc.Lines {
		invAcc, err := e.resolveInventoryAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		cogsAcc, err := e.resolveCOGSAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		k := pair{cogs: cogsAcc, inv: invAcc}
		totals[k] = totals[k].Add(line.TotalCost)
	}

	result := make([]accdomain.CreateLineInput, 0, len(totals)*2)
	for k, amount := range totals {
		// Dr COGS
		result = append(result, accdomain.CreateLineInput{
			AccountID:    k.cogs,
			Description:  "قیمت تمام‌شده — حواله #" + intToStr(doc.DocumentNumber),
			Debit:        amount,
			Credit:       decimal.Zero,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		})
		// Cr Inventory
		result = append(result, accdomain.CreateLineInput{
			AccountID:    k.inv,
			Description:  "خروج کالا — حواله #" + intToStr(doc.DocumentNumber),
			Debit:        decimal.Zero,
			Credit:       amount,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		})
	}
	return result, nil
}

// ── Adjustment In: Dr Inventory / Cr Inventory Gain ───────────────

func (e *PostingEngine) buildAdjustmentInLines(
	ctx context.Context, doc *invdomain.InventoryDocument, settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	totals := map[uuid.UUID]decimal.Decimal{}
	for _, line := range doc.Lines {
		invAcc, err := e.resolveInventoryAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		totals[invAcc] = totals[invAcc].Add(line.TotalCost)
	}

	if settings.DefaultInventoryGainAccountID == nil {
		return nil, apperror.New("MISSING_GAIN_ACCOUNT",
			"please configure default inventory gain account in inventory settings", 400)
	}

	result := make([]accdomain.CreateLineInput, 0, len(totals)+1)
	totalAmount := decimal.Zero
	for accID, amount := range totals {
		result = append(result, accdomain.CreateLineInput{
			AccountID: accID, Debit: amount, Credit: decimal.Zero,
			Description: "مازاد انبارگردانی — سند #" + intToStr(doc.DocumentNumber),
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
		totalAmount = totalAmount.Add(amount)
	}
	result = append(result, accdomain.CreateLineInput{
		AccountID: *settings.DefaultInventoryGainAccountID, Debit: decimal.Zero, Credit: totalAmount,
		Description: "درآمد مازاد — سند #" + intToStr(doc.DocumentNumber),
		CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
	})
	return result, nil
}

// ── Adjustment Out: Dr Inventory Loss / Cr Inventory ───────────────

func (e *PostingEngine) buildAdjustmentOutLines(
	ctx context.Context, doc *invdomain.InventoryDocument, settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	totals := map[uuid.UUID]decimal.Decimal{}
	for _, line := range doc.Lines {
		invAcc, err := e.resolveInventoryAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		totals[invAcc] = totals[invAcc].Add(line.TotalCost)
	}

	if settings.DefaultInventoryLossAccountID == nil {
		return nil, apperror.New("MISSING_LOSS_ACCOUNT",
			"please configure default inventory loss account in inventory settings", 400)
	}

	result := make([]accdomain.CreateLineInput, 0, len(totals)+1)
	totalAmount := decimal.Zero
	for accID, amount := range totals {
		result = append(result, accdomain.CreateLineInput{
			AccountID: accID, Debit: decimal.Zero, Credit: amount,
			Description: "کسری انبارگردانی — سند #" + intToStr(doc.DocumentNumber),
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
		totalAmount = totalAmount.Add(amount)
	}
	result = append(result, accdomain.CreateLineInput{
		AccountID: *settings.DefaultInventoryLossAccountID, Debit: totalAmount, Credit: decimal.Zero,
		Description: "هزینه کسری — سند #" + intToStr(doc.DocumentNumber),
		CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
	})
	return result, nil
}

// ── Return In: Dr Inventory / Cr A/R (or COGS reversal) ────────────

func (e *PostingEngine) buildReturnInLines(
	ctx context.Context, doc *invdomain.InventoryDocument, settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	// فعلاً مثل receipt رفتار می‌کند ولی طرف مقابل A/R است
	totals := map[uuid.UUID]decimal.Decimal{}
	for _, line := range doc.Lines {
		invAcc, err := e.resolveInventoryAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		totals[invAcc] = totals[invAcc].Add(line.TotalCost)
	}

	counterpartyAcc := e.resolveCounterpartyAccount(doc, settings,
		settings.DefaultSalesReceivableAccountID, settings.DefaultCashAccountID)
	if counterpartyAcc == nil {
		return nil, apperror.New("MISSING_COUNTERPARTY_ACCOUNT",
			"no counterparty account for return-in: please configure default sales receivable account", 400)
	}

	result := make([]accdomain.CreateLineInput, 0, len(totals)+1)
	totalAmount := decimal.Zero
	for accID, amount := range totals {
		result = append(result, accdomain.CreateLineInput{
			AccountID: accID, Debit: amount, Credit: decimal.Zero,
			Description: "برگشت از فروش — سند #" + intToStr(doc.DocumentNumber),
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
		totalAmount = totalAmount.Add(amount)
	}
	result = append(result, accdomain.CreateLineInput{
		AccountID: *counterpartyAcc, Debit: decimal.Zero, Credit: totalAmount,
		Description: "کاهش دریافتنی — برگشت #" + intToStr(doc.DocumentNumber),
		CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
	})
	return result, nil
}

// ── Return Out: Dr A/P / Cr Inventory ──────────────────────────────

func (e *PostingEngine) buildReturnOutLines(
	ctx context.Context, doc *invdomain.InventoryDocument, settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	totals := map[uuid.UUID]decimal.Decimal{}
	for _, line := range doc.Lines {
		invAcc, err := e.resolveInventoryAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		totals[invAcc] = totals[invAcc].Add(line.TotalCost)
	}

	counterpartyAcc := e.resolveCounterpartyAccount(doc, settings,
		settings.DefaultPurchasePayableAccountID, settings.DefaultCashAccountID)
	if counterpartyAcc == nil {
		return nil, apperror.New("MISSING_COUNTERPARTY_ACCOUNT",
			"no counterparty account for return-out", 400)
	}

	result := make([]accdomain.CreateLineInput, 0, len(totals)+1)
	totalAmount := decimal.Zero
	for accID, amount := range totals {
		result = append(result, accdomain.CreateLineInput{
			AccountID: accID, Debit: decimal.Zero, Credit: amount,
			Description: "برگشت به تأمین‌کننده — سند #" + intToStr(doc.DocumentNumber),
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
		totalAmount = totalAmount.Add(amount)
	}
	result = append(result, accdomain.CreateLineInput{
		AccountID: *counterpartyAcc, Debit: totalAmount, Credit: decimal.Zero,
		Description: "کاهش بدهی — برگشت #" + intToStr(doc.DocumentNumber),
		CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
	})
	return result, nil
}

// ── Opening: Dr Inventory / Cr Equity (or specified counterparty) ──

func (e *PostingEngine) buildOpeningLines(
	ctx context.Context, doc *invdomain.InventoryDocument, settings *invdomain.InventorySettings,
) ([]accdomain.CreateLineInput, error) {
	totals := map[uuid.UUID]decimal.Decimal{}
	for _, line := range doc.Lines {
		invAcc, err := e.resolveInventoryAccount(ctx, doc.TenantID, line.ProductID, settings)
		if err != nil {
			return nil, err
		}
		totals[invAcc] = totals[invAcc].Add(line.TotalCost)
	}

	// برای opening، counterparty باید مشخص شده باشد (معمولاً حساب سرمایه)
	if doc.CounterpartyAccountID == nil {
		return nil, apperror.New("MISSING_COUNTERPARTY_ACCOUNT",
			"opening documents require counterparty_account_id (typically equity / capital account)", 400)
	}

	result := make([]accdomain.CreateLineInput, 0, len(totals)+1)
	totalAmount := decimal.Zero
	for accID, amount := range totals {
		result = append(result, accdomain.CreateLineInput{
			AccountID: accID, Debit: amount, Credit: decimal.Zero,
			Description: "موجودی آغازین — سند #" + intToStr(doc.DocumentNumber),
			CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
		})
		totalAmount = totalAmount.Add(amount)
	}
	result = append(result, accdomain.CreateLineInput{
		AccountID: *doc.CounterpartyAccountID, Debit: decimal.Zero, Credit: totalAmount,
		Description: "موجودی آغازین — سرمایه",
		CurrencyCode: "IRR", FCAmount: decimal.Zero, ExchangeRate: decimal.NewFromInt(1),
	})
	return result, nil
}

// ── Account resolvers ─────────────────────────────────────────────────

// resolveInventoryAccount — حساب موجودی per product یا fallback
func (e *PostingEngine) resolveInventoryAccount(
	ctx context.Context, tenantID, productID uuid.UUID, settings *invdomain.InventorySettings,
) (uuid.UUID, error) {
	product, err := e.products.GetByID(ctx, tenantID, productID)
	if err != nil {
		return uuid.Nil, err
	}
	if product.InventoryAccountID != nil {
		return *product.InventoryAccountID, nil
	}
	if settings.DefaultInventoryAccountID != nil {
		return *settings.DefaultInventoryAccountID, nil
	}
	return uuid.Nil, apperror.New("MISSING_INVENTORY_ACCOUNT",
		"product '"+product.Name+"' has no inventory_account_id and no default is configured", 400)
}

// resolveCOGSAccount — حساب بهای تمام‌شده per product یا fallback
func (e *PostingEngine) resolveCOGSAccount(
	ctx context.Context, tenantID, productID uuid.UUID, settings *invdomain.InventorySettings,
) (uuid.UUID, error) {
	product, err := e.products.GetByID(ctx, tenantID, productID)
	if err != nil {
		return uuid.Nil, err
	}
	if product.COGSAccountID != nil {
		return *product.COGSAccountID, nil
	}
	if settings.DefaultCOGSAccountID != nil {
		return *settings.DefaultCOGSAccountID, nil
	}
	return uuid.Nil, apperror.New("MISSING_COGS_ACCOUNT",
		"product '"+product.Name+"' has no cogs_account_id and no default is configured", 400)
}

// resolveCounterpartyAccount — اول از doc.CounterpartyAccountID، سپس fallback به settings
func (e *PostingEngine) resolveCounterpartyAccount(
	doc *invdomain.InventoryDocument,
	settings *invdomain.InventorySettings,
	primaryFallback *uuid.UUID,
	secondaryFallback *uuid.UUID,
) *uuid.UUID {
	if doc.CounterpartyAccountID != nil {
		return doc.CounterpartyAccountID
	}
	if primaryFallback != nil {
		return primaryFallback
	}
	if secondaryFallback != nil {
		return secondaryFallback
	}
	return nil
}

// ── String helpers ────────────────────────────────────────────────────

func buildDescription(doc *invdomain.InventoryDocument) string {
	base := docTypeLabel(doc.DocumentType) + " شماره " + intToStr(doc.DocumentNumber)
	if doc.Description != "" {
		base += " — " + doc.Description
	}
	if doc.Reference != "" {
		base += " (مرجع: " + doc.Reference + ")"
	}
	return strings.TrimSpace(base)
}

func docTypeLabel(t invdomain.InvDocType) string {
	switch t {
	case invdomain.InvDocReceipt:
		return "رسید انبار"
	case invdomain.InvDocIssue:
		return "حواله انبار"
	case invdomain.InvDocTransfer:
		return "انتقال بین انبار"
	case invdomain.InvDocAdjustmentIn:
		return "مازاد انبارگردانی"
	case invdomain.InvDocAdjustmentOut:
		return "کسری انبارگردانی"
	case invdomain.InvDocReturnIn:
		return "برگشت از فروش"
	case invdomain.InvDocReturnOut:
		return "برگشت به تأمین‌کننده"
	case invdomain.InvDocOpening:
		return "موجودی آغازین"
	}
	return "سند انبار"
}

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

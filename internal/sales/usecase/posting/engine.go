// Package posting — تولید سند حسابداری از اسناد فروش
//
// منطق:
//
//	فاکتور فروش (Invoice):
//	  Dr  حساب‌های دریافتنی (مشتری)     total_amount
//	  Cr  درآمد فروش                    subtotal - discount
//	  Cr  مالیات بر فروش                tax_amount
//	  (تخفیف به‌صورت کاهش subtotal لحاظ می‌شود، نه ردیف جدا)
//	  در صورت تنظیم default_discount_account_id:
//	  Dr  هزینه‌ی تخفیف فروش            discount
//	  Cr  حساب‌های دریافتنی              discount (به‌جای کاهش subtotal)
//
//	برگشت از فروش (Return):
//	  عکس Invoice
//
//	پیش‌فاکتور (Quote) / سفارش (Order):
//	  هیچ سند مالی ندارند
//
//	دریافت (Payment):
//	  Dr  صندوق/بانک                    amount
//	  Cr  حساب‌های دریافتنی              amount
package posting

import (
	"context"
	"strings"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	salesdomain "github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type PostingEngine struct {
	settings     salesdomain.SettingsRepository
	customers    salesdomain.CustomerRepository
	createDraft  *accjournal.CreateDraftUseCase
	promoteTemp  *accjournal.PromoteToTempUseCase
	postFinal    *accjournal.PostFinalUseCase
	reverseEntry *accjournal.ReverseEntryUseCase

	accounts accdomain.AccountRepository
}

func NewPostingEngine(
	settings salesdomain.SettingsRepository,
	customers salesdomain.CustomerRepository,
	createDraft *accjournal.CreateDraftUseCase,
	promoteTemp *accjournal.PromoteToTempUseCase,
	postFinal *accjournal.PostFinalUseCase,
	reverseEntry *accjournal.ReverseEntryUseCase,
	accounts accdomain.AccountRepository,
) *PostingEngine {
	return &PostingEngine{
		settings: settings, customers: customers,
		createDraft: createDraft, promoteTemp: promoteTemp,
		postFinal: postFinal, reverseEntry: reverseEntry,
		accounts: accounts,
	}
}

// ── PostDocument — تولید سند مالی از سند فروش ───────────────────

func (e *PostingEngine) PostDocument(
	ctx context.Context,
	doc *salesdomain.SalesDocument,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	// quote و order سند مالی ندارند
	if doc.DocumentType == salesdomain.SalesDocQuote || doc.DocumentType == salesdomain.SalesDocOrder {
		return nil, nil
	}

	settings, err := e.settings.Get(ctx, doc.TenantID)
	if err != nil {
		return nil, err
	}

	// مشتری برای دریافت حساب دریافتنی
	customer, err := e.customers.GetByID(ctx, doc.TenantID, doc.CustomerID)
	if err != nil {
		return nil, err
	}

	receivableAcc := e.resolveReceivableAccount(customer, settings)
	if receivableAcc == nil {
		return nil, apperror.New("MISSING_RECEIVABLE_ACCOUNT",
			"حساب دریافتنی پیش‌فرض را در تنظیمات فروش یا برای مشتری تعریف کنید", 400)
	}

	if settings.DefaultRevenueAccountID == nil {
		return nil, apperror.New("MISSING_REVENUE_ACCOUNT",
			"لطفاً حساب درآمد پیش‌فرض را در تنظیمات فروش تعریف کنید", 400)
	}

	var lines []accdomain.CreateLineInput
	switch doc.DocumentType {
	case salesdomain.SalesDocInvoice:
		lines = e.buildInvoiceLines(doc, settings, *receivableAcc)
	case salesdomain.SalesDocReturn:
		lines = e.buildReturnLines(doc, settings, *receivableAcc)
	default:
		return nil, nil
	}

	description := buildDocDescription(doc)
	reference := "SALES-" + string(doc.DocumentType) + "-" + intToStr(doc.DocumentNumber)
	if doc.Reference != "" {
		reference = doc.Reference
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

	entry, err := e.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"failed to create journal entry: "+err.Error(), 500)
	}

	if settings.AutoPostJournal {
		if err := e.promoteTemp.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
			return nil, apperror.New("POSTING_FAILED", "promote to temp failed: "+err.Error(), 500)
		}
		if err := e.postFinal.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
			return nil, apperror.New("POSTING_FAILED", "post final failed: "+err.Error(), 500)
		}
	}

	return &entry.ID, nil
}

// buildInvoiceLines:
//
//	Dr  A/R         total_amount
//	Cr  Revenue     subtotal - discount
//	Cr  Tax         tax_amount
func (e *PostingEngine) buildInvoiceLines(
	doc *salesdomain.SalesDocument,
	settings *salesdomain.SalesSettings,
	receivableAcc uuid.UUID,
) []accdomain.CreateLineInput {
	netRevenue := doc.Subtotal.Sub(doc.DiscountAmount)
	desc := "فاکتور فروش شماره " + intToStr(doc.DocumentNumber)

	result := []accdomain.CreateLineInput{}

	// Dr A/R
	result = append(result, accdomain.CreateLineInput{
		AccountID:    receivableAcc,
		Description:  desc + " — حساب دریافتنی",
		Debit:        doc.TotalAmount,
		Credit:       decimal.Zero,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	// Cr Revenue
	result = append(result, accdomain.CreateLineInput{
		AccountID:    *settings.DefaultRevenueAccountID,
		Description:  desc + " — درآمد فروش",
		Debit:        decimal.Zero,
		Credit:       netRevenue,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	// Cr Tax Payable (if any tax)
	if doc.TaxAmount.GreaterThan(decimal.Zero) && settings.DefaultTaxPayableAccountID != nil {
		result = append(result, accdomain.CreateLineInput{
			AccountID:    *settings.DefaultTaxPayableAccountID,
			Description:  desc + " — مالیات بر فروش",
			Debit:        decimal.Zero,
			Credit:       doc.TaxAmount,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		})
	}

	return result
}

// buildReturnLines: عکس Invoice
func (e *PostingEngine) buildReturnLines(
	doc *salesdomain.SalesDocument,
	settings *salesdomain.SalesSettings,
	receivableAcc uuid.UUID,
) []accdomain.CreateLineInput {
	netRevenue := doc.Subtotal.Sub(doc.DiscountAmount)
	desc := "برگشت از فروش شماره " + intToStr(doc.DocumentNumber)

	result := []accdomain.CreateLineInput{}

	// Dr Revenue (reverse)
	result = append(result, accdomain.CreateLineInput{
		AccountID:    *settings.DefaultRevenueAccountID,
		Description:  desc + " — کاهش درآمد",
		Debit:        netRevenue,
		Credit:       decimal.Zero,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	// Dr Tax (reverse)
	if doc.TaxAmount.GreaterThan(decimal.Zero) && settings.DefaultTaxPayableAccountID != nil {
		result = append(result, accdomain.CreateLineInput{
			AccountID:    *settings.DefaultTaxPayableAccountID,
			Description:  desc + " — کاهش مالیات",
			Debit:        doc.TaxAmount,
			Credit:       decimal.Zero,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		})
	}

	// Cr A/R
	result = append(result, accdomain.CreateLineInput{
		AccountID:    receivableAcc,
		Description:  desc + " — کاهش دریافتنی",
		Debit:        decimal.Zero,
		Credit:       doc.TotalAmount,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	return result
}

// ── ReverseDocument — معکوس فاکتور هنگام void ──────────────────

func (e *PostingEngine) ReverseDocument(
	ctx context.Context,
	doc *salesdomain.SalesDocument,
	userID uuid.UUID,
	reason string,
) (*uuid.UUID, error) {
	if doc.JournalEntryID == nil {
		return nil, nil
	}
	reasonText := "ابطال " + getDocLabel(doc.DocumentType) + " شماره " + intToStr(doc.DocumentNumber)
	if reason != "" {
		reasonText += " — " + reason
	}
	entry, err := e.reverseEntry.Execute(ctx, doc.TenantID, &accjournal.ReverseEntryInput{
		SourceEntryID: *doc.JournalEntryID,
		ReversalDate:  doc.DocumentDate,
		Reason:        reasonText,
	}, userID)
	if err != nil {
		return nil, err
	}
	if err := e.promoteTemp.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	if err := e.postFinal.Execute(ctx, doc.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	return &entry.ID, nil
}

// ── PostPayment — ثبت دریافت ────────────────────────────────────
//
//	Dr  Cash/Bank   amount
//	Cr  A/R         amount
func (e *PostingEngine) PostPayment(
	ctx context.Context,
	p *salesdomain.SalesPayment,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	settings, err := e.settings.Get(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}

	customer, err := e.customers.GetByID(ctx, p.TenantID, p.CustomerID)
	if err != nil {
		return nil, err
	}

	receivableAcc := e.resolveReceivableAccount(customer, settings)
	if receivableAcc == nil {
		return nil, apperror.New("MISSING_RECEIVABLE_ACCOUNT",
			"لطفاً حساب دریافتنی پیش‌فرض را در تنظیمات فروش تعریف کنید", 400)
	}

	// Cash account: ابتدا از p.CashAccountID، سپس settings.DefaultCashAccountID
	cashAcc := p.CashAccountID
	if cashAcc == nil {
		cashAcc = settings.DefaultCashAccountID
	}
	if cashAcc == nil {
		return nil, apperror.New("MISSING_CASH_ACCOUNT",
			"حساب صندوق را روی پرداخت مشخص کنید یا پیش‌فرض را در تنظیمات فروش تعریف کنید", 400)
	}

	desc := "دریافت از مشتری — شماره " + intToStr(p.PaymentNumber)

	lines := []accdomain.CreateLineInput{
		{
			AccountID:    *cashAcc,
			Description:  desc + " — صندوق/بانک",
			Debit:        p.Amount,
			Credit:       decimal.Zero,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		},
		{
			AccountID:    *receivableAcc,
			Description:  desc + " — کاهش دریافتنی",
			Debit:        decimal.Zero,
			Credit:       p.Amount,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		},
	}

	input := &accdomain.CreateJournalInput{
		TenantID:        p.TenantID,
		FiscalYearID:    p.FiscalYearID,
		EntryDate:       p.PaymentDate,
		Description:     desc,
		ReferenceNumber: "PAY-" + intToStr(p.PaymentNumber),
		Source:          accdomain.SourceEvent,
		SourceRef:       &p.ID,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, apperror.New("POSTING_FAILED",
			"failed to create journal: "+err.Error(), 500)
	}

	if settings.AutoPostJournal {
		if err := e.promoteTemp.Execute(ctx, p.TenantID, entry.ID, userID); err != nil {
			return nil, apperror.New("POSTING_FAILED", "promote failed: "+err.Error(), 500)
		}
		if err := e.postFinal.Execute(ctx, p.TenantID, entry.ID, userID); err != nil {
			return nil, apperror.New("POSTING_FAILED", "post failed: "+err.Error(), 500)
		}
	}

	return &entry.ID, nil
}

// ReversePayment
func (e *PostingEngine) ReversePayment(
	ctx context.Context,
	p *salesdomain.SalesPayment,
	userID uuid.UUID,
	reason string,
) (*uuid.UUID, error) {
	if p.JournalEntryID == nil {
		return nil, nil
	}
	reasonText := "ابطال دریافت شماره " + intToStr(p.PaymentNumber)
	if reason != "" {
		reasonText += " — " + reason
	}
	entry, err := e.reverseEntry.Execute(ctx, p.TenantID, &accjournal.ReverseEntryInput{
		SourceEntryID: *p.JournalEntryID,
		ReversalDate:  p.PaymentDate,
		Reason:        reasonText,
	}, userID)
	if err != nil {
		return nil, err
	}
	if err := e.promoteTemp.Execute(ctx, p.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	if err := e.postFinal.Execute(ctx, p.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}
	return &entry.ID, nil
}

// ── Helpers ──────────────────────────────────────────────────────

func (e *PostingEngine) resolveReceivableAccount(
	c *salesdomain.Customer,
	settings *salesdomain.SalesSettings,
) *uuid.UUID {
	if c.ReceivableAccountID != nil {
		return c.ReceivableAccountID
	}
	return settings.DefaultReceivableAccountID
}

func buildDocDescription(doc *salesdomain.SalesDocument) string {
	base := getDocLabel(doc.DocumentType) + " شماره " + intToStr(doc.DocumentNumber)
	if doc.Description != "" {
		base += " — " + doc.Description
	}
	return strings.TrimSpace(base)
}

func getDocLabel(t salesdomain.SalesDocType) string {
	switch t {
	case salesdomain.SalesDocQuote:
		return "پیش‌فاکتور"
	case salesdomain.SalesDocOrder:
		return "سفارش فروش"
	case salesdomain.SalesDocInvoice:
		return "فاکتور فروش"
	case salesdomain.SalesDocReturn:
		return "برگشت از فروش"
	}
	return "سند فروش"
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

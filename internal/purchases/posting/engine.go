// Package posting — تولید سند حسابداری از اسناد خرید
//
// منطق:
//
//   فاکتور خرید (Invoice):
//     Dr  موجودی کالا (انبار)            subtotal - discount  [if inventory]
//     Dr  حساب خرید/هزینه                 subtotal - discount  [if no inventory]
//     Dr  مالیات بر خرید                  tax_amount  [if any]
//     Cr  حساب‌های پرداختنی (تامین‌کننده)   total_amount
//
//   برگشت از خرید (Return):
//     عکس Invoice
//
//   سفارش خرید (Order):
//     هیچ سند مالی ندارد
//
//   پرداخت (Payment):
//     Dr  حساب‌های پرداختنی              amount
//     Cr  صندوق/بانک                    amount
package posting

import (
	"context"
	"time"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	purchasesdomain "github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// InventoryAdapter — minimal interface from inventory module
type InventoryAdapter interface {
	CreateDocFromPurchase(ctx context.Context, doc *purchasesdomain.PurchaseDocument, userID uuid.UUID) (*uuid.UUID, error)
	ReverseDoc(ctx context.Context, tenantID, invDocID, userID uuid.UUID, reason string) error
}

type PostingEngine struct {
	settings     purchasesdomain.PurchasesSettingsRepository
	suppliers    purchasesdomain.SupplierRepository
	inventory    InventoryAdapter
	createDraft  *accjournal.CreateDraftUseCase
	promoteTemp  *accjournal.PromoteToTempUseCase
	postFinal    *accjournal.PostFinalUseCase
	reverseEntry *accjournal.ReverseEntryUseCase
}

func NewPostingEngine(
	settings purchasesdomain.PurchasesSettingsRepository,
	suppliers purchasesdomain.SupplierRepository,
	inventory InventoryAdapter,
	createDraft *accjournal.CreateDraftUseCase,
	promoteTemp *accjournal.PromoteToTempUseCase,
	postFinal *accjournal.PostFinalUseCase,
	reverseEntry *accjournal.ReverseEntryUseCase,
) *PostingEngine {
	return &PostingEngine{
		settings: settings, suppliers: suppliers, inventory: inventory,
		createDraft: createDraft, promoteTemp: promoteTemp,
		postFinal: postFinal, reverseEntry: reverseEntry,
	}
}

// PostDocument — تولید سند مالی + سند انبار از سند خرید
func (e *PostingEngine) PostDocument(
	ctx context.Context,
	doc *purchasesdomain.PurchaseDocument,
	userID uuid.UUID,
) (journalID *uuid.UUID, invDocID *uuid.UUID, err error) {
	// order doesn't post anything
	if doc.DocumentType == purchasesdomain.PurchaseDocOrder {
		return nil, nil, nil
	}

	settings, err := e.settings.Get(ctx, doc.TenantID)
	if err != nil {
		return nil, nil, err
	}

	supplier, err := e.suppliers.GetByID(ctx, doc.SupplierID, doc.TenantID)
	if err != nil {
		return nil, nil, err
	}

	payableAcc := e.resolvePayableAccount(supplier, settings)
	if payableAcc == nil {
		return nil, nil, apperror.New("MISSING_PAYABLE_ACCOUNT",
			"حساب پرداختنی پیش‌فرض را در تنظیمات خرید تنظیم کنید", 400)
	}
	if settings.DefaultPurchaseAccountID == nil {
		return nil, nil, apperror.New("MISSING_PURCHASE_ACCOUNT",
			"حساب خرید پیش‌فرض را در تنظیمات تنظیم کنید", 400)
	}

	// 1. Inventory document (for invoice only — return creates an issue instead)
	if e.inventory != nil && doc.WarehouseID != nil {
		invID, ierr := e.inventory.CreateDocFromPurchase(ctx, doc, userID)
		if ierr != nil {
			return nil, nil, apperror.New("INVENTORY_POSTING_FAILED",
				"خطا در ایجاد سند انبار: "+ierr.Error(), 500)
		}
		invDocID = invID
	}

	// 2. Accounting journal
	var lines []accdomain.CreateLineInput
	switch doc.DocumentType {
	case purchasesdomain.PurchaseDocInvoice:
		lines = e.buildInvoiceLines(doc, settings, *payableAcc)
	case purchasesdomain.PurchaseDocReturn:
		lines = e.buildReturnLines(doc, settings, *payableAcc)
	default:
		return nil, invDocID, nil
	}

	desc := buildDocDescription(doc)
	ref := "PURCHASE-" + string(doc.DocumentType) + "-" + strconv.Itoa(doc.DocumentNumber)
	if doc.Reference != "" {
		ref = doc.Reference
	}

	input := &accdomain.CreateJournalInput{
		TenantID:        doc.TenantID,
		FiscalYearID:    doc.FiscalYearID,
		EntryDate:       doc.DocumentDate,
		Description:     desc,
		ReferenceNumber: ref,
		Source:          accdomain.SourceEvent,
		SourceRef:       &doc.ID,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, input, userID)
	if err != nil {
		return nil, invDocID, apperror.New("POSTING_FAILED",
			"خطا در ایجاد سند مالی: "+err.Error(), 500)
	}
	journalID = &entry.ID

	return journalID, invDocID, nil
}

// ── Build Lines ────────────────────────────────────────────────

// buildInvoiceLines:
//   Dr  Purchase Acc (or Inventory)   subtotal - discount
//   Dr  Tax (if any)                  tax_amount
//   Cr  A/P                          total_amount
func (e *PostingEngine) buildInvoiceLines(
	doc *purchasesdomain.PurchaseDocument,
	settings *purchasesdomain.PurchasesSettings,
	payableAcc uuid.UUID,
) []accdomain.CreateLineInput {
	netCost := doc.Subtotal.Sub(doc.DiscountAmount)
	desc := "فاکتور خرید شماره " + strconv.Itoa(doc.DocumentNumber)

	result := []accdomain.CreateLineInput{}

	// Dr Purchase Account
	result = append(result, accdomain.CreateLineInput{
		AccountID:    *settings.DefaultPurchaseAccountID,
		Description:  desc + " — خرید",
		Debit:        netCost,
		Credit:       decimal.Zero,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	// Dr Tax Receivable (input tax)
	if doc.TaxAmount.GreaterThan(decimal.Zero) && settings.DefaultTaxAccountID != nil {
		result = append(result, accdomain.CreateLineInput{
			AccountID:    *settings.DefaultTaxAccountID,
			Description:  desc + " — مالیات بر خرید",
			Debit:        doc.TaxAmount,
			Credit:       decimal.Zero,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		})
	}

	// Cr A/P
	result = append(result, accdomain.CreateLineInput{
		AccountID:    payableAcc,
		Description:  desc + " — حساب پرداختنی",
		Debit:        decimal.Zero,
		Credit:       doc.TotalAmount,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	return result
}

// buildReturnLines: عکس Invoice
func (e *PostingEngine) buildReturnLines(
	doc *purchasesdomain.PurchaseDocument,
	settings *purchasesdomain.PurchasesSettings,
	payableAcc uuid.UUID,
) []accdomain.CreateLineInput {
	netCost := doc.Subtotal.Sub(doc.DiscountAmount)
	desc := "برگشت از خرید شماره " + strconv.Itoa(doc.DocumentNumber)

	result := []accdomain.CreateLineInput{}

	// Dr A/P (reverse)
	result = append(result, accdomain.CreateLineInput{
		AccountID:    payableAcc,
		Description:  desc + " — کاهش پرداختنی",
		Debit:        doc.TotalAmount,
		Credit:       decimal.Zero,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	// Cr Tax (reverse)
	if doc.TaxAmount.GreaterThan(decimal.Zero) && settings.DefaultTaxAccountID != nil {
		result = append(result, accdomain.CreateLineInput{
			AccountID:    *settings.DefaultTaxAccountID,
			Description:  desc + " — کاهش مالیات",
			Debit:        decimal.Zero,
			Credit:       doc.TaxAmount,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		})
	}

	// Cr Purchase
	result = append(result, accdomain.CreateLineInput{
		AccountID:    *settings.DefaultPurchaseAccountID,
		Description:  desc + " — کاهش خرید",
		Debit:        decimal.Zero,
		Credit:       netCost,
		CurrencyCode: "IRR",
		FCAmount:     decimal.Zero,
		ExchangeRate: decimal.NewFromInt(1),
	})

	return result
}

// ── ReverseDocument ────────────────────────────────────────────

func (e *PostingEngine) ReverseDocument(
	ctx context.Context,
	doc *purchasesdomain.PurchaseDocument,
	userID uuid.UUID,
	reason string,
) (*uuid.UUID, error) {
	// Reverse inventory document
	if doc.InventoryDocID != nil && e.inventory != nil {
		if err := e.inventory.ReverseDoc(ctx, doc.TenantID, *doc.InventoryDocID, userID, reason); err != nil {
			return nil, apperror.New("INVENTORY_REVERSE_FAILED",
				"خطا در ابطال سند انبار: "+err.Error(), 500)
		}
	}

	// Reverse journal
	if doc.JournalEntryID == nil {
		return nil, nil
	}
	reversal, err := e.reverseEntry.Execute(ctx, doc.TenantID,
		&accjournal.ReverseEntryInput{
			SourceEntryID: *doc.JournalEntryID,
			ReversalDate:  time.Now(),
			Reason:        reason,
		}, userID)
	if err != nil {
		return nil, apperror.New("REVERSE_FAILED",
			"خطا در ایجاد سند برگشت: "+err.Error(), 500)
	}
	return &reversal.ID, nil
}

// ── Payment Posting ────────────────────────────────────────────

func (e *PostingEngine) PostPayment(
	ctx context.Context,
	p *purchasesdomain.PurchasePayment,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	settings, err := e.settings.Get(ctx, p.TenantID)
	if err != nil {
		return nil, err
	}

	supplier, err := e.suppliers.GetByID(ctx, p.SupplierID, p.TenantID)
	if err != nil {
		return nil, err
	}

	payableAcc := e.resolvePayableAccount(supplier, settings)
	if payableAcc == nil {
		return nil, apperror.New("MISSING_PAYABLE_ACCOUNT",
			"حساب پرداختنی پیش‌فرض را تنظیم کنید", 400)
	}

	cashAcc := p.CashAccountID
	if cashAcc == nil {
		cashAcc = settings.DefaultCashAccountID
	}
	if cashAcc == nil {
		return nil, apperror.New("MISSING_CASH_ACCOUNT",
			"حساب صندوق/بانک پیش‌فرض را تنظیم کنید", 400)
	}

	desc := fmt.Sprintf("پرداخت به تامین‌کننده — شماره %d", p.PaymentNumber)
	ref := "PURCHASE-PAY-" + strconv.Itoa(p.PaymentNumber)
	if p.Reference != "" {
		ref = p.Reference
	}

	lines := []accdomain.CreateLineInput{
		// Dr A/P
		{
			AccountID:    *payableAcc,
			Description:  desc + " — کاهش پرداختنی",
			Debit:        p.Amount,
			Credit:       decimal.Zero,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		},
		// Cr Cash/Bank
		{
			AccountID:    *cashAcc,
			Description:  desc + " — خروج وجه",
			Debit:        decimal.Zero,
			Credit:       p.Amount,
			CurrencyCode: "IRR",
			FCAmount:     decimal.Zero,
			ExchangeRate: decimal.NewFromInt(1),
		},
	}

	entry, err := e.createDraft.Execute(ctx, &accdomain.CreateJournalInput{
		TenantID:        p.TenantID,
		FiscalYearID:    p.FiscalYearID,
		EntryDate:       p.PaymentDate,
		Description:     desc,
		ReferenceNumber: ref,
		Source:          accdomain.SourceEvent,
		SourceRef:       &p.ID,
		Lines:           lines,
	}, userID)
	if err != nil {
		return nil, apperror.New("PAYMENT_POSTING_FAILED",
			"خطا در ایجاد سند پرداخت: "+err.Error(), 500)
	}
	return &entry.ID, nil
}

func (e *PostingEngine) ReversePayment(
	ctx context.Context,
	p *purchasesdomain.PurchasePayment,
	userID uuid.UUID,
	reason string,
) (*uuid.UUID, error) {
	if p.JournalEntryID == nil {
		return nil, nil
	}
	reversal, err := e.reverseEntry.Execute(ctx, p.TenantID,
		&accjournal.ReverseEntryInput{
			SourceEntryID: *p.JournalEntryID,
			ReversalDate:  time.Now(),
			Reason:        reason,
		}, userID)
	if err != nil {
		return nil, apperror.New("REVERSE_FAILED",
			"خطا در ایجاد سند برگشت پرداخت: "+err.Error(), 500)
	}
	return &reversal.ID, nil
}

// ── Helpers ────────────────────────────────────────────────────

func (e *PostingEngine) resolvePayableAccount(
	s *purchasesdomain.Supplier,
	settings *purchasesdomain.PurchasesSettings,
) *uuid.UUID {
	if s.PayableAccountID != nil {
		return s.PayableAccountID
	}
	return settings.DefaultPayableAccountID
}

func buildDocDescription(doc *purchasesdomain.PurchaseDocument) string {
	parts := []string{}
	switch doc.DocumentType {
	case purchasesdomain.PurchaseDocInvoice:
		parts = append(parts, "فاکتور خرید")
	case purchasesdomain.PurchaseDocReturn:
		parts = append(parts, "برگشت از خرید")
	default:
		parts = append(parts, "سند خرید")
	}
	parts = append(parts, "شماره", strconv.Itoa(doc.DocumentNumber))
	if doc.Description != "" {
		parts = append(parts, "—", doc.Description)
	}
	return strings.Join(parts, " ")
}

// Package documents — مدیریت اسناد فروش
//
// چرخه‌ی فاکتور فروش هنگام Confirm:
//   1. ساخت حواله انبار (issue) خودکار → کاهش موجودی + سند COGS
//   2. ساخت سند حسابداری فروش: Dr A/R / Cr Revenue + Cr Tax Payable
package documents

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/sales/usecase/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// InventoryIntegration — interface برای ساخت حواله انبار از فاکتور
//
// این interface برای جلوگیری از circular dependency تعریف شده. پیاده‌سازی
// در container انجام می‌شود با wrapping ماژول انبار.
type InventoryIntegration interface {
	// CreateAndConfirmIssue — یک حواله انبار با نوع issue می‌سازد و قطعی می‌کند
	// خروجی: ID سند انبار
	CreateAndConfirmIssue(
		ctx context.Context,
		tenantID, fiscalYearID, warehouseID, customerID, userID uuid.UUID,
		documentDate string,
		reference string,
		lines []IssueLineInput,
	) (uuid.UUID, error)

	// ReverseIssue — سند انبار را void می‌کند (هنگام void فاکتور)
	ReverseIssue(ctx context.Context, tenantID, invDocID, userID uuid.UUID, reason string) error
}

type IssueLineInput struct {
	ProductID uuid.UUID
	Quantity  decimal.Decimal
}


// computeDocumentTotals — محاسبه‌ی همه‌ی sumها از روی lines + overall discount
//
// منطق:
//   line_subtotal       = quantity * unit_price
//   line_discount       = line_subtotal * discount_pct / 100  (یا discount_amount مستقیم)
//   line_after_discount = line_subtotal - line_discount
//   document_subtotal   = sum(line_subtotal)
//   line_discounts_total = sum(line_discount)
//
//   overall_discount = یا مقدار مستقیم، یا درصدی از (subtotal - line_discounts_total)
//
//   distributed_overall_discount per line = (line_after_discount / sum(line_after_discounts)) * overall_discount
//   final_line_after_discount = line_after_discount - distributed_overall
//   line_tax = final_line_after_discount * tax_rate / 100
//   line_total = final_line_after_discount + line_tax
//
//   document_total = sum(line_total)
//   document_discount_amount = line_discounts_total + overall_discount
func computeDocumentTotals(doc *domain.SalesDocument, in *domain.CreateSalesDocInput) {
	subtotal := decimal.Zero
	lineDiscTotal := decimal.Zero
	lineAfterDiscTotal := decimal.Zero

	// مرحله ۱: محاسبه‌ی subtotal و تخفیف ردیفی
	for _, lineIn := range in.Lines {
		ls := lineIn.Quantity.Mul(lineIn.UnitPrice)
		ld := lineIn.DiscountAmount
		if lineIn.DiscountPct.GreaterThan(decimal.Zero) {
			ld = ls.Mul(lineIn.DiscountPct).Div(decimal.NewFromInt(100)).Round(2)
		}
		subtotal = subtotal.Add(ls)
		lineDiscTotal = lineDiscTotal.Add(ld)
		lineAfterDiscTotal = lineAfterDiscTotal.Add(ls.Sub(ld))
	}

	// مرحله ۲: محاسبه‌ی overall discount
	overall := in.OverallDiscount
	if in.OverallDiscountPct.GreaterThan(decimal.Zero) {
		overall = lineAfterDiscTotal.Mul(in.OverallDiscountPct).Div(decimal.NewFromInt(100)).Round(2)
	}
	// محدود کردن overall به حداکثر lineAfterDiscTotal
	if overall.GreaterThan(lineAfterDiscTotal) {
		overall = lineAfterDiscTotal
	}

	// مرحله ۳: ساخت ردیف‌های نهایی با توزیع overall discount
	taxTotal := decimal.Zero
	docTotal := decimal.Zero
	doc.Lines = make([]*domain.SalesDocumentLine, 0, len(in.Lines))

	for i, lineIn := range in.Lines {
		ls := lineIn.Quantity.Mul(lineIn.UnitPrice)
		ld := lineIn.DiscountAmount
		if lineIn.DiscountPct.GreaterThan(decimal.Zero) {
			ld = ls.Mul(lineIn.DiscountPct).Div(decimal.NewFromInt(100)).Round(2)
		}
		lineAfterDisc := ls.Sub(ld)

		// سهم این ردیف از overall discount
		var lineOverallShare decimal.Decimal
		if !lineAfterDiscTotal.IsZero() {
			lineOverallShare = lineAfterDisc.Mul(overall).Div(lineAfterDiscTotal).Round(2)
		}
		finalAfterDisc := lineAfterDisc.Sub(lineOverallShare)

		lineTax := finalAfterDisc.Mul(lineIn.TaxRate).Div(decimal.NewFromInt(100)).Round(2)
		lineTotal := finalAfterDisc.Add(lineTax)

		// total discount per line = line discount + share of overall
		lineTotalDiscount := ld.Add(lineOverallShare)

		doc.Lines = append(doc.Lines, &domain.SalesDocumentLine{
			LineNo:         i + 1,
			ProductID:      lineIn.ProductID,
			Quantity:       lineIn.Quantity,
			UnitPrice:      lineIn.UnitPrice,
			DiscountPct:    lineIn.DiscountPct,
			DiscountAmount: lineTotalDiscount,
			TaxRate:        lineIn.TaxRate,
			TaxAmount:      lineTax,
			LineSubtotal:   ls,
			LineTotal:      lineTotal,
			Description:    strings.TrimSpace(lineIn.Description),
		})

		taxTotal = taxTotal.Add(lineTax)
		docTotal = docTotal.Add(lineTotal)
	}

	doc.Subtotal = subtotal
	doc.DiscountAmount = lineDiscTotal.Add(overall)
	doc.OverallDiscount = overall
	doc.OverallDiscountPct = in.OverallDiscountPct
	doc.TaxAmount = taxTotal
	doc.TotalAmount = docTotal
}

// CRUDUseCase
type CRUDUseCase struct {
	docs       domain.SalesDocumentRepository
	customers  domain.CustomerRepository
	settings   domain.SettingsRepository
	posting    *posting.PostingEngine
	inventory  InventoryIntegration
}

func NewCRUDUseCase(
	docs domain.SalesDocumentRepository,
	customers domain.CustomerRepository,
	settings domain.SettingsRepository,
	posting *posting.PostingEngine,
	inventory InventoryIntegration,
) *CRUDUseCase {
	return &CRUDUseCase{
		docs: docs, customers: customers, settings: settings,
		posting: posting, inventory: inventory,
	}
}

// ── Create / Update / Delete / Get / List ───────────────────────

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateSalesDocInput) (*domain.SalesDocument, error) {
	if err := uc.validateInput(ctx, in); err != nil {
		return nil, err
	}

	docNum, err := uc.docs.NextDocumentNumber(ctx, in.TenantID, in.FiscalYearID, in.DocumentType)
	if err != nil {
		return nil, err
	}

	doc := &domain.SalesDocument{
		TenantID:         in.TenantID,
		FiscalYearID:     in.FiscalYearID,
		DocumentType:     in.DocumentType,
		DocumentNumber:   docNum,
		Status:           domain.SalesStatusDraft,
		DocumentDate:     in.DocumentDate,
		DueDate:          in.DueDate,
		CustomerID:       in.CustomerID,
		WarehouseID:      in.WarehouseID,
		Reference:        strings.TrimSpace(in.Reference),
		Description:      strings.TrimSpace(in.Description),
		ParentDocumentID: in.ParentDocumentID,
		CreatedBy:        in.CreatedBy,
		Lines:            []*domain.SalesDocumentLine{},
	}

	computeDocumentTotals(doc, in)
	return uc.docs.Create(ctx, doc)
}

func (uc *CRUDUseCase) validateInput(ctx context.Context, in *domain.CreateSalesDocInput) error {
	if len(in.Lines) == 0 {
		return apperror.New("NO_LINES", "document must have at least one line", 400)
	}
	if in.CustomerID == uuid.Nil {
		return apperror.New("MISSING_CUSTOMER", "customer is required", 400)
	}
	_, err := uc.customers.GetByID(ctx, in.TenantID, in.CustomerID)
	if err != nil {
		return err
	}
	// برای فاکتور/برگشت، انبار اجباری
	if in.DocumentType == domain.SalesDocInvoice || in.DocumentType == domain.SalesDocReturn {
		if in.WarehouseID == nil {
			return apperror.New("MISSING_WAREHOUSE", "warehouse is required for invoice/return", 400)
		}
	}
	for _, line := range in.Lines {
		if line.Quantity.LessThanOrEqual(decimal.Zero) {
			return apperror.New("INVALID_QUANTITY", "quantity must be positive", 400)
		}
		if line.UnitPrice.LessThan(decimal.Zero) {
			return apperror.New("INVALID_PRICE", "unit price cannot be negative", 400)
		}
	}
	return nil
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.CreateSalesDocInput) (*domain.SalesDocument, error) {
	existing, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if existing.Status != domain.SalesStatusDraft {
		return nil, apperror.New("NOT_DRAFT", "only draft documents can be edited", 400)
	}
	if err := uc.validateInput(ctx, in); err != nil {
		return nil, err
	}

	existing.DocumentDate = in.DocumentDate
	existing.DueDate = in.DueDate
	existing.CustomerID = in.CustomerID
	existing.WarehouseID = in.WarehouseID
	existing.Reference = strings.TrimSpace(in.Reference)
	existing.Description = strings.TrimSpace(in.Description)
	existing.ParentDocumentID = in.ParentDocumentID

	// Rebuild lines + recalculate
	existing.Lines = nil
	computeDocumentTotals(existing, in)

	if err := uc.docs.Update(ctx, existing); err != nil {
		return nil, err
	}
	return uc.docs.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.docs.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesDocument, error) {
	return uc.docs.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListSalesDocOptions) ([]*domain.SalesDocument, error) {
	return uc.docs.List(ctx, tenantID, opts)
}

// ── Confirm ─────────────────────────────────────────────────────

func (uc *CRUDUseCase) Confirm(ctx context.Context, tenantID, id, userID uuid.UUID) (*domain.SalesDocument, error) {
	doc, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if doc.Status != domain.SalesStatusDraft {
		return nil, apperror.New("NOT_DRAFT", "only draft documents can be confirmed", 400)
	}

	settings, err := uc.settings.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// 1. برای invoice و return، حواله/رسید انبار خودکار بساز
	if uc.inventory != nil && settings.AutoCreateInventoryDoc {
		if doc.DocumentType == domain.SalesDocInvoice && doc.WarehouseID != nil {
			lines := make([]IssueLineInput, 0, len(doc.Lines))
			for _, l := range doc.Lines {
				lines = append(lines, IssueLineInput{ProductID: l.ProductID, Quantity: l.Quantity})
			}
			invDocID, err := uc.inventory.CreateAndConfirmIssue(
				ctx, tenantID, doc.FiscalYearID, *doc.WarehouseID,
				doc.CustomerID, userID,
				doc.DocumentDate.Format("2006-01-02"),
				"SALE-"+intToStr(doc.DocumentNumber),
				lines,
			)
			if err != nil {
				return nil, apperror.New("INVENTORY_FAILED",
					"failed to create inventory issue: "+err.Error(), 500)
			}
			if err := uc.docs.SetInventoryDocID(ctx, tenantID, id, invDocID); err != nil {
				return nil, err
			}
		}
	}

	// 2. تغییر status به confirmed
	if err := uc.docs.UpdateStatus(ctx, tenantID, id, domain.SalesStatusConfirmed, userID); err != nil {
		return nil, err
	}

	// 3. ساخت سند حسابداری
	if uc.posting != nil {
		// Re-load doc to get updated fields
		doc, _ = uc.docs.GetByID(ctx, tenantID, id)
		journalID, err := uc.posting.PostDocument(ctx, doc, userID)
		if err != nil {
			return nil, apperror.New("POSTING_FAILED",
				"document confirmed but failed to create journal entry: "+err.Error(), 500)
		}
		if journalID != nil {
			if err := uc.docs.SetJournalEntryID(ctx, tenantID, id, *journalID); err != nil {
				return nil, err
			}
		}
	}

	return uc.docs.GetByID(ctx, tenantID, id)
}

// ── Void ────────────────────────────────────────────────────────

func (uc *CRUDUseCase) Void(ctx context.Context, tenantID, id, userID uuid.UUID, reason string) error {
	doc, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if doc.Status != domain.SalesStatusConfirmed {
		return apperror.New("NOT_CONFIRMED", "only confirmed documents can be voided", 400)
	}

	// 1. معکوس کردن سند انبار
	if uc.inventory != nil && doc.InventoryDocID != nil {
		if err := uc.inventory.ReverseIssue(ctx, tenantID, *doc.InventoryDocID, userID, reason); err != nil {
			return apperror.New("INVENTORY_REVERSAL_FAILED",
				"failed to reverse inventory document: "+err.Error(), 500)
		}
	}

	// 2. معکوس کردن سند حسابداری
	if uc.posting != nil && doc.JournalEntryID != nil {
		reversalID, err := uc.posting.ReverseDocument(ctx, doc, userID, reason)
		if err != nil {
			return apperror.New("REVERSAL_FAILED", "failed to reverse journal: "+err.Error(), 500)
		}
		if reversalID != nil {
			if err := uc.docs.SetReversalJournalEntryID(ctx, tenantID, id, *reversalID); err != nil {
				return err
			}
		}
	}

	// 3. تغییر status
	return uc.docs.UpdateStatus(ctx, tenantID, id, domain.SalesStatusVoided, userID)
}

// ── CustomerBalance ──────────────────────────────────────────────

func (uc *CRUDUseCase) GetCustomerBalance(ctx context.Context, tenantID, customerID uuid.UUID) (string, string, error) {
	return uc.docs.GetCustomerBalance(ctx, tenantID, customerID)
}

// ── Helpers ──────────────────────────────────────────────────────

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

// ── ConvertToInvoice — تبدیل پیش‌فاکتور/سفارش به فاکتور ─────────────
//
// از روی یک سند quote یا order، یک سند invoice جدید به‌صورت draft می‌سازد
// با همان ردیف‌ها و قیمت‌ها. سند parent مرجع می‌شود.
func (uc *CRUDUseCase) ConvertToInvoice(
	ctx context.Context,
	tenantID, sourceID, userID uuid.UUID,
	warehouseID *uuid.UUID,
) (*domain.SalesDocument, error) {
	source, err := uc.docs.GetByID(ctx, tenantID, sourceID)
	if err != nil {
		return nil, err
	}
	if source.DocumentType != domain.SalesDocQuote && source.DocumentType != domain.SalesDocOrder {
		return nil, apperror.New("INVALID_SOURCE", "only quote or order can be converted to invoice", 400)
	}
	if source.Status == domain.SalesStatusVoided {
		return nil, apperror.New("VOIDED_SOURCE", "cannot convert voided document", 400)
	}

	lineInputs := make([]domain.SalesLineInput, 0, len(source.Lines))
	for _, l := range source.Lines {
		lineInputs = append(lineInputs, domain.SalesLineInput{
			ProductID:      l.ProductID,
			Quantity:       l.Quantity,
			UnitPrice:      l.UnitPrice,
			DiscountPct:    l.DiscountPct,
			DiscountAmount: l.DiscountAmount,
			TaxRate:        l.TaxRate,
			Description:    l.Description,
		})
	}

	in := &domain.CreateSalesDocInput{
		TenantID:         tenantID,
		FiscalYearID:     source.FiscalYearID,
		DocumentType:     domain.SalesDocInvoice,
		DocumentDate:     time.Now(),
		CustomerID:       source.CustomerID,
		WarehouseID:      warehouseID,
		Reference:        source.Reference,
		Description:      source.Description,
		ParentDocumentID: &source.ID,
		Lines:            lineInputs,
		CreatedBy:        userID,
	}

	invoice, err := uc.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	// تغییر وضعیت سند مرجع به invoiced
	if source.Status != domain.SalesStatusInvoiced {
		_ = uc.docs.UpdateStatus(ctx, tenantID, source.ID, domain.SalesStatusInvoiced, userID)
	}

	return invoice, nil
}

// ── Duplicate — کپی یک سند بدون لینک parent ────────────────────────
//
// از روی سند موجود، یک سند جدید draft از همان نوع می‌سازد
// (برخلاف ConvertToInvoice که نوع رو تغییر می‌ده و parent ست می‌کنه)
func (uc *CRUDUseCase) Duplicate(
	ctx context.Context,
	tenantID, sourceID, userID uuid.UUID,
) (*domain.SalesDocument, error) {
	source, err := uc.docs.GetByID(ctx, tenantID, sourceID)
	if err != nil {
		return nil, err
	}

	lineInputs := make([]domain.SalesLineInput, 0, len(source.Lines))
	for _, l := range source.Lines {
		lineInputs = append(lineInputs, domain.SalesLineInput{
			ProductID:      l.ProductID,
			Quantity:       l.Quantity,
			UnitPrice:      l.UnitPrice,
			DiscountPct:    l.DiscountPct,
			DiscountAmount: l.DiscountAmount,
			TaxRate:        l.TaxRate,
			Description:    l.Description,
		})
	}

	in := &domain.CreateSalesDocInput{
		TenantID:           tenantID,
		FiscalYearID:       source.FiscalYearID,
		DocumentType:       source.DocumentType,
		DocumentDate:       time.Now(),
		CustomerID:         source.CustomerID,
		WarehouseID:        source.WarehouseID,
		Reference:          source.Reference,
		Description:        source.Description,
		OverallDiscount:    source.OverallDiscount,
		OverallDiscountPct: source.OverallDiscountPct,
		Lines:              lineInputs,
		CreatedBy:          userID,
		// ParentDocumentID خالی - این کپی جدا از مرجع است
	}

	return uc.Create(ctx, in)
}

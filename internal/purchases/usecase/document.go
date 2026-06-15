package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/purchases/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type DocumentCRUDUseCase struct {
	docs    domain.PurchaseDocumentRepository
	posting *posting.PostingEngine
}

func NewDocumentCRUD(
	docs domain.PurchaseDocumentRepository,
	post *posting.PostingEngine,
) *DocumentCRUDUseCase {
	return &DocumentCRUDUseCase{docs: docs, posting: post}
}

// ── Create ──────────────────────────────────────────────────────

func (uc *DocumentCRUDUseCase) Create(ctx context.Context, in *domain.CreatePurchaseDocInput) (*domain.PurchaseDocument, error) {
	if len(in.Lines) == 0 {
		return nil, apperror.New("EMPTY_LINES", "حداقل یک ردیف الزامی است", 400)
	}

	num, err := uc.docs.NextNumber(ctx, in.TenantID, in.FiscalYearID, in.DocumentType)
	if err != nil {
		return nil, err
	}

	doc := &domain.PurchaseDocument{
		TenantID:           in.TenantID,
		FiscalYearID:       in.FiscalYearID,
		DocumentType:       in.DocumentType,
		DocumentNumber:     num,
		Status:             domain.PurchaseStatusDraft,
		DocumentDate:       in.DocumentDate,
		DueDate:            in.DueDate,
		SupplierID:         in.SupplierID,
		WarehouseID:        in.WarehouseID,
		Reference:          in.Reference,
		Description:        in.Description,
		ParentDocumentID:   in.ParentDocumentID,
		OverallDiscount:    in.OverallDiscount,
		OverallDiscountPct: in.OverallDiscountPct,
		CreatedBy:          in.CreatedBy,
		Lines:              make([]*domain.PurchaseDocLine, 0, len(in.Lines)),
	}

	for i, l := range in.Lines {
		doc.Lines = append(doc.Lines, &domain.PurchaseDocLine{
			LineNo:      i + 1,
			ProductID:   l.ProductID,
			Description: l.Description,
			Quantity:    l.Quantity,
			UnitPrice:   l.UnitPrice,
			DiscountPct: l.DiscountPct,
			TaxRate:     l.TaxRate,
		})
	}

	computeTotals(doc)

	if err := uc.docs.Create(ctx, doc); err != nil {
		return nil, err
	}
	return doc, nil
}

// ── Get / List ──────────────────────────────────────────────────

func (uc *DocumentCRUDUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.PurchaseDocument, error) {
	return uc.docs.GetByID(ctx, id, tenantID)
}

func (uc *DocumentCRUDUseCase) List(ctx context.Context, f *domain.ListPurchaseDocsFilter) ([]*domain.PurchaseDocument, int64, error) {
	return uc.docs.List(ctx, f)
}

// ── Update (only drafts) ────────────────────────────────────────

func (uc *DocumentCRUDUseCase) Update(ctx context.Context, id, tenantID uuid.UUID, in *domain.UpdatePurchaseDocInput) (*domain.PurchaseDocument, error) {
	existing, err := uc.docs.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if existing.Status != domain.PurchaseStatusDraft {
		return nil, apperror.New("NOT_DRAFT", "فقط اسناد پیش‌نویس قابل ویرایش هستند", 409)
	}
	if len(in.Lines) == 0 {
		return nil, apperror.New("EMPTY_LINES", "حداقل یک ردیف الزامی است", 400)
	}

	existing.DocumentDate = in.DocumentDate
	existing.DueDate = in.DueDate
	existing.SupplierID = in.SupplierID
	existing.WarehouseID = in.WarehouseID
	existing.Reference = in.Reference
	existing.Description = in.Description
	existing.OverallDiscount = in.OverallDiscount
	existing.OverallDiscountPct = in.OverallDiscountPct

	existing.Lines = make([]*domain.PurchaseDocLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		existing.Lines = append(existing.Lines, &domain.PurchaseDocLine{
			DocumentID:  existing.ID,
			LineNo:      i + 1,
			ProductID:   l.ProductID,
			Description: l.Description,
			Quantity:    l.Quantity,
			UnitPrice:   l.UnitPrice,
			DiscountPct: l.DiscountPct,
			TaxRate:     l.TaxRate,
		})
	}
	computeTotals(existing)

	if err := uc.docs.Update(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

func (uc *DocumentCRUDUseCase) Delete(ctx context.Context, id, tenantID uuid.UUID) error {
	return uc.docs.Delete(ctx, id, tenantID)
}

// ── Confirm (post to inventory & accounting) ────────────────────

func (uc *DocumentCRUDUseCase) Confirm(ctx context.Context, id, tenantID, userID uuid.UUID) (*domain.PurchaseDocument, error) {
	doc, err := uc.docs.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if doc.Status != domain.PurchaseStatusDraft {
		return nil, apperror.New("NOT_DRAFT", "فقط اسناد پیش‌نویس قابل تأیید هستند", 409)
	}

	// Post inventory & accounting
	journalID, invDocID, err := uc.posting.PostDocument(ctx, doc, userID)
	if err != nil {
		return nil, err
	}

	if err := uc.docs.MarkConfirmed(ctx, id, userID, journalID, invDocID); err != nil {
		return nil, err
	}
	return uc.docs.GetByID(ctx, id, tenantID)
}

// ── Void ────────────────────────────────────────────────────────

func (uc *DocumentCRUDUseCase) Void(ctx context.Context, id, tenantID, userID uuid.UUID, reason string) error {
	doc, err := uc.docs.GetByID(ctx, id, tenantID)
	if err != nil {
		return err
	}
	if doc.Status != domain.PurchaseStatusConfirmed {
		return apperror.New("NOT_CONFIRMED", "فقط اسناد تأییدشده قابل ابطال هستند", 409)
	}

	reversalJournalID, err := uc.posting.ReverseDocument(ctx, doc, userID, reason)
	if err != nil {
		return err
	}
	return uc.docs.MarkVoided(ctx, id, userID, strings.TrimSpace(reason), reversalJournalID)
}

// ── Convert order to invoice ────────────────────────────────────

func (uc *DocumentCRUDUseCase) ConvertToInvoice(ctx context.Context, id, tenantID, userID uuid.UUID) (*domain.PurchaseDocument, error) {
	src, err := uc.docs.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}
	if src.DocumentType != domain.PurchaseDocOrder {
		return nil, apperror.New("INVALID_CONVERT", "فقط سفارش‌ها قابل تبدیل به فاکتور هستند", 400)
	}
	if src.Status == domain.PurchaseStatusVoided || src.Status == domain.PurchaseStatusInvoiced {
		return nil, apperror.New("INVALID_CONVERT", "این سند قبلاً پردازش شده است", 409)
	}

	// Create a new invoice with same lines
	lines := make([]domain.CreatePurchaseDocLineInput, len(src.Lines))
	for i, l := range src.Lines {
		lines[i] = domain.CreatePurchaseDocLineInput{
			ProductID:   l.ProductID,
			Description: l.Description,
			Quantity:    l.Quantity,
			UnitPrice:   l.UnitPrice,
			DiscountPct: l.DiscountPct,
			TaxRate:     l.TaxRate,
		}
	}

	newDoc, err := uc.Create(ctx, &domain.CreatePurchaseDocInput{
		TenantID:           src.TenantID,
		FiscalYearID:       src.FiscalYearID,
		DocumentType:       domain.PurchaseDocInvoice,
		DocumentDate:       src.DocumentDate,
		DueDate:            src.DueDate,
		SupplierID:         src.SupplierID,
		WarehouseID:        src.WarehouseID,
		Reference:          src.Reference,
		Description:        src.Description,
		ParentDocumentID:   &src.ID,
		OverallDiscount:    src.OverallDiscount,
		OverallDiscountPct: src.OverallDiscountPct,
		Lines:              lines,
		CreatedBy:          userID,
	})
	if err != nil {
		return nil, err
	}

	_ = uc.docs.MarkInvoiced(ctx, src.ID)
	return newDoc, nil
}

// ── Duplicate ───────────────────────────────────────────────────

func (uc *DocumentCRUDUseCase) Duplicate(ctx context.Context, id, tenantID, userID uuid.UUID) (*domain.PurchaseDocument, error) {
	src, err := uc.docs.GetByID(ctx, id, tenantID)
	if err != nil {
		return nil, err
	}

	lines := make([]domain.CreatePurchaseDocLineInput, len(src.Lines))
	for i, l := range src.Lines {
		lines[i] = domain.CreatePurchaseDocLineInput{
			ProductID:   l.ProductID,
			Description: l.Description,
			Quantity:    l.Quantity,
			UnitPrice:   l.UnitPrice,
			DiscountPct: l.DiscountPct,
			TaxRate:     l.TaxRate,
		}
	}

	return uc.Create(ctx, &domain.CreatePurchaseDocInput{
		TenantID:           src.TenantID,
		FiscalYearID:       src.FiscalYearID,
		DocumentType:       src.DocumentType,
		DocumentDate:       src.DocumentDate,
		SupplierID:         src.SupplierID,
		WarehouseID:        src.WarehouseID,
		Reference:          src.Reference,
		Description:        src.Description,
		OverallDiscount:    src.OverallDiscount,
		OverallDiscountPct: src.OverallDiscountPct,
		Lines:              lines,
		CreatedBy:          userID,
	})
}

// ── Compute Totals ──────────────────────────────────────────────
// Same logic as sales: each line subtotal − discount, then overall discount
// distributed proportionally, then tax computed on after-discount

func computeTotals(doc *domain.PurchaseDocument) {
	subtotal := decimal.Zero
	lineDiscountSum := decimal.Zero

	// Step 1: compute per-line subtotals and discounts
	for _, l := range doc.Lines {
		lineSubtotal := l.Quantity.Mul(l.UnitPrice)
		if l.DiscountPct.GreaterThan(decimal.Zero) {
			l.DiscountAmount = lineSubtotal.Mul(l.DiscountPct).Div(decimal.NewFromInt(100))
		}
		subtotal = subtotal.Add(lineSubtotal)
		lineDiscountSum = lineDiscountSum.Add(l.DiscountAmount)
	}

	lineAfterDiscTotal := subtotal.Sub(lineDiscountSum)

	// Step 2: overall discount (either pct or fixed amount)
	overall := doc.OverallDiscount
	if doc.OverallDiscountPct.GreaterThan(decimal.Zero) {
		overall = lineAfterDiscTotal.Mul(doc.OverallDiscountPct).Div(decimal.NewFromInt(100))
		doc.OverallDiscount = overall
	}

	// Step 3: distribute overall discount per line, compute tax, finalize line totals
	taxSum := decimal.Zero
	totalSum := decimal.Zero

	for _, l := range doc.Lines {
		lineAfterLineDisc := l.Quantity.Mul(l.UnitPrice).Sub(l.DiscountAmount)
		var lineShare decimal.Decimal
		if lineAfterDiscTotal.GreaterThan(decimal.Zero) {
			lineShare = lineAfterLineDisc.Div(lineAfterDiscTotal).Mul(overall)
		}
		lineFinalAfterDisc := lineAfterLineDisc.Sub(lineShare)
		l.TaxAmount = lineFinalAfterDisc.Mul(l.TaxRate).Div(decimal.NewFromInt(100))
		l.LineTotal = lineFinalAfterDisc.Add(l.TaxAmount)
		taxSum = taxSum.Add(l.TaxAmount)
		totalSum = totalSum.Add(l.LineTotal)
	}

	doc.Subtotal = subtotal
	doc.DiscountAmount = lineDiscountSum.Add(overall)
	doc.TaxAmount = taxSum
	doc.TotalAmount = totalSum
}

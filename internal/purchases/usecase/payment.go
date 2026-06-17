package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/purchases/domain"
	"github.com/saas-accounting/backend/internal/purchases/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type PaymentCRUDUseCase struct {
	payments domain.PurchasePaymentRepository
	docs     domain.PurchaseDocumentRepository
	posting  *posting.PostingEngine
}

func NewPaymentCRUD(
	pay domain.PurchasePaymentRepository,
	docs domain.PurchaseDocumentRepository,
	post *posting.PostingEngine,
) *PaymentCRUDUseCase {
	return &PaymentCRUDUseCase{payments: pay, docs: docs, posting: post}
}

func (uc *PaymentCRUDUseCase) Create(ctx context.Context, in *domain.CreatePurchasePaymentInput) (*domain.PurchasePayment, error) {
	if in.Amount.LessThanOrEqual(decimal.Zero) {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ باید مثبت باشد", 400)
	}

	num, err := uc.payments.NextNumber(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}

	p := &domain.PurchasePayment{
		TenantID:           in.TenantID,
		FiscalYearID:       in.FiscalYearID,
		PaymentNumber:      num,
		PaymentDate:        in.PaymentDate,
		SupplierID:         in.SupplierID,
		PurchaseDocumentID: in.PurchaseDocumentID,
		Method:             in.Method,
		Amount:             in.Amount,
		Reference:          in.Reference,
		Description:        in.Description,
		CashAccountID:      in.CashAccountID,
		CreatedBy:          in.CreatedBy,
	}

	if err := uc.payments.Create(ctx, p); err != nil {
		return nil, err
	}

	// Validate + create allocations
	if len(in.Allocations) > 0 {
		allocSum := decimal.Zero
		for _, a := range in.Allocations {
			allocSum = allocSum.Add(a.Amount)
		}
		if allocSum.GreaterThan(p.Amount) {
			return nil, apperror.New("ALLOC_EXCEEDS", "تخصیص‌ها از مبلغ پرداخت بیشتر است", 400)
		}
		if err := uc.payments.CreateAllocations(ctx, p.ID, in.Allocations); err != nil {
			return nil, err
		}
		// update paid_amount on each allocated document
		for _, a := range in.Allocations {
			_ = uc.docs.AddPayment(ctx, a.PurchaseDocumentID, a.Amount)
		}
	} else if p.PurchaseDocumentID != nil {
		_ = uc.docs.AddPayment(ctx, *p.PurchaseDocumentID, p.Amount)
	}

	// Post to accounting
	journalID, err := uc.posting.PostPayment(ctx, p, in.CreatedBy)
	if err != nil {
		return nil, err
	}
	if journalID != nil {
		_ = uc.payments.SetJournalEntryID(ctx, p.ID, *journalID)
		p.JournalEntryID = journalID
	}

	return p, nil
}

func (uc *PaymentCRUDUseCase) Get(ctx context.Context, id, tenantID uuid.UUID) (*domain.PurchasePayment, error) {
	return uc.payments.GetByID(ctx, id, tenantID)
}

func (uc *PaymentCRUDUseCase) List(ctx context.Context, f *domain.ListPurchasePaymentsFilter) ([]*domain.PurchasePayment, int64, error) {
	return uc.payments.List(ctx, f)
}

func (uc *PaymentCRUDUseCase) Void(ctx context.Context, id, tenantID, userID uuid.UUID, reason string) error {
	p, err := uc.payments.GetByID(ctx, id, tenantID)
	if err != nil {
		return err
	}
	if p.IsVoided {
		return apperror.New("ALREADY_VOIDED", "این پرداخت قبلاً ابطال شده است", 409)
	}

	reversalJournalID, err := uc.posting.ReversePayment(ctx, p, userID, reason)
	if err != nil {
		return err
	}

	// reverse allocations on documents
	allocs, _ := uc.payments.GetAllocations(ctx, p.ID)
	if len(allocs) > 0 {
		for _, a := range allocs {
			_ = uc.docs.SubtractPayment(ctx, a.PurchaseDocumentID, a.Amount)
		}
	} else if p.PurchaseDocumentID != nil {
		_ = uc.docs.SubtractPayment(ctx, *p.PurchaseDocumentID, p.Amount)
	}

	return uc.payments.MarkVoided(ctx, id, userID, reason, reversalJournalID)
}

func (uc *PaymentCRUDUseCase) GetAllocations(ctx context.Context, paymentID uuid.UUID) ([]*domain.PurchasePaymentAllocation, error) {
	return uc.payments.GetAllocations(ctx, paymentID)
}

// ── Settings ────────────────────────────────────────────────────

type SettingsUseCase struct {
	repo domain.PurchasesSettingsRepository
}

func NewSettings(r domain.PurchasesSettingsRepository) *SettingsUseCase {
	return &SettingsUseCase{repo: r}
}

func (uc *SettingsUseCase) Get(ctx context.Context, tenantID uuid.UUID) (*domain.PurchasesSettings, error) {
	return uc.repo.Get(ctx, tenantID)
}

func (uc *SettingsUseCase) Update(ctx context.Context, s *domain.PurchasesSettings) error {
	return uc.repo.Upsert(ctx, s)
}

// ListOutstandingBySupplier — فاکتورهای باز یک تأمین‌کننده (برای تسویه‌ی پرداخت)
func (uc *PaymentCRUDUseCase) ListOutstandingBySupplier(ctx context.Context, tenantID, supplierID uuid.UUID) ([]*domain.OutstandingPurchaseInvoice, error) {
	return uc.docs.ListOutstandingBySupplier(ctx, tenantID, supplierID)
}

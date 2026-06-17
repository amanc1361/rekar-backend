package payments

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/sales/usecase/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type UseCase struct {
	payments   domain.PaymentRepository
	docs       domain.SalesDocumentRepository
	customers  domain.CustomerRepository
	settings   domain.SettingsRepository
	posting    *posting.PostingEngine
	commission CommissionIntegration // nil-safe
}

func NewUseCase(
	payments domain.PaymentRepository,
	docs domain.SalesDocumentRepository,
	customers domain.CustomerRepository,
	settings domain.SettingsRepository,
	post *posting.PostingEngine,
	commission CommissionIntegration,
) *UseCase {
	return &UseCase{
		payments: payments, docs: docs, customers: customers, settings: settings,
		posting: post, commission: commission,
	}
}

// Create — ثبت دریافت (به‌صورت confirmed مستقیم) + سند مالی
func (uc *UseCase) Create(ctx context.Context, in *domain.CreatePaymentInput) (*domain.SalesPayment, error) {
	if in.Amount.LessThanOrEqual(decimal.Zero) {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ باید مثبت باشد", 400)
	}
	if _, err := uc.customers.GetByID(ctx, in.TenantID, in.CustomerID); err != nil {
		return nil, err
	}

	// validate sales document if provided
	if in.SalesDocumentID != nil {
		sd, err := uc.docs.GetByID(ctx, in.TenantID, *in.SalesDocumentID)
		if err != nil {
			return nil, err
		}
		if sd.CustomerID != in.CustomerID {
			return nil, apperror.New("CUSTOMER_MISMATCH", "مشتری پرداخت با مشتری فاکتور یکسان نیست", 400)
		}
	}

	num, err := uc.payments.NextPaymentNumber(ctx, in.TenantID, in.FiscalYearID)
	if err != nil {
		return nil, err
	}

	p := &domain.SalesPayment{
		TenantID:        in.TenantID,
		FiscalYearID:    in.FiscalYearID,
		PaymentNumber:   num,
		PaymentDate:     in.PaymentDate,
		CustomerID:      in.CustomerID,
		SalesDocumentID: in.SalesDocumentID,
		Method:          in.Method,
		Amount:          in.Amount,
		Reference:       in.Reference,
		Description:     in.Description,
		CashAccountID:   in.CashAccountID,
		Status:          domain.SalesStatusConfirmed,
		CreatedBy:       in.CreatedBy,
	}

	created, err := uc.payments.Create(ctx, p)
	if err != nil {
		return nil, err
	}

	// به‌روزرسانی paid_amount روی فاکتور(ها)
	if len(in.Allocations) > 0 {
		// multi-invoice allocation
		totalAllocated := decimal.Zero
		for _, a := range in.Allocations {
			totalAllocated = totalAllocated.Add(a.Amount)
		}
		if totalAllocated.GreaterThan(in.Amount) {
			return nil, apperror.New("ALLOCATION_EXCEEDS_AMOUNT",
				"مجموع تخصیص‌ها از مبلغ پرداخت بیشتر است", 400)
		}
		if err := uc.payments.CreateAllocations(ctx, created.ID, in.Allocations); err != nil {
			return nil, err
		}
		for _, a := range in.Allocations {
			if err := uc.docs.AddPaidAmount(ctx, in.TenantID, a.SalesDocumentID, a.Amount.String()); err != nil {
				return nil, err
			}
		}
	} else if in.SalesDocumentID != nil {
		// legacy single-invoice
		if err := uc.docs.AddPaidAmount(ctx, in.TenantID, *in.SalesDocumentID, in.Amount.String()); err != nil {
			return nil, err
		}
	}

	// ساخت سند حسابداری: Dr Cash / Cr A/R
	if uc.posting != nil {
		journalID, err := uc.posting.PostPayment(ctx, created, in.CreatedBy)
		if err != nil {
			return nil, apperror.New("POSTING_FAILED",
				"payment saved but journal entry failed: "+err.Error(), 500)
		}
		if journalID != nil {
			if err := uc.payments.SetJournalEntryID(ctx, in.TenantID, created.ID, *journalID); err != nil {
				return nil, err
			}
		}
	}

	// Phase 3.1: hook کمیسیون — اگر فاکتور مرتبط است و base=collected، approve می‌کند
	if uc.commission != nil && in.SalesDocumentID != nil {
		doc, err := uc.docs.GetByID(ctx, in.TenantID, *in.SalesDocumentID)
		if err == nil && doc != nil {
			_ = uc.commission.OnPaymentReceived(
				ctx, in.TenantID, doc.ID, in.CreatedBy,
				doc.PaidAmount.Add(in.Amount), doc.TotalAmount,
			)
		}
	}

	return uc.payments.GetByID(ctx, in.TenantID, created.ID)
}

// Void — ابطال یک پرداخت + معکوس سند مالی
func (uc *UseCase) Void(ctx context.Context, tenantID, id, userID uuid.UUID, reason string) error {
	p, err := uc.payments.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if p.Status != domain.SalesStatusConfirmed {
		return apperror.New("NOT_CONFIRMED", "فقط پرداخت‌های تأییدشده قابل ابطال هستند", 400)
	}

	// 1. معکوس سند حسابداری
	if uc.posting != nil && p.JournalEntryID != nil {
		reversalID, err := uc.posting.ReversePayment(ctx, p, userID, reason)
		if err != nil {
			return apperror.New("REVERSAL_FAILED", "failed to reverse journal: "+err.Error(), 500)
		}
		if reversalID != nil {
			if err := uc.payments.SetReversalJournalEntryID(ctx, tenantID, id, *reversalID); err != nil {
				return err
			}
		}
	}

	// 2. کاهش paid_amount از فاکتور(ها) - برای هر allocation
	allocs, _ := uc.payments.ListAllocations(ctx, tenantID, id)
	if len(allocs) > 0 {
		for _, a := range allocs {
			if err := uc.docs.AddPaidAmount(ctx, tenantID, a.SalesDocumentID, a.Amount.Neg().String()); err != nil {
				return err
			}
		}
	} else if p.SalesDocumentID != nil {
		if err := uc.docs.AddPaidAmount(ctx, tenantID, *p.SalesDocumentID, p.Amount.Neg().String()); err != nil {
			return err
		}
	}

	// 3. تغییر status
	return uc.payments.UpdateStatus(ctx, tenantID, id, domain.SalesStatusVoided, userID, reason)
}

func (uc *UseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesPayment, error) {
	return uc.payments.GetByID(ctx, tenantID, id)
}

func (uc *UseCase) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListPaymentOptions) ([]*domain.SalesPayment, error) {
	return uc.payments.List(ctx, tenantID, opts)
}

// GetAllocations — لیست allocations یک پرداخت
func (uc *UseCase) GetAllocations(ctx context.Context, tenantID, paymentID uuid.UUID) ([]*domain.PaymentAllocation, error) {
	return uc.payments.ListAllocations(ctx, tenantID, paymentID)
}

// GetAllocationsForDocument — لیست allocations های یک فاکتور (همه‌ی پرداخت‌های مرتبط با این فاکتور)
func (uc *UseCase) GetAllocationsForDocument(ctx context.Context, tenantID, docID uuid.UUID) ([]*domain.PaymentAllocation, error) {
	return uc.payments.GetAllocationsForDocument(ctx, tenantID, docID)
}

// ListOutstandingByCustomer — فاکتورهای باز یک مشتری (برای تسویه‌ی دریافت)
func (uc *UseCase) ListOutstandingByCustomer(ctx context.Context, tenantID, customerID uuid.UUID) ([]*domain.OutstandingInvoice, error) {
	return uc.docs.ListOutstandingByCustomer(ctx, tenantID, customerID)
}

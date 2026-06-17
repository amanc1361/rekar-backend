package domain

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type SupplierRepository interface {
	Create(ctx context.Context, in *CreateSupplierInput) (*Supplier, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*Supplier, error)
	List(ctx context.Context, f *ListSuppliersFilter) ([]*Supplier, int64, error)
	Search(ctx context.Context, tenantID uuid.UUID, q string, limit int) ([]*Supplier, error)
	Update(ctx context.Context, id, tenantID uuid.UUID, in *UpdateSupplierInput) (*Supplier, error)
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
	NextCode(ctx context.Context, tenantID uuid.UUID) (string, error)
	GetBalance(ctx context.Context, id, tenantID uuid.UUID) (decimal.Decimal, error)
	SetFloatingSubID(ctx context.Context, tenantID, id, floatingSubID uuid.UUID) error
}

type PurchaseDocumentRepository interface {
	Create(ctx context.Context, doc *PurchaseDocument) error
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*PurchaseDocument, error)
	List(ctx context.Context, f *ListPurchaseDocsFilter) ([]*PurchaseDocument, int64, error)
	// ListOutstandingBySupplier — فاکتورهای پرداخت‌نشده/ناقص یک تأمین‌کننده (total > paid)
	ListOutstandingBySupplier(ctx context.Context, tenantID, supplierID uuid.UUID) ([]*OutstandingPurchaseInvoice, error)
	Update(ctx context.Context, doc *PurchaseDocument) error
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
	NextNumber(ctx context.Context, tenantID, fyID uuid.UUID, docType PurchaseDocType) (int, error)

	// Status changes
	MarkConfirmed(ctx context.Context, id uuid.UUID, by uuid.UUID, journalID, invDocID *uuid.UUID) error
	MarkVoided(ctx context.Context, id uuid.UUID, by uuid.UUID, reason string, reversalJournalID *uuid.UUID) error
	MarkInvoiced(ctx context.Context, id uuid.UUID) error
	AddPayment(ctx context.Context, id uuid.UUID, amount decimal.Decimal) error
	SubtractPayment(ctx context.Context, id uuid.UUID, amount decimal.Decimal) error
}

type PurchasePaymentRepository interface {
	Create(ctx context.Context, p *PurchasePayment) error
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*PurchasePayment, error)
	List(ctx context.Context, f *ListPurchasePaymentsFilter) ([]*PurchasePayment, int64, error)
	NextNumber(ctx context.Context, tenantID, fyID uuid.UUID) (int, error)
	MarkVoided(ctx context.Context, id uuid.UUID, by uuid.UUID, reason string, reversalJournalID *uuid.UUID) error
	SetJournalEntryID(ctx context.Context, id, journalID uuid.UUID) error

	// Allocations
	CreateAllocations(ctx context.Context, paymentID uuid.UUID, allocs []CreatePurchasePaymentAllocInput) error
	GetAllocations(ctx context.Context, paymentID uuid.UUID) ([]*PurchasePaymentAllocation, error)
	GetAllocationsForDocument(ctx context.Context, docID uuid.UUID) ([]*PurchasePaymentAllocation, error)
}

type PurchasesSettingsRepository interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*PurchasesSettings, error)
	Upsert(ctx context.Context, s *PurchasesSettings) error
}

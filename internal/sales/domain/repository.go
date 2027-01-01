package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── CustomerRepository ───────────────────────────────────────────

type CustomerRepository interface {
	Create(ctx context.Context, in *CreateCustomerInput) (*Customer, error)
	// NextCode — کد پیشنهادی برای مشتری بعدی (بیشترین بخش عددی + ۱)
	NextCode(ctx context.Context, tenantID uuid.UUID) (string, error)
	Update(ctx context.Context, tenantID, id uuid.UUID, in *UpdateCustomerInput) (*Customer, error)
	UpdateLocation(ctx context.Context, tenantID, id uuid.UUID, lat, lng *decimal.Decimal) error // Phase 4.3
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Customer, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*Customer, error)
	List(ctx context.Context, tenantID uuid.UUID, opts ListCustomerOptions) ([]*Customer, int64, error)
	Search(ctx context.Context, tenantID uuid.UUID, query string, limit int) ([]*Customer, error)
	HasDocuments(ctx context.Context, tenantID, id uuid.UUID) (bool, error)
	SetFloatingSubID(ctx context.Context, tenantID, id, floatingSubID uuid.UUID) error
}

type ListCustomerOptions struct {
	ActiveOnly   bool
	CustomerType *CustomerType
	Search       string
	Limit        int
	Offset       int
}

// ── SalesDocumentRepository ──────────────────────────────────────

type SalesDocumentRepository interface {
	Create(ctx context.Context, doc *SalesDocument) (*SalesDocument, error)
	Update(ctx context.Context, doc *SalesDocument) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*SalesDocument, error)
	List(ctx context.Context, tenantID uuid.UUID, opts ListSalesDocOptions) ([]*SalesDocument, int64, error)
	// ListOutstandingByCustomer — فاکتورهای پرداخت‌نشده/ناقص یک مشتری (total > paid)
	ListOutstandingByCustomer(ctx context.Context, tenantID, customerID uuid.UUID) ([]*OutstandingInvoice, error)
	NextDocumentNumber(ctx context.Context, tenantID, fiscalYearID uuid.UUID, docType SalesDocType) (int, error)
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status SalesDocStatus, byUser uuid.UUID) error
	SetJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error
	SetReversalJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error
	SetInventoryDocID(ctx context.Context, tenantID, id, invDocID uuid.UUID) error
	AddPaidAmount(ctx context.Context, tenantID, id uuid.UUID, amount string) error
	GetCustomerBalance(ctx context.Context, tenantID, customerID uuid.UUID) (totalInvoices, totalPaid string, err error)
	// Phase 2: returns
	SumReturnsByInvoice(ctx context.Context, tenantID, invoiceID uuid.UUID) (map[uuid.UUID]decimal.Decimal, error)
	ListReturnsByInvoice(ctx context.Context, tenantID, invoiceID uuid.UUID) ([]*SalesDocument, error)
	// Phase 3.1: split commission persistence
	ReplaceDocumentAgents(ctx context.Context, tenantID, docID uuid.UUID,
		shares []CommissionShare, primaryAgentID *uuid.UUID) error
	ListDocumentAgents(ctx context.Context, tenantID, docID uuid.UUID) ([]*SalesDocumentAgent, error)
	// Phase 4.5: signature
	SetSignature(ctx context.Context, tenantID, id uuid.UUID, dataURL string) error
	SetAutoPayment(ctx context.Context, tenantID, id, paymentID uuid.UUID) error
}

type ListSalesDocOptions struct {
	FiscalYearID *uuid.UUID
	DocumentType *SalesDocType
	Status       *SalesDocStatus
	CustomerID   *uuid.UUID
	SalesAgentID *uuid.UUID // Phase 4: filter توسط agent (برای visitor portal)
	FromDate     *time.Time
	ToDate       *time.Time
	Limit        int
	Offset       int
}

// ── PaymentRepository ────────────────────────────────────────────

type PaymentRepository interface {
	Create(ctx context.Context, p *SalesPayment) (*SalesPayment, error)
	CreateAllocations(ctx context.Context, paymentID uuid.UUID, allocations []AllocationInput) error
	ListAllocations(ctx context.Context, tenantID, paymentID uuid.UUID) ([]*PaymentAllocation, error)
	GetAllocationsForDocument(ctx context.Context, tenantID, docID uuid.UUID) ([]*PaymentAllocation, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*SalesPayment, error)
	List(ctx context.Context, tenantID uuid.UUID, opts ListPaymentOptions) ([]*SalesPayment, error)
	NextPaymentNumber(ctx context.Context, tenantID, fiscalYearID uuid.UUID) (int, error)
	SetJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error
	SetReversalJournalEntryID(ctx context.Context, tenantID, id, journalID uuid.UUID) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status SalesDocStatus, byUser uuid.UUID, reason string) error
}

type ListPaymentOptions struct {
	FiscalYearID    *uuid.UUID
	CustomerID      *uuid.UUID
	SalesDocumentID *uuid.UUID
	Method          *PaymentMethod
	FromDate        *time.Time
	ToDate          *time.Time
}

// ── SettingsRepository ───────────────────────────────────────────

type SettingsRepository interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*SalesSettings, error)
	Upsert(ctx context.Context, tenantID uuid.UUID, in *UpdateSalesSettingsInput) (*SalesSettings, error)
}

// SalesLineAttachmentRepository — پیوست فایل روی خط فاکتور
type SalesLineAttachmentRepository interface {
	ListByDocument(ctx context.Context, tenantID, documentID uuid.UUID) ([]*SalesLineAttachment, error)
	// GetByDocument — پیوست فقط اگر مال همین شرکت و ردیفی از همین سند باشد
	GetByDocument(ctx context.Context, tenantID, documentID, id uuid.UUID) (*SalesLineAttachment, error)
	// GetByID — برای حذف: کلید storage پیش از حذف ردیف لازم است
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*SalesLineAttachment, error)
	Create(ctx context.Context, a *SalesLineAttachment) (*SalesLineAttachment, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) (*SalesLineAttachment, error)
}

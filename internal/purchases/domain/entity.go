package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Supplier ─────────────────────────────────────────────────────

type SupplierType string

const (
	SupplierTypePerson  SupplierType = "person"
	SupplierTypeCompany SupplierType = "company"
)

type Supplier struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	Code             string
	Name             string
	SupplierType     SupplierType
	Phone            string
	Email            string
	Address          string
	PostalCode       string
	City             string
	NationalID       string
	TaxID            string
	EconomicCode     string
	PaymentTermsDays int
	PayableAccountID *uuid.UUID
	FloatingSubID    *uuid.UUID
	IsActive         bool
	Notes            string
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

type CreateSupplierInput struct {
	TenantID         uuid.UUID
	Code             string
	Name             string
	SupplierType     SupplierType
	Phone            string
	Email            string
	Address          string
	PostalCode       string
	City             string
	NationalID       string
	TaxID            string
	EconomicCode     string
	PaymentTermsDays int
	PayableAccountID *uuid.UUID
	Notes            string
}

type UpdateSupplierInput struct {
	Name             string
	SupplierType     SupplierType
	Phone            string
	Email            string
	Address          string
	PostalCode       string
	City             string
	NationalID       string
	TaxID            string
	EconomicCode     string
	PaymentTermsDays int
	PayableAccountID *uuid.UUID
	IsActive         bool
	Notes            string
}

// ── Purchase Document ─────────────────────────────────────────────

type PurchaseDocType string

const (
	PurchaseDocOrder   PurchaseDocType = "order"
	PurchaseDocInvoice PurchaseDocType = "invoice"
	PurchaseDocReturn  PurchaseDocType = "return"
)

type PurchaseDocStatus string

const (
	PurchaseStatusDraft     PurchaseDocStatus = "draft"
	PurchaseStatusConfirmed PurchaseDocStatus = "confirmed"
	PurchaseStatusInvoiced  PurchaseDocStatus = "invoiced"
	PurchaseStatusVoided    PurchaseDocStatus = "voided"
)

type PurchaseDocument struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	DocumentType           PurchaseDocType
	DocumentNumber         int
	Status                 PurchaseDocStatus
	DocumentDate           time.Time
	DueDate                *time.Time
	SupplierID             uuid.UUID
	WarehouseID            *uuid.UUID
	Reference              string
	Description            string
	ParentDocumentID       *uuid.UUID
	Subtotal               decimal.Decimal
	DiscountAmount         decimal.Decimal
	OverallDiscount        decimal.Decimal
	OverallDiscountPct     decimal.Decimal
	TaxAmount              decimal.Decimal
	TotalAmount            decimal.Decimal
	PaidAmount             decimal.Decimal
	JournalEntryID         *uuid.UUID
	InventoryDocID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	ConfirmedAt            *time.Time
	ConfirmedBy            *uuid.UUID
	VoidedAt               *time.Time
	VoidedBy               *uuid.UUID
	VoidReason             string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
	UpdatedAt              time.Time
	Lines                  []*PurchaseDocLine
}

type PurchaseDocLine struct {
	ID             uuid.UUID
	DocumentID     uuid.UUID
	LineNo         int
	ProductID      uuid.UUID
	Description    string
	Quantity       decimal.Decimal
	UnitPrice      decimal.Decimal
	DiscountPct    decimal.Decimal
	DiscountAmount decimal.Decimal
	TaxRate        decimal.Decimal
	TaxAmount      decimal.Decimal
	LineTotal      decimal.Decimal
}

type CreatePurchaseDocInput struct {
	TenantID           uuid.UUID
	FiscalYearID       uuid.UUID
	DocumentType       PurchaseDocType
	DocumentDate       time.Time
	DueDate            *time.Time
	SupplierID         uuid.UUID
	WarehouseID        *uuid.UUID
	Reference          string
	Description        string
	ParentDocumentID   *uuid.UUID
	OverallDiscount    decimal.Decimal
	OverallDiscountPct decimal.Decimal
	Lines              []CreatePurchaseDocLineInput
	CreatedBy          uuid.UUID
}

type CreatePurchaseDocLineInput struct {
	ProductID   uuid.UUID
	Description string
	Quantity    decimal.Decimal
	UnitPrice   decimal.Decimal
	DiscountPct decimal.Decimal
	TaxRate     decimal.Decimal
}

type UpdatePurchaseDocInput struct {
	DocumentDate       time.Time
	DueDate            *time.Time
	SupplierID         uuid.UUID
	WarehouseID        *uuid.UUID
	Reference          string
	Description        string
	OverallDiscount    decimal.Decimal
	OverallDiscountPct decimal.Decimal
	Lines              []CreatePurchaseDocLineInput
}

// ── Purchase Payment ──────────────────────────────────────────────

type PurchasePaymentMethod string

const (
	PurchasePayCash         PurchasePaymentMethod = "cash"
	PurchasePayBankTransfer PurchasePaymentMethod = "bank_transfer"
	PurchasePayCard         PurchasePaymentMethod = "card"
	PurchasePayCheque       PurchasePaymentMethod = "cheque"
	PurchasePayOther        PurchasePaymentMethod = "other"
)

type PurchasePayment struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	PaymentNumber          int
	PaymentDate            time.Time
	SupplierID             uuid.UUID
	PurchaseDocumentID     *uuid.UUID
	Method                 PurchasePaymentMethod
	Amount                 decimal.Decimal
	Reference              string
	Description            string
	CashAccountID          *uuid.UUID
	JournalEntryID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	IsVoided               bool
	VoidedAt               *time.Time
	VoidReason             string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
	Allocations            []*PurchasePaymentAllocation
}

type PurchasePaymentAllocation struct {
	ID                 uuid.UUID
	PaymentID          uuid.UUID
	PurchaseDocumentID uuid.UUID
	Amount             decimal.Decimal
	CreatedAt          time.Time
}

type CreatePurchasePaymentInput struct {
	TenantID           uuid.UUID
	FiscalYearID       uuid.UUID
	PaymentDate        time.Time
	SupplierID         uuid.UUID
	PurchaseDocumentID *uuid.UUID
	Method             PurchasePaymentMethod
	Amount             decimal.Decimal
	Reference          string
	Description        string
	CashAccountID      *uuid.UUID
	Allocations        []CreatePurchasePaymentAllocInput
	CreatedBy          uuid.UUID
}

type CreatePurchasePaymentAllocInput struct {
	PurchaseDocumentID uuid.UUID
	Amount             decimal.Decimal
}

// ── Settings ──────────────────────────────────────────────────────

type PurchasesSettings struct {
	TenantID                     uuid.UUID
	DefaultPayableAccountID      *uuid.UUID
	DefaultCashAccountID         *uuid.UUID
	DefaultPurchaseAccountID     *uuid.UUID
	DefaultTaxAccountID          *uuid.UUID
	DefaultWarehouseID           *uuid.UUID
	DefaultSupplierFloatingSubID *uuid.UUID
	DefaultTaxRate               decimal.Decimal
	RequireSupplierCode          bool
	UpdatedAt                    time.Time
}

// ── Filters ───────────────────────────────────────────────────────

type ListSuppliersFilter struct {
	TenantID uuid.UUID
	Search   string
	IsActive *bool
	Page     int
	PerPage  int
}

type ListPurchaseDocsFilter struct {
	TenantID     uuid.UUID
	FiscalYearID *uuid.UUID
	Type         *PurchaseDocType
	Status       *PurchaseDocStatus
	SupplierID   *uuid.UUID
	FromDate     *time.Time
	ToDate       *time.Time
	Search       string
	Page         int
	PerPage      int
}

type ListPurchasePaymentsFilter struct {
	TenantID     uuid.UUID
	FiscalYearID *uuid.UUID
	SupplierID   *uuid.UUID
	FromDate     *time.Time
	ToDate       *time.Time
	IsVoided     *bool
	Page         int
	PerPage      int
}

// OutstandingPurchaseInvoice — فاکتور خرید باز (پرداخت‌نشده/ناقص) یک تأمین‌کننده برای تسویه
type OutstandingPurchaseInvoice struct {
	ID             uuid.UUID       `json:"id"`
	DocumentNumber int             `json:"document_number"`
	DocumentDate   time.Time       `json:"document_date"`
	TotalAmount    decimal.Decimal `json:"total_amount"`
	PaidAmount     decimal.Decimal `json:"paid_amount"`
	Remaining      decimal.Decimal `json:"remaining"`
}

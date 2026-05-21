package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ── Customer ─────────────────────────────────────────────────────

type CustomerType string

const (
	CustomerTypePerson  CustomerType = "person"
	CustomerTypeCompany CustomerType = "company"
)

type Customer struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	Code                string
	Name                string
	CustomerType        CustomerType
	Phone               string
	Email               string
	Address             string
	PostalCode          string
	City                string
	NationalID          string
	TaxID               string
	EconomicCode        string
	CreditLimit         decimal.Decimal
	PaymentTermsDays    int
	ReceivableAccountID *uuid.UUID
	FloatingSubID       *uuid.UUID
	IsActive            bool
	Notes               string
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

type CreateCustomerInput struct {
	TenantID            uuid.UUID
	Code                string
	Name                string
	CustomerType        CustomerType
	Phone               string
	Email               string
	Address             string
	PostalCode          string
	City                string
	NationalID          string
	TaxID               string
	EconomicCode        string
	CreditLimit         decimal.Decimal
	PaymentTermsDays    int
	ReceivableAccountID *uuid.UUID
	Notes               string
}

type UpdateCustomerInput struct {
	Name                string
	CustomerType        CustomerType
	Phone               string
	Email               string
	Address             string
	PostalCode          string
	City                string
	NationalID          string
	TaxID               string
	EconomicCode        string
	CreditLimit         decimal.Decimal
	PaymentTermsDays    int
	ReceivableAccountID *uuid.UUID
	IsActive            bool
	Notes               string
}

// ── Sales Document ───────────────────────────────────────────────

type SalesDocType string

const (
	SalesDocQuote   SalesDocType = "quote"
	SalesDocOrder   SalesDocType = "order"
	SalesDocInvoice SalesDocType = "invoice"
	SalesDocReturn  SalesDocType = "return"
)

type SalesDocStatus string

const (
	SalesStatusDraft     SalesDocStatus = "draft"
	SalesStatusConfirmed SalesDocStatus = "confirmed"
	SalesStatusInvoiced  SalesDocStatus = "invoiced"
	SalesStatusVoided    SalesDocStatus = "voided"
)

type SalesDocument struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	DocumentType           SalesDocType
	DocumentNumber         int
	Status                 SalesDocStatus
	DocumentDate           time.Time
	DueDate                *time.Time
	CustomerID             uuid.UUID
	WarehouseID            *uuid.UUID
	Reference              string
	Description            string
	ParentDocumentID       *uuid.UUID
	Subtotal               decimal.Decimal
	DiscountAmount         decimal.Decimal // مجموع تخفیف‌های ردیفی + overall
	OverallDiscount        decimal.Decimal // تخفیف کلی سند
	OverallDiscountPct     decimal.Decimal // درصد تخفیف کلی (اگر استفاده شده)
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
	Lines                  []*SalesDocumentLine
}

type SalesDocumentLine struct {
	ID             uuid.UUID
	DocumentID     uuid.UUID
	LineNo         int
	ProductID      uuid.UUID
	Quantity       decimal.Decimal
	UnitPrice      decimal.Decimal
	DiscountPct    decimal.Decimal
	DiscountAmount decimal.Decimal
	TaxRate        decimal.Decimal
	TaxAmount      decimal.Decimal
	LineSubtotal   decimal.Decimal
	LineTotal      decimal.Decimal
	Description    string
}

type CreateSalesDocInput struct {
	TenantID         uuid.UUID
	FiscalYearID     uuid.UUID
	DocumentType     SalesDocType
	DocumentDate     time.Time
	DueDate          *time.Time
	CustomerID       uuid.UUID
	WarehouseID      *uuid.UUID
	Reference        string
	Description      string
	ParentDocumentID   *uuid.UUID
	OverallDiscount    decimal.Decimal
	OverallDiscountPct decimal.Decimal
	Lines              []SalesLineInput
	CreatedBy          uuid.UUID
}

type SalesLineInput struct {
	ProductID      uuid.UUID
	Quantity       decimal.Decimal
	UnitPrice      decimal.Decimal
	DiscountPct    decimal.Decimal
	DiscountAmount decimal.Decimal
	TaxRate        decimal.Decimal
	Description    string
}

// ── Payment ──────────────────────────────────────────────────────

type PaymentMethod string

const (
	PaymentMethodCash         PaymentMethod = "cash"
	PaymentMethodCard         PaymentMethod = "card"
	PaymentMethodCheque       PaymentMethod = "cheque"
	PaymentMethodBankTransfer PaymentMethod = "bank_transfer"
	PaymentMethodOnline       PaymentMethod = "online"
)

type SalesPayment struct {
	ID                     uuid.UUID
	TenantID               uuid.UUID
	FiscalYearID           uuid.UUID
	PaymentNumber          int
	PaymentDate            time.Time
	CustomerID             uuid.UUID
	SalesDocumentID        *uuid.UUID
	Method                 PaymentMethod
	Amount                 decimal.Decimal
	Reference              string
	Description            string
	CashAccountID          *uuid.UUID
	JournalEntryID         *uuid.UUID
	ReversalJournalEntryID *uuid.UUID
	Status                 SalesDocStatus
	VoidedAt               *time.Time
	VoidedBy               *uuid.UUID
	VoidReason             string
	CreatedAt              time.Time
	CreatedBy              uuid.UUID
	UpdatedAt              time.Time
}

type CreatePaymentInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	PaymentDate     time.Time
	CustomerID      uuid.UUID
	SalesDocumentID *uuid.UUID         // legacy single-invoice link (deprecated when allocations provided)
	Allocations     []AllocationInput  // optional: multi-invoice allocation
	Method          PaymentMethod
	Amount          decimal.Decimal
	Reference       string
	Description     string
	CashAccountID   *uuid.UUID
	CreatedBy       uuid.UUID
}

// ── Settings ─────────────────────────────────────────────────────

type SalesSettings struct {
	TenantID                   uuid.UUID
	DefaultWarehouseID         *uuid.UUID
	DefaultReceivableAccountID *uuid.UUID
	DefaultRevenueAccountID    *uuid.UUID
	DefaultTaxPayableAccountID *uuid.UUID
	DefaultDiscountAccountID   *uuid.UUID
	DefaultCashAccountID       *uuid.UUID
	DefaultTaxRate             decimal.Decimal
	AutoPostJournal            bool
	AutoCreateInventoryDoc     bool
	UpdatedAt                  time.Time
}

type UpdateSalesSettingsInput struct {
	DefaultWarehouseID         *uuid.UUID
	DefaultReceivableAccountID *uuid.UUID
	DefaultRevenueAccountID    *uuid.UUID
	DefaultTaxPayableAccountID *uuid.UUID
	DefaultDiscountAccountID   *uuid.UUID
	DefaultCashAccountID       *uuid.UUID
	DefaultTaxRate             decimal.Decimal
	AutoPostJournal            bool
	AutoCreateInventoryDoc     bool
}

// ── Payment Allocation — تقسیم یک پرداخت بین چند فاکتور ──────────

type PaymentAllocation struct {
	ID              uuid.UUID
	PaymentID       uuid.UUID
	SalesDocumentID uuid.UUID
	Amount          decimal.Decimal
	CreatedAt       time.Time
}

// AllocationInput - input برای ایجاد allocation هنگام Create payment
type AllocationInput struct {
	SalesDocumentID uuid.UUID
	Amount          decimal.Decimal
}

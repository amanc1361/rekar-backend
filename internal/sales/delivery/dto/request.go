package dto

import (
	"github.com/google/uuid"
)

// ── Customers ───────────────────────────────────────────────────

type CreateCustomerRequest struct {
	Code                string     `json:"code"               validate:"omitempty,max=50"` // خالی = خودکار
	Name                string     `json:"name"               validate:"required,min=1,max=200"`
	CustomerType        string     `json:"customer_type"      validate:"omitempty,oneof=person company"`
	Phone               string     `json:"phone"              validate:"omitempty,max=50"`
	Email               string     `json:"email"              validate:"omitempty,email"`
	Address             string     `json:"address"            validate:"omitempty,max=500"`
	PostalCode          string     `json:"postal_code"        validate:"omitempty,max=20"`
	City                string     `json:"city"               validate:"omitempty,max=100"`
	NationalID          string     `json:"national_id"        validate:"omitempty,max=20"`
	TaxID               string     `json:"tax_id"             validate:"omitempty,max=20"`
	EconomicCode        string     `json:"economic_code"      validate:"omitempty,max=20"`
	CreditLimit         string     `json:"credit_limit"       validate:"omitempty"` // decimal as string
	PaymentTermsDays    int        `json:"payment_terms_days" validate:"omitempty,min=0"`
	ReceivableAccountID *uuid.UUID `json:"receivable_account_id"`
	Notes               string     `json:"notes"              validate:"omitempty,max=1000"`
}

type UpdateCustomerRequest struct {
	Name                string     `json:"name"               validate:"required,min=1,max=200"`
	CustomerType        string     `json:"customer_type"      validate:"omitempty,oneof=person company"`
	Phone               string     `json:"phone"              validate:"omitempty,max=50"`
	Email               string     `json:"email"              validate:"omitempty,email"`
	Address             string     `json:"address"            validate:"omitempty,max=500"`
	PostalCode          string     `json:"postal_code"        validate:"omitempty,max=20"`
	City                string     `json:"city"               validate:"omitempty,max=100"`
	NationalID          string     `json:"national_id"        validate:"omitempty,max=20"`
	TaxID               string     `json:"tax_id"             validate:"omitempty,max=20"`
	EconomicCode        string     `json:"economic_code"      validate:"omitempty,max=20"`
	CreditLimit         string     `json:"credit_limit"       validate:"omitempty"`
	PaymentTermsDays    int        `json:"payment_terms_days" validate:"omitempty,min=0"`
	ReceivableAccountID *uuid.UUID `json:"receivable_account_id"`
	IsActive            bool       `json:"is_active"`
	Notes               string     `json:"notes"              validate:"omitempty,max=1000"`
}

// ── Sales Document ──────────────────────────────────────────────

type CreateSalesDocRequest struct {
	FiscalYearID       uuid.UUID  `json:"fiscal_year_id"        validate:"required"`
	DocumentType       string     `json:"document_type"         validate:"required,oneof=quote order invoice return"`
	DocumentDate       string     `json:"document_date"         validate:"required"`
	DueDate            string     `json:"due_date"              validate:"omitempty"`
	CustomerID         uuid.UUID  `json:"customer_id"           validate:"required"`
	WarehouseID        *uuid.UUID `json:"warehouse_id"`
	Reference          string     `json:"reference"             validate:"omitempty,max=200"`
	Description        string     `json:"description"           validate:"omitempty,max=2000"`
	ParentDocumentID   *uuid.UUID `json:"parent_document_id"`
	OverallDiscount    string     `json:"overall_discount"      validate:"omitempty"`
	OverallDiscountPct string     `json:"overall_discount_pct"  validate:"omitempty"`
	// ── Phase 1 fields ─────────────────────────────────────────
	PriceListID      *uuid.UUID `json:"price_list_id"`
	DocDiscountType  string     `json:"doc_discount_type"  validate:"omitempty,oneof=percentage fixed"`
	DocDiscountValue string     `json:"doc_discount_value" validate:"omitempty"`
	CouponCode       string     `json:"coupon_code"        validate:"omitempty,max=50"`
	// ── Phase 3 fields ─────────────────────────────────────────
	SalesAgentID     *uuid.UUID               `json:"sales_agent_id"`
	// نحوه‌ی تسویه: credit | cash | card | transfer (خالی = credit)
	SettlementMethod    string     `json:"settlement_method"    validate:"omitempty,oneof=credit cash card transfer"`
	SettlementAccountID *uuid.UUID `json:"settlement_account_id"`
	// SettlementLines — تسویه‌ی ترکیبی: چند روش پرداخت با مبالغ جدا.
	// اگر پر باشد، settlement_method نادیده گرفته می‌شود و باقی‌مانده‌ی
	// مبلغ فاکتور خودکار نسیه می‌ماند.
	SettlementLines []SettlementLineDTO `json:"settlement_lines" validate:"omitempty,max=6,dive"`
	CommissionShares []CommissionShareRequest `json:"commission_shares" validate:"omitempty,dive"`
	// ───────────────────────────────────────────────────────────
	Lines []SalesLineRequest `json:"lines"                 validate:"required,min=1,dive"`
}

type CommissionShareRequest struct {
	AgentID      uuid.UUID `json:"agent_id"      validate:"required"`
	SharePercent string    `json:"share_percent" validate:"required"`
}

type SalesLineRequest struct {
	ProductID      uuid.UUID `json:"product_id"      validate:"required"`
	Quantity       string    `json:"quantity"        validate:"required"`
	UnitPrice      string    `json:"unit_price"      validate:"required"`
	DiscountPct    string    `json:"discount_pct"    validate:"omitempty"`
	DiscountAmount string    `json:"discount_amount" validate:"omitempty"`
	TaxRate        string    `json:"tax_rate"        validate:"omitempty"`
	Description    string    `json:"description"     validate:"omitempty,max=500"`
	// ── Phase 1 fields ─────────────────────────────────────────
	ItemDiscountType  string `json:"item_discount_type"  validate:"omitempty,oneof=percentage fixed"`
	ItemDiscountValue string `json:"item_discount_value" validate:"omitempty"`
	UnitName         string `json:"unit_name"         validate:"omitempty,max=60"`
	UnitQuantity     string `json:"unit_quantity"     validate:"omitempty"`
	ConversionFactor string `json:"conversion_factor" validate:"omitempty"`
	// محصول پارامتری
	OptionsSnapshot  string `json:"options_snapshot"  validate:"omitempty"`
	OptionsSummary   string `json:"options_summary"   validate:"omitempty,max=500"`
}

type VoidSalesDocRequest struct {
	Reason string `json:"reason" validate:"omitempty,max=500"`
}

// ── Payment ─────────────────────────────────────────────────────

type AllocationRequest struct {
	SalesDocumentID uuid.UUID `json:"sales_document_id" validate:"required"`
	Amount          string    `json:"amount"            validate:"required"`
}

type CreatePaymentRequest struct {
	FiscalYearID    uuid.UUID           `json:"fiscal_year_id"     validate:"required"`
	PaymentDate     string              `json:"payment_date"       validate:"required"`
	CustomerID      uuid.UUID           `json:"customer_id"        validate:"required"`
	SalesDocumentID *uuid.UUID          `json:"sales_document_id"`
	Allocations     []AllocationRequest `json:"allocations"        validate:"omitempty,dive"`
	Method          string              `json:"method"             validate:"required,oneof=cash card cheque bank_transfer online"`
	Amount          string              `json:"amount"             validate:"required"`
	Reference       string              `json:"reference"          validate:"omitempty,max=200"`
	Description     string              `json:"description"        validate:"omitempty,max=2000"`
	CashAccountID   *uuid.UUID          `json:"cash_account_id"`
}

type VoidPaymentRequest struct {
	Reason string `json:"reason" validate:"omitempty,max=500"`
}

// ── Settings ────────────────────────────────────────────────────

type UpdateSalesSettingsRequest struct {
	DefaultWarehouseID         string `json:"default_warehouse_id"          validate:"omitempty,uuid4"`
	DefaultReceivableAccountID string `json:"default_receivable_account_id" validate:"omitempty,uuid4"`
	DefaultRevenueAccountID    string `json:"default_revenue_account_id"    validate:"omitempty,uuid4"`
	DefaultTaxPayableAccountID string `json:"default_tax_payable_account_id" validate:"omitempty,uuid4"`
	DefaultDiscountAccountID   string `json:"default_discount_account_id"   validate:"omitempty,uuid4"`
	DefaultCashAccountID       string `json:"default_cash_account_id"       validate:"omitempty,uuid4"`
	// Phase 3.1
	CommissionExpenseAccountID string `json:"commission_expense_account_id" validate:"omitempty,uuid4"`
	CommissionPayableAccountID string `json:"commission_payable_account_id" validate:"omitempty,uuid4"`
	DefaultTaxRate             string `json:"default_tax_rate"              validate:"omitempty"`
	AutoPostJournal            bool   `json:"auto_post_journal"`
	AutoCreateInventoryDoc     bool   `json:"auto_create_inventory_doc"`
}


// SettlementLineDTO — یک خط تسویه‌ی ترکیبی
type SettlementLineDTO struct {
	Method        string     `json:"method"          validate:"required,oneof=cash card transfer"`
	Amount        string     `json:"amount"          validate:"required"`
	CashAccountID *uuid.UUID `json:"cash_account_id"`
	Reference     string     `json:"reference"       validate:"omitempty,max=200"`
}

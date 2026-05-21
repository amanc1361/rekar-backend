package dto

import "time"

// ── Supplier ─────────────────────────────────────────────────────

type CreateSupplierRequest struct {
	Code             string  `json:"code"`
	Name             string  `json:"name" validate:"required,min=2"`
	SupplierType     string  `json:"supplier_type"`
	Phone            string  `json:"phone"`
	Email            string  `json:"email" validate:"omitempty,email"`
	Address          string  `json:"address"`
	PostalCode       string  `json:"postal_code"`
	City             string  `json:"city"`
	NationalID       string  `json:"national_id"`
	TaxID            string  `json:"tax_id"`
	EconomicCode     string  `json:"economic_code"`
	PaymentTermsDays int     `json:"payment_terms_days"`
	PayableAccountID *string `json:"payable_account_id"`
	Notes            string  `json:"notes"`
}

type UpdateSupplierRequest struct {
	Name             string  `json:"name" validate:"required,min=2"`
	SupplierType     string  `json:"supplier_type"`
	Phone            string  `json:"phone"`
	Email            string  `json:"email" validate:"omitempty,email"`
	Address          string  `json:"address"`
	PostalCode       string  `json:"postal_code"`
	City             string  `json:"city"`
	NationalID       string  `json:"national_id"`
	TaxID            string  `json:"tax_id"`
	EconomicCode     string  `json:"economic_code"`
	PaymentTermsDays int     `json:"payment_terms_days"`
	PayableAccountID *string `json:"payable_account_id"`
	IsActive         bool    `json:"is_active"`
	Notes            string  `json:"notes"`
}

type SupplierResponse struct {
	ID               string    `json:"id"`
	Code             string    `json:"code"`
	Name             string    `json:"name"`
	SupplierType     string    `json:"supplier_type"`
	Phone            string    `json:"phone"`
	Email            string    `json:"email"`
	Address          string    `json:"address"`
	PostalCode       string    `json:"postal_code"`
	City             string    `json:"city"`
	NationalID       string    `json:"national_id"`
	TaxID            string    `json:"tax_id"`
	EconomicCode     string    `json:"economic_code"`
	PaymentTermsDays int       `json:"payment_terms_days"`
	PayableAccountID *string   `json:"payable_account_id"`
	FloatingSubID    *string   `json:"floating_sub_id"`
	IsActive         bool      `json:"is_active"`
	Notes            string    `json:"notes"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ── Document ──────────────────────────────────────────────────────

type PurchaseDocLineRequest struct {
	ProductID   string `json:"product_id" validate:"required,uuid"`
	Description string `json:"description"`
	Quantity    string `json:"quantity" validate:"required"`
	UnitPrice   string `json:"unit_price" validate:"required"`
	DiscountPct string `json:"discount_pct"`
	TaxRate     string `json:"tax_rate"`
}

type CreatePurchaseDocRequest struct {
	FiscalYearID       string                    `json:"fiscal_year_id" validate:"required,uuid"`
	DocumentType       string                    `json:"document_type" validate:"required,oneof=order invoice return"`
	DocumentDate       string                    `json:"document_date" validate:"required"`
	DueDate            string                    `json:"due_date"`
	SupplierID         string                    `json:"supplier_id" validate:"required,uuid"`
	WarehouseID        string                    `json:"warehouse_id"`
	Reference          string                    `json:"reference"`
	Description        string                    `json:"description"`
	ParentDocumentID   string                    `json:"parent_document_id"`
	OverallDiscount    string                    `json:"overall_discount"`
	OverallDiscountPct string                    `json:"overall_discount_pct"`
	Lines              []PurchaseDocLineRequest  `json:"lines" validate:"required,min=1,dive"`
}

type UpdatePurchaseDocRequest = CreatePurchaseDocRequest

type VoidPurchaseDocRequest struct {
	Reason string `json:"reason"`
}

type PurchaseDocLineResponse struct {
	ID             string `json:"id"`
	LineNo         int    `json:"line_no"`
	ProductID      string `json:"product_id"`
	Description    string `json:"description"`
	Quantity       string `json:"quantity"`
	UnitPrice      string `json:"unit_price"`
	DiscountPct    string `json:"discount_pct"`
	DiscountAmount string `json:"discount_amount"`
	TaxRate        string `json:"tax_rate"`
	TaxAmount      string `json:"tax_amount"`
	LineTotal      string `json:"line_total"`
}

type PurchaseDocResponse struct {
	ID                       string                    `json:"id"`
	TenantID                 string                    `json:"tenant_id"`
	FiscalYearID             string                    `json:"fiscal_year_id"`
	DocumentType             string                    `json:"document_type"`
	DocumentNumber           int                       `json:"document_number"`
	Status                   string                    `json:"status"`
	DocumentDate             string                    `json:"document_date"`
	DueDate                  *string                   `json:"due_date"`
	SupplierID               string                    `json:"supplier_id"`
	WarehouseID              *string                   `json:"warehouse_id"`
	Reference                string                    `json:"reference"`
	Description              string                    `json:"description"`
	ParentDocumentID         *string                   `json:"parent_document_id"`
	Subtotal                 string                    `json:"subtotal"`
	DiscountAmount           string                    `json:"discount_amount"`
	OverallDiscount          string                    `json:"overall_discount"`
	OverallDiscountPct       string                    `json:"overall_discount_pct"`
	TaxAmount                string                    `json:"tax_amount"`
	TotalAmount              string                    `json:"total_amount"`
	PaidAmount               string                    `json:"paid_amount"`
	JournalEntryID           *string                   `json:"journal_entry_id"`
	InventoryDocID           *string                   `json:"inventory_doc_id"`
	ReversalJournalEntryID   *string                   `json:"reversal_journal_entry_id"`
	ConfirmedAt              *time.Time                `json:"confirmed_at"`
	ConfirmedBy              *string                   `json:"confirmed_by"`
	VoidedAt                 *time.Time                `json:"voided_at"`
	VoidedBy                 *string                   `json:"voided_by"`
	VoidReason               string                    `json:"void_reason"`
	CreatedAt                time.Time                 `json:"created_at"`
	CreatedBy                string                    `json:"created_by"`
	Lines                    []PurchaseDocLineResponse `json:"lines"`
}

// ── Payment ───────────────────────────────────────────────────────

type PurchasePaymentAllocRequest struct {
	PurchaseDocumentID string `json:"purchase_document_id" validate:"required,uuid"`
	Amount             string `json:"amount" validate:"required"`
}

type CreatePurchasePaymentRequest struct {
	FiscalYearID       string                        `json:"fiscal_year_id" validate:"required,uuid"`
	PaymentDate        string                        `json:"payment_date" validate:"required"`
	SupplierID         string                        `json:"supplier_id" validate:"required,uuid"`
	PurchaseDocumentID string                        `json:"purchase_document_id"`
	Method             string                        `json:"method" validate:"required,oneof=cash bank_transfer card cheque other"`
	Amount             string                        `json:"amount" validate:"required"`
	Reference          string                        `json:"reference"`
	Description        string                        `json:"description"`
	CashAccountID      string                        `json:"cash_account_id"`
	Allocations        []PurchasePaymentAllocRequest `json:"allocations"`
}

type PurchasePaymentResponse struct {
	ID                     string     `json:"id"`
	PaymentNumber          int        `json:"payment_number"`
	PaymentDate            string     `json:"payment_date"`
	SupplierID             string     `json:"supplier_id"`
	PurchaseDocumentID     *string    `json:"purchase_document_id"`
	Method                 string     `json:"method"`
	Amount                 string     `json:"amount"`
	Reference              string     `json:"reference"`
	Description            string     `json:"description"`
	CashAccountID          *string    `json:"cash_account_id"`
	JournalEntryID         *string    `json:"journal_entry_id"`
	IsVoided               bool       `json:"is_voided"`
	VoidedAt               *time.Time `json:"voided_at"`
	VoidReason             string     `json:"void_reason"`
	CreatedAt              time.Time  `json:"created_at"`
}

// ── Settings ──────────────────────────────────────────────────────

type PurchasesSettingsResponse struct {
	DefaultPayableAccountID      *string `json:"default_payable_account_id"`
	DefaultCashAccountID         *string `json:"default_cash_account_id"`
	DefaultPurchaseAccountID     *string `json:"default_purchase_account_id"`
	DefaultTaxAccountID          *string `json:"default_tax_account_id"`
	DefaultWarehouseID           *string `json:"default_warehouse_id"`
	DefaultSupplierFloatingSubID *string `json:"default_supplier_floating_sub_id"`
	DefaultTaxRate               string  `json:"default_tax_rate"`
	RequireSupplierCode          bool    `json:"require_supplier_code"`
}

type UpdatePurchasesSettingsRequest struct {
	DefaultPayableAccountID      *string `json:"default_payable_account_id"`
	DefaultCashAccountID         *string `json:"default_cash_account_id"`
	DefaultPurchaseAccountID     *string `json:"default_purchase_account_id"`
	DefaultTaxAccountID          *string `json:"default_tax_account_id"`
	DefaultWarehouseID           *string `json:"default_warehouse_id"`
	DefaultSupplierFloatingSubID *string `json:"default_supplier_floating_sub_id"`
	DefaultTaxRate               string  `json:"default_tax_rate"`
	RequireSupplierCode          bool    `json:"require_supplier_code"`
}

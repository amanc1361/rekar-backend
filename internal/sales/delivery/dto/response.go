package dto

import (
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
)

type CustomerResponse struct {
	ID                  string     `json:"id"`
	Code                string     `json:"code"`
	Name                string     `json:"name"`
	CustomerType        string     `json:"customer_type"`
	Phone               string     `json:"phone"`
	Email               string     `json:"email"`
	Address             string     `json:"address"`
	PostalCode          string     `json:"postal_code"`
	City                string     `json:"city"`
	NationalID          string     `json:"national_id"`
	TaxID               string     `json:"tax_id"`
	EconomicCode        string     `json:"economic_code"`
	CreditLimit         string     `json:"credit_limit"`
	PaymentTermsDays    int        `json:"payment_terms_days"`
	ReceivableAccountID *uuid.UUID `json:"receivable_account_id"`
	FloatingSubID       *uuid.UUID `json:"floating_sub_id"`
	IsActive            bool       `json:"is_active"`
	Notes               string     `json:"notes"`
	Latitude            *string    `json:"latitude"`  // Phase 4.3
	Longitude           *string    `json:"longitude"` // Phase 4.3
	CreatedAt           string     `json:"created_at"`
	UpdatedAt           string     `json:"updated_at"`
}

func ToCustomerResponse(c *domain.Customer) *CustomerResponse {
	resp := &CustomerResponse{
		ID:                  c.ID.String(),
		Code:                c.Code,
		Name:                c.Name,
		CustomerType:        string(c.CustomerType),
		Phone:               c.Phone,
		Email:               c.Email,
		Address:             c.Address,
		PostalCode:          c.PostalCode,
		City:                c.City,
		NationalID:          c.NationalID,
		TaxID:               c.TaxID,
		EconomicCode:        c.EconomicCode,
		CreditLimit:         c.CreditLimit.String(),
		PaymentTermsDays:    c.PaymentTermsDays,
		ReceivableAccountID: c.ReceivableAccountID,
		FloatingSubID:       c.FloatingSubID,
		IsActive:            c.IsActive,
		Notes:               c.Notes,
		CreatedAt:           c.CreatedAt.Format("2006-01-02T15:04:05Z"),
		UpdatedAt:           c.UpdatedAt.Format("2006-01-02T15:04:05Z"),
	}
	if c.Latitude != nil {
		s := c.Latitude.String()
		resp.Latitude = &s
	}
	if c.Longitude != nil {
		s := c.Longitude.String()
		resp.Longitude = &s
	}
	return resp
}

type SalesDocLineResponse struct {
	ID             string `json:"id"`
	LineNo         int    `json:"line_no"`
	ProductID      string `json:"product_id"`
	Quantity       string `json:"quantity"`
	UnitPrice      string `json:"unit_price"`
	DiscountPct    string `json:"discount_pct"`
	DiscountAmount string `json:"discount_amount"`
	TaxRate        string `json:"tax_rate"`
	TaxAmount      string `json:"tax_amount"`
	LineSubtotal   string `json:"line_subtotal"`
	LineTotal      string `json:"line_total"`
	Description    string `json:"description"`
	// Phase 1
	BaseUnitPrice      string `json:"base_unit_price"`
	ItemDiscountType   string `json:"item_discount_type"`
	ItemDiscountValue  string `json:"item_discount_value"`
	ItemDiscountAmount string `json:"item_discount_amount"`
	UnitName           string `json:"unit_name"`
	UnitQuantity       string `json:"unit_quantity"`
	ConversionFactor   string `json:"conversion_factor"`
	OptionsSnapshot    string `json:"options_snapshot"`
	OptionsSummary     string `json:"options_summary"`
}

type SalesDocResponse struct {
	ID                     string     `json:"id"`
	FiscalYearID           string     `json:"fiscal_year_id"`
	DocumentType           string     `json:"document_type"`
	DocumentNumber         int        `json:"document_number"`
	Status                 string     `json:"status"`
	DocumentDate           string     `json:"document_date"`
	DueDate                *string    `json:"due_date"`
	CustomerID             string     `json:"customer_id"`
	WarehouseID            *uuid.UUID `json:"warehouse_id"`
	Reference              string     `json:"reference"`
	Description            string     `json:"description"`
	ParentDocumentID       *uuid.UUID `json:"parent_document_id"`
	Subtotal               string     `json:"subtotal"`
	DiscountAmount         string     `json:"discount_amount"`
	OverallDiscount        string     `json:"overall_discount"`
	OverallDiscountPct     string     `json:"overall_discount_pct"`
	TaxAmount              string     `json:"tax_amount"`
	TotalAmount            string     `json:"total_amount"`
	PaidAmount             string     `json:"paid_amount"`
	SettlementMethod       string     `json:"settlement_method"`
	SettlementAccountID    *uuid.UUID `json:"settlement_account_id"`
	AutoPaymentID          *uuid.UUID `json:"auto_payment_id"`
	JournalEntryID         *uuid.UUID `json:"journal_entry_id"`
	InventoryDocID         *uuid.UUID `json:"inventory_doc_id"`
	ReversalJournalEntryID *uuid.UUID `json:"reversal_journal_entry_id"`
	// Phase 1
	PriceListID          *uuid.UUID `json:"price_list_id"`
	DocDiscountType      string     `json:"doc_discount_type"`
	DocDiscountValue     string     `json:"doc_discount_value"`
	DocDiscountAmount    string     `json:"doc_discount_amount"`
	CouponID             *uuid.UUID `json:"coupon_id"`
	CouponDiscountAmount string     `json:"coupon_discount_amount"`
	TotalDiscountAmount  string     `json:"total_discount_amount"`
	// Phase 3
	SalesAgentID      *uuid.UUID             `json:"sales_agent_id"`
	AgentRoleSnapshot string                 `json:"agent_role_snapshot"`
	Lines             []SalesDocLineResponse `json:"lines"`
	CreatedAt         string                 `json:"created_at"`
}

func ToSalesDocResponse(d *domain.SalesDocument) *SalesDocResponse {
	var due *string
	if d.DueDate != nil {
		s := d.DueDate.Format("2006-01-02")
		due = &s
	}
	lines := make([]SalesDocLineResponse, 0, len(d.Lines))
	for _, l := range d.Lines {
		lines = append(lines, SalesDocLineResponse{
			ID:             l.ID.String(),
			LineNo:         l.LineNo,
			ProductID:      l.ProductID.String(),
			Quantity:       l.Quantity.String(),
			UnitPrice:      l.UnitPrice.String(),
			DiscountPct:    l.DiscountPct.String(),
			DiscountAmount: l.DiscountAmount.String(),
			TaxRate:        l.TaxRate.String(),
			TaxAmount:      l.TaxAmount.String(),
			LineSubtotal:   l.LineSubtotal.String(),
			LineTotal:      l.LineTotal.String(),
			Description:    l.Description,
			// Phase 1
			BaseUnitPrice:      l.BaseUnitPrice.String(),
			ItemDiscountType:   l.ItemDiscountType,
			ItemDiscountValue:  l.ItemDiscountValue.String(),
			ItemDiscountAmount: l.ItemDiscountAmount.String(),
			UnitName:           l.UnitName,
			UnitQuantity:       l.UnitQuantity.String(),
			ConversionFactor:   l.ConversionFactor.String(),
			OptionsSnapshot:    l.OptionsSnapshot,
			OptionsSummary:     l.OptionsSummary,
		})
	}
	return &SalesDocResponse{
		ID:                     d.ID.String(),
		FiscalYearID:           d.FiscalYearID.String(),
		DocumentType:           string(d.DocumentType),
		DocumentNumber:         d.DocumentNumber,
		Status:                 string(d.Status),
		DocumentDate:           d.DocumentDate.Format("2006-01-02"),
		DueDate:                due,
		CustomerID:             d.CustomerID.String(),
		WarehouseID:            d.WarehouseID,
		Reference:              d.Reference,
		Description:            d.Description,
		ParentDocumentID:       d.ParentDocumentID,
		Subtotal:               d.Subtotal.String(),
		DiscountAmount:         d.DiscountAmount.String(),
		OverallDiscount:        d.OverallDiscount.String(),
		OverallDiscountPct:     d.OverallDiscountPct.String(),
		TaxAmount:              d.TaxAmount.String(),
		TotalAmount:            d.TotalAmount.String(),
		PaidAmount:             d.PaidAmount.String(),
		SettlementMethod:       string(d.SettlementMethod),
		SettlementAccountID:    d.SettlementAccountID,
		AutoPaymentID:          d.AutoPaymentID,
		JournalEntryID:         d.JournalEntryID,
		InventoryDocID:         d.InventoryDocID,
		ReversalJournalEntryID: d.ReversalJournalEntryID,
		// Phase 1
		PriceListID:          d.PriceListID,
		DocDiscountType:      d.DocDiscountType,
		DocDiscountValue:     d.DocDiscountValue.String(),
		DocDiscountAmount:    d.DocDiscountAmount.String(),
		CouponID:             d.CouponID,
		CouponDiscountAmount: d.CouponDiscountAmount.String(),
		TotalDiscountAmount:  d.TotalDiscountAmount.String(),
		// Phase 3
		SalesAgentID:      d.SalesAgentID,
		AgentRoleSnapshot: d.AgentRoleSnapshot,
		Lines:             lines,
		CreatedAt:         d.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

type PaymentResponse struct {
	ID                     string     `json:"id"`
	FiscalYearID           string     `json:"fiscal_year_id"`
	PaymentNumber          int        `json:"payment_number"`
	PaymentDate            string     `json:"payment_date"`
	CustomerID             string     `json:"customer_id"`
	SalesDocumentID        *uuid.UUID `json:"sales_document_id"`
	Method                 string     `json:"method"`
	Amount                 string     `json:"amount"`
	Reference              string     `json:"reference"`
	Description            string     `json:"description"`
	CashAccountID          *uuid.UUID `json:"cash_account_id"`
	JournalEntryID         *uuid.UUID `json:"journal_entry_id"`
	ReversalJournalEntryID *uuid.UUID `json:"reversal_journal_entry_id"`
	Status                 string     `json:"status"`
	CreatedAt              string     `json:"created_at"`
}

func ToPaymentResponse(p *domain.SalesPayment) *PaymentResponse {
	return &PaymentResponse{
		ID:                     p.ID.String(),
		FiscalYearID:           p.FiscalYearID.String(),
		PaymentNumber:          p.PaymentNumber,
		PaymentDate:            p.PaymentDate.Format("2006-01-02"),
		CustomerID:             p.CustomerID.String(),
		SalesDocumentID:        p.SalesDocumentID,
		Method:                 string(p.Method),
		Amount:                 p.Amount.String(),
		Reference:              p.Reference,
		Description:            p.Description,
		CashAccountID:          p.CashAccountID,
		JournalEntryID:         p.JournalEntryID,
		ReversalJournalEntryID: p.ReversalJournalEntryID,
		Status:                 string(p.Status),
		CreatedAt:              p.CreatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

type SalesSettingsResponse struct {
	TenantID                   string     `json:"tenant_id"`
	DefaultWarehouseID         *uuid.UUID `json:"default_warehouse_id"`
	DefaultReceivableAccountID *uuid.UUID `json:"default_receivable_account_id"`
	DefaultRevenueAccountID    *uuid.UUID `json:"default_revenue_account_id"`
	DefaultTaxPayableAccountID *uuid.UUID `json:"default_tax_payable_account_id"`
	DefaultDiscountAccountID   *uuid.UUID `json:"default_discount_account_id"`
	DefaultCashAccountID       *uuid.UUID `json:"default_cash_account_id"`
	// Phase 3.1
	CommissionExpenseAccountID *uuid.UUID `json:"commission_expense_account_id"`
	CommissionPayableAccountID *uuid.UUID `json:"commission_payable_account_id"`
	DefaultTaxRate             string     `json:"default_tax_rate"`
	AutoPostJournal            bool       `json:"auto_post_journal"`
	AutoCreateInventoryDoc     bool       `json:"auto_create_inventory_doc"`
	UpdatedAt                  string     `json:"updated_at"`
}

func ToSalesSettingsResponse(s *domain.SalesSettings) *SalesSettingsResponse {
	return &SalesSettingsResponse{
		TenantID:                   s.TenantID.String(),
		DefaultWarehouseID:         s.DefaultWarehouseID,
		DefaultReceivableAccountID: s.DefaultReceivableAccountID,
		DefaultRevenueAccountID:    s.DefaultRevenueAccountID,
		DefaultTaxPayableAccountID: s.DefaultTaxPayableAccountID,
		DefaultDiscountAccountID:   s.DefaultDiscountAccountID,
		DefaultCashAccountID:       s.DefaultCashAccountID,
		// Phase 3.1
		CommissionExpenseAccountID: s.CommissionExpenseAccountID,
		CommissionPayableAccountID: s.CommissionPayableAccountID,
		DefaultTaxRate:             s.DefaultTaxRate.String(),
		AutoPostJournal:            s.AutoPostJournal,
		AutoCreateInventoryDoc:     s.AutoCreateInventoryDoc,
		UpdatedAt:                  s.UpdatedAt.Format("2006-01-02T15:04:05Z"),
	}
}

type CustomerBalanceResponse struct {
	TotalInvoices string `json:"total_invoices"`
	TotalPaid     string `json:"total_paid"`
	Balance       string `json:"balance"`
}

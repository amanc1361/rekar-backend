package dto

import (
	"github.com/saas-accounting/backend/internal/purchases/domain"
)

func ToSupplierResponse(s *domain.Supplier) *SupplierResponse {
	r := &SupplierResponse{
		ID: s.ID.String(), Code: s.Code, Name: s.Name,
		SupplierType:     string(s.SupplierType),
		Phone:            s.Phone, Email: s.Email, Address: s.Address,
		PostalCode:       s.PostalCode, City: s.City,
		NationalID:       s.NationalID, TaxID: s.TaxID, EconomicCode: s.EconomicCode,
		PaymentTermsDays: s.PaymentTermsDays,
		IsActive:         s.IsActive, Notes: s.Notes,
		CreatedAt:        s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
	if s.PayableAccountID != nil {
		v := s.PayableAccountID.String()
		r.PayableAccountID = &v
	}
	if s.FloatingSubID != nil {
		v := s.FloatingSubID.String()
		r.FloatingSubID = &v
	}
	return r
}

func ToPurchaseDocResponse(d *domain.PurchaseDocument) *PurchaseDocResponse {
	r := &PurchaseDocResponse{
		ID: d.ID.String(), TenantID: d.TenantID.String(),
		FiscalYearID:       d.FiscalYearID.String(),
		DocumentType:       string(d.DocumentType),
		DocumentNumber:     d.DocumentNumber,
		Status:             string(d.Status),
		DocumentDate:       d.DocumentDate.Format("2006-01-02"),
		SupplierID:         d.SupplierID.String(),
		Reference:          d.Reference, Description: d.Description,
		Subtotal:           d.Subtotal.String(),
		DiscountAmount:     d.DiscountAmount.String(),
		OverallDiscount:    d.OverallDiscount.String(),
		OverallDiscountPct: d.OverallDiscountPct.String(),
		TaxAmount:          d.TaxAmount.String(),
		TotalAmount:        d.TotalAmount.String(),
		PaidAmount:         d.PaidAmount.String(),
		ConfirmedAt:        d.ConfirmedAt, VoidedAt: d.VoidedAt,
		VoidReason: d.VoidReason,
		CreatedAt:  d.CreatedAt, CreatedBy: d.CreatedBy.String(),
		Lines: make([]PurchaseDocLineResponse, len(d.Lines)),
	}
	if d.DueDate != nil {
		s := d.DueDate.Format("2006-01-02")
		r.DueDate = &s
	}
	if d.WarehouseID != nil {
		s := d.WarehouseID.String()
		r.WarehouseID = &s
	}
	if d.ParentDocumentID != nil {
		s := d.ParentDocumentID.String()
		r.ParentDocumentID = &s
	}
	if d.JournalEntryID != nil {
		s := d.JournalEntryID.String()
		r.JournalEntryID = &s
	}
	if d.InventoryDocID != nil {
		s := d.InventoryDocID.String()
		r.InventoryDocID = &s
	}
	if d.ReversalJournalEntryID != nil {
		s := d.ReversalJournalEntryID.String()
		r.ReversalJournalEntryID = &s
	}
	if d.ConfirmedBy != nil {
		s := d.ConfirmedBy.String()
		r.ConfirmedBy = &s
	}
	if d.VoidedBy != nil {
		s := d.VoidedBy.String()
		r.VoidedBy = &s
	}
	for i, l := range d.Lines {
		r.Lines[i] = PurchaseDocLineResponse{
			ID: l.ID.String(), LineNo: l.LineNo,
			ProductID:      l.ProductID.String(),
			Description:    l.Description,
			Quantity:       l.Quantity.String(),
			UnitPrice:      l.UnitPrice.String(),
			DiscountPct:    l.DiscountPct.String(),
			DiscountAmount: l.DiscountAmount.String(),
			TaxRate:        l.TaxRate.String(),
			TaxAmount:      l.TaxAmount.String(),
			LineTotal:      l.LineTotal.String(),
		}
	}
	return r
}

func ToPurchasePaymentResponse(p *domain.PurchasePayment) *PurchasePaymentResponse {
	r := &PurchasePaymentResponse{
		ID: p.ID.String(), PaymentNumber: p.PaymentNumber,
		PaymentDate:   p.PaymentDate.Format("2006-01-02"),
		SupplierID:    p.SupplierID.String(),
		Method:        string(p.Method),
		Amount:        p.Amount.String(),
		Reference:     p.Reference, Description: p.Description,
		IsVoided:      p.IsVoided,
		VoidedAt:      p.VoidedAt, VoidReason: p.VoidReason,
		CreatedAt: p.CreatedAt,
	}
	if p.PurchaseDocumentID != nil {
		s := p.PurchaseDocumentID.String()
		r.PurchaseDocumentID = &s
	}
	if p.CashAccountID != nil {
		s := p.CashAccountID.String()
		r.CashAccountID = &s
	}
	if p.JournalEntryID != nil {
		s := p.JournalEntryID.String()
		r.JournalEntryID = &s
	}
	return r
}

func ToSettingsResponse(s *domain.PurchasesSettings) *PurchasesSettingsResponse {
	r := &PurchasesSettingsResponse{
		DefaultTaxRate:      s.DefaultTaxRate.String(),
		RequireSupplierCode: s.RequireSupplierCode,
	}
	if s.DefaultPayableAccountID != nil {
		v := s.DefaultPayableAccountID.String()
		r.DefaultPayableAccountID = &v
	}
	if s.DefaultCashAccountID != nil {
		v := s.DefaultCashAccountID.String()
		r.DefaultCashAccountID = &v
	}
	if s.DefaultPurchaseAccountID != nil {
		v := s.DefaultPurchaseAccountID.String()
		r.DefaultPurchaseAccountID = &v
	}
	if s.DefaultTaxAccountID != nil {
		v := s.DefaultTaxAccountID.String()
		r.DefaultTaxAccountID = &v
	}
	if s.DefaultWarehouseID != nil {
		v := s.DefaultWarehouseID.String()
		r.DefaultWarehouseID = &v
	}
	if s.DefaultSupplierFloatingSubID != nil {
		v := s.DefaultSupplierFloatingSubID.String()
		r.DefaultSupplierFloatingSubID = &v
	}
	return r
}

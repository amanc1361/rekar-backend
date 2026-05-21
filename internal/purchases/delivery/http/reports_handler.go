package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// PurchasesByPeriod GET /purchases/reports/by-period
func (h *Handler) PurchasesByPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	var fyID *uuid.UUID
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			fyID = &id
		}
	}
	var from, to *time.Time
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			from = &t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			to = &t
		}
	}

	rows, err := h.reports.PurchasesByPeriod(r.Context(), tenantID, fyID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}

	type item struct {
		Period       string `json:"period"`
		InvoiceCount int    `json:"invoice_count"`
		Subtotal     string `json:"subtotal"`
		Discount     string `json:"discount"`
		Tax          string `json:"tax"`
		Total        string `json:"total"`
		PaidAmount   string `json:"paid_amount"`
		Balance      string `json:"balance"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			Period: r.Period, InvoiceCount: r.InvoiceCount,
			Subtotal: r.Subtotal.String(), Discount: r.Discount.String(),
			Tax: r.Tax.String(), Total: r.Total.String(),
			PaidAmount: r.PaidAmount.String(), Balance: r.Balance.String(),
		})
	}
	response.OK(w, out)
}

// TopSuppliers GET /purchases/reports/top-suppliers
func (h *Handler) TopSuppliers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	var fyID *uuid.UUID
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			fyID = &id
		}
	}
	limit := 20
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}

	rows, err := h.reports.TopSuppliers(r.Context(), tenantID, fyID, limit)
	if err != nil {
		response.Error(w, err)
		return
	}

	type item struct {
		SupplierID   string `json:"supplier_id"`
		SupplierCode string `json:"supplier_code"`
		SupplierName string `json:"supplier_name"`
		InvoiceCount int    `json:"invoice_count"`
		TotalAmount  string `json:"total_amount"`
		PaidAmount   string `json:"paid_amount"`
		Balance      string `json:"balance"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			SupplierID: r.SupplierID.String(), SupplierCode: r.SupplierCode, SupplierName: r.SupplierName,
			InvoiceCount: r.InvoiceCount, TotalAmount: r.TotalAmount.String(),
			PaidAmount: r.PaidAmount.String(), Balance: r.Balance.String(),
		})
	}
	response.OK(w, out)
}

// TopProducts GET /purchases/reports/top-products
func (h *Handler) TopProducts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	var fyID *uuid.UUID
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			fyID = &id
		}
	}
	limit := 20
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}

	rows, err := h.reports.TopProducts(r.Context(), tenantID, fyID, limit)
	if err != nil {
		response.Error(w, err)
		return
	}

	type item struct {
		ProductID    string `json:"product_id"`
		ProductCode  string `json:"product_code"`
		ProductName  string `json:"product_name"`
		Quantity     string `json:"quantity"`
		TotalAmount  string `json:"total_amount"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			ProductID:   r.ProductID.String(),
			ProductCode: r.ProductCode,
			ProductName: r.ProductName,
			Quantity:    r.Quantity.String(),
			TotalAmount: r.TotalAmount.String(),
		})
	}
	response.OK(w, out)
}

// PayablesAging GET /purchases/reports/aging
func (h *Handler) PayablesAging(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	var asOf time.Time
	if v := q.Get("as_of"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			asOf = t
		}
	}
	if asOf.IsZero() {
		asOf = time.Now()
	}

	rows, err := h.reports.PayablesAging(r.Context(), tenantID, asOf)
	if err != nil {
		response.Error(w, err)
		return
	}

	type item struct {
		SupplierID   string `json:"supplier_id"`
		SupplierCode string `json:"supplier_code"`
		SupplierName string `json:"supplier_name"`
		Current      string `json:"current"`
		D30          string `json:"d_30"`
		D60          string `json:"d_60"`
		D90          string `json:"d_90"`
		Over90       string `json:"over_90"`
		Total        string `json:"total"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			SupplierID: r.SupplierID.String(), SupplierCode: r.SupplierCode, SupplierName: r.SupplierName,
			Current: r.Current.String(), D30: r.D30.String(), D60: r.D60.String(),
			D90: r.D90.String(), Over90: r.Over90.String(), Total: r.Total.String(),
		})
	}
	response.OK(w, out)
}

// PurchasesSummary GET /purchases/reports/summary
func (h *Handler) PurchasesSummary(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	var fyID *uuid.UUID
	if v := q.Get("fiscal_year_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			fyID = &id
		}
	}
	asOf := time.Now()
	if v := q.Get("as_of"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			asOf = t
		}
	}

	s, err := h.reports.Summary(r.Context(), tenantID, fyID, asOf)
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, map[string]any{
		"invoice_count":       s.InvoiceCount,
		"total_purchases":     s.TotalPurchases.String(),
		"total_payable":       s.TotalPayable.String(),
		"total_paid":          s.TotalPaid.String(),
		"return_count":        s.ReturnCount,
		"total_returns":       s.TotalReturns.String(),
		"order_count":         s.OrderCount,
		"top_supplier_name":   s.TopSupplierName,
		"top_supplier_amount": s.TopSupplierAmount.String(),
		"as_of_date":          asOf.Format("2006-01-02"),
	})
}

// SupplierStatement GET /purchases/suppliers/{id}/statement
func (h *Handler) SupplierStatement(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	var from, to time.Time
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			from = t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			to = t
		}
	}
	if to.IsZero() {
		to = time.Now()
	}
	if from.IsZero() {
		from = to.AddDate(0, -1, 0) // default: last 1 month
	}

	st, err := h.statements.Generate(r.Context(), tenantID, id, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}

	type entry struct {
		Date        string `json:"date"`
		EntryType   string `json:"entry_type"`
		DocumentID  string `json:"document_id"`
		DocumentNum int    `json:"document_num"`
		Description string `json:"description"`
		Debit       string `json:"debit"`
		Credit      string `json:"credit"`
		Balance     string `json:"balance"`
	}
	entries := make([]entry, 0, len(st.Entries))
	for _, e := range st.Entries {
		entries = append(entries, entry{
			Date: e.Date.Format("2006-01-02"), EntryType: e.EntryType,
			DocumentID: e.DocumentID.String(), DocumentNum: e.DocumentNum,
			Description: e.Description,
			Debit:       e.Debit.String(), Credit: e.Credit.String(),
			Balance: e.Balance.String(),
		})
	}

	response.OK(w, map[string]any{
		"supplier_id":     st.SupplierID.String(),
		"supplier_name":   st.SupplierName,
		"supplier_code":   st.SupplierCode,
		"from_date":       st.FromDate.Format("2006-01-02"),
		"to_date":         st.ToDate.Format("2006-01-02"),
		"opening_balance": st.OpeningBalance.String(),
		"total_debit":     st.TotalDebit.String(),
		"total_credit":    st.TotalCredit.String(),
		"closing_balance": st.ClosingBalance.String(),
		"entries":         entries,
	})
}

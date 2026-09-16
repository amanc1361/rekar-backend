package http

import (
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/xlsxreport"
	"github.com/saas-accounting/backend/internal/sales/usecase/reports"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) SalesByPeriod(w http.ResponseWriter, r *http.Request) {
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

	rows, err := h.reports.SalesByPeriod(r.Context(), tenantID, fyID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := reports.ExportSalesByPeriod(rows, r.URL.Query().Get("period_label"))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "sales-by-period.xlsx", buf)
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

func (h *Handler) TopCustomers(w http.ResponseWriter, r *http.Request) {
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

	rows, err := h.reports.TopCustomers(r.Context(), tenantID, fyID, limit)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := reports.ExportTopCustomers(rows, r.URL.Query().Get("period_label"))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "top-customers.xlsx", buf)
		return
	}

	type item struct {
		CustomerID   string `json:"customer_id"`
		CustomerCode string `json:"customer_code"`
		CustomerName string `json:"customer_name"`
		InvoiceCount int    `json:"invoice_count"`
		TotalAmount  string `json:"total_amount"`
		PaidAmount   string `json:"paid_amount"`
		Balance      string `json:"balance"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			CustomerID: r.CustomerID.String(), CustomerCode: r.CustomerCode, CustomerName: r.CustomerName,
			InvoiceCount: r.InvoiceCount, TotalAmount: r.TotalAmount.String(),
			PaidAmount: r.PaidAmount.String(), Balance: r.Balance.String(),
		})
	}
	response.OK(w, out)
}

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

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := reports.ExportTopProducts(rows, r.URL.Query().Get("period_label"))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "top-products.xlsx", buf)
		return
	}

	type item struct {
		ProductID   string `json:"product_id"`
		ProductCode string `json:"product_code"`
		ProductName string `json:"product_name"`
		Quantity    string `json:"quantity"`
		Revenue     string `json:"revenue"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			ProductID: r.ProductID.String(), ProductCode: r.ProductCode, ProductName: r.ProductName,
			Quantity: r.Quantity.String(), Revenue: r.Revenue.String(),
		})
	}
	response.OK(w, out)
}

func (h *Handler) ReceivablesAging(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	asOf := time.Now()
	if v := r.URL.Query().Get("as_of"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			asOf = t
		}
	}

	rows, err := h.reports.ReceivablesAging(r.Context(), tenantID, asOf)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, xerr := reports.ExportReceivablesAging(rows, r.URL.Query().Get("as_of_label"))
		if xerr != nil {
			response.Error(w, apperror.ErrInternal.Wrap(xerr))
			return
		}
		xlsxreport.WriteHTTP(w, "receivables-aging.xlsx", buf)
		return
	}

	type item struct {
		CustomerID    string `json:"customer_id"`
		CustomerCode  string `json:"customer_code"`
		CustomerName  string `json:"customer_name"`
		Current       string `json:"current"`
		Overdue1_30   string `json:"overdue_1_30"`
		Overdue31_60  string `json:"overdue_31_60"`
		Overdue61_90  string `json:"overdue_61_90"`
		Overdue90Plus string `json:"overdue_90_plus"`
		Total         string `json:"total"`
	}
	out := make([]item, 0, len(rows))
	for _, r := range rows {
		out = append(out, item{
			CustomerID: r.CustomerID.String(), CustomerCode: r.CustomerCode, CustomerName: r.CustomerName,
			Current:     r.Current.String(),
			Overdue1_30: r.Overdue1_30.String(), Overdue31_60: r.Overdue31_60.String(),
			Overdue61_90: r.Overdue61_90.String(), Overdue90Plus: r.Overdue90Plus.String(),
			Total: r.Total.String(),
		})
	}
	response.OK(w, out)
}

func (h *Handler) SalesSummary(w http.ResponseWriter, r *http.Request) {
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

	type out struct {
		TotalInvoiceCount   int    `json:"total_invoice_count"`
		TotalSales          string `json:"total_sales"`
		TotalReceivable     string `json:"total_receivable"`
		TotalReceived       string `json:"total_received"`
		OverdueAmount       string `json:"overdue_amount"`
		OverdueCount        int    `json:"overdue_count"`
		TopCustomerName     string `json:"top_customer_name"`
		TopCustomerAmount   string `json:"top_customer_amount"`
		CustomerCount       int    `json:"customer_count"`
		ActiveCustomerCount int    `json:"active_customer_count"`
	}
	response.OK(w, &out{
		TotalInvoiceCount:   s.TotalInvoiceCount,
		TotalSales:          s.TotalSales.String(),
		TotalReceivable:     s.TotalReceivable.String(),
		TotalReceived:       s.TotalReceived.String(),
		OverdueAmount:       s.OverdueAmount.String(),
		OverdueCount:        s.OverdueCount,
		TopCustomerName:     s.TopCustomerName,
		TopCustomerAmount:   s.TopCustomerAmount.String(),
		CustomerCount:       s.CustomerCount,
		ActiveCustomerCount: s.ActiveCustomerCount,
	})
}

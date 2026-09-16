package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/usecase/reports"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// SetAdvancedReports — تزریق usecaseهای گزارش‌های پیشرفته (setter تا امضای NewHandler دست‌نخورده بماند)
func (h *Handler) SetAdvancedReports(ftb *reports.FloatingTrialBalanceUseCase, aging *reports.AgingUseCase) {
	h.floatingTB = ftb
	h.aging = aging
}

// GET /accounting/reports/floating-trial-balance?fiscal_year_id&dimension_type_id&account_id?&from_date&to_date&from_doc&to_doc
// تراز تفصیلی شناور — به تفکیک مشتری/پروژه/مرکز هزینه
func (h *Handler) FloatingTrialBalanceReport(w http.ResponseWriter, r *http.Request) {
	if h.floatingTB == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "گزارش پیکربندی نشده", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	dimID, err := uuid.Parse(q.Get("dimension_type_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_DIMENSION", "نوع تفصیلی نامعتبر است", 400))
		return
	}
	var accountID *uuid.UUID
	if v := q.Get("account_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			accountID = &id
		}
	}
	report, err := h.floatingTB.Execute(r.Context(), filter, dimID, accountID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if q.Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportFloatingTrialBalance(report)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		writeExcel(w, "floating-trial-balance.xlsx", buf.Bytes())
		return
	}
	response.OK(w, dto.ToFloatingTBResponse(report))
}

// GET /accounting/reports/aging?fiscal_year_id&account_id&dimension_type_id&as_of_date&direction=receivable|payable
// سن مطالبات / سن بدهی‌ها روی سرفصل حسابداری
func (h *Handler) AgingReport(w http.ResponseWriter, r *http.Request) {
	if h.aging == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "گزارش پیکربندی نشده", 500))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}
	accountID, err := uuid.Parse(q.Get("account_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_ACCOUNT", "حساب نامعتبر است", 400))
		return
	}
	dimID, err := uuid.Parse(q.Get("dimension_type_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_DIMENSION", "نوع تفصیلی نامعتبر است", 400))
		return
	}
	asOf := time.Now()
	if v := q.Get("as_of_date"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			asOf = t
		}
	}
	direction := q.Get("direction")
	includeNonFinal := q.Get("include_non_final") == "true"

	report, err := h.aging.Execute(r.Context(), tenantID, fyID, accountID, dimID, asOf, direction, includeNonFinal)
	if err != nil {
		response.Error(w, err)
		return
	}
	if q.Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportAging(report)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		writeExcel(w, "aging-"+report.Direction+".xlsx", buf.Bytes())
		return
	}
	response.OK(w, dto.ToAgingResponse(report))
}

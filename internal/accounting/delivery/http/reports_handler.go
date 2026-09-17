package http

import (
	"strconv"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/reports"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// parseReportFilter از query parameters
func parseReportFilter(r *http.Request, tenantID uuid.UUID) (domain.ReportFilter, error) {
	q := r.URL.Query()

	fyStr := q.Get("fiscal_year_id")
	fyID, err := uuid.Parse(fyStr)
	if err != nil {
		return domain.ReportFilter{}, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400)
	}

	filter := domain.ReportFilter{
		TenantID:        tenantID,
		FiscalYearID:    fyID,
		IncludeNonFinal: q.Get("include_non_final") == "true",
	}

	// صفحه‌بندی اختیاری برای گزارش‌های سنگین (limit=0 یا غایب = همه‌ی ردیف‌ها)
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			if n > 5000 {
				n = 5000 // سقف امن هر تکه
			}
			filter.Limit = n
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			filter.Offset = n
		}
	}
	// بازه‌ی شماره سند
	if v := q.Get("from_doc"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			filter.FromDocNumber = n
		}
	}
	if v := q.Get("to_doc"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			filter.ToDocNumber = n
		}
	}

	if v := q.Get("from_date"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return filter, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400)
		}
		filter.FromDate = &t
	}
	if v := q.Get("to_date"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return filter, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400)
		}
		filter.ToDate = &t
	}
	return filter, nil
}

// TrialBalance GET /accounting/reports/trial-balance
func (h *Handler) TrialBalanceReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	// سطح تجمیع تراز: کل=۱، معین=۲، تفصیلی=۳ (یا خالی/۰ = همه‌ی تفصیلی)
	switch r.URL.Query().Get("level") {
	case "1", "kol":
		filter.Level = 1
	case "2", "moin":
		filter.Level = 2
	case "3", "tafsili":
		filter.Level = 3
	}
	report, err := h.trialBalance.Execute(r.Context(), filter)
	if err != nil {
		response.Error(w, err)
		return
	}

	// خروجی Excel
	if r.URL.Query().Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportTrialBalance(report)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		writeExcel(w, "trial-balance.xlsx", buf.Bytes())
		return
	}

	response.OK(w, dto.ToTrialBalanceResponse(report))
}

// GeneralLedger GET /accounting/reports/general-ledger/:accountId
func (h *Handler) GeneralLedgerReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	accountID, err := uuid.Parse(chi.URLParam(r, "accountId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	report, err := h.generalLedger.Execute(r.Context(), filter, accountID)
	if err != nil {
		response.Error(w, err)
		return
	}

	if r.URL.Query().Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportGeneralLedger(report)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		filename := fmt.Sprintf("general-ledger-%s.xlsx", report.AccountCode)
		writeExcel(w, filename, buf.Bytes())
		return
	}

	response.OK(w, dto.ToGLResponse(report))
}

// SubsidiaryLedger GET /accounting/reports/subsidiary-ledger/:accountId/:dimensionTypeId
func (h *Handler) SubsidiaryLedgerReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	accountID, err := uuid.Parse(chi.URLParam(r, "accountId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	dimID, err := uuid.Parse(chi.URLParam(r, "dimensionTypeId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	report, err := h.subsidiaryLedger.Execute(r.Context(), filter, accountID, dimID)
	if err != nil {
		response.Error(w, err)
		return
	}
	if r.URL.Query().Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportSubsidiaryLedger(report)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		writeExcel(w, fmt.Sprintf("subsidiary-ledger-%s.xlsx", report.AccountCode), buf.Bytes())
		return
	}
	response.OK(w, dto.ToSLResponse(report))
}

// JournalLedger GET /accounting/reports/journal-ledger
func (h *Handler) JournalLedgerReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.journalLedger.Execute(r.Context(), filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	if r.URL.Query().Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportJournalLedger(rows)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		writeExcel(w, "journal-ledger.xlsx", buf.Bytes())
		return
	}
	response.OK(w, dto.ToJournalLedgerRows(rows))
}

// BalanceSheet GET /accounting/reports/balance-sheet
func (h *Handler) BalanceSheetReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}
	asOfStr := q.Get("as_of_date")
	if asOfStr == "" {
		response.Error(w, apperror.New("MISSING_DATE", "تاریخ مرجع الزامی است", 400))
		return
	}
	asOfDate, err := time.Parse("2006-01-02", asOfStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ مرجع نامعتبر است", 400))
		return
	}
	includeNonFinal := q.Get("include_non_final") == "true"

	var report *domain.BalanceSheetReport
	if q.Get("compare") == "true" {
		report, err = h.balanceSheet.ExecuteComparative(r.Context(), tenantID, fyID, asOfDate, includeNonFinal)
	} else {
		report, err = h.balanceSheet.Execute(r.Context(), tenantID, fyID, asOfDate, includeNonFinal)
	}
	if err != nil {
		response.Error(w, err)
		return
	}

	if q.Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportBalanceSheet(report)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		writeExcel(w, "balance-sheet.xlsx", buf.Bytes())
		return
	}

	response.OK(w, dto.ToBalanceSheetResponse(report))
}

// ProfitLoss GET /accounting/reports/profit-loss
func (h *Handler) ProfitLossReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}
	fromStr, toStr := q.Get("from_date"), q.Get("to_date")
	if fromStr == "" || toStr == "" {
		response.Error(w, apperror.New("MISSING_DATE", "تاریخ شروع و پایان الزامی هستند", 400))
		return
	}
	from, err := time.Parse("2006-01-02", fromStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}
	to, err := time.Parse("2006-01-02", toStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
		return
	}
	includeNonFinal := q.Get("include_non_final") == "true"

	// حالت مقایسه‌ای: اگر تاریخ‌های دوره‌ی مقایسه ارسال شده باشند
	cmpFromStr, cmpToStr := q.Get("compare_from_date"), q.Get("compare_to_date")
	if cmpFromStr != "" && cmpToStr != "" {
		cmpFrom, err := time.Parse("2006-01-02", cmpFromStr)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع مقایسه نامعتبر است", 400))
			return
		}
		cmpTo, err := time.Parse("2006-01-02", cmpToStr)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان مقایسه نامعتبر است", 400))
			return
		}
		// سال مالی مقایسه (اگر ارسال نشده، همان سال مالی جاری)
		cmpFY := fyID
		if v := q.Get("compare_fiscal_year_id"); v != "" {
			if parsed, err := uuid.Parse(v); err == nil {
				cmpFY = parsed
			}
		}
		report, err := h.profitLoss.ExecuteComparative(
			r.Context(), tenantID, fyID, from, to, cmpFY, cmpFrom, cmpTo, includeNonFinal)
		if err != nil {
			response.Error(w, err)
			return
		}
		if q.Get("format") == "xlsx" {
			buf, err := h.excelExport.ExportPnL(report)
			if err != nil {
				response.Error(w, apperror.ErrInternal.Wrap(err))
				return
			}
			writeExcel(w, "profit-loss.xlsx", buf.Bytes())
			return
		}
		response.OK(w, dto.ToPnLResponse(report))
		return
	}

	report, err := h.profitLoss.Execute(r.Context(), tenantID, fyID, from, to, includeNonFinal)
	if err != nil {
		response.Error(w, err)
		return
	}

	if q.Get("format") == "xlsx" {
		buf, err := h.excelExport.ExportPnL(report)
		if err != nil {
			response.Error(w, apperror.ErrInternal.Wrap(err))
			return
		}
		writeExcel(w, "profit-loss.xlsx", buf.Bytes())
		return
	}

	response.OK(w, dto.ToPnLResponse(report))
}

// AccountBrowse GET /accounting/reports/account-browse
func (h *Handler) AccountBrowseReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}

	nodes, err := h.accountBrowse.Execute(r.Context(), filter)
	if err != nil {
		response.Error(w, err)
		return
	}

	// تبدیل به DTO
	result := make([]*dto.AccountBrowseNodeDTO, 0, len(nodes))
	for _, n := range nodes {
		result = append(result, convertBrowseNode(n))
	}
	response.OK(w, result)
}

// AccountBalance — GET /accounting/reports/account-balance?account_id=...&fiscal_year_id=...
// مانده‌ی یک حساب خاص (برای نمایش بدهی/طلب طرف‌حساب در فرم دریافت/پرداخت)
func (h *Handler) AccountBalance(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	accountIDStr := r.URL.Query().Get("account_id")
	accountID, err := uuid.Parse(accountIDStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_ACCOUNT", "شناسه حساب نامعتبر است", 400))
		return
	}
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.accountBalance.Execute(r.Context(), filter, accountID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}
func convertBrowseNode(node *reports.BrowseNode) *dto.AccountBrowseNodeDTO {
	row := node.AccountBrowseRow
	d := &dto.AccountBrowseNodeDTO{
		AccountID: row.AccountID, AccountCode: row.AccountCode,
		AccountName: row.AccountName, AccountType: string(row.AccountType),
		Level: row.Level, ParentID: row.ParentID,
		OpeningDebit:  row.OpeningDebit.String(),
		OpeningCredit: row.OpeningCredit.String(),
		PeriodDebit:   row.PeriodDebit.String(),
		PeriodCredit:  row.PeriodCredit.String(),
		ClosingDebit:  row.ClosingDebit.String(),
		ClosingCredit: row.ClosingCredit.String(),
		NetBalance:    row.NetBalance.String(),
		Children:      []*dto.AccountBrowseNodeDTO{},
	}
	for _, c := range node.Children {
		d.Children = append(d.Children, convertBrowseNode(c))
	}
	return d
}

// writeExcel headers + body
func writeExcel(w http.ResponseWriter, filename string, body []byte) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

// ── Cash Flow Report ────────────────────────────────────────────

func (h *Handler) CashFlowReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyID, err := uuid.Parse(q.Get("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "شناسه‌ی سال مالی نامعتبر است", 400))
		return
	}
	fromStr, toStr := q.Get("from_date"), q.Get("to_date")
	if fromStr == "" || toStr == "" {
		response.Error(w, apperror.New("MISSING_DATE", "تاریخ شروع و پایان الزامی هستند", 400))
		return
	}
	from, err := time.Parse("2006-01-02", fromStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ شروع نامعتبر است", 400))
		return
	}
	to, err := time.Parse("2006-01-02", toStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ پایان نامعتبر است", 400))
		return
	}

	method := domain.CashFlowMethodIndirect
	if q.Get("method") == "direct" {
		method = domain.CashFlowMethodDirect
	}

	report, err := h.cashFlow.Execute(r.Context(), reports.CashFlowInput{
		TenantID:     tenantID,
		FiscalYearID: fyID,
		FromDate:     from,
		ToDate:       to,
		Method:       method,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.ToCashFlowResponse(report))
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// FloatingSubLedger GET /accounting/reports/floating-sub-ledger/:floatingSubId
// کارت حساب یک تفصیل شناور (ریز هر تفصیل) با مانده در حال گردش
func (h *Handler) FloatingSubLedgerReport(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	subID, err := uuid.Parse(chi.URLParam(r, "floatingSubId"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	filter, err := parseReportFilter(r, tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	report, err := h.floatingSubLedger.Execute(r.Context(), filter, subID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToFSLResponse(report))
}

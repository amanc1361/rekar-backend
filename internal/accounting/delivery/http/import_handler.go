package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ImportHandler — ایمپورت عمومی داده‌ها از فایل Excel هر نرم‌افزاری
// (سپیدار، محک، هلو، راهکاران، یا هر فرمت دلخواه) با نگاشت ستون توسط کاربر.
type ImportHandler struct {
	importUC       *usecase.SepidarImportUseCase
	journalCreate  usecase.JournalCreator
	journalPromote usecase.JournalPromoter
}

func NewImportHandler(importUC *usecase.SepidarImportUseCase, journalCreate usecase.JournalCreator, journalPromote usecase.JournalPromoter) *ImportHandler {
	return &ImportHandler{importUC: importUC, journalCreate: journalCreate, journalPromote: journalPromote}
}

func (h *ImportHandler) RegisterRoutes(
	r chi.Router,
	authMW func(http.Handler) http.Handler,
	tenantMW func(http.Handler) http.Handler,
) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)
		r.With(middleware.RequirePermission("acc:account:read")).
			Post("/accounting/import/inspect", h.InspectFile)
		r.With(middleware.RequirePermission("acc:account:create")).
			Post("/accounting/import/accounts", h.ImportAccounts)
		// ایمپورت اسناد با نگاشت ستون
		r.With(middleware.RequirePermission("acc:journal:create")).
			Post("/accounting/import/vouchers", h.ImportVouchers)
		// دسته‌های ایمپورت اسناد — لیست و حذف گروهی
		r.With(middleware.RequirePermission("acc:journal:read")).
			Get("/accounting/import/batches", h.ListImportBatches)
		r.With(middleware.RequirePermission("acc:journal:delete")).
			Delete("/accounting/import/batches/{batchID}", h.DeleteImportBatch)
		// نوع‌های تفصیلی (برای انتخاب در UI ایمپورت طرف‌حساب)
		r.With(middleware.RequirePermission("acc:account:read")).
			Get("/accounting/import/dimension-types", h.ListDimensionTypes)
		// ایمپورت طرف‌حساب‌ها (تفصیلی شناور)
		r.With(middleware.RequirePermission("acc:account:create")).
			Post("/accounting/import/floating-subs", h.ImportFloatingSubs)
		// سازگاری عقب: مسیر قدیمی سپیدار (تشخیص خودکار)
		r.With(middleware.RequirePermission("acc:account:create")).
			Post("/accounting/import/sepidar/accounts", h.ImportSepidarAccounts)
	})
}

// ─── ۱) بررسی فایل (Inspect) ─────────────────────────────────────

type InspectResult struct {
	Sheets     []string       `json:"sheets"`
	Headers    []string       `json:"headers"`
	SampleRows [][]string     `json:"sample_rows"`
	TotalRows  int            `json:"total_rows"`
	Suggested  map[string]int `json:"suggested"`
}

func (h *ImportHandler) InspectFile(w http.ResponseWriter, r *http.Request) {
	xl, _, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	sheetParam := r.FormValue("sheet")
	sheets := xl.GetSheetList()
	if len(sheets) == 0 {
		response.Error(w, apperror.New("NO_SHEET", "فایل فاقد شیت است", 400))
		return
	}
	sheet := sheets[0]
	if sheetParam != "" {
		for _, s := range sheets {
			if s == sheetParam {
				sheet = s
				break
			}
		}
	}

	allRows, err := xl.GetRows(sheet)
	if err != nil || len(allRows) < 1 {
		response.Error(w, apperror.New("EMPTY_SHEET", "شیت خالی است", 400))
		return
	}

	headers := allRows[0]
	sample := [][]string{}
	for i := 1; i < len(allRows) && i <= 5; i++ {
		sample = append(sample, allRows[i])
	}

	suggested := map[string]int{}
	for i, hdr := range headers {
		key := normalizeHeader(hdr)
		if key != "" {
			if _, exists := suggested[key]; !exists {
				suggested[key] = i
			}
		}
	}

	response.OK(w, InspectResult{
		Sheets:     sheets,
		Headers:    headers,
		SampleRows: sample,
		TotalRows:  len(allRows) - 1,
		Suggested:  suggested,
	})
}

// ─── ۲) ایمپورت با نگاشت ستون (عمومی) ────────────────────────────

type ColumnMapping struct {
	FullCode       *int `json:"fullcode"`
	Title          *int `json:"title"`
	Type           *int `json:"type"`
	ParentFullCode *int `json:"parentfullcode"`
	BalanceType    *int `json:"balancetype"`
}

func (h *ImportHandler) ImportAccounts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	xl, _, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	mappingJSON := r.FormValue("mapping")
	if mappingJSON == "" {
		response.Error(w, apperror.New("NO_MAPPING", "نگاشت ستون‌ها ارسال نشده است", 400))
		return
	}
	var mapping ColumnMapping
	if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
		response.Error(w, apperror.New("INVALID_MAPPING", "نگاشت ستون‌ها نامعتبر است", 400))
		return
	}
	sheet := r.FormValue("sheet")
	dryRun := r.FormValue("dry_run") == "true"

	if mapping.FullCode == nil || mapping.Title == nil {
		response.Error(w, apperror.New("MISSING_REQUIRED", "نگاشت «کد حساب» و «عنوان» الزامی است", 400))
		return
	}

	rows, err := parseWithMapping(xl, sheet, mapping)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(rows) == 0 {
		response.Error(w, apperror.New("EMPTY_FILE", "هیچ ردیف معتبری یافت نشد", 400))
		return
	}

	// حالت هوشمند: اگر کاربر ستون «کد والد» را نگاشت نکرده باشد، والد از روی
	// ساختارِ خودِ کدها تشخیص داده می‌شود (ستونِ «سطح»، در صورت وجود، برای
	// سلسله‌مراتب نادیده گرفته می‌شود چون کدها منبعِ حقیقت‌اند).
	// پیش‌تر اگر فقط ستون «سطح» نگاشت می‌شد ولی «کد والد» نه، مسیر دستی همه‌ی
	// حساب‌ها را در ریشه می‌ساخت و درخت تخت/قاطی می‌شد.
	var result *usecase.SepidarImportResult
	if mapping.ParentFullCode == nil {
		inputs := make([]usecase.AutoAccountInput, 0, len(rows))
		for _, row := range rows {
			inputs = append(inputs, usecase.AutoAccountInput{
				Code:        row.FullCode,
				Title:       row.Title,
				BalanceType: row.BalanceType,
			})
		}
		// گروه‌سازیِ خودکار پیش‌فرض روشن است (مناسبِ خروجیِ سپیدار که از «کل»
		// شروع می‌شود)؛ با synthesize_groups=false قابل خاموش‌کردن است.
		synthGroups := r.FormValue("synthesize_groups") != "false"
		result, err = h.importUC.ImportAccountsAuto(r.Context(), tenantID, inputs, synthGroups, dryRun)
	} else {
		result, err = h.importUC.ImportAccounts(r.Context(), tenantID, rows, dryRun)
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

func parseWithMapping(xl *excelize.File, sheet string, m ColumnMapping) ([]usecase.SepidarAccountRow, error) {
	sheets := xl.GetSheetList()
	if len(sheets) == 0 {
		return nil, apperror.New("NO_SHEET", "فایل فاقد شیت است", 400)
	}
	target := sheets[0]
	if sheet != "" {
		for _, s := range sheets {
			if s == sheet {
				target = s
				break
			}
		}
	}
	allRows, err := xl.GetRows(target)
	if err != nil || len(allRows) < 2 {
		return nil, apperror.New("EMPTY_SHEET", "شیت خالی است یا فقط هدر دارد", 400)
	}

	cell := func(row []string, idx *int) string {
		if idx == nil || *idx < 0 || *idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[*idx])
	}

	out := []usecase.SepidarAccountRow{}
	for _, row := range allRows[1:] {
		if len(row) == 0 {
			continue
		}
		fullCode := cell(row, m.FullCode)
		title := cell(row, m.Title)
		if fullCode == "" && title == "" {
			continue
		}
		typeVal := 0
		if t := cell(row, m.Type); t != "" {
			if n, err := strconv.Atoi(t); err == nil {
				typeVal = n
			} else {
				typeVal = typeFromPersianLabel(t)
			}
		}
		if typeVal == 0 {
			typeVal = guessTypeFromCode(fullCode)
		}
		balanceType := 0
		if b := cell(row, m.BalanceType); b != "" {
			if n, err := strconv.Atoi(b); err == nil {
				balanceType = n
			} else if strings.Contains(b, "بدهکار") {
				balanceType = 1
			} else if strings.Contains(b, "بستانکار") {
				balanceType = 2
			}
		}
		out = append(out, usecase.SepidarAccountRow{
			FullCode:       fullCode,
			Title:          title,
			Type:           typeVal,
			ParentFullCode: cell(row, m.ParentFullCode),
			BalanceType:    balanceType,
		})
	}
	return out, nil
}

// ─── ایمپورت اسناد با نگاشت ستون ─────────────────────────────────

// VoucherColumnMapping — نگاشت ستون‌های فایل اسناد
type VoucherColumnMapping struct {
	VoucherNumber *int `json:"voucher_number"` // ضروری — شماره سند (برای گروه‌بندی)
	Date          *int `json:"date"`           // ضروری — تاریخ سند
	Description   *int `json:"description"`    // اختیاری — شرح سند
	AccountCode   *int `json:"account_code"`   // ضروری — کد حساب
	LineDesc      *int `json:"line_desc"`      // اختیاری — شرح ردیف
	Debit         *int `json:"debit"`          // ضروری — بدهکار
	Credit        *int `json:"credit"`         // ضروری — بستانکار
}

// ImportVouchers — POST /accounting/import/vouchers
// فایل اسناد + نگاشت ستون + fiscal_year_id را می‌گیرد.
func (h *ImportHandler) ImportVouchers(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	xl, _, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	fyStr := r.FormValue("fiscal_year_id")
	fyID, err := uuid.Parse(fyStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "سال مالی نامعتبر است", 400))
		return
	}

	mappingJSON := r.FormValue("mapping")
	if mappingJSON == "" {
		response.Error(w, apperror.New("NO_MAPPING", "نگاشت ستون‌ها ارسال نشده است", 400))
		return
	}
	var mapping VoucherColumnMapping
	if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
		response.Error(w, apperror.New("INVALID_MAPPING", "نگاشت ستون‌ها نامعتبر است", 400))
		return
	}
	if mapping.VoucherNumber == nil || mapping.Date == nil || mapping.AccountCode == nil ||
		mapping.Debit == nil || mapping.Credit == nil {
		response.Error(w, apperror.New("MISSING_REQUIRED",
			"نگاشت «شماره سند»، «تاریخ»، «کد حساب»، «بدهکار» و «بستانکار» الزامی است", 400))
		return
	}

	sheet := r.FormValue("sheet")
	dryRun := r.FormValue("dry_run") == "true"

	// وضعیت مقصد: draft (پیش‌فرض) | temp | final
	targetStatus := domain.StatusDraft
	switch r.FormValue("target_status") {
	case "temp":
		targetStatus = domain.StatusTemp
	case "final":
		targetStatus = domain.StatusFinal
	}

	rows, err := parseVouchersWithMapping(xl, sheet, mapping)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(rows) == 0 {
		response.Error(w, apperror.New("EMPTY_FILE", "هیچ ردیف معتبری یافت نشد", 400))
		return
	}

	// مسیر بهینه: پیش‌بارگذاری یک‌باره + درج تکه‌ای + برچسب import_batch_id
	result, _, err := h.importUC.ImportVouchersBulk(r.Context(), tenantID, fyID, userID, rows, targetStatus, dryRun)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

// ─── دسته‌های ایمپورت (لیست + حذف گروهی) ─────────────────────────

// ListImportBatches — GET /accounting/import/batches?fiscal_year_id=
// خلاصه‌ی ایمپورت‌های اخیر اسناد را برمی‌گرداند تا کاربر بتواند یک ایمپورت
// نصفه/اشتباه را پیدا و حذف کند (حتی اگر درخواستِ اولیه timeout خورده باشد).
func (h *ImportHandler) ListImportBatches(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	var fyPtr *uuid.UUID
	if fyStr := r.URL.Query().Get("fiscal_year_id"); fyStr != "" {
		if id, err := uuid.Parse(fyStr); err == nil {
			fyPtr = &id
		}
	}

	batches, err := h.importUC.ListImportBatches(r.Context(), tenantID, fyPtr)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"batches": batches})
}

// DeleteImportBatch — DELETE /accounting/import/batches/{batchID}
// سندهای draft/temp این دسته را نرم‌حذف می‌کند (final ها باقی می‌مانند).
func (h *ImportHandler) DeleteImportBatch(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	batchID, err := uuid.Parse(chi.URLParam(r, "batchID"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_BATCH_ID", "شناسه‌ی دسته‌ی ایمپورت نامعتبر است", 400))
		return
	}

	deleted, skippedFinal, err := h.importUC.DeleteImportBatch(r.Context(), tenantID, batchID, userID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{
		"deleted":       deleted,
		"skipped_final": skippedFinal,
	})
}

func parseVouchersWithMapping(xl *excelize.File, sheet string, m VoucherColumnMapping) ([]usecase.SepidarVoucherRow, error) {
	sheets := xl.GetSheetList()
	if len(sheets) == 0 {
		return nil, apperror.New("NO_SHEET", "فایل فاقد شیت است", 400)
	}
	target := sheets[0]
	if sheet != "" {
		for _, s := range sheets {
			if s == sheet {
				target = s
				break
			}
		}
	}
	allRows, err := xl.GetRows(target)
	if err != nil || len(allRows) < 2 {
		return nil, apperror.New("EMPTY_SHEET", "شیت خالی است یا فقط هدر دارد", 400)
	}
	cell := func(row []string, idx *int) string {
		if idx == nil || *idx < 0 || *idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[*idx])
	}
	out := []usecase.SepidarVoucherRow{}
	for _, row := range allRows[1:] {
		if len(row) == 0 {
			continue
		}
		vnum := cell(row, m.VoucherNumber)
		accCode := cell(row, m.AccountCode)
		if vnum == "" && accCode == "" {
			continue
		}
		out = append(out, usecase.SepidarVoucherRow{
			VoucherNumber: vnum,
			Date:          cell(row, m.Date),
			Description:   cell(row, m.Description),
			AccountCode:   accCode,
			LineDesc:      cell(row, m.LineDesc),
			Debit:         cell(row, m.Debit),
			Credit:        cell(row, m.Credit),
		})
	}
	return out, nil
}

// ─── ایمپورت طرف‌حساب‌ها (تفصیلی شناور) ──────────────────────────

// ListDimensionTypes — GET /accounting/import/dimension-types
func (h *ImportHandler) ListDimensionTypes(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	types, err := h.importUC.ListDimensionTypes(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]map[string]string, 0, len(types))
	for _, t := range types {
		out = append(out, map[string]string{
			"id":   t.ID.String(),
			"code": t.Code,
			"name": t.Name,
		})
	}
	response.OK(w, map[string]any{"dimension_types": out})
}

// FloatingSubColumnMapping — نگاشت ستون‌های فایل طرف‌حساب
type FloatingSubColumnMapping struct {
	Code        *int `json:"code"`        // اختیاری
	Name        *int `json:"name"`        // ضروری
	Description *int `json:"description"` // اختیاری
}

// ImportFloatingSubs — POST /accounting/import/floating-subs
func (h *ImportHandler) ImportFloatingSubs(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	xl, _, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	dtStr := r.FormValue("dimension_type_id")
	dtID, err := uuid.Parse(dtStr)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DT", "نوع تفصیلی نامعتبر است", 400))
		return
	}

	mappingJSON := r.FormValue("mapping")
	if mappingJSON == "" {
		response.Error(w, apperror.New("NO_MAPPING", "نگاشت ستون‌ها ارسال نشده است", 400))
		return
	}
	var mapping FloatingSubColumnMapping
	if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
		response.Error(w, apperror.New("INVALID_MAPPING", "نگاشت ستون‌ها نامعتبر است", 400))
		return
	}
	if mapping.Name == nil {
		response.Error(w, apperror.New("MISSING_REQUIRED", "نگاشت «نام» الزامی است", 400))
		return
	}

	sheet := r.FormValue("sheet")
	dryRun := r.FormValue("dry_run") == "true"

	rows, err := parseFloatingSubsWithMapping(xl, sheet, mapping)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(rows) == 0 {
		response.Error(w, apperror.New("EMPTY_FILE", "هیچ ردیف معتبری یافت نشد", 400))
		return
	}

	result, err := h.importUC.ImportFloatingSubs(r.Context(), tenantID, dtID, rows, dryRun)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

func parseFloatingSubsWithMapping(xl *excelize.File, sheet string, m FloatingSubColumnMapping) ([]usecase.FloatingSubRow, error) {
	sheets := xl.GetSheetList()
	if len(sheets) == 0 {
		return nil, apperror.New("NO_SHEET", "فایل فاقد شیت است", 400)
	}
	target := sheets[0]
	if sheet != "" {
		for _, s := range sheets {
			if s == sheet {
				target = s
				break
			}
		}
	}
	allRows, err := xl.GetRows(target)
	if err != nil || len(allRows) < 2 {
		return nil, apperror.New("EMPTY_SHEET", "شیت خالی است یا فقط هدر دارد", 400)
	}
	cell := func(row []string, idx *int) string {
		if idx == nil || *idx < 0 || *idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[*idx])
	}
	out := []usecase.FloatingSubRow{}
	for _, row := range allRows[1:] {
		if len(row) == 0 {
			continue
		}
		name := cell(row, m.Name)
		code := cell(row, m.Code)
		if name == "" && code == "" {
			continue
		}
		out = append(out, usecase.FloatingSubRow{
			Code:        code,
			Name:        name,
			Description: cell(row, m.Description),
		})
	}
	return out, nil
}

func typeFromPersianLabel(s string) int {
	switch {
	case strings.Contains(s, "کل"):
		return 1
	case strings.Contains(s, "معین"):
		return 2
	case strings.Contains(s, "تفصیل"):
		return 3
	case strings.Contains(s, "گروه"):
		return 1
	}
	return 0
}

// ─── سازگاری عقب: ایمپورت سپیدار با تشخیص خودکار ─────────────────

func (h *ImportHandler) ImportSepidarAccounts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	xl, _, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	dryRun := r.FormValue("dry_run") == "true"
	rows, err := parseSepidarAccountSheet(xl)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(rows) == 0 {
		response.Error(w, apperror.New("EMPTY_FILE", "هیچ ردیف معتبری در فایل یافت نشد", 400))
		return
	}
	result, err := h.importUC.ImportAccounts(r.Context(), tenantID, rows, dryRun)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

// ─── کمک‌تابع‌ها ─────────────────────────────────────────────────

func openUploadedExcel(r *http.Request) (*excelize.File, string, error) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return nil, "", apperror.New("INVALID_UPLOAD", "خطا در دریافت فایل", 400)
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		return nil, "", apperror.New("NO_FILE", "فایلی ارسال نشده است", 400)
	}
	defer file.Close()
	xl, err := excelize.OpenReader(file)
	if err != nil {
		return nil, "", apperror.New("INVALID_EXCEL", "فایل Excel معتبر نیست", 400)
	}
	name := ""
	if hdr != nil {
		name = hdr.Filename
	}
	return xl, name, nil
}

func parseSepidarAccountSheet(xl *excelize.File) ([]usecase.SepidarAccountRow, error) {
	sheets := xl.GetSheetList()
	if len(sheets) == 0 {
		return nil, apperror.New("NO_SHEET", "فایل فاقد شیت است", 400)
	}
	allRows, err := xl.GetRows(sheets[0])
	if err != nil {
		return nil, apperror.New("READ_ERROR", "خطا در خواندن شیت", 400)
	}
	if len(allRows) < 2 {
		return nil, apperror.New("EMPTY_SHEET", "شیت خالی است", 400)
	}
	header := allRows[0]
	col := map[string]int{}
	for i, h := range header {
		key := normalizeHeader(h)
		if key != "" {
			if _, ok := col[key]; !ok {
				col[key] = i
			}
		}
	}
	get := func(row []string, key string) string {
		idx, ok := col[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}
	out := []usecase.SepidarAccountRow{}
	for _, row := range allRows[1:] {
		if len(row) == 0 {
			continue
		}
		fullCode := get(row, "fullcode")
		if fullCode == "" {
			fullCode = get(row, "code")
		}
		title := get(row, "title")
		if fullCode == "" && title == "" {
			continue
		}
		typeVal := 0
		if t := get(row, "type"); t != "" {
			if n, err := strconv.Atoi(t); err == nil {
				typeVal = n
			} else {
				typeVal = typeFromPersianLabel(t)
			}
		}
		if typeVal == 0 {
			typeVal = guessTypeFromCode(fullCode)
		}
		balanceType := 0
		if b := get(row, "balancetype"); b != "" {
			if n, err := strconv.Atoi(b); err == nil {
				balanceType = n
			} else if strings.Contains(b, "بدهکار") {
				balanceType = 1
			} else if strings.Contains(b, "بستانکار") {
				balanceType = 2
			}
		}
		out = append(out, usecase.SepidarAccountRow{
			Code:           get(row, "code"),
			FullCode:       fullCode,
			Title:          title,
			Type:           typeVal,
			ParentFullCode: get(row, "parentfullcode"),
			BalanceType:    balanceType,
		})
	}
	return out, nil
}

func normalizeHeader(h string) string {
	h = strings.TrimSpace(strings.ToLower(h))
	switch {
	case strings.Contains(h, "parentfullcode") || strings.Contains(h, "parent") || strings.Contains(h, "کد والد") || strings.Contains(h, "والد"):
		return "parentfullcode"
	case strings.Contains(h, "balancetype") || strings.Contains(h, "ماهیت") || strings.Contains(h, "نوع مانده"):
		return "balancetype"
	case strings.Contains(h, "openingbalance") || strings.Contains(h, "افتتاحیه") || strings.Contains(h, "مانده اول"):
		return "openingbalance"
	case strings.Contains(h, "fullcode") || strings.Contains(h, "کد کامل") || h == "کدکامل" || h == "کد حساب" || strings.Contains(h, "کد معین") || strings.Contains(h, "کد تفصیل"):
		return "fullcode"
	case strings.Contains(h, "title") || strings.Contains(h, "name") || strings.Contains(h, "عنوان") || strings.Contains(h, "نام") || strings.Contains(h, "شرح حساب"):
		return "title"
	case strings.Contains(h, "type") || strings.Contains(h, "نوع") || strings.Contains(h, "سطح") || strings.Contains(h, "level"):
		return "type"
	case strings.Contains(h, "code") || h == "کد":
		return "code"
	}
	return ""
}

func guessTypeFromCode(code string) int {
	n := len(strings.ReplaceAll(code, "-", ""))
	switch {
	case n <= 2:
		return 1
	case n <= 4:
		return 2
	default:
		return 3
	}
}

package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/saas-accounting/backend/internal/inventory/usecase/products"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// ImportHandler — ایمپورت کالاها و موجودی اولیه از فایل Excel
type ImportHandler struct {
	importUC     *products.ImportUseCase
	openingUC    *products.OpeningStockUseCase
	warehouseDoc *products.WarehouseDocUseCase
}

func NewImportHandler(importUC *products.ImportUseCase, openingUC *products.OpeningStockUseCase, warehouseDoc *products.WarehouseDocUseCase) *ImportHandler {
	return &ImportHandler{importUC: importUC, openingUC: openingUC, warehouseDoc: warehouseDoc}
}

func (h *ImportHandler) RegisterRoutes(
	r chi.Router,
	authMW func(http.Handler) http.Handler,
	tenantMW func(http.Handler) http.Handler,
) {
	r.Group(func(r chi.Router) {
		r.Use(authMW)
		r.Use(tenantMW)
		r.With(middleware.RequirePermission("inv:product:read")).
			Post("/inventory/import/inspect", h.InspectFile)
		r.With(middleware.RequirePermission("inv:product:create")).
			Post("/inventory/import/products", h.ImportProducts)
		r.With(middleware.RequirePermission("inv:document:create")).
			Post("/inventory/import/opening-stock", h.ImportOpeningStock)
		r.With(middleware.RequirePermission("inv:document:create")).
			Post("/inventory/import/warehouse-docs", h.ImportWarehouseDocs)
	})
}

type InspectResult struct {
	Sheets     []string       `json:"sheets"`
	Headers    []string       `json:"headers"`
	SampleRows [][]string     `json:"sample_rows"`
	TotalRows  int            `json:"total_rows"`
	Suggested  map[string]int `json:"suggested"`
}

func (h *ImportHandler) InspectFile(w http.ResponseWriter, r *http.Request) {
	xl, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	sheets := xl.GetSheetList()
	if len(sheets) == 0 {
		response.Error(w, apperror.New("NO_SHEET", "فایل فاقد شیت است", 400))
		return
	}
	sheet := sheets[0]
	if s := r.FormValue("sheet"); s != "" {
		for _, sh := range sheets {
			if sh == s {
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
		key := normalizeProductHeader(hdr)
		if key != "" {
			if _, ok := suggested[key]; !ok {
				suggested[key] = i
			}
		}
	}
	response.OK(w, InspectResult{
		Sheets: sheets, Headers: headers, SampleRows: sample,
		TotalRows: len(allRows) - 1, Suggested: suggested,
	})
}

// ProductColumnMapping — نگاشت ستون‌های فایل کالا
type ProductColumnMapping struct {
	Category    *int `json:"category"`
	Subcategory *int `json:"subcategory"`
	Code        *int `json:"code"`
	Name        *int `json:"name"`
	BaseUnit    *int `json:"base_unit"`
	Barcode     *int `json:"barcode"`
	SKU         *int `json:"sku"`
	Description *int `json:"description"`
}

func (h *ImportHandler) ImportProducts(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())

	xl, err := openUploadedExcel(r)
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
	var mapping ProductColumnMapping
	if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
		response.Error(w, apperror.New("INVALID_MAPPING", "نگاشت ستون‌ها نامعتبر است", 400))
		return
	}
	if mapping.Code == nil || mapping.Name == nil {
		response.Error(w, apperror.New("MISSING_REQUIRED", "نگاشت «کد کالا» و «نام کالا» الزامی است", 400))
		return
	}
	sheet := r.FormValue("sheet")
	dryRun := r.FormValue("dry_run") == "true"

	rows, err := parseProductsWithMapping(xl, sheet, mapping)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(rows) == 0 {
		response.Error(w, apperror.New("EMPTY_FILE", "هیچ ردیف معتبری یافت نشد", 400))
		return
	}

	options := products.ImportOptions{
		CreateCategories: r.FormValue("create_categories") == "true",
		UpdateCategories: r.FormValue("update_categories") == "true",
	}
	required := []string{}
	if options.CreateCategories {
		required = append(required, "inv:category:create")
	}
	if options.UpdateCategories {
		required = append(required, "inv:product:update")
	}
	allowed := false
	middleware.RequireAllPermissions(required...)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { allowed = true })).ServeHTTP(w, r)
	if !allowed {
		return
	}
	result, err := h.importUC.Import(r.Context(), tenantID, rows, dryRun, options)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

func parseProductsWithMapping(xl *excelize.File, sheet string, m ProductColumnMapping) ([]products.ProductRow, error) {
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
	out := []products.ProductRow{}
	for _, row := range allRows[1:] {
		if len(row) == 0 {
			continue
		}
		code := cell(row, m.Code)
		name := cell(row, m.Name)
		if code == "" && name == "" {
			continue
		}
		out = append(out, products.ProductRow{
			Category:    cell(row, m.Category),
			Subcategory: cell(row, m.Subcategory),
			Code:        code,
			Name:        name,
			BaseUnit:    cell(row, m.BaseUnit),
			Barcode:     cell(row, m.Barcode),
			SKU:         cell(row, m.SKU),
			Description: cell(row, m.Description),
		})
	}
	return out, nil
}

func normalizeProductHeader(h string) string {
	h = strings.TrimSpace(strings.ToLower(h))
	h = strings.ReplaceAll(strings.ReplaceAll(h, "ي", "ی"), "ك", "ک")
	compact := strings.NewReplacer(" ", "", "_", "", "-", "", "\u200c", "").Replace(h)
	switch {
	case strings.Contains(compact, "زیرگروه") || strings.Contains(compact, "subcategory") || strings.Contains(compact, "subgroup"):
		return "subcategory"
	case strings.Contains(compact, "گروه") || strings.Contains(compact, "category") || strings.Contains(compact, "group"):
		return "category"
	case strings.Contains(h, "barcode") || strings.Contains(h, "بارکد") || strings.Contains(h, "بارکُد"):
		return "barcode"
	case strings.Contains(h, "sku"):
		return "sku"
	case strings.Contains(h, "baseunit") || strings.Contains(h, "base_unit") || strings.Contains(h, "واحد") || strings.Contains(h, "unit"):
		return "base_unit"
	case strings.Contains(h, "description") || strings.Contains(h, "توضیح") || strings.Contains(h, "شرح"):
		return "description"
	case strings.Contains(h, "code") || strings.Contains(h, "کد"):
		return "code"
	case strings.Contains(h, "name") || strings.Contains(h, "title") || strings.Contains(h, "نام") || strings.Contains(h, "عنوان") || strings.Contains(h, "کالا"):
		return "name"
	}
	return ""
}

func openUploadedExcel(r *http.Request) (*excelize.File, error) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return nil, apperror.New("INVALID_UPLOAD", "خطا در دریافت فایل", 400)
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		return nil, apperror.New("NO_FILE", "فایلی ارسال نشده است", 400)
	}
	defer file.Close()
	xl, err := excelize.OpenReader(file)
	if err != nil {
		return nil, apperror.New("INVALID_EXCEL", "فایل Excel معتبر نیست", 400)
	}
	return xl, nil
}

// ─── ایمپورت موجودی اولیه ────────────────────────────────────────

// OpeningStockColumnMapping — نگاشت ستون‌های فایل موجودی اولیه
type OpeningStockColumnMapping struct {
	ProductCode *int `json:"product_code"` // ضروری — کد کالا
	Quantity    *int `json:"quantity"`     // ضروری — تعداد
	UnitCost    *int `json:"unit_cost"`    // ضروری — قیمت واحد
}

// ImportOpeningStock — POST /inventory/import/opening-stock
// یک سند انبار از نوع «موجودی اولیه» با کالا/تعداد/قیمت می‌سازد.
func (h *ImportHandler) ImportOpeningStock(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	xl, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	fyID, err := uuid.Parse(r.FormValue("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "سال مالی نامعتبر است", 400))
		return
	}
	whID, err := uuid.Parse(r.FormValue("warehouse_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_WH", "انبار نامعتبر است", 400))
		return
	}

	docDate := time.Now()
	if v := r.FormValue("document_date"); v != "" {
		if t, e := time.Parse("2006-01-02", v); e == nil {
			docDate = t
		}
	}

	mappingJSON := r.FormValue("mapping")
	if mappingJSON == "" {
		response.Error(w, apperror.New("NO_MAPPING", "نگاشت ستون‌ها ارسال نشده است", 400))
		return
	}
	var mapping OpeningStockColumnMapping
	if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
		response.Error(w, apperror.New("INVALID_MAPPING", "نگاشت ستون‌ها نامعتبر است", 400))
		return
	}
	if mapping.ProductCode == nil || mapping.Quantity == nil {
		response.Error(w, apperror.New("MISSING_REQUIRED", "نگاشت «کد کالا» و «تعداد» الزامی است", 400))
		return
	}

	sheet := r.FormValue("sheet")
	dryRun := r.FormValue("dry_run") == "true"

	// حساب طرف مقابل (معمولاً حقوق صاحبان سهام) — برای سند حسابداری افتتاحیه
	var counterpartyAccountID *uuid.UUID
	if v := r.FormValue("counterparty_account_id"); v != "" {
		if id, e := uuid.Parse(v); e == nil {
			counterpartyAccountID = &id
		}
	}

	rows, err := parseOpeningStockWithMapping(xl, sheet, mapping)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(rows) == 0 {
		response.Error(w, apperror.New("EMPTY_FILE", "هیچ ردیف معتبری یافت نشد", 400))
		return
	}

	result, err := h.openingUC.Import(r.Context(), tenantID, fyID, whID, userID, counterpartyAccountID, docDate, rows, dryRun)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

func parseOpeningStockWithMapping(xl *excelize.File, sheet string, m OpeningStockColumnMapping) ([]products.OpeningStockRow, error) {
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
	out := []products.OpeningStockRow{}
	for _, row := range allRows[1:] {
		if len(row) == 0 {
			continue
		}
		code := cell(row, m.ProductCode)
		if code == "" {
			continue
		}
		out = append(out, products.OpeningStockRow{
			ProductCode: code,
			Quantity:    cell(row, m.Quantity),
			UnitCost:    cell(row, m.UnitCost),
		})
	}
	return out, nil
}

// ─── ایمپورت رسید/حواله انبار ────────────────────────────────────

// WarehouseDocColumnMapping — نگاشت ستون‌های فایل رسید/حواله
type WarehouseDocColumnMapping struct {
	DocNumber   *int `json:"doc_number"`   // ضروری — شماره رسید/حواله (برای گروه‌بندی)
	Date        *int `json:"date"`         // ضروری — تاریخ
	ProductCode *int `json:"product_code"` // ضروری — کد کالا
	Quantity    *int `json:"quantity"`     // ضروری — تعداد
	UnitCost    *int `json:"unit_cost"`    // اختیاری — قیمت واحد
	Description *int `json:"description"`  // اختیاری — شرح
}

// ImportWarehouseDocs — POST /inventory/import/warehouse-docs
// رسید (ورود) یا حواله (خروج) انبار را با ریز اقلام ثبت می‌کند.
func (h *ImportHandler) ImportWarehouseDocs(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	xl, err := openUploadedExcel(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	defer xl.Close()

	fyID, err := uuid.Parse(r.FormValue("fiscal_year_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "سال مالی نامعتبر است", 400))
		return
	}
	whID, err := uuid.Parse(r.FormValue("warehouse_id"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_WH", "انبار نامعتبر است", 400))
		return
	}

	// نوع سند: receipt (رسید) یا issue (حواله)
	kindStr := r.FormValue("kind")
	var kind products.WarehouseDocKind
	switch kindStr {
	case "receipt":
		kind = products.KindReceipt
	case "issue":
		kind = products.KindIssue
	default:
		response.Error(w, apperror.New("INVALID_KIND", "نوع سند باید receipt یا issue باشد", 400))
		return
	}

	mappingJSON := r.FormValue("mapping")
	if mappingJSON == "" {
		response.Error(w, apperror.New("NO_MAPPING", "نگاشت ستون‌ها ارسال نشده است", 400))
		return
	}
	var mapping WarehouseDocColumnMapping
	if err := json.Unmarshal([]byte(mappingJSON), &mapping); err != nil {
		response.Error(w, apperror.New("INVALID_MAPPING", "نگاشت ستون‌ها نامعتبر است", 400))
		return
	}
	if mapping.DocNumber == nil || mapping.ProductCode == nil || mapping.Quantity == nil {
		response.Error(w, apperror.New("MISSING_REQUIRED", "نگاشت «شماره سند»، «کد کالا» و «تعداد» الزامی است", 400))
		return
	}

	var counterpartyAccountID *uuid.UUID
	if v := r.FormValue("counterparty_account_id"); v != "" {
		if id, e := uuid.Parse(v); e == nil {
			counterpartyAccountID = &id
		}
	}

	sheet := r.FormValue("sheet")
	dryRun := r.FormValue("dry_run") == "true"

	rows, err := parseWarehouseDocsWithMapping(xl, sheet, mapping)
	if err != nil {
		response.Error(w, err)
		return
	}
	if len(rows) == 0 {
		response.Error(w, apperror.New("EMPTY_FILE", "هیچ ردیف معتبری یافت نشد", 400))
		return
	}

	result, err := h.warehouseDoc.Import(r.Context(), tenantID, fyID, whID, userID, kind, counterpartyAccountID, rows, dryRun)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, result)
}

func parseWarehouseDocsWithMapping(xl *excelize.File, sheet string, m WarehouseDocColumnMapping) ([]products.WarehouseDocRow, error) {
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
	out := []products.WarehouseDocRow{}
	for _, row := range allRows[1:] {
		if len(row) == 0 {
			continue
		}
		docNum := cell(row, m.DocNumber)
		if docNum == "" {
			continue
		}
		out = append(out, products.WarehouseDocRow{
			DocNumber:   docNum,
			Date:        cell(row, m.Date),
			ProductCode: cell(row, m.ProductCode),
			Quantity:    cell(row, m.Quantity),
			UnitCost:    cell(row, m.UnitCost),
			Description: cell(row, m.Description),
		})
	}
	return out, nil
}

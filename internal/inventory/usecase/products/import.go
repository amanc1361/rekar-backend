package products

import (
	"context"
	"github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	"strings"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/inventory/domain"
)

// ─── ایمپورت کالاها از فایل Excel (عمومی) ────────────────────────

// ProductRow — یک ردیف کالا از خروجی Excel هر نرم‌افزاری
type ProductRow struct {
	Code        string // کد کالا (ضروری)
	Name        string // نام کالا (ضروری)
	BaseUnit    string // واحد اصلی (مثلاً عدد، کیلوگرم)
	Barcode     string // بارکد (اختیاری)
	Description string // توضیحات (اختیاری)
}

// ProductImportResult — نتیجه‌ی ایمپورت کالاها
type ProductImportResult struct {
	TotalRows int                `json:"total_rows"`
	Created   int                `json:"created"`
	Skipped   int                `json:"skipped"`
	Failed    int                `json:"failed"`
	Errors    []ProductImportErr `json:"errors"`
}

type ProductImportErr struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

// ImportUseCase — ایمپورت کالاها (کالای ساده) از همان مسیر فرم کالا: سرویس
// کاتالوگ، با همان اعتبارسنجی. واحد با نام از فهرست واحد شرکت؛ واحد
// ناشناخته به فهرست اضافه می‌شود.
type ImportUseCase struct {
	catalog  *catalog.Service
	variants domain.VariantLookup
}

func NewImportUseCase(c *catalog.Service, variants domain.VariantLookup) *ImportUseCase {
	return &ImportUseCase{catalog: c, variants: variants}
}

// Import — کالاها را به سیستم ایمپورت می‌کند
func (uc *ImportUseCase) Import(ctx context.Context, tenantID uuid.UUID, rows []ProductRow, dryRun bool) (*ProductImportResult, error) {
	result := &ProductImportResult{TotalRows: len(rows), Errors: []ProductImportErr{}}
	repo := uc.catalog.Repo()
	seen := map[string]bool{}
	for _, row := range rows {
		code := strings.TrimSpace(row.Code)
		name := normalizeFa(strings.TrimSpace(row.Name))
		if code == "" || name == "" {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{Code: code, Title: name, Message: "کد یا نام کالا خالی است"})
			continue
		}
		if seen[code] {
			result.Skipped++
			continue
		}
		seen[code] = true
		if v, _ := uc.variants.FindVariantByCode(ctx, tenantID, code); v != nil {
			result.Skipped++
			continue
		}
		if dryRun {
			result.Created++
			continue
		}
		unitName := normalizeFa(strings.TrimSpace(row.BaseUnit))
		if unitName == "" {
			unitName = "عدد"
		}
		unit, err := repo.UnitByName(ctx, tenantID, unitName)
		if err == nil && unit == nil {
			unit, err = repo.CreateUnit(ctx, tenantID, unitName, "other")
		}
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{Code: code, Title: name, Message: err.Error()})
			continue
		}
		in := &domain.SaveProductInput{Code: code, Name: name, Description: normalizeFa(strings.TrimSpace(row.Description)),
			ProductType: domain.ProductTypeGoods, BaseUnitID: unit.ID, StructureType: domain.StructureSimple,
			TrackingType: domain.TrackingNone, IsActive: true}
		if bc := strings.TrimSpace(row.Barcode); bc != "" {
			in.Barcodes = []domain.BarcodeInput{{Barcode: bc, IsPrimary: true}}
		}
		if _, err := uc.catalog.CreateProduct(ctx, tenantID, in); err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{Code: code, Title: name, Message: err.Error()})
			continue
		}
		result.Created++
	}
	return result, nil
}

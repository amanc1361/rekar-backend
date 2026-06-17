package products

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
)

// ─── ایمپورت کالاها از فایل Excel (عمومی) ────────────────────────

// ProductRow — یک ردیف کالا از خروجی Excel هر نرم‌افزاری
type ProductRow struct {
	Code        string // کد کالا (ضروری)
	Name        string // نام کالا (ضروری)
	BaseUnit    string // واحد اصلی (مثلاً عدد، کیلوگرم)
	Barcode     string // بارکد (اختیاری)
	SKU         string // SKU (اختیاری)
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

// ImportUseCase — ایمپورت کالاها
type ImportUseCase struct {
	products domain.ProductRepository
}

func NewImportUseCase(products domain.ProductRepository) *ImportUseCase {
	return &ImportUseCase{products: products}
}

// Import — کالاها را به سیستم ایمپورت می‌کند
func (uc *ImportUseCase) Import(
	ctx context.Context,
	tenantID uuid.UUID,
	rows []ProductRow,
	dryRun bool,
) (*ProductImportResult, error) {
	result := &ProductImportResult{
		TotalRows: len(rows),
		Errors:    []ProductImportErr{},
	}

	seenCode := map[string]bool{}

	for _, row := range rows {
		code := strings.TrimSpace(row.Code)
		name := normalizeFa(strings.TrimSpace(row.Name))
		if code == "" || name == "" {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: code, Title: name, Message: "کد یا نام کالا خالی است",
			})
			continue
		}

		// تکراری در همین فایل؟
		if seenCode[code] {
			result.Skipped++
			continue
		}
		// از قبل در سیستم؟
		existing, _ := uc.products.GetByCode(ctx, tenantID, code)
		if existing != nil {
			result.Skipped++
			seenCode[code] = true
			continue
		}

		if dryRun {
			result.Created++
			seenCode[code] = true
			continue
		}

		baseUnit := normalizeFa(strings.TrimSpace(row.BaseUnit))
		if baseUnit == "" {
			baseUnit = "عدد"
		}

		in := &domain.CreateProductInput{
			TenantID:        tenantID,
			Code:            code,
			Name:            name,
			Description:     normalizeFa(strings.TrimSpace(row.Description)),
			ProductType:     domain.ProductTypeGoods,
			BaseUnit:        baseUnit,
			ValuationMethod: domain.ValuationWeightedAvg,
			TrackStock:      true,
			TrackingMode:    domain.TrackingNone,
			MinStockLevel:   decimal.Zero,
			Barcode:         strings.TrimSpace(row.Barcode),
			SKU:             strings.TrimSpace(row.SKU),
			TaxRate:         decimal.Zero,
		}
		_, err := uc.products.Create(ctx, in)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: code, Title: name, Message: err.Error(),
			})
			continue
		}
		result.Created++
		seenCode[code] = true
	}

	return result, nil
}

package products

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ─── ایمپورت کالاها از فایل Excel (عمومی) ────────────────────────

// ProductRow — یک ردیف کالا از خروجی Excel هر نرم‌افزاری
type ProductRow struct {
	Category    string
	Subcategory string
	Code        string // کد کالا (ضروری)
	Name        string // نام کالا (ضروری)
	BaseUnit    string // واحد اصلی (مثلاً عدد، کیلوگرم)
	Barcode     string // بارکد (اختیاری)
	SKU         string // SKU (اختیاری)
	Description string // توضیحات (اختیاری)
}

// ProductImportResult — نتیجه‌ی ایمپورت کالاها
type ProductImportResult struct {
	TotalRows         int                `json:"total_rows"`
	Updated           int                `json:"updated"`
	CategoriesCreated []string           `json:"categories_created"`
	Created           int                `json:"created"`
	Skipped           int                `json:"skipped"`
	Failed            int                `json:"failed"`
	Errors            []ProductImportErr `json:"errors"`
}

type ProductImportErr struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

// ImportUseCase — ایمپورت کالاها
type ImportUseCase struct {
	products   domain.ProductRepository
	categories domain.CategoryRepository
}

func NewImportUseCase(products domain.ProductRepository, categories domain.CategoryRepository) *ImportUseCase {
	return &ImportUseCase{products: products, categories: categories}
}

type ImportOptions struct {
	CreateCategories bool
	UpdateCategories bool
}

// Import — کالاها را به سیستم ایمپورت می‌کند
func (uc *ImportUseCase) Import(
	ctx context.Context,
	tenantID uuid.UUID,
	rows []ProductRow,
	dryRun bool,
	options ImportOptions,
) (*ProductImportResult, error) {
	result := &ProductImportResult{
		TotalRows:         len(rows),
		Errors:            []ProductImportErr{},
		CategoriesCreated: []string{},
	}

	seenCode := map[string]bool{}
	// Scope category names by parent; duplicate sibling names are ambiguous.
	categories := map[string][]*domain.ProductCategory{}
	loaded, err := uc.categories.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	key := func(parent *uuid.UUID, name string) string {
		prefix := "root"
		if parent != nil {
			prefix = parent.String()
		}
		return prefix + "\x00" + normalizeFa(strings.TrimSpace(name))
	}
	for _, c := range loaded {
		k := key(c.ParentID, c.Name)
		categories[k] = append(categories[k], c)
	}
	resolve := func(parent *uuid.UUID, name, path string) (*uuid.UUID, error) {
		k := key(parent, name)
		matches := categories[k]
		if len(matches) > 1 {
			return nil, fmt.Errorf("گروه «%s» مبهم است؛ چند گروه هم‌نام وجود دارد", path)
		}
		if len(matches) == 1 {
			if !matches[0].IsActive {
				return nil, fmt.Errorf("گروه «%s» غیرفعال است", path)
			}
			return &matches[0].ID, nil
		}
		if !options.CreateCategories {
			return nil, fmt.Errorf("گروه «%s» یافت نشد؛ ساخت خودکار گروه‌ها را فعال کنید", path)
		}
		c := &domain.ProductCategory{ID: uuid.New(), IsActive: true}
		if !dryRun {
			var err error
			c, err = uc.categories.Create(ctx, &domain.CreateCategoryInput{TenantID: tenantID, ParentID: parent, Name: name})
			if err != nil {
				return nil, err
			}
		}
		categories[k] = []*domain.ProductCategory{c}
		result.CategoriesCreated = append(result.CategoriesCreated, path)
		return &c.ID, nil
	}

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
		existing, lookupErr := uc.products.GetByCode(ctx, tenantID, code)
		var appErr *apperror.AppError
		if lookupErr != nil && !(errors.As(lookupErr, &appErr) && appErr.Status == 404) {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{Code: code, Title: name, Message: lookupErr.Error()})
			continue
		}
		if existing != nil && !options.UpdateCategories {
			result.Skipped++
			seenCode[code] = true
			continue
		}
		group := normalizeFa(strings.TrimSpace(row.Category))
		subgroup := normalizeFa(strings.TrimSpace(row.Subcategory))
		if group == "" && subgroup != "" {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{Code: code, Title: name, Message: "برای زیرگروه باید گروه اصلی هم مشخص شود"})
			continue
		}
		var categoryID *uuid.UUID
		var categoryErr error
		if group != "" {
			categoryID, categoryErr = resolve(nil, group, group)
			if categoryErr == nil && subgroup != "" {
				categoryID, categoryErr = resolve(categoryID, subgroup, group+" / "+subgroup)
			}
		}
		if categoryErr != nil {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{Code: code, Title: name, Message: categoryErr.Error()})
			continue
		}
		if existing != nil {
			if categoryID == nil || (existing.CategoryID != nil && *existing.CategoryID == *categoryID) {
				result.Skipped++
				seenCode[code] = true
				continue
			}
			if !dryRun {
				if err := uc.products.UpdateCategory(ctx, tenantID, existing.ID, categoryID); err != nil {
					result.Failed++
					result.Errors = append(result.Errors, ProductImportErr{Code: code, Title: name, Message: err.Error()})
					continue
				}
			}
			result.Updated++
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
			CategoryID:      categoryID,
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

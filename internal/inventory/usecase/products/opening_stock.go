package products

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/inventory/domain"
)

// ─── ایمپورت موجودی اولیه‌ی کالاها ───────────────────────────────

// OpeningStockRow — یک ردیف موجودی اولیه از فایل Excel
type OpeningStockRow struct {
	ProductCode string // کد کالا (ضروری — باید از قبل وجود داشته باشد)
	Quantity    string // تعداد/مقدار (ضروری)
	UnitCost    string // قیمت واحد (ضروری برای ارزش‌گذاری)
}

// OpeningStockResult — نتیجه‌ی ایمپورت موجودی اولیه
type OpeningStockResult struct {
	TotalRows  int                `json:"total_rows"`
	LinesAdded int                `json:"lines_added"`
	Skipped    int                `json:"skipped"`
	Failed     int                `json:"failed"`
	DocumentID string             `json:"document_id"`
	Errors     []ProductImportErr `json:"errors"`
}

// DocumentCreator — اینترفیس ساخت + تأیید سند انبار (تزریق CRUDUseCase)
type DocumentCreator interface {
	Create(ctx context.Context, in *domain.CreateDocumentInput, userID uuid.UUID) (*domain.InventoryDocument, error)
	Confirm(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) (*domain.InventoryDocument, error)
}

// OpeningStockUseCase — ایمپورت موجودی اولیه از طریق سند انبار «opening»
type OpeningStockUseCase struct {
	products domain.VariantLookup
	docs     DocumentCreator
}

func NewOpeningStockUseCase(products domain.VariantLookup, docs DocumentCreator) *OpeningStockUseCase {
	return &OpeningStockUseCase{products: products, docs: docs}
}

// Import — موجودی اولیه را به‌صورت یک سند انبار از نوع opening ثبت می‌کند.
func (uc *OpeningStockUseCase) Import(
	ctx context.Context,
	tenantID, fiscalYearID, warehouseID, userID uuid.UUID,
	counterpartyAccountID *uuid.UUID,
	docDate time.Time,
	rows []OpeningStockRow,
	dryRun bool,
) (*OpeningStockResult, error) {
	result := &OpeningStockResult{
		TotalRows: len(rows),
		Errors:    []ProductImportErr{},
	}

	// کش کد کالا → product_id
	codeCache := map[string]uuid.UUID{}
	resolve := func(code string) (uuid.UUID, error) {
		code = strings.TrimSpace(code)
		if id, ok := codeCache[code]; ok {
			return id, nil
		}
		p, err := uc.products.FindVariantByCode(ctx, tenantID, code)
		if err != nil || p == nil {
			return uuid.Nil, fmt.Errorf("کالا با کد %s یافت نشد", code)
		}
		codeCache[code] = p.VariantID
		return p.VariantID, nil
	}

	lines := []domain.DocumentLineInput{}
	for _, row := range rows {
		code := strings.TrimSpace(row.ProductCode)
		if code == "" {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: code, Title: "", Message: "کد کالا خالی است",
			})
			continue
		}
		qty := parseDecimal(row.Quantity)
		if qty.LessThanOrEqual(decimal.Zero) {
			result.Skipped++
			continue
		}
		pid, err := resolve(code)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: code, Title: "", Message: err.Error(),
			})
			continue
		}
		lines = append(lines, domain.DocumentLineInput{
			VariantID: pid,
			Quantity:  qty,
			UnitCost:  parseDecimal(row.UnitCost),
		})
		result.LinesAdded++
	}

	if len(lines) == 0 {
		return result, nil
	}

	if dryRun {
		return result, nil
	}

	doc, err := uc.docs.Create(ctx, &domain.CreateDocumentInput{
		TenantID:               tenantID,
		FiscalYearID:           fiscalYearID,
		DocumentType:           domain.DocTypeOpening,
		DocumentDate:           docDate,
		DestinationWarehouseID: &warehouseID,
		CounterpartyAccountID:  counterpartyAccountID,
		Description:            "موجودی اولیه (ایمپورت از Excel)",
		Lines:                  lines,
		CreatedBy:              userID,
	}, userID)
	if err != nil {
		// در صورت خطای ساخت سند، همه‌ی ردیف‌ها ناموفق محسوب می‌شوند
		result.Failed += result.LinesAdded
		result.LinesAdded = 0
		result.Errors = append(result.Errors, ProductImportErr{
			Code: "", Title: "سند موجودی اولیه", Message: err.Error(),
		})
		return result, nil
	}
	result.DocumentID = doc.ID.String()

	// تأیید خودکار سند تا موجودی بلافاصله اعمال شود
	if _, err := uc.docs.Confirm(ctx, tenantID, doc.ID, userID); err != nil {
		result.Errors = append(result.Errors, ProductImportErr{
			Code: "", Title: "تأیید سند",
			Message: "سند ساخته شد اما تأیید نشد (به‌صورت پیش‌نویس باقی ماند): " + err.Error(),
		})
	}
	return result, nil
}

// parseDecimal — پارس عدد با پشتیبانی از جداکننده و ارقام فارسی
func parseDecimal(s string) decimal.Decimal {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	s = faToEnDigitsInv(s)
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

func faToEnDigitsInv(s string) string {
	repl := map[rune]rune{
		'۰': '0', '۱': '1', '۲': '2', '۳': '3', '۴': '4',
		'۵': '5', '۶': '6', '۷': '7', '۸': '8', '۹': '9',
		'٠': '0', '١': '1', '٢': '2', '٣': '3', '٤': '4',
		'٥': '5', '٦': '6', '٧': '7', '٨': '8', '٩': '9',
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if e, ok := repl[r]; ok {
			out = append(out, e)
		} else {
			out = append(out, r)
		}
	}
	return string(out)
}

// normalizeFa — حروف عربی (ك/ي) را به فارسی (ک/ی) تبدیل می‌کند.
// خروجی نرم‌افزارهایی مثل سپیدار اغلب حروف عربی دارند.
func normalizeFa(s string) string {
	repl := map[rune]rune{
		'ك': 'ک', 'ي': 'ی',
		'ﻱ': 'ی', 'ﻲ': 'ی', 'ﻰ': 'ی',
		'ﻙ': 'ک', 'ﻚ': 'ک', 'ﻛ': 'ک', 'ﻜ': 'ک',
		'ة': 'ه',
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if e, ok := repl[r]; ok {
			out = append(out, e)
		} else {
			out = append(out, r)
		}
	}
	return string(out)
}

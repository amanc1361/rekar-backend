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

// ─── ایمپورت رسید/حواله انبار (با ریز اقلام) ─────────────────────

// WarehouseDocRow — یک ردیف از فایل رسید/حواله
// ردیف‌های هم‌شماره با هم یک سند انبار می‌شوند.
type WarehouseDocRow struct {
	DocNumber   string // شماره رسید/حواله (برای گروه‌بندی)
	Date        string // تاریخ
	ProductCode string // کد کالا (ضروری برای ریز اقلام)
	Quantity    string // تعداد
	UnitCost    string // قیمت واحد (اختیاری)
	Description string // شرح
}

// WarehouseDocResult — نتیجه‌ی ایمپورت رسید/حواله
type WarehouseDocResult struct {
	TotalRows  int                `json:"total_rows"`
	TotalDocs  int                `json:"total_docs"`
	Created    int                `json:"created"`
	Skipped    int                `json:"skipped"`
	Failed     int                `json:"failed"`
	Errors     []ProductImportErr `json:"errors"`
}

// WarehouseDocKind — نوع سند: رسید (ورود) یا حواله (خروج)
type WarehouseDocKind string

const (
	KindReceipt WarehouseDocKind = "receipt" // رسید — ورود به انبار
	KindIssue   WarehouseDocKind = "issue"   // حواله — خروج از انبار
)

// WarehouseDocUseCase — ایمپورت رسید/حواله از Excel
type WarehouseDocUseCase struct {
	products domain.VariantLookup
	docs     DocumentCreator
}

func NewWarehouseDocUseCase(products domain.VariantLookup, docs DocumentCreator) *WarehouseDocUseCase {
	return &WarehouseDocUseCase{products: products, docs: docs}
}

// Import — رسید/حواله را به‌صورت اسناد انبار ثبت می‌کند.
// ردیف‌های هم‌شماره یک سند می‌شوند. هر سند خودکار تأیید می‌شود تا موجودی اعمال شود.
func (uc *WarehouseDocUseCase) Import(
	ctx context.Context,
	tenantID, fiscalYearID, warehouseID, userID uuid.UUID,
	kind WarehouseDocKind,
	counterpartyAccountID *uuid.UUID,
	rows []WarehouseDocRow,
	dryRun bool,
) (*WarehouseDocResult, error) {
	result := &WarehouseDocResult{
		TotalRows: len(rows),
		Errors:    []ProductImportErr{},
	}

	// نوع سند انبار
	var docType domain.InvDocType
	switch kind {
	case KindReceipt:
		docType = domain.DocTypeReceipt
	case KindIssue:
		docType = domain.DocTypeIssue
	default:
		return nil, fmt.Errorf("نوع سند نامعتبر است")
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

	// گروه‌بندی ردیف‌ها بر اساس شماره سند (با حفظ ترتیب)
	order := []string{}
	groups := map[string][]WarehouseDocRow{}
	for _, r := range rows {
		key := strings.TrimSpace(r.DocNumber)
		if key == "" {
			continue
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}
	result.TotalDocs = len(order)

	for _, docNum := range order {
		docRows := groups[docNum]
		first := docRows[0]

		entryDate, err := ParseInventoryDate(first.Date)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: docNum, Title: "", Message: "تاریخ نامعتبر: " + first.Date,
			})
			continue
		}

		// ساخت ریز اقلام
		lines := []domain.DocumentLineInput{}
		lineErr := ""
		for _, dr := range docRows {
			code := strings.TrimSpace(dr.ProductCode)
			if code == "" {
				continue // ردیف بدون کالا (مثلاً ردیف سرجمع) رد می‌شود
			}
			qty := parseDecimal(dr.Quantity)
			if qty.LessThanOrEqual(decimal.Zero) {
				continue
			}
			pid, err := resolve(code)
			if err != nil {
				lineErr = err.Error()
				break
			}
			lines = append(lines, domain.DocumentLineInput{
				VariantID:   pid,
				Quantity:    qty,
				UnitCost:    parseDecimal(dr.UnitCost),
				Description: normalizeFa(strings.TrimSpace(dr.Description)),
			})
		}
		if lineErr != "" {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: docNum, Title: "", Message: lineErr,
			})
			continue
		}
		if len(lines) == 0 {
			// سند فاقد ریز اقلام معتبر (احتمالاً فقط سرسند بدون کالا)
			result.Skipped++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: docNum, Title: "",
				Message: "این سند ریز اقلام کالا ندارد — رسید/حواله بدون کد کالا و تعداد قابل ثبت نیست",
			})
			continue
		}

		if dryRun {
			result.Created++
			continue
		}

		in := &domain.CreateDocumentInput{
			TenantID:              tenantID,
			FiscalYearID:          fiscalYearID,
			DocumentType:          docType,
			DocumentDate:          entryDate,
			Reference:             docNum,
			CounterpartyAccountID: counterpartyAccountID,
			Description:           normalizeFa(strings.TrimSpace(first.Description)),
			Lines:                 lines,
			CreatedBy:             userID,
		}
		// رسید → ورود (مقصد)، حواله → خروج (مبدأ)
		if kind == KindReceipt {
			in.DestinationWarehouseID = &warehouseID
		} else {
			in.SourceWarehouseID = &warehouseID
		}

		doc, err := uc.docs.Create(ctx, in, userID)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ProductImportErr{
				Code: docNum, Title: "", Message: err.Error(),
			})
			continue
		}
		// تأیید خودکار تا موجودی اعمال شود
		if _, err := uc.docs.Confirm(ctx, tenantID, doc.ID, userID); err != nil {
			result.Errors = append(result.Errors, ProductImportErr{
				Code: docNum, Title: "",
				Message: "سند ساخته شد اما تأیید نشد: " + err.Error(),
			})
		}
		result.Created++
	}

	return result, nil
}

// ParseInventoryDate — تاریخ جلالی yyyy/mm/dd یا میلادی را پارس می‌کند
func ParseInventoryDate(s string) (time.Time, error) {
	s = strings.TrimSpace(faToEnDigitsInv(s))
	if s == "" {
		return time.Time{}, fmt.Errorf("تاریخ خالی است")
	}
	norm := strings.ReplaceAll(s, "-", "/")
	parts := strings.Split(norm, "/")
	if len(parts) == 3 {
		var y, m, d int
		if _, err := fmt.Sscanf(parts[0], "%d", &y); err == nil {
			fmt.Sscanf(parts[1], "%d", &m)
			fmt.Sscanf(parts[2], "%d", &d)
			// سال > 1700 = جلالی (سال میلادی واقعی هیچ‌گاه این‌قدر بزرگ نیست در این بافت)
			// سال‌های جلالی معمولاً 1300..1500 هستند
			if y >= 1300 && y <= 1700 {
				gy, gm, gd := jalaliToGregorian(y, m, d)
				return time.Date(gy, time.Month(gm), gd, 0, 0, 0, 0, time.UTC), nil
			}
			// در غیر این صورت میلادی
			if y >= 1900 && m >= 1 && m <= 12 && d >= 1 && d <= 31 {
				return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC), nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("فرمت تاریخ نامعتبر: %s", s)
}

// jalaliToGregorian — تبدیل تاریخ جلالی به میلادی
func jalaliToGregorian(jy, jm, jd int) (int, int, int) {
	jy += 1595
	days := -355668 + (365 * jy) + ((jy / 33) * 8) + (((jy % 33) + 3) / 4) + jd
	if jm < 7 {
		days += (jm - 1) * 31
	} else {
		days += ((jm - 7) * 30) + 186
	}
	gy := 400 * (days / 146097)
	days %= 146097
	if days > 36524 {
		days--
		gy += 100 * (days / 36524)
		days %= 36524
		if days >= 365 {
			days++
		}
	}
	gy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		gy += (days - 1) / 365
		days = (days - 1) % 365
	}
	gd := days + 1
	sal_a := []int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if (gy%4 == 0 && gy%100 != 0) || gy%400 == 0 {
		sal_a[2] = 29
	}
	gm := 0
	for gm = 1; gm <= 12; gm++ {
		if gd <= sal_a[gm] {
			break
		}
		gd -= sal_a[gm]
	}
	return gy, gm, gd
}

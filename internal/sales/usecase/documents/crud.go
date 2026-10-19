// Package documents — مدیریت اسناد فروش
//
// چرخه‌ی فاکتور فروش هنگام Confirm:
//  1. ساخت حواله انبار (issue) خودکار → کاهش موجودی + سند COGS
//  2. ساخت سند حسابداری فروش: Dr A/R / Cr Revenue + Cr Tax Payable
package documents

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/sales/usecase/posting"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// InventoryIntegration — interface برای ساخت حواله انبار از فاکتور
//
// این interface برای جلوگیری از circular dependency تعریف شده. پیاده‌سازی
// در container انجام می‌شود با wrapping ماژول انبار.
type InventoryIntegration interface {
	// CreateAndConfirmIssue — یک حواله انبار با نوع issue می‌سازد و قطعی می‌کند
	// خروجی: ID سند انبار
	CreateAndConfirmIssue(
		ctx context.Context,
		tenantID, fiscalYearID, warehouseID, customerID, userID uuid.UUID,
		documentDate string,
		reference string,
		lines []IssueLineInput,
	) (uuid.UUID, error)

	// CreateAndConfirmReceipt — برای برگشت از فروش (Phase 2): موجودی را افزایش می‌دهد
	// با همان امضای issue
	CreateAndConfirmReceipt(
		ctx context.Context,
		tenantID, fiscalYearID, warehouseID, customerID, userID uuid.UUID,
		documentDate string,
		reference string,
		lines []IssueLineInput,
	) (uuid.UUID, error)

	// ReverseIssue — سند انبار را void می‌کند (هنگام void فاکتور)
	ReverseIssue(ctx context.Context, tenantID, invDocID, userID uuid.UUID, reason string) error
}

type IssueLineInput struct {
	ProductID uuid.UUID
	Quantity  decimal.Decimal
}

// computeDocumentTotals — محاسبه‌ی همه‌ی sumها از روی lines + overall discount
//
// LEGACY: این تابع برای backward compatibility نگه داشته شده است.
// مسیر جدید از computeDocumentTotalsV2 با calculator استفاده می‌کند.
//
// منطق:
//
//	line_subtotal       = quantity * unit_price
//	line_discount       = line_subtotal * discount_pct / 100  (یا discount_amount مستقیم)
//	line_after_discount = line_subtotal - line_discount
//	document_subtotal   = sum(line_subtotal)
//	line_discounts_total = sum(line_discount)
//
//	overall_discount = یا مقدار مستقیم، یا درصدی از (subtotal - line_discounts_total)
//
//	distributed_overall_discount per line = (line_after_discount / sum(line_after_discounts)) * overall_discount
//	final_line_after_discount = line_after_discount - distributed_overall
//	line_tax = final_line_after_discount * tax_rate / 100
//	line_total = final_line_after_discount + line_tax
//
//	document_total = sum(line_total)
//	document_discount_amount = line_discounts_total + overall_discount
func computeDocumentTotals(doc *domain.SalesDocument, in *domain.CreateSalesDocInput) {
	subtotal := decimal.Zero
	lineDiscTotal := decimal.Zero
	lineAfterDiscTotal := decimal.Zero

	// مرحله ۱: محاسبه‌ی subtotal و تخفیف ردیفی
	for _, lineIn := range in.Lines {
		ls := lineIn.Quantity.Mul(lineIn.UnitPrice)
		ld := lineIn.DiscountAmount
		if lineIn.DiscountPct.GreaterThan(decimal.Zero) {
			ld = ls.Mul(lineIn.DiscountPct).Div(decimal.NewFromInt(100)).Round(2)
		}
		subtotal = subtotal.Add(ls)
		lineDiscTotal = lineDiscTotal.Add(ld)
		lineAfterDiscTotal = lineAfterDiscTotal.Add(ls.Sub(ld))
	}

	// مرحله ۲: محاسبه‌ی overall discount
	overall := in.OverallDiscount
	if in.OverallDiscountPct.GreaterThan(decimal.Zero) {
		overall = lineAfterDiscTotal.Mul(in.OverallDiscountPct).Div(decimal.NewFromInt(100)).Round(2)
	}
	// محدود کردن overall به حداکثر lineAfterDiscTotal
	if overall.GreaterThan(lineAfterDiscTotal) {
		overall = lineAfterDiscTotal
	}

	// مرحله ۳: ساخت ردیف‌های نهایی با توزیع overall discount
	taxTotal := decimal.Zero
	docTotal := decimal.Zero
	doc.Lines = make([]*domain.SalesDocumentLine, 0, len(in.Lines))

	for i, lineIn := range in.Lines {
		ls := lineIn.Quantity.Mul(lineIn.UnitPrice)
		ld := lineIn.DiscountAmount
		if lineIn.DiscountPct.GreaterThan(decimal.Zero) {
			ld = ls.Mul(lineIn.DiscountPct).Div(decimal.NewFromInt(100)).Round(2)
		}
		lineAfterDisc := ls.Sub(ld)

		// سهم این ردیف از overall discount
		var lineOverallShare decimal.Decimal
		if !lineAfterDiscTotal.IsZero() {
			lineOverallShare = lineAfterDisc.Mul(overall).Div(lineAfterDiscTotal).Round(2)
		}
		finalAfterDisc := lineAfterDisc.Sub(lineOverallShare)

		lineTax := finalAfterDisc.Mul(lineIn.TaxRate).Div(decimal.NewFromInt(100)).Round(2)
		lineTotal := finalAfterDisc.Add(lineTax)

		// total discount per line = line discount + share of overall
		lineTotalDiscount := ld.Add(lineOverallShare)

		doc.Lines = append(doc.Lines, &domain.SalesDocumentLine{
			LineNo:           i + 1,
			ProductID:        lineIn.ProductID,
			Quantity:         lineIn.Quantity,
			UnitPrice:        lineIn.UnitPrice,
			DiscountPct:      lineIn.DiscountPct,
			DiscountAmount:   lineTotalDiscount,
			TaxRate:          lineIn.TaxRate,
			TaxAmount:        lineTax,
			LineSubtotal:     ls,
			LineTotal:        lineTotal,
			Description:      strings.TrimSpace(lineIn.Description),
			UnitName:         lineIn.UnitName,
			UnitQuantity:     lineIn.UnitQuantity,
			ConversionFactor: lineIn.ConversionFactor,
			OptionsSnapshot:  lineIn.OptionsSnapshot,
			OptionsSummary:   lineIn.OptionsSummary,
		})

		taxTotal = taxTotal.Add(lineTax)
		docTotal = docTotal.Add(lineTotal)
	}

	doc.Subtotal = subtotal
	doc.DiscountAmount = lineDiscTotal.Add(overall)
	doc.OverallDiscount = overall
	doc.OverallDiscountPct = in.OverallDiscountPct
	doc.TaxAmount = taxTotal
	doc.TotalAmount = docTotal
}

// CRUDUseCase
type CRUDUseCase struct {
	docs            domain.SalesDocumentRepository
	customers       domain.CustomerRepository
	settings        domain.SettingsRepository
	posting         *posting.PostingEngine
	inventory       InventoryIntegration
	pricing         PricingIntegration              // nil-safe — اگر pricing module در دسترس نباشد
	commission      CommissionIntegration           // nil-safe — اگر agents module در دسترس نباشد
	payments        PaymentIntegration              // nil-safe — تسویه‌ی خودکار فاکتور نقدی/کارت
	mto             MTOIntegration                  // nil-safe — سفارش تولید خودکار (ساخت بر اساس سفارش)
	settlementLines domain.SettlementLineRepository // nil-safe — تسویه‌ی ترکیبی
}

func NewCRUDUseCase(
	docs domain.SalesDocumentRepository,
	customers domain.CustomerRepository,
	settings domain.SettingsRepository,
	posting *posting.PostingEngine,
	inventory InventoryIntegration,
	pricing PricingIntegration,
	commission CommissionIntegration,
) *CRUDUseCase {
	return &CRUDUseCase{
		docs: docs, customers: customers, settings: settings,
		posting: posting, inventory: inventory, pricing: pricing,
		commission: commission,
	}
}

// ── Create / Update / Delete / Get / List ───────────────────────

func (uc *CRUDUseCase) Create(ctx context.Context, in *domain.CreateSalesDocInput) (*domain.SalesDocument, error) {
	if err := uc.validateInput(ctx, in); err != nil {
		return nil, err
	}

	docNum, err := uc.docs.NextDocumentNumber(ctx, in.TenantID, in.FiscalYearID, in.DocumentType)
	if err != nil {
		return nil, err
	}

	doc := &domain.SalesDocument{
		TenantID:            in.TenantID,
		FiscalYearID:        in.FiscalYearID,
		DocumentType:        in.DocumentType,
		DocumentNumber:      docNum,
		Status:              domain.SalesStatusDraft,
		DocumentDate:        in.DocumentDate,
		DueDate:             in.DueDate,
		CustomerID:          in.CustomerID,
		WarehouseID:         in.WarehouseID,
		SettlementMethod:    in.SettlementMethod,
		SettlementAccountID: in.SettlementAccountID,
		Reference:           strings.TrimSpace(in.Reference),
		Description:         strings.TrimSpace(in.Description),
		ParentDocumentID:    in.ParentDocumentID,
		SalesAgentID:        in.SalesAgentID,
		CreatedBy:           in.CreatedBy,
		Lines:               []*domain.SalesDocumentLine{},
	}

	// مسیر جدید: اگر یکی از فیلدهای فاز ۱ پر است یا pricing integration وجود دارد
	if uc.usesPhase1Pricing(in) {
		if err := uc.applyPricingAndCalculate(ctx, doc, in); err != nil {
			return nil, err
		}
	} else {
		// مسیر legacy
		computeDocumentTotals(doc, in)
	}
	created, err := uc.docs.Create(ctx, doc)
	if err != nil {
		return nil, err
	}

	// Phase 3.1: ذخیره split agents اگر داده شده
	if err := uc.persistShares(ctx, in.TenantID, created.ID, in.SalesAgentID, in.CommissionShares); err != nil {
		// non-fatal: doc ساخته شد، فقط persist split fail شد
		_ = err
	}

	// تسویه‌ی ترکیبی: خطوط پرداخت ذخیره می‌شوند تا هنگام تأیید اعمال شوند
	if len(in.SettlementLines) > 0 && uc.settlementLines != nil {
		if err := domain.ValidateSettlementLines(in.SettlementLines, created.TotalAmount); err != nil {
			return nil, err
		}
		if err := uc.settlementLines.ReplaceForDocument(ctx, in.TenantID, created.ID, in.SettlementLines); err != nil {
			return nil, err
		}
	}
	return created, nil
}

// persistShares — ذخیره shares صریح در sales_document_agents
// اگر shares خالی باشد ولی primary agent داریم، یک رکورد با share=100 ساخته می‌شود.
// اگر هر دو خالی باشد، چیزی persist نمی‌شود.
func (uc *CRUDUseCase) persistShares(
	ctx context.Context, tenantID, docID uuid.UUID,
	primaryAgentID *uuid.UUID, shares []domain.CommissionShare,
) error {
	if len(shares) == 0 && primaryAgentID == nil {
		return nil
	}
	finalShares := shares
	if len(finalShares) == 0 && primaryAgentID != nil {
		// فقط primary، با share=100
		finalShares = []domain.CommissionShare{{
			AgentID:      *primaryAgentID,
			SharePercent: decimal.NewFromInt(100),
		}}
	}
	// validation: مجموع باید 100
	total := decimal.Zero
	for _, s := range finalShares {
		total = total.Add(s.SharePercent)
	}
	if total.Sub(decimal.NewFromInt(100)).Abs().GreaterThan(decimal.NewFromFloat(0.01)) {
		return apperror.New("INVALID_SHARES",
			"مجموع share باید 100 باشد", 400)
	}
	return uc.docs.ReplaceDocumentAgents(ctx, tenantID, docID, finalShares, primaryAgentID)
}

// usesPhase1Pricing — تشخیص می‌دهد آیا باید مسیر جدید را برویم یا legacy
func (uc *CRUDUseCase) usesPhase1Pricing(in *domain.CreateSalesDocInput) bool {
	if in.PriceListID != nil {
		return true
	}
	if in.DocDiscountType != "" {
		return true
	}
	if in.CouponCode != "" {
		return true
	}
	for _, l := range in.Lines {
		if l.ItemDiscountType != "" {
			return true
		}
	}
	// همچنین اگر pricing integration وجود دارد و مشتری price list دارد
	if uc.pricing != nil {
		pl, err := uc.pricing.GetCustomerPriceList(context.Background(), in.TenantID, in.CustomerID)
		if err == nil && pl != nil {
			return true
		}
	}
	return false
}

func (uc *CRUDUseCase) validateInput(ctx context.Context, in *domain.CreateSalesDocInput) error {
	if len(in.Lines) == 0 {
		return apperror.New("NO_LINES", "سند باید حداقل یک ردیف داشته باشد", 400)
	}
	if in.CustomerID == uuid.Nil {
		return apperror.New("MISSING_CUSTOMER", "انتخاب مشتری الزامی است", 400)
	}
	_, err := uc.customers.GetByID(ctx, in.TenantID, in.CustomerID)
	if err != nil {
		return err
	}
	// برای فاکتور/برگشت، انبار اجباری
	if in.DocumentType == domain.SalesDocInvoice || in.DocumentType == domain.SalesDocReturn {
		if in.WarehouseID == nil {
			return apperror.New("MISSING_WAREHOUSE", "انتخاب انبار برای فاکتور/برگشت الزامی است", 400)
		}
	}
	for _, line := range in.Lines {
		if line.Quantity.LessThanOrEqual(decimal.Zero) {
			return apperror.New("INVALID_QUANTITY", "تعداد باید مثبت باشد", 400)
		}
		if line.UnitPrice.LessThan(decimal.Zero) {
			return apperror.New("INVALID_PRICE", "قیمت واحد نمی‌تواند منفی باشد", 400)
		}
	}
	return nil
}

func (uc *CRUDUseCase) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.CreateSalesDocInput) (*domain.SalesDocument, error) {
	existing, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if existing.Status != domain.SalesStatusDraft {
		return nil, apperror.New("NOT_DRAFT", "فقط اسناد پیش‌نویس قابل ویرایش هستند", 400)
	}
	if err := uc.validateInput(ctx, in); err != nil {
		return nil, err
	}

	existing.DocumentDate = in.DocumentDate
	existing.DueDate = in.DueDate
	existing.CustomerID = in.CustomerID
	existing.WarehouseID = in.WarehouseID
	existing.Reference = strings.TrimSpace(in.Reference)
	existing.Description = strings.TrimSpace(in.Description)
	existing.ParentDocumentID = in.ParentDocumentID

	// Rebuild lines + recalculate
	existing.Lines = nil
	if uc.usesPhase1Pricing(in) {
		if err := uc.applyPricingAndCalculate(ctx, existing, in); err != nil {
			return nil, err
		}
	} else {
		computeDocumentTotals(existing, in)
	}

	if err := uc.docs.Update(ctx, existing); err != nil {
		return nil, err
	}

	// Phase 3.1: ذخیره/به‌روزرسانی split agents
	if err := uc.persistShares(ctx, tenantID, id, in.SalesAgentID, in.CommissionShares); err != nil {
		_ = err
	}
	return uc.docs.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return uc.docs.Delete(ctx, tenantID, id)
}

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.SalesDocument, error) {
	return uc.docs.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListSalesDocOptions) ([]*domain.SalesDocument, int64, error) {
	return uc.docs.List(ctx, tenantID, opts)
}

// ── Confirm ─────────────────────────────────────────────────────

func (uc *CRUDUseCase) Confirm(ctx context.Context, tenantID, id, userID uuid.UUID) (*domain.SalesDocument, error) {
	doc, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if doc.Status != domain.SalesStatusDraft {
		return nil, apperror.New("NOT_DRAFT", "فقط اسناد پیش‌نویس قابل تأیید هستند", 400)
	}

	settings, err := uc.settings.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	// 1. برای invoice و return، حواله/رسید انبار خودکار بساز
	if uc.inventory != nil && settings.AutoCreateInventoryDoc {
		if doc.DocumentType == domain.SalesDocInvoice && doc.WarehouseID != nil {
			lines := make([]IssueLineInput, 0, len(doc.Lines))
			for _, l := range doc.Lines {
				lines = append(lines, IssueLineInput{ProductID: l.ProductID, Quantity: l.Quantity})
			}
			invDocID, err := uc.inventory.CreateAndConfirmIssue(
				ctx, tenantID, doc.FiscalYearID, *doc.WarehouseID,
				doc.CustomerID, userID,
				doc.DocumentDate.Format("2006-01-02"),
				"SALE-"+intToStr(doc.DocumentNumber),
				lines,
			)
			if err != nil {
				return nil, apperror.New("INVENTORY_FAILED",
					"failed to create inventory issue: "+err.Error(), 500)
			}
			if err := uc.docs.SetInventoryDocID(ctx, tenantID, id, invDocID); err != nil {
				return nil, err
			}
		}
		// Phase 2: Return → Receipt (افزایش موجودی)
		if doc.DocumentType == domain.SalesDocReturn && doc.WarehouseID != nil {
			lines := make([]IssueLineInput, 0, len(doc.Lines))
			for _, l := range doc.Lines {
				lines = append(lines, IssueLineInput{ProductID: l.ProductID, Quantity: l.Quantity})
			}
			invDocID, err := uc.inventory.CreateAndConfirmReceipt(
				ctx, tenantID, doc.FiscalYearID, *doc.WarehouseID,
				doc.CustomerID, userID,
				doc.DocumentDate.Format("2006-01-02"),
				"RETURN-"+intToStr(doc.DocumentNumber),
				lines,
			)
			if err != nil {
				return nil, apperror.New("INVENTORY_FAILED",
					"failed to create inventory receipt for return: "+err.Error(), 500)
			}
			if err := uc.docs.SetInventoryDocID(ctx, tenantID, id, invDocID); err != nil {
				return nil, err
			}
		}
	}

	// 2. تغییر status به confirmed
	if err := uc.docs.UpdateStatus(ctx, tenantID, id, domain.SalesStatusConfirmed, userID); err != nil {
		return nil, err
	}

	// 2.5 ثبت usage کوپن (اگر هست)
	if uc.pricing != nil && doc.CouponID != nil && doc.CouponDiscountAmount.IsPositive() {
		if err := uc.pricing.RecordCouponUsage(
			ctx, tenantID, *doc.CouponID, id, doc.CustomerID, doc.CouponDiscountAmount,
		); err != nil {
			// usage failure نباید فاکتور را block کند (warning فقط)
			// log می‌شود ولی ادامه می‌دهیم
			_ = err
		}
	}

	// 3. ساخت سند حسابداری
	if uc.posting != nil {
		// Re-load doc to get updated fields
		doc, _ = uc.docs.GetByID(ctx, tenantID, id)
		journalID, err := uc.posting.PostDocument(ctx, doc, userID)
		if err != nil {
			return nil, apperror.New("POSTING_FAILED",
				"document confirmed but failed to create journal entry: "+err.Error(), 500)
		}
		if journalID != nil {
			if err := uc.docs.SetJournalEntryID(ctx, tenantID, id, *journalID); err != nil {
				return nil, err
			}
		}
	}

	// 4. (Phase 3) ساخت کمیسیون per agent share
	if uc.commission != nil && doc.DocumentType == domain.SalesDocInvoice {
		// reload to be sure of latest totals
		doc, _ = uc.docs.GetByID(ctx, tenantID, id)
		shares := uc.resolveAgentShares(ctx, tenantID, doc)
		if len(shares) > 0 {
			productIDs := make([]uuid.UUID, 0, len(doc.Lines))
			for _, l := range doc.Lines {
				productIDs = append(productIDs, l.ProductID)
			}

			// Phase 3.2: محاسبه amounts بر حسب base مختلف
			// gross = sum of (qty × unit_price) قبل از هر تخفیف
			// net   = subtotal (پس از تخفیف، قبل از مالیات)
			// total = total فاکتور (با مالیات)
			grossAmount := decimal.Zero
			for _, l := range doc.Lines {
				grossAmount = grossAmount.Add(l.Quantity.Mul(l.UnitPrice))
			}
			netAmount := doc.Subtotal
			if netAmount.IsZero() {
				netAmount = grossAmount
			}
			totalAmount := doc.TotalAmount

			if err := uc.commission.CreateForDocument(
				ctx, tenantID, id, doc.CustomerID,
				shares, grossAmount, netAmount, totalAmount, productIDs,
			); err != nil {
				// failure در commission نباید فاکتور را block کند — warning فقط
				_ = err
			}
		}
	}

	// 5. تسویه‌ی خودکار: فاکتور نقدی/کارت/حواله → دریافت به مبلغ کل همان لحظه ثبت می‌شود.
	// نتیجه برای فروشگاه‌دار: یک کلیک «تأیید» = فاکتور + انبار + سند فروش + دریافت وجه.
	// (همان کاری که POS در checkout می‌کند؛ حالا فاکتور دستی هم یک‌مرحله‌ای است.)
	if uc.payments != nil && doc.DocumentType == domain.SalesDocInvoice {
		fresh, ferr := uc.docs.GetByID(ctx, tenantID, id)
		if ferr == nil && fresh.TotalAmount.IsPositive() {
			// تسویه‌ی ترکیبی: چند خط پرداخت با روش‌های مختلف.
			// باقی‌مانده‌ی مبلغ خودکار نسیه می‌ماند و خط ندارد.
			var lines []*domain.SettlementLine
			if uc.settlementLines != nil {
				lines, _ = uc.settlementLines.ListByDocument(ctx, tenantID, id)
			}

			if len(lines) > 0 {
				for _, ln := range lines {
					if ln.AutoPaymentID != nil {
						continue // قبلاً ثبت شده (تأیید دوباره)
					}
					cashAcc := ln.CashAccountID
					if cashAcc == nil {
						cashAcc = settings.DefaultCashAccountID
					}
					pay, perr := uc.payments.Create(ctx, &domain.CreatePaymentInput{
						TenantID:        tenantID,
						FiscalYearID:    fresh.FiscalYearID,
						PaymentDate:     fresh.DocumentDate,
						CustomerID:      fresh.CustomerID,
						SalesDocumentID: &fresh.ID,
						Method:          ln.Method.PaymentMethodFor(),
						Amount:          ln.Amount,
						Reference:       ln.Reference,
						Description:     "تسویه‌ی خودکار فاکتور " + intToStr(fresh.DocumentNumber),
						CashAccountID:   cashAcc,
						CreatedBy:       userID,
					})
					if perr != nil {
						return nil, apperror.New("AUTO_SETTLEMENT_FAILED",
							"فاکتور تأیید شد ولی ثبت دریافت خودکار ناموفق بود: "+perr.Error()+" — دریافت را دستی ثبت کنید", 400)
					}
					_ = uc.settlementLines.SetAutoPayment(ctx, tenantID, ln.ID, pay.ID)
				}
			} else if fresh.SettlementMethod.IsImmediate() && fresh.AutoPaymentID == nil {
				// حالت تک‌روشی (سازگاری عقب‌رو): کل مبلغ با یک روش
				cashAcc := fresh.SettlementAccountID
				if cashAcc == nil {
					cashAcc = settings.DefaultCashAccountID
				}
				pay, perr := uc.payments.Create(ctx, &domain.CreatePaymentInput{
					TenantID:        tenantID,
					FiscalYearID:    fresh.FiscalYearID,
					PaymentDate:     fresh.DocumentDate,
					CustomerID:      fresh.CustomerID,
					SalesDocumentID: &fresh.ID,
					Method:          fresh.SettlementMethod.PaymentMethodFor(),
					Amount:          fresh.TotalAmount,
					Description:     "تسویه‌ی خودکار فاکتور " + intToStr(fresh.DocumentNumber),
					CashAccountID:   cashAcc,
					CreatedBy:       userID,
				})
				if perr != nil {
					return nil, apperror.New("AUTO_SETTLEMENT_FAILED",
						"فاکتور تأیید شد ولی ثبت دریافت خودکار ناموفق بود: "+perr.Error()+" — دریافت را دستی ثبت کنید", 400)
				}
				_ = uc.docs.SetAutoPayment(ctx, tenantID, id, pay.ID)
			}
		}
	}

	// 6. ساخت بر اساس سفارش: ردیف‌های تولیدی → سفارش تولید خودکار
	// (بنر ۲×۳ → سفارش تولید ۶ مترمربع که ۶.۳ متر رول مصرف می‌کند)
	if uc.mto != nil {
		if fresh, err := uc.docs.GetByID(ctx, tenantID, id); err == nil {
			_ = uc.createProductionOrders(ctx, fresh)
		}
	}

	return uc.docs.GetByID(ctx, tenantID, id)
}

// resolveAgentShares — shares نهایی را برمی‌گرداند با اولویت:
//
//	۱) split shares ذخیره‌شده در sales_document_agents (Phase 3.1)
//	۲) primary agent از doc.SalesAgentID با share=100
//	۳) اگر هیچ agent تنظیم نشده، marketer فعال مشتری چک می‌شود
func (uc *CRUDUseCase) resolveAgentShares(
	ctx context.Context, tenantID uuid.UUID, doc *domain.SalesDocument,
) []AgentShareInput {
	shares := []AgentShareInput{}

	// 1) split persistent
	saved, err := uc.docs.ListDocumentAgents(ctx, tenantID, doc.ID)
	if err == nil && len(saved) > 0 {
		for _, s := range saved {
			shares = append(shares, AgentShareInput{
				AgentID:      s.AgentID,
				SharePercent: s.SharePercent,
			})
		}
		return shares
	}

	// 2) primary agent با share=100
	if doc.SalesAgentID != nil {
		shares = append(shares, AgentShareInput{
			AgentID:      *doc.SalesAgentID,
			SharePercent: decimal.NewFromInt(100),
		})
		return shares
	}

	// 3) marketer attribution فعال
	if uc.commission != nil {
		marketerID, err := uc.commission.FindActiveMarketerForCustomer(ctx, tenantID, doc.CustomerID)
		if err == nil && marketerID != nil {
			shares = append(shares, AgentShareInput{
				AgentID:      *marketerID,
				SharePercent: decimal.NewFromInt(100),
			})
		}
	}
	return shares
}

// ── Void ────────────────────────────────────────────────────────

func (uc *CRUDUseCase) Void(ctx context.Context, tenantID, id, userID uuid.UUID, reason string) error {
	doc, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if doc.Status != domain.SalesStatusConfirmed {
		return apperror.New("NOT_CONFIRMED", "فقط اسناد تأییدشده قابل ابطال هستند", 400)
	}

	// 1. معکوس کردن سند انبار
	// سفارش‌های تولید مرتبط را لغو کن (وگرنه تولید کاری می‌شود که فروخته نشده)
	if uc.mto != nil {
		if err := uc.mto.CancelForSalesDocument(ctx, tenantID, id, userID, reason); err != nil {
			return apperror.New("MTO_CANCEL_FAILED",
				"لغو سفارش تولید مرتبط ناموفق بود: "+err.Error(), 400)
		}
	}

	// تسویه‌ی خودکار را هم برگردان (وگرنه صندوق/بانک اشتباه می‌ماند)
	if uc.payments != nil {
		// تسویه‌ی ترکیبی: هر خط پرداخت خودش را دارد
		if uc.settlementLines != nil {
			lines, lerr := uc.settlementLines.ListByDocument(ctx, tenantID, id)
			if lerr == nil {
				for _, ln := range lines {
					if ln.AutoPaymentID == nil {
						continue
					}
					if err := uc.payments.Void(ctx, tenantID, *ln.AutoPaymentID, userID, "ابطال فاکتور: "+reason); err != nil {
						return apperror.New("AUTO_PAYMENT_VOID_FAILED",
							"ابطال دریافت خودکار ناموفق بود: "+err.Error(), 400)
					}
				}
				if len(lines) > 0 {
					_ = uc.settlementLines.ClearAutoPayments(ctx, tenantID, id)
				}
			}
		}
		// حالت تک‌روشی
		if doc.AutoPaymentID != nil {
			if err := uc.payments.Void(ctx, tenantID, *doc.AutoPaymentID, userID, "ابطال فاکتور: "+reason); err != nil {
				return apperror.New("AUTO_PAYMENT_VOID_FAILED",
					"ابطال دریافت خودکار ناموفق بود: "+err.Error(), 400)
			}
		}
	}

	if uc.inventory != nil && doc.InventoryDocID != nil {
		if err := uc.inventory.ReverseIssue(ctx, tenantID, *doc.InventoryDocID, userID, reason); err != nil {
			return apperror.New("INVENTORY_REVERSAL_FAILED",
				"failed to reverse inventory document: "+err.Error(), 500)
		}
	}

	// 2. معکوس کردن سند حسابداری
	if uc.posting != nil && doc.JournalEntryID != nil {
		reversalID, err := uc.posting.ReverseDocument(ctx, doc, userID, reason)
		if err != nil {
			return apperror.New("REVERSAL_FAILED", "failed to reverse journal: "+err.Error(), 500)
		}
		if reversalID != nil {
			if err := uc.docs.SetReversalJournalEntryID(ctx, tenantID, id, *reversalID); err != nil {
				return err
			}
		}
	}

	// 3. تغییر status
	if err := uc.docs.UpdateStatus(ctx, tenantID, id, domain.SalesStatusVoided, userID); err != nil {
		return err
	}

	// 4. حذف usage کوپن
	if uc.pricing != nil && doc.CouponID != nil {
		_ = uc.pricing.RemoveCouponUsage(ctx, tenantID, id)
	}

	// 5. (Phase 3) لغو کمیسیون‌های مرتبط (pending/approved، نه paid)
	if uc.commission != nil {
		_ = uc.commission.CancelByDoc(ctx, tenantID, id)
	}

	return nil
}

// ── CustomerBalance ──────────────────────────────────────────────

func (uc *CRUDUseCase) GetCustomerBalance(ctx context.Context, tenantID, customerID uuid.UUID) (string, string, error) {
	return uc.docs.GetCustomerBalance(ctx, tenantID, customerID)
}

// CreditCheckResult — نتیجه‌ی بررسی سقف اعتبار مشتری
type CreditCheckResult struct {
	CreditLimit      decimal.Decimal `json:"credit_limit"`
	CurrentBalance   decimal.Decimal `json:"current_balance"` // مانده بدهی فعلی مشتری
	NewInvoiceTotal  decimal.Decimal `json:"new_invoice_total"`
	ProjectedBalance decimal.Decimal `json:"projected_balance"` // مانده پس از این فاکتور
	HasLimit         bool            `json:"has_limit"`         // آیا سقف تعریف شده؟
	Exceeded         bool            `json:"exceeded"`          // آیا از سقف عبور می‌کند؟
	AvailableCredit  decimal.Decimal `json:"available_credit"`  // اعتبار باقیمانده
}

// CheckCreditLimit — بررسی می‌کند که آیا فاکتور جدید مشتری را از سقف اعتبارش عبور می‌دهد.
// غیرمسدودکننده است: نتیجه را برمی‌گرداند تا UI هشدار دهد.
func (uc *CRUDUseCase) CheckCreditLimit(
	ctx context.Context, tenantID, customerID uuid.UUID, newInvoiceTotal decimal.Decimal,
) (*CreditCheckResult, error) {
	cust, err := uc.customers.GetByID(ctx, tenantID, customerID)
	if err != nil {
		return nil, err
	}
	totalInv, totalPaid, err := uc.docs.GetCustomerBalance(ctx, tenantID, customerID)
	if err != nil {
		return nil, err
	}
	inv, _ := decimal.NewFromString(totalInv)
	paid, _ := decimal.NewFromString(totalPaid)
	balance := inv.Sub(paid) // مانده بدهی

	projected := balance.Add(newInvoiceTotal)
	hasLimit := cust.CreditLimit.IsPositive()
	exceeded := hasLimit && projected.GreaterThan(cust.CreditLimit)
	available := decimal.Zero
	if hasLimit {
		available = cust.CreditLimit.Sub(balance)
	}

	return &CreditCheckResult{
		CreditLimit:      cust.CreditLimit,
		CurrentBalance:   balance,
		NewInvoiceTotal:  newInvoiceTotal,
		ProjectedBalance: projected,
		HasLimit:         hasLimit,
		Exceeded:         exceeded,
		AvailableCredit:  available,
	}, nil
}

// Phase 3.1: GetDocumentAgents — agents مرتبط با یک سند (split shares)
func (uc *CRUDUseCase) GetDocumentAgents(
	ctx context.Context, tenantID, docID uuid.UUID,
) ([]*domain.SalesDocumentAgent, error) {
	return uc.docs.ListDocumentAgents(ctx, tenantID, docID)
}

// ── Helpers ──────────────────────────────────────────────────────

func intToStr(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

// ── ConvertToInvoice — تبدیل پیش‌فاکتور/سفارش به فاکتور ─────────────
//
// از روی یک سند quote یا order، یک سند invoice جدید به‌صورت draft می‌سازد
// با همان ردیف‌ها و قیمت‌ها. سند parent مرجع می‌شود.
func (uc *CRUDUseCase) ConvertToInvoice(
	ctx context.Context,
	tenantID, sourceID, userID uuid.UUID,
	warehouseID *uuid.UUID,
) (*domain.SalesDocument, error) {
	source, err := uc.docs.GetByID(ctx, tenantID, sourceID)
	if err != nil {
		return nil, err
	}
	if source.DocumentType != domain.SalesDocQuote && source.DocumentType != domain.SalesDocOrder {
		return nil, apperror.New("INVALID_SOURCE", "فقط پیش‌فاکتور یا سفارش قابل تبدیل به فاکتور است", 400)
	}
	if source.Status == domain.SalesStatusVoided {
		return nil, apperror.New("VOIDED_SOURCE", "سند ابطال‌شده قابل تبدیل نیست", 400)
	}

	lineInputs := make([]domain.SalesLineInput, 0, len(source.Lines))
	for _, l := range source.Lines {
		lineInputs = append(lineInputs, domain.SalesLineInput{
			ProductID:        l.ProductID,
			Quantity:         l.Quantity,
			UnitPrice:        l.UnitPrice,
			DiscountPct:      l.DiscountPct,
			DiscountAmount:   l.DiscountAmount,
			TaxRate:          l.TaxRate,
			Description:      l.Description,
			UnitName:         l.UnitName,
			UnitQuantity:     l.UnitQuantity,
			ConversionFactor: l.ConversionFactor,
			OptionsSnapshot:  l.OptionsSnapshot,
			OptionsSummary:   l.OptionsSummary,
		})
	}

	in := &domain.CreateSalesDocInput{
		TenantID:         tenantID,
		FiscalYearID:     source.FiscalYearID,
		DocumentType:     domain.SalesDocInvoice,
		DocumentDate:     time.Now(),
		CustomerID:       source.CustomerID,
		WarehouseID:      warehouseID,
		Reference:        source.Reference,
		Description:      source.Description,
		ParentDocumentID: &source.ID,
		Lines:            lineInputs,
		CreatedBy:        userID,
	}

	invoice, err := uc.Create(ctx, in)
	if err != nil {
		return nil, err
	}

	// تغییر وضعیت سند مرجع به invoiced
	if source.Status != domain.SalesStatusInvoiced {
		_ = uc.docs.UpdateStatus(ctx, tenantID, source.ID, domain.SalesStatusInvoiced, userID)
	}

	return invoice, nil
}

// ── CreateReturnFromInvoice (Phase 2) — برگشت از فاکتور موجود ───────
//
// از یک invoice با status=confirmed، یک return draft می‌سازد.
// کاربر می‌تواند یک یا چند ردیف را با مقادیر دلخواه (≤ موجود) برگرداند.
//
// validation:
//   - فاکتور باید invoice و confirmed باشد
//   - quantity_to_return ≤ quantity اصلی − برگشت‌های قبلی
//   - product_id باید در فاکتور اصلی باشد
type ReturnLineInput struct {
	ProductID uuid.UUID
	Quantity  decimal.Decimal // مقدار برای برگشت (می‌تواند ≤ مقدار اصلی)
}

func (uc *CRUDUseCase) CreateReturnFromInvoice(
	ctx context.Context,
	tenantID, sourceID, userID uuid.UUID,
	returnLines []ReturnLineInput,
	reason string,
) (*domain.SalesDocument, error) {
	source, err := uc.docs.GetByID(ctx, tenantID, sourceID)
	if err != nil {
		return nil, err
	}
	if source.DocumentType != domain.SalesDocInvoice {
		return nil, apperror.New("INVALID_SOURCE", "فقط فاکتور قابل برگشت است", 400)
	}
	if source.Status != domain.SalesStatusConfirmed {
		return nil, apperror.New("NOT_CONFIRMED", "فقط فاکتور تأییدشده قابل برگشت است", 400)
	}
	if source.WarehouseID == nil {
		return nil, apperror.New("NO_WAREHOUSE", "فاکتور بدون انبار، قابل برگشت نیست", 400)
	}
	if len(returnLines) == 0 {
		return nil, apperror.New("NO_LINES", "حداقل یک ردیف برای برگشت لازم است", 400)
	}

	// محاسبه‌ی مجموع برگشت‌های قبلی per product
	priorReturns, err := uc.docs.SumReturnsByInvoice(ctx, tenantID, sourceID)
	if err != nil {
		return nil, err
	}

	// نگاشت محصول → ردیف اصلی برای دسترسی به قیمت و تخفیف
	originalByProduct := make(map[uuid.UUID]*domain.SalesDocumentLine)
	for _, l := range source.Lines {
		originalByProduct[l.ProductID] = l
	}

	// ساخت ردیف‌های return
	lineInputs := make([]domain.SalesLineInput, 0, len(returnLines))
	for _, rl := range returnLines {
		if rl.Quantity.LessThanOrEqual(decimal.Zero) {
			return nil, apperror.New("INVALID_QTY",
				"مقدار برگشت باید مثبت باشد", 400)
		}
		origLine, ok := originalByProduct[rl.ProductID]
		if !ok {
			return nil, apperror.New("PRODUCT_NOT_IN_INVOICE",
				"این محصول در فاکتور اصلی وجود ندارد", 400)
		}
		// چک حداکثر مقدار قابل برگشت
		alreadyReturned := priorReturns[rl.ProductID]
		maxReturnable := origLine.Quantity.Sub(alreadyReturned)
		if rl.Quantity.GreaterThan(maxReturnable) {
			return nil, apperror.New("EXCEEDS_RETURNABLE",
				"مقدار برگشت بیشتر از مقدار قابل برگشت است (مقدار اصلی منهای برگشت‌های قبلی)", 400)
		}
		retFactor := origLine.ConversionFactor
		if retFactor.LessThanOrEqual(decimal.Zero) {
			retFactor = decimal.NewFromInt(1)
		}
		lineInputs = append(lineInputs, domain.SalesLineInput{
			ProductID:        rl.ProductID,
			Quantity:         rl.Quantity,
			UnitPrice:        origLine.UnitPrice,
			DiscountPct:      origLine.DiscountPct,
			DiscountAmount:   decimal.Zero, // محاسبه مجدد بر اساس quantity جدید
			TaxRate:          origLine.TaxRate,
			Description:      origLine.Description,
			UnitName:         origLine.UnitName,
			UnitQuantity:     rl.Quantity.Div(retFactor),
			ConversionFactor: retFactor,
			OptionsSnapshot:  origLine.OptionsSnapshot,
			OptionsSummary:   origLine.OptionsSummary,
		})
	}

	description := "برگشت از فاکتور " + intToStr(source.DocumentNumber)
	if reason != "" {
		description += " — " + reason
	}

	in := &domain.CreateSalesDocInput{
		TenantID:         tenantID,
		FiscalYearID:     source.FiscalYearID,
		DocumentType:     domain.SalesDocReturn,
		DocumentDate:     time.Now(),
		CustomerID:       source.CustomerID,
		WarehouseID:      source.WarehouseID,
		Reference:        "RET-" + intToStr(source.DocumentNumber),
		Description:      description,
		ParentDocumentID: &source.ID,
		Lines:            lineInputs,
		CreatedBy:        userID,
	}

	return uc.Create(ctx, in)
}

// ── Duplicate — کپی یک سند بدون لینک parent ────────────────────────
//
// از روی سند موجود، یک سند جدید draft از همان نوع می‌سازد
// (برخلاف ConvertToInvoice که نوع رو تغییر می‌ده و parent ست می‌کنه)
func (uc *CRUDUseCase) Duplicate(
	ctx context.Context,
	tenantID, sourceID, userID uuid.UUID,
) (*domain.SalesDocument, error) {
	source, err := uc.docs.GetByID(ctx, tenantID, sourceID)
	if err != nil {
		return nil, err
	}

	lineInputs := make([]domain.SalesLineInput, 0, len(source.Lines))
	for _, l := range source.Lines {
		lineInputs = append(lineInputs, domain.SalesLineInput{
			ProductID:        l.ProductID,
			Quantity:         l.Quantity,
			UnitPrice:        l.UnitPrice,
			DiscountPct:      l.DiscountPct,
			DiscountAmount:   l.DiscountAmount,
			TaxRate:          l.TaxRate,
			Description:      l.Description,
			UnitName:         l.UnitName,
			UnitQuantity:     l.UnitQuantity,
			ConversionFactor: l.ConversionFactor,
			OptionsSnapshot:  l.OptionsSnapshot,
			OptionsSummary:   l.OptionsSummary,
		})
	}

	in := &domain.CreateSalesDocInput{
		TenantID:           tenantID,
		FiscalYearID:       source.FiscalYearID,
		DocumentType:       source.DocumentType,
		DocumentDate:       time.Now(),
		CustomerID:         source.CustomerID,
		WarehouseID:        source.WarehouseID,
		Reference:          source.Reference,
		Description:        source.Description,
		OverallDiscount:    source.OverallDiscount,
		OverallDiscountPct: source.OverallDiscountPct,
		Lines:              lineInputs,
		CreatedBy:          userID,
		// ParentDocumentID خالی - این کپی جدا از مرجع است
	}

	return uc.Create(ctx, in)
}

// ── Phase 2: Returns query methods ────────────────────────────────

// ListReturnsByInvoice — فهرست همه return های مرتبط با یک فاکتور
func (uc *CRUDUseCase) ListReturnsByInvoice(
	ctx context.Context, tenantID, invoiceID uuid.UUID,
) ([]*domain.SalesDocument, error) {
	return uc.docs.ListReturnsByInvoice(ctx, tenantID, invoiceID)
}

// ReturnableQuantity — مقدار قابل برگشت per product برای یک فاکتور
type ReturnableQuantity struct {
	ProductID          uuid.UUID       `json:"product_id"`
	OriginalQuantity   decimal.Decimal `json:"original_quantity"`
	ReturnedQuantity   decimal.Decimal `json:"returned_quantity"`
	ReturnableQuantity decimal.Decimal `json:"returnable_quantity"`
	UnitPrice          decimal.Decimal `json:"unit_price"`
}

// GetReturnableQuantities — برای هر product در فاکتور: مقدار اصلی، برگشتی، قابل برگشت
func (uc *CRUDUseCase) GetReturnableQuantities(
	ctx context.Context, tenantID, invoiceID uuid.UUID,
) ([]*ReturnableQuantity, error) {
	doc, err := uc.docs.GetByID(ctx, tenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	if doc.DocumentType != domain.SalesDocInvoice {
		return nil, apperror.New("NOT_INVOICE", "فقط فاکتور قابل برگشت است", 400)
	}
	priorReturns, err := uc.docs.SumReturnsByInvoice(ctx, tenantID, invoiceID)
	if err != nil {
		return nil, err
	}
	result := make([]*ReturnableQuantity, 0, len(doc.Lines))
	for _, l := range doc.Lines {
		returned := priorReturns[l.ProductID]
		returnable := l.Quantity.Sub(returned)
		if returnable.IsNegative() {
			returnable = decimal.Zero
		}
		result = append(result, &ReturnableQuantity{
			ProductID:          l.ProductID,
			OriginalQuantity:   l.Quantity,
			ReturnedQuantity:   returned,
			ReturnableQuantity: returnable,
			UnitPrice:          l.UnitPrice,
		})
	}
	return result, nil
}

// SetSignature — Phase 4.5: ضمیمه‌ی امضای دیجیتال مشتری به سند
// dataURL باید base64 PNG معتبر باشد
func (uc *CRUDUseCase) SetSignature(
	ctx context.Context, tenantID, id uuid.UUID, dataURL string,
) error {
	const maxLen = 500 * 1024 // 500KB حداکثر (PNG 600x300 معمولاً 30-80KB)
	if len(dataURL) > maxLen {
		return apperror.New("SIGNATURE_TOO_LARGE",
			"حجم امضا بیش از حد مجاز", 400)
	}
	if dataURL != "" && !strings.HasPrefix(dataURL, "data:image/") {
		return apperror.New("INVALID_SIGNATURE",
			"فرمت امضا نامعتبر است (data URL لازم)", 400)
	}
	// بررسی موجودیت
	_, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	return uc.docs.SetSignature(ctx, tenantID, id, dataURL)
}

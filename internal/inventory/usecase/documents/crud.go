// Package documents — Use case برای مدیریت اسناد انبار با اتصال خودکار به حسابداری
package documents

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/posting"
	"github.com/saas-accounting/backend/internal/inventory/usecase/valuation"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// CRUDUseCase — مدیریت اسناد انبار
//
// چرخه: draft → confirmed → (optional) voided
// در زمان confirm:
//   - حرکات موجودی ثبت می‌شود (مدیریت توسط valuation engine)
//   - سند حسابداری متناظر ساخته می‌شود (در صورت تنظیم posting)
//
// در زمان void:
//   - سند حسابداری معکوس می‌شود
//   - status تغییر می‌کند (movement ها فعلاً پاک نمی‌شوند، فقط reversal سند مالی)
type CRUDUseCase struct {
	docs       domain.DocumentRepository
	lines      domain.DocumentLineRepository
	movements  domain.MovementRepository
	stock      domain.StockRepository
	products   domain.ProductRepository
	warehouses domain.WarehouseRepository
	settings   domain.SettingsRepository
	valuation  *valuation.Engine
	posting    *posting.PostingEngine
}

func NewCRUDUseCase(
	docs domain.DocumentRepository,
	lines domain.DocumentLineRepository,
	movements domain.MovementRepository,
	stock domain.StockRepository,
	products domain.ProductRepository,
	warehouses domain.WarehouseRepository,
	settings domain.SettingsRepository,
	val *valuation.Engine,
	post *posting.PostingEngine,
) *CRUDUseCase {
	return &CRUDUseCase{
		docs: docs, lines: lines, movements: movements,
		stock: stock, products: products, warehouses: warehouses,
		settings: settings, valuation: val, posting: post,
	}
}

// ── Create — ساخت سند جدید به صورت draft ─────────────────────────

func (uc *CRUDUseCase) Create(
	ctx context.Context,
	in *domain.CreateDocumentInput,
	userID uuid.UUID,
) (*domain.InventoryDocument, error) {
	if err := uc.validateInput(ctx, in); err != nil {
		return nil, err
	}

	docNumber, err := uc.docs.NextDocumentNumber(ctx, in.TenantID, in.FiscalYearID, in.DocumentType)
	if err != nil {
		return nil, err
	}

	doc := &domain.InventoryDocument{
		ID:                     uuid.New(),
		TenantID:               in.TenantID,
		FiscalYearID:           in.FiscalYearID,
		DocumentType:           in.DocumentType,
		DocumentNumber:         docNumber,
		Status:                 domain.DocStatusDraft,
		DocumentDate:           in.DocumentDate,
		SourceWarehouseID:      in.SourceWarehouseID,
		DestinationWarehouseID: in.DestinationWarehouseID,
		Reference:              strings.TrimSpace(in.Reference),
		CounterpartyID:         in.CounterpartyID,
		CounterpartyAccountID:  in.CounterpartyAccountID,
		Description:            strings.TrimSpace(in.Description),
		CreatedBy:              userID,
	}

	created, err := uc.docs.Create(ctx, doc)
	if err != nil {
		return nil, err
	}

	// اضافه کردن lines (یا inline در Create شد، یا جدا)
	if len(created.Lines) == 0 {
		for i, lineInput := range in.Lines {
			line := &domain.DocumentLine{
				ID:          uuid.New(),
				DocumentID:  created.ID,
				LineNo:      i + 1,
				ProductID:   lineInput.ProductID,
				Quantity:    lineInput.Quantity,
				UnitCost:    lineInput.UnitCost,
				TotalCost:   lineInput.Quantity.Mul(lineInput.UnitCost),
				Description: strings.TrimSpace(lineInput.Description),
			}
			if err := uc.lines.Create(ctx, line); err != nil {
				return nil, err
			}
			created.Lines = append(created.Lines, line)
		}
	}

	return created, nil
}

// validateInput — اعتبارسنجی بسته به نوع سند
func (uc *CRUDUseCase) validateInput(ctx context.Context, in *domain.CreateDocumentInput) error {
	if len(in.Lines) == 0 {
		return apperror.New("NO_LINES", "سند باید حداقل یک ردیف داشته باشد", 400)
	}

	switch in.DocumentType {
	case domain.DocTypeReceipt, domain.DocTypeAdjustmentIn, domain.DocTypeReturnIn, domain.DocTypeOpening:
		if in.DestinationWarehouseID == nil {
			return apperror.New("MISSING_DEST_WAREHOUSE",
				"انبار مقصد برای اسناد ورودی الزامی است", 400)
		}
	case domain.DocTypeIssue, domain.DocTypeAdjustmentOut, domain.DocTypeReturnOut:
		if in.SourceWarehouseID == nil {
			return apperror.New("MISSING_SOURCE_WAREHOUSE",
				"انبار مبدأ برای اسناد خروجی الزامی است", 400)
		}
	case domain.DocTypeTransfer:
		if in.SourceWarehouseID == nil || in.DestinationWarehouseID == nil {
			return apperror.New("MISSING_WAREHOUSES",
				"حواله نیاز به انبار مبدأ و مقصد دارد", 400)
		}
		if *in.SourceWarehouseID == *in.DestinationWarehouseID {
			return apperror.New("SAME_WAREHOUSE",
				"مبدأ و مقصد نمی‌توانند یکسان باشند", 400)
		}
	}

	for _, line := range in.Lines {
		if line.Quantity.IsZero() || line.Quantity.IsNegative() {
			return apperror.New("INVALID_QUANTITY",
				"تعداد در ردیف باید مثبت باشد", 400)
		}
		if isInbound(in.DocumentType) && line.UnitCost.IsZero() {
			return apperror.New("INVALID_COST",
				"بهای واحد برای ردیف‌های ورودی الزامی است", 400)
		}
		_, err := uc.products.GetByID(ctx, in.TenantID, line.ProductID)
		if err != nil {
			return apperror.New("PRODUCT_NOT_FOUND", "محصول یافت نشد", 400)
		}
	}

	return nil
}

// ── Get / List / Delete ──────────────────────────────────────────

func (uc *CRUDUseCase) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.InventoryDocument, error) {
	return uc.docs.GetByID(ctx, tenantID, id)
}

func (uc *CRUDUseCase) List(ctx context.Context, tenantID uuid.UUID, opts domain.ListDocumentOptions) ([]*domain.InventoryDocument, error) {
	return uc.docs.List(ctx, tenantID, opts)
}

func (uc *CRUDUseCase) Delete(ctx context.Context, tenantID, id uuid.UUID, userID uuid.UUID) error {
	doc, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if doc.Status != domain.DocStatusDraft {
		return apperror.New("CANNOT_DELETE",
			"فقط اسناد پیش‌نویس قابل حذف هستند", 400)
	}
	_ = userID
	return uc.docs.Delete(ctx, tenantID, id)
}

// ── Update — به‌روزرسانی سند draft ─────────────────────────────────

func (uc *CRUDUseCase) Update(
	ctx context.Context,
	tenantID, id uuid.UUID,
	in *domain.CreateDocumentInput,
	userID uuid.UUID,
) (*domain.InventoryDocument, error) {
	existing, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if existing.Status != domain.DocStatusDraft {
		return nil, apperror.New("NOT_DRAFT",
			"فقط اسناد پیش‌نویس قابل ویرایش هستند", 400)
	}
	if err := uc.validateInput(ctx, in); err != nil {
		return nil, err
	}

	existing.DocumentDate = in.DocumentDate
	existing.SourceWarehouseID = in.SourceWarehouseID
	existing.DestinationWarehouseID = in.DestinationWarehouseID
	existing.Reference = strings.TrimSpace(in.Reference)
	existing.CounterpartyID = in.CounterpartyID
	existing.CounterpartyAccountID = in.CounterpartyAccountID
	existing.Description = strings.TrimSpace(in.Description)

	// Rebuild lines
	existing.Lines = make([]*domain.DocumentLine, 0, len(in.Lines))
	for i, lineInput := range in.Lines {
		existing.Lines = append(existing.Lines, &domain.DocumentLine{
			ID:          uuid.New(),
			DocumentID:  existing.ID,
			LineNo:      i + 1,
			ProductID:   lineInput.ProductID,
			Quantity:    lineInput.Quantity,
			UnitCost:    lineInput.UnitCost,
			TotalCost:   lineInput.Quantity.Mul(lineInput.UnitCost),
			Description: strings.TrimSpace(lineInput.Description),
		})
	}

	if err := uc.docs.Update(ctx, existing); err != nil {
		return nil, err
	}
	_ = userID
	return uc.docs.GetByID(ctx, tenantID, id)
}

// ── Confirm — قطعی کردن سند ─────────────────────────────────────

func (uc *CRUDUseCase) Confirm(
	ctx context.Context,
	tenantID, id uuid.UUID,
	userID uuid.UUID,
) (*domain.InventoryDocument, error) {
	doc, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if doc.Status != domain.DocStatusDraft {
		return nil, apperror.New("NOT_DRAFT",
			"فقط اسناد پیش‌نویس قابل تأیید هستند", 400)
	}

	// 1. اعمال حرکات موجودی (per line)
	for _, line := range doc.Lines {
		if err := uc.processLine(ctx, doc, line); err != nil {
			return nil, err
		}
	}

	// 2. تغییر status به confirmed
	if err := uc.docs.UpdateStatus(ctx, tenantID, id, domain.DocStatusConfirmed, userID); err != nil {
		return nil, err
	}

	// 3. ساخت سند حسابداری متناظر
	// Re-load doc so lines have updated unit_cost (for outbound)
	doc, err = uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if uc.posting != nil {
		journalID, err := uc.posting.PostDocument(ctx, doc, userID)
		if err != nil {
			// مهم: اگر posting شکست بخورد، باید بدانیم چه کنیم
			// در نسخه فعلی، movement‌ها قبلاً ثبت شده‌اند ولی سند مالی failed
			// بهترین کار: log و برگرداندن خطا (admin می‌تواند بعداً rebuild posting کند)
			return nil, apperror.New("POSTING_FAILED",
				"document confirmed but failed to create journal entry: "+err.Error(), 500)
		}
		if journalID != nil {
			if err := uc.docs.SetJournalEntryID(ctx, tenantID, id, *journalID); err != nil {
				return nil, err
			}
		}
	}

	return uc.docs.GetByID(ctx, tenantID, id)
}

// ── Void — ابطال سند ─────────────────────────────────────────────
//
// Void یک سند انبار:
//  1. حرکات معکوس موجودی ایجاد می‌کند (audit-friendly، movement های اصلی باقی می‌مانند)
//  2. moving_average و FIFO layers را تنظیم می‌کند
//  3. سند حسابداری معکوس می‌سازد
//  4. status را به voided تغییر می‌دهد
func (uc *CRUDUseCase) Void(
	ctx context.Context,
	tenantID, id uuid.UUID,
	reason string,
	userID uuid.UUID,
) error {
	doc, err := uc.docs.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if doc.Status != domain.DocStatusConfirmed {
		return apperror.New("NOT_CONFIRMED",
			"فقط اسناد تأییدشده قابل ابطال هستند", 400)
	}

	// 1. معکوس کردن حرکات موجودی (per line)
	for _, line := range doc.Lines {
		if err := uc.reverseLine(ctx, doc, line); err != nil {
			return apperror.New("REVERSAL_FAILED",
				"failed to reverse inventory movement: "+err.Error(), 500)
		}
	}

	// 2. ساخت سند معکوس حسابداری
	if uc.posting != nil && doc.JournalEntryID != nil {
		reversalID, err := uc.posting.ReverseDocument(ctx, doc, userID, reason)
		if err != nil {
			return apperror.New("REVERSAL_FAILED",
				"failed to reverse journal entry: "+err.Error(), 500)
		}
		if reversalID != nil {
			if err := uc.docs.SetReversalJournalEntryID(ctx, tenantID, id, *reversalID); err != nil {
				return err
			}
		}
	}

	// 3. تغییر status به voided
	return uc.docs.UpdateStatus(ctx, tenantID, id, domain.DocStatusVoided, userID)
}

// reverseLine — حرکت معکوس برای یک سطر سند هنگام void
//
// منطق:
//   - برای سند ورودی (مثل رسید): یک حرکت خروج با همان مقدار و قیمت
//   - برای سند خروجی (مثل حواله): یک حرکت ورود با همان مقدار و قیمت
//   - برای transfer: دو حرکت معکوس (یکی برای source یکی برای destination)
func (uc *CRUDUseCase) reverseLine(
	ctx context.Context,
	doc *domain.InventoryDocument,
	line *domain.DocumentLine,
) error {
	switch doc.DocumentType {
	case domain.DocTypeReceipt, domain.DocTypeAdjustmentIn, domain.DocTypeReturnIn, domain.DocTypeOpening:
		// سند ورودی → معکوس آن خروج است
		return uc.applyReverseOutbound(ctx, doc, line, *doc.DestinationWarehouseID)

	case domain.DocTypeIssue, domain.DocTypeAdjustmentOut, domain.DocTypeReturnOut:
		// سند خروجی → معکوس آن ورود است (با همان unit_cost که در confirm محاسبه شد)
		return uc.applyReverseInbound(ctx, doc, line, *doc.SourceWarehouseID)

	case domain.DocTypeTransfer:
		// transfer → دو معکوس
		if err := uc.applyReverseInbound(ctx, doc, line, *doc.SourceWarehouseID); err != nil {
			return err
		}
		return uc.applyReverseOutbound(ctx, doc, line, *doc.DestinationWarehouseID)
	}
	return nil
}

// applyReverseInbound — خروج معکوس از انبار (با قیمت ثابت از سند اصلی)
//
// این فقط stock_items را کاهش می‌دهد. avg_cost را حفظ می‌کند تا historical
// valuations دست‌نخورده بمانند.
func (uc *CRUDUseCase) applyReverseInbound(
	ctx context.Context,
	doc *domain.InventoryDocument,
	line *domain.DocumentLine,
	warehouseID uuid.UUID,
) error {
	current, err := uc.stock.GetItem(ctx, doc.TenantID, line.ProductID, warehouseID)
	if err != nil {
		return err
	}

	newQty := current.Quantity.Sub(line.Quantity)
	// avg_cost دست‌نخورده می‌ماند
	newAvg := current.AvgCost
	if newQty.IsZero() || newQty.IsNegative() {
		newAvg = decimal.Zero
		if newQty.IsNegative() {
			newQty = decimal.Zero
		}
	}

	if err := uc.stock.UpsertStock(ctx, doc.TenantID, line.ProductID, warehouseID, newQty, newAvg); err != nil {
		return err
	}

	// ساخت movement معکوس برای audit trail
	reverseMov := &domain.StockMovement{
		ID:                uuid.New(),
		TenantID:          doc.TenantID,
		DocumentID:        doc.ID,
		DocumentLineID:    &line.ID,
		MovementType:      domain.MoveOut, // معکوس ورود = خروج
		MovementDate:      doc.DocumentDate,
		ProductID:         line.ProductID,
		WarehouseID:       warehouseID,
		Quantity:          line.Quantity.Neg(),
		UnitCost:          line.UnitCost,
		TotalCost:         line.TotalCost,
		BalanceAfterQty:   newQty,
		BalanceAfterValue: newQty.Mul(newAvg),
		AvgCostAfter:      newAvg,
	}
	return uc.movements.Create(ctx, reverseMov)
}

// applyReverseOutbound — ورود معکوس به انبار (برای ابطال خروج)
func (uc *CRUDUseCase) applyReverseOutbound(
	ctx context.Context,
	doc *domain.InventoryDocument,
	line *domain.DocumentLine,
	warehouseID uuid.UUID,
) error {
	current, err := uc.stock.GetItem(ctx, doc.TenantID, line.ProductID, warehouseID)
	if err != nil {
		return err
	}

	// محاسبه avg جدید مثل ورود معمولی
	newQty := current.Quantity.Add(line.Quantity)
	var newAvg decimal.Decimal
	if current.Quantity.IsZero() {
		newAvg = line.UnitCost
	} else {
		oldValue := current.Quantity.Mul(current.AvgCost)
		newValue := line.Quantity.Mul(line.UnitCost)
		newAvg = oldValue.Add(newValue).Div(newQty).Round(4)
	}

	if err := uc.stock.UpsertStock(ctx, doc.TenantID, line.ProductID, warehouseID, newQty, newAvg); err != nil {
		return err
	}

	// ساخت movement معکوس
	reverseMov := &domain.StockMovement{
		ID:                uuid.New(),
		TenantID:          doc.TenantID,
		DocumentID:        doc.ID,
		DocumentLineID:    &line.ID,
		MovementType:      domain.MoveIn, // معکوس خروج = ورود
		MovementDate:      doc.DocumentDate,
		ProductID:         line.ProductID,
		WarehouseID:       warehouseID,
		Quantity:          line.Quantity,
		UnitCost:          line.UnitCost,
		TotalCost:         line.TotalCost,
		BalanceAfterQty:   newQty,
		BalanceAfterValue: newQty.Mul(newAvg),
		AvgCostAfter:      newAvg,
	}
	return uc.movements.Create(ctx, reverseMov)
}

// ── Inventory movement processing ────────────────────────────────

func (uc *CRUDUseCase) processLine(
	ctx context.Context,
	doc *domain.InventoryDocument,
	line *domain.DocumentLine,
) error {
	switch doc.DocumentType {
	case domain.DocTypeReceipt, domain.DocTypeAdjustmentIn, domain.DocTypeReturnIn, domain.DocTypeOpening:
		return uc.applyInbound(ctx, doc, line, *doc.DestinationWarehouseID, mapToMovType(doc.DocumentType))

	case domain.DocTypeIssue, domain.DocTypeAdjustmentOut, domain.DocTypeReturnOut:
		return uc.applyOutbound(ctx, doc, line, *doc.SourceWarehouseID, mapToMovType(doc.DocumentType))

	case domain.DocTypeTransfer:
		// خروج از source
		if err := uc.applyOutbound(ctx, doc, line, *doc.SourceWarehouseID, domain.MoveTransferOut); err != nil {
			return err
		}
		// ورود به destination با همان cost
		return uc.applyInbound(ctx, doc, line, *doc.DestinationWarehouseID, domain.MoveTransferIn)
	}
	return nil
}

func (uc *CRUDUseCase) applyInbound(
	ctx context.Context,
	doc *domain.InventoryDocument,
	line *domain.DocumentLine,
	warehouseID uuid.UUID,
	movType domain.StockMovementType,
) error {
	movement := &domain.StockMovement{
		ID:             uuid.New(),
		TenantID:       doc.TenantID,
		DocumentID:     doc.ID,
		DocumentLineID: &line.ID,
		MovementType:   movType,
		MovementDate:   doc.DocumentDate,
		ProductID:      line.ProductID,
		WarehouseID:    warehouseID,
		Quantity:       line.Quantity,
		UnitCost:       line.UnitCost,
		TotalCost:      line.TotalCost,
	}

	if err := uc.movements.Create(ctx, movement); err != nil {
		return err
	}

	result, err := uc.valuation.ApplyIncoming(ctx, doc.TenantID, line.ProductID, warehouseID,
		line.Quantity, line.UnitCost, movement.ID, doc.DocumentDate)
	if err != nil {
		return err
	}

	return uc.movements.UpdateBalance(ctx, movement.ID,
		result.NewQuantity, result.NewTotalValue, result.NewAvgCost)
}

func (uc *CRUDUseCase) applyOutbound(
	ctx context.Context,
	doc *domain.InventoryDocument,
	line *domain.DocumentLine,
	warehouseID uuid.UUID,
	movType domain.StockMovementType,
) error {
	// آیا اجازه‌ی منفی شدن موجودی فعال است؟
	allowNegative := false
	if uc.settings != nil {
		if s, sErr := uc.settings.Get(ctx, doc.TenantID); sErr == nil && s != nil {
			allowNegative = s.AllowNegativeStock
		}
	}

	stock, err := uc.stock.GetItem(ctx, doc.TenantID, line.ProductID, warehouseID)
	if err != nil {
		// موجودی صفر/ناموجود — اگر منفی مجاز نیست، خطا بده
		if !allowNegative {
			return apperror.New("INSUFFICIENT_STOCK",
				"موجودی این محصول در انبار صفر است", 400)
		}
	} else if stock.Quantity.LessThan(line.Quantity) && !allowNegative {
		return apperror.New("INSUFFICIENT_STOCK",
			"موجودی انبار کافی نیست", 400)
	}
	_ = stock

	// محاسبه قیمت تمام‌شده (و بروزرسانی valuation_layers)
	result, err := uc.valuation.CalculateOutgoingCost(ctx, doc.TenantID, line.ProductID, warehouseID, line.Quantity, allowNegative)
	if err != nil {
		return err
	}

	// به‌روزرسانی unit_cost و total_cost در line
	line.UnitCost = result.UnitCost
	line.TotalCost = result.UnitCost.Mul(line.Quantity)
	if err := uc.lines.UpdateCost(ctx, line.ID, line.UnitCost, line.TotalCost); err != nil {
		return err
	}

	// ساخت movement
	movement := &domain.StockMovement{
		ID:             uuid.New(),
		TenantID:       doc.TenantID,
		DocumentID:     doc.ID,
		DocumentLineID: &line.ID,
		MovementType:   movType,
		MovementDate:   doc.DocumentDate,
		ProductID:      line.ProductID,
		WarehouseID:    warehouseID,
		Quantity:       line.Quantity.Neg(),
		UnitCost:       line.UnitCost,
		TotalCost:      line.TotalCost,
	}
	if err := uc.movements.Create(ctx, movement); err != nil {
		return err
	}

	// به‌روزرسانی stock_items شده توسط CalculateOutgoingCost
	// ولی هنوز snapshot روی movement بروز نیست:
	return uc.movements.UpdateBalance(ctx, movement.ID,
		result.NewQuantity, result.NewQuantity.Mul(result.NewAvgCost), result.NewAvgCost)
}

// ── Helpers ──────────────────────────────────────────────────────

func isInbound(t domain.InvDocType) bool {
	switch t {
	case domain.DocTypeReceipt, domain.DocTypeAdjustmentIn, domain.DocTypeReturnIn, domain.DocTypeOpening:
		return true
	}
	return false
}

func mapToMovType(t domain.InvDocType) domain.StockMovementType {
	switch t {
	case domain.DocTypeReceipt, domain.DocTypeReturnIn:
		return domain.MoveIn
	case domain.DocTypeOpening:
		return domain.MoveOpening
	case domain.DocTypeAdjustmentIn:
		return domain.MoveAdjustmentIn
	case domain.DocTypeIssue, domain.DocTypeReturnOut:
		return domain.MoveOut
	case domain.DocTypeAdjustmentOut:
		return domain.MoveAdjustmentOut
	}
	return domain.MoveOut
}

// silence unused
var _ = time.Now
var _ = decimal.Zero

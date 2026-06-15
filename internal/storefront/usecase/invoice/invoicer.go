// Package invoice — تبدیل خودکار سفارش آنلاین به فاکتور فروش رسمی.
//
// منطق:
//
//   وقتی customer_orders به وضعیت paid/confirmed می‌رسد، باید یک فاکتور فروش
//   رسمی (sales_documents type='invoice') ساخته شود تا:
//     ۱. موجودی کم شود (stock_movements via inventory module)
//     ۲. سند حسابداری ثبت شود (journal_entries via posting engine)
//     ۳. قابل ردیابی در گزارش‌های فروش باشد
//
//   بدون این، سفارش‌های آنلاین فقط در customer_orders می‌مانند و در هیچ
//   گزارش حسابداری یا انباری دیده نمی‌شوند.
//
// Idempotency:
//   اگر customer_orders.sales_document_id قبلاً set شده باشد، EnsureInvoice
//   هیچ کاری انجام نمی‌دهد (skip می‌کند).
package invoice

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	sfdomain "github.com/saas-accounting/backend/internal/storefront/domain"
	checkoutuc "github.com/saas-accounting/backend/internal/storefront/usecase/checkout"
)

// Invoicer — service تبدیل online order به sales invoice
type Invoicer struct {
	orders    sfdomain.CustomerOrderRepository
	sales     checkoutuc.SalesIntegration
	customers checkoutuc.CustomerIntegration
	fiscal    checkoutuc.FiscalYearProvider
	warehouse WarehouseProvider
	owner     TenantOwnerProvider

	// اختیاری — تسویه‌ی پرداخت سفارش به خزانه (با setter تزریق می‌شود)
	settlement OrderSettlement
}

// OrderSettlement — واریز پرداخت سفارش آنلاین به خزانه و تسویه‌ی مطالبات.
// online_gateway → بانک، COD → صندوق (هنگام وصول). non-fatal است.
type OrderSettlement interface {
	SettleOrderPayment(ctx context.Context, in OrderSettlementInput) error
}

type OrderSettlementInput struct {
	TenantID        uuid.UUID
	FiscalYearID    uuid.UUID
	OrderID         uuid.UUID
	CustomerID      uuid.UUID
	PaymentMethod   string // "online_gateway" | "cod" | ...
	Amount          decimal.Decimal
	Reference       string
	CreatedBy       uuid.UUID
}

// SetSettlement — تزریق اختیاری تسویه‌ی خزانه
func (s *Invoicer) SetSettlement(set OrderSettlement) {
	s.settlement = set
}

// WarehouseProvider — تعیین انبار پیش‌فرض tenant (از sales_settings).
// فاکتور بدون انبار قابل confirm نیست (کاهش موجودی نیاز به انبار دارد).
type WarehouseProvider interface {
	GetDefaultWarehouseID(ctx context.Context, tenantID uuid.UUID) (*uuid.UUID, error)
}

// TenantOwnerProvider — مالک tenant را برمی‌گرداند.
// journal_entries.created_by FK به users دارد، پس created_by باید یک کاربر
// واقعی باشد. برای فاکتورهای اتومات (که user مشخصی trigger نمی‌کند)،
// مالک tenant به‌عنوان creator استفاده می‌شود.
type TenantOwnerProvider interface {
	GetOwnerID(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, error)
}

func NewInvoicer(
	orders sfdomain.CustomerOrderRepository,
	sales checkoutuc.SalesIntegration,
	customers checkoutuc.CustomerIntegration,
	fiscal checkoutuc.FiscalYearProvider,
	warehouse WarehouseProvider,
	owner TenantOwnerProvider,
) *Invoicer {
	return &Invoicer{
		orders:    orders,
		sales:     sales,
		customers: customers,
		fiscal:    fiscal,
		warehouse: warehouse,
		owner:     owner,
	}
}

// EnsureInvoice — فاکتور را برای سفارش آنلاین می‌سازد (در صورت لزوم).
//
// شرایط:
//   - اگر customer_orders.sales_document_id از قبل ست شده → skip (idempotent)
//   - اگر سفارش هنوز paid یا preparing/shipped/delivered نیست → error
//
// خروجی:
//   - documentID, documentNumber در صورت موفقیت
//   - اگر skip شد، documentID از قبل موجود برمی‌گردد
func (s *Invoicer) EnsureInvoice(
	ctx context.Context,
	tenantID, orderID uuid.UUID,
) (uuid.UUID, error) {
	// ─── ۱. سفارش را بخوان ─────────────────────────────────────────
	order, err := s.orders.GetByID(ctx, tenantID, orderID)
	if err != nil {
		return uuid.Nil, err
	}

	// ─── ۲. Idempotency: اگر sales_document از قبل موجود است، skip ──
	if order.SalesDocumentID != nil {
		return *order.SalesDocumentID, nil
	}

	// ─── ۳. status validation — فقط سفارش‌های پرداخت‌شده ────────────
	if !canCreateInvoice(order.Status) {
		return uuid.Nil, apperror.New("INVALID_ORDER_STATUS",
			fmt.Sprintf("فاکتور فقط برای سفارش‌های پرداخت‌شده/تأییدشده ایجاد می‌شود (وضعیت فعلی: %s)", order.Status),
			400)
	}

	if len(order.Lines) == 0 {
		return uuid.Nil, apperror.New("EMPTY_ORDER",
			"سفارش بدون ردیف قابل تبدیل به فاکتور نیست", 400)
	}

	// ─── ۴. مشتری ──────────────────────────────────────────────────
	// اگر order.CustomerID نیست، از "مشتری متفرقه" استفاده می‌کنیم
	// و در description شماره موبایل و نام مشتری guest را ثبت می‌کنیم.
	var customerID uuid.UUID
	if order.CustomerID != nil {
		if err := s.customers.EnsureExists(ctx, tenantID, *order.CustomerID); err != nil {
			return uuid.Nil, err
		}
		customerID = *order.CustomerID
	} else {
		customerID, err = s.customers.GetDefaultCustomerID(ctx, tenantID)
		if err != nil {
			return uuid.Nil, err
		}
	}

	// ─── ۵. سال مالی فعال ─────────────────────────────────────────
	now := time.Now()
	fyID, err := s.fiscal.GetActiveID(ctx, tenantID, now)
	if err != nil {
		return uuid.Nil, err
	}

	// ─── ۵.۱. انبار پیش‌فرض ───────────────────────────────────────
	// confirm فاکتور موجودی را کاهش می‌دهد، پس انبار الزامی است.
	whID, err := s.warehouse.GetDefaultWarehouseID(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	if whID == nil {
		return uuid.Nil, apperror.New("NO_DEFAULT_WAREHOUSE",
			"انبار پیش‌فرض تنظیم نشده است — در تنظیمات فروش، انبار پیش‌فرض را مشخص کنید", 400)
	}

	// ─── ۵.۲. مالک tenant به‌عنوان creator ─────────────────────────
	// journal_entries.created_by FK به users دارد و سفارش آنلاین user
	// مشخصی ندارد — مالک tenant استفاده می‌شود.
	ownerID, err := s.owner.GetOwnerID(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}

	// ─── ۶. ساخت description با اطلاعات سفارش آنلاین ──────────────
	description := fmt.Sprintf(
		"سفارش آنلاین %s — مشتری: %s (%s)",
		order.OrderNumber, order.CustomerName, order.CustomerPhone,
	)

	// ─── ۷. خطوط فاکتور از روی snapshot سفارش ─────────────────────
	lines := make([]checkoutuc.SaleLine, 0, len(order.Lines))
	for _, l := range order.Lines {
		lines = append(lines, checkoutuc.SaleLine{
			ProductID:   l.ProductID,
			Quantity:    l.Quantity,
			UnitPrice:   l.UnitPrice,
			DiscountAmt: l.DiscountAmount,
			TaxRate:     l.TaxRate,
			Description: l.ProductName,
		})
	}

	// ─── ۸. CreateAndConfirm (inventory + posting خودکار) ─────────
	out, err := s.sales.CreateAndConfirm(ctx, checkoutuc.CreateAndConfirmInput{
		TenantID:     tenantID,
		FiscalYearID: fyID,
		DocumentDate: now,
		CustomerID:   customerID,
		WarehouseID:  whID,
		Reference:    order.OrderNumber,
		Description:  description,
		// تخفیف کلی صفر — تخفیف per-line در lines است
		Lines: lines,
		// creator: مالک tenant (journal_entries.created_by FK به users دارد)
		CreatedBy: ownerID,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("create sales document failed: %w", err)
	}

	// ─── ۹. ذخیره‌ی لینک در customer_orders ───────────────────────
	if err := s.orders.SetSalesDocumentID(ctx, tenantID, orderID, out.DocumentID); err != nil {
		// فاکتور ساخته شد ولی لینک ذخیره نشد — هشدار و ادامه
		// (دفعه‌ی بعدی EnsureInvoice با همان order یک invoice تکراری می‌سازد)
		return out.DocumentID, fmt.Errorf("link sales_document to order failed: %w", err)
	}

	// ─── ۱۰. تسویه‌ی پرداخت به خزانه (اختیاری، non-fatal) ─────────
	// اگر سفارش پرداخت‌شده است (online یا COD وصول‌شده)، پول را به خزانه
	// واریز و مطالبات را تسویه می‌کنیم. شکست اینجا فاکتور را باطل نمی‌کند.
	if s.settlement != nil && isPaidOrder(order.Status) {
		method := ""
		if order.PaymentMethod != nil {
			method = string(*order.PaymentMethod)
		}
		setErr := s.settlement.SettleOrderPayment(ctx, OrderSettlementInput{
			TenantID:      tenantID,
			FiscalYearID:  fyID,
			OrderID:       orderID,
			CustomerID:    customerID,
			PaymentMethod: method,
			Amount:        order.TotalAmount,
			Reference:     order.OrderNumber,
			CreatedBy:     ownerID,
		})
		if setErr != nil {
			slog.Warn("online order treasury settlement failed",
				slog.String("order", order.OrderNumber), slog.Any("error", setErr))
		}
	}

	return out.DocumentID, nil
}

// isPaidOrder — آیا سفارش پرداخت‌شده تلقی می‌شود (برای تسویه‌ی خزانه)؟
func isPaidOrder(status sfdomain.OrderStatus) bool {
	switch status {
	case sfdomain.OrderPaid,
		sfdomain.OrderPreparing,
		sfdomain.OrderShipped,
		sfdomain.OrderDelivered:
		return true
	}
	return false
}

// canCreateInvoice — آیا وضعیت سفارش مجاز به ایجاد فاکتور هست؟
func canCreateInvoice(status sfdomain.OrderStatus) bool {
	switch status {
	case sfdomain.OrderPaid,
		sfdomain.OrderPreparing,
		sfdomain.OrderShipped,
		sfdomain.OrderDelivered:
		return true
	}
	return false
}

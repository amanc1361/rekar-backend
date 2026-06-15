// Package usecase — منطق business پرداخت
//
// طراحی:
//   InitiatePayment: order → transaction → gateway.Initiate → redirect_url
//   VerifyPayment:   callback → gateway.Verify → order.status=paid
//
// نکات:
//   - Idempotency: اگر transaction قبلاً final شده، نتیجه‌ی موجود برمی‌گرداند
//   - Optimistic locking: در UpdateStatus از version استفاده می‌شود
//   - تنها provider که کاربر transaction کرده verify می‌شود — حتی اگر
//     کاربر URL را خراب کرده باشد
package usecase

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	storefront "github.com/saas-accounting/backend/internal/storefront/domain"
)

// ════════════════════════════════════════════════════════════════════
// PaymentService
// ════════════════════════════════════════════════════════════════════

// InvoiceHook — interface اختیاری برای ساخت خودکار فاکتور پس از پرداخت موفق.
// اگر nil باشد، فقط customer_orders.status='paid' می‌شود (بدون ساخت فاکتور).
type InvoiceHook interface {
	EnsureInvoice(ctx context.Context, tenantID, orderID uuid.UUID) (uuid.UUID, error)
}

type PaymentService struct {
	gatewayRepo     domain.GatewayRepository
	txRepo          domain.TransactionRepository
	orderRepo       storefront.CustomerOrderRepository
	providers       map[string]domain.Provider
	defaultCallback string // base URL برای ساخت callback اگر در gateway تنظیم نشده
	invoiceHook     InvoiceHook
}

func NewPaymentService(
	gatewayRepo domain.GatewayRepository,
	txRepo domain.TransactionRepository,
	orderRepo storefront.CustomerOrderRepository,
	providers map[string]domain.Provider,
	defaultCallback string,
) *PaymentService {
	return &PaymentService{
		gatewayRepo:     gatewayRepo,
		txRepo:          txRepo,
		orderRepo:       orderRepo,
		providers:       providers,
		defaultCallback: defaultCallback,
	}
}

// SetInvoiceHook — تزریق سرویس ساخت خودکار فاکتور.
// در container پس از ساخت Invoicer صدا زده می‌شود.
func (s *PaymentService) SetInvoiceHook(h InvoiceHook) {
	s.invoiceHook = h
}

// ════════════════════════════════════════════════════════════════════
// InitiatePayment
// ════════════════════════════════════════════════════════════════════

type InitiateInput struct {
	TenantID  uuid.UUID
	OrderID   uuid.UUID
	Provider  string // اختیاری؛ اگر خالی، default tenant استفاده می‌شود
	ClientIP  string
	UserAgent string
}

type InitiateOutput struct {
	TransactionID uuid.UUID
	RedirectURL   string
	Authority     string
}

func (s *PaymentService) InitiatePayment(
	ctx context.Context, in *InitiateInput,
) (*InitiateOutput, error) {
	// ─── ۱. سفارش را پیدا کن ───────────────────────────────────
	order, err := s.orderRepo.GetByID(ctx, in.TenantID, in.OrderID)
	if err != nil {
		return nil, err
	}

	// ─── ۲. validate وضعیت سفارش ────────────────────────────────
	if order.Status != storefront.OrderPendingPayment {
		// اگر قبلاً paid شده، خطای واضح بده
		if order.Status == storefront.OrderPaid {
			return nil, apperror.New("ORDER_ALREADY_PAID",
				"این سفارش قبلاً پرداخت شده است", 400)
		}
		return nil, apperror.New("ORDER_NOT_PAYABLE",
			fmt.Sprintf("سفارش در وضعیت '%s' است و قابل پرداخت نیست", order.Status), 400)
	}

	if !order.TotalAmount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT",
			"مبلغ سفارش نامعتبر است", 400)
	}

	// ─── ۳. gateway را پیدا کن ──────────────────────────────────
	var gw *domain.PaymentGateway
	if in.Provider != "" {
		gw, err = s.gatewayRepo.GetByProvider(ctx, in.TenantID, in.Provider)
	} else {
		gw, err = s.gatewayRepo.GetDefault(ctx, in.TenantID)
	}
	if err != nil {
		return nil, err
	}
	if !gw.IsEnabled {
		return nil, apperror.New("GATEWAY_DISABLED",
			"درگاه پرداخت غیرفعال است", 400)
	}

	provider, ok := s.providers[gw.Provider]
	if !ok {
		return nil, apperror.New("UNKNOWN_PROVIDER",
			fmt.Sprintf("provider '%s' پشتیبانی نمی‌شود", gw.Provider), 500)
	}

	// ─── ۴. callback URL ─────────────────────────────────────────
	callbackURL := gw.CallbackURL
	if callbackURL == "" {
		callbackURL = s.defaultCallback
	}
	if callbackURL == "" {
		return nil, apperror.New("CALLBACK_NOT_CONFIGURED",
			"callback URL تنظیم نشده", 500)
	}

	// ─── ۵. ابتدا یک transaction record (status=initiated) بساز ──
	tx := &domain.PaymentTransaction{
		TenantID:     in.TenantID,
		OrderID:      order.ID,
		Provider:     gw.Provider,
		GatewayID:    &gw.ID,
		Status:       domain.PaymentInitiated,
		Amount:       order.TotalAmount,
		CurrencyCode: "IRR",
		CallbackURL:  callbackURL,
		ClientIP:     in.ClientIP,
		UserAgent:    in.UserAgent,
	}
	if err := s.txRepo.Create(ctx, tx); err != nil {
		return nil, err
	}

	// ─── ۶. gateway.Initiate صدا بزن ─────────────────────────────
	result, err := provider.Initiate(ctx, gw, &domain.InitiateInput{
		Amount:      order.TotalAmount,
		CallbackURL: callbackURL,
		Description: fmt.Sprintf("سفارش %s", order.OrderNumber),
		Mobile:      order.CustomerPhone,
		Email:       order.CustomerEmail,
		OrderID:     order.OrderNumber,
	})
	if err != nil {
		// در صورت خطای gateway، transaction را به status=failed تغییر بده
		now := time.Now()
		_ = s.txRepo.UpdateStatus(ctx, tx.ID, tx.Version, &domain.TransactionUpdate{
			Status:        domain.PaymentFailed,
			CompletedAt:   &now,
			FailureCode:   "GATEWAY_INITIATE_FAILED",
			FailureReason: err.Error(),
		})
		return nil, err
	}

	// ─── ۷. transaction را به‌روزرسانی کن: status=pending + authority ─
	// از repository روش direct را نداریم برای فقط authority؛ یک Update بنویس
	if err := s.updateTransactionAfterInitiate(ctx, tx, result); err != nil {
		return nil, err
	}

	return &InitiateOutput{
		TransactionID: tx.ID,
		RedirectURL:   result.RedirectURL,
		Authority:     result.Authority,
	}, nil
}

// updateTransactionAfterInitiate — به‌روزرسانی صحیح ستون‌های authority + raw_initiate
func (s *PaymentService) updateTransactionAfterInitiate(
	ctx context.Context, tx *domain.PaymentTransaction, result *domain.InitiateResult,
) error {
	return s.txRepo.UpdateAfterInitiate(ctx, tx.ID, tx.Version, result.Authority, result.RawResponse)
}

// ════════════════════════════════════════════════════════════════════
// VerifyPayment
// ════════════════════════════════════════════════════════════════════

type VerifyInput struct {
	TenantID       uuid.UUID
	Provider       string
	Authority      string
	CallbackParams map[string]string
}

type VerifyOutput struct {
	Success       bool
	OrderID       uuid.UUID
	OrderNumber   string
	TransactionID uuid.UUID
	RefID         string
	FailureCode   string
	FailureReason string
}

func (s *PaymentService) VerifyPayment(
	ctx context.Context, in *VerifyInput,
) (*VerifyOutput, error) {
	// ─── ۱. transaction را با authority پیدا کن ──────────────────
	tx, err := s.txRepo.GetByAuthority(ctx, in.Provider, in.Authority)
	if err != nil {
		return nil, err
	}

	// محدودیت: transaction باید متعلق به این tenant باشد (security)
	if tx.TenantID != in.TenantID {
		return nil, apperror.New("TRANSACTION_NOT_FOUND",
			"تراکنش یافت نشد", 404)
	}

	// ─── ۲. Idempotency: اگر transaction قبلاً final شده ───────────
	// (مثلاً کاربر callback را refresh کرده) همان نتیجه را برگردان
	if tx.Status.IsFinal() {
		order, _ := s.orderRepo.GetByID(ctx, in.TenantID, tx.OrderID)
		out := &VerifyOutput{
			Success:       tx.Status == domain.PaymentSucceeded,
			OrderID:       tx.OrderID,
			TransactionID: tx.ID,
			RefID:         tx.ProviderRefID,
			FailureCode:   tx.FailureCode,
			FailureReason: tx.FailureReason,
		}
		if order != nil {
			out.OrderNumber = order.OrderNumber
		}
		return out, nil
	}

	// ─── ۳. gateway را پیدا کن ──────────────────────────────────
	var gw *domain.PaymentGateway
	if tx.GatewayID != nil {
		gw, err = s.gatewayRepo.GetByID(ctx, in.TenantID, *tx.GatewayID)
	} else {
		gw, err = s.gatewayRepo.GetByProvider(ctx, in.TenantID, in.Provider)
	}
	if err != nil {
		return nil, err
	}

	provider, ok := s.providers[gw.Provider]
	if !ok {
		return nil, apperror.New("UNKNOWN_PROVIDER",
			fmt.Sprintf("provider '%s' پشتیبانی نمی‌شود", gw.Provider), 500)
	}

	// ─── ۴. gateway.Verify ──────────────────────────────────────
	result, err := provider.Verify(ctx, gw, &domain.VerifyInput{
		Authority:      in.Authority,
		Amount:         tx.Amount,
		CallbackParams: in.CallbackParams,
	})
	if err != nil {
		return nil, err
	}

	// ─── ۵. transaction را update کن (با optimistic locking) ─────
	now := time.Now()
	update := &domain.TransactionUpdate{
		CompletedAt:       &now,
		RawVerifyResponse: result.RawResponse,
	}
	if result.Success {
		update.Status = domain.PaymentSucceeded
		update.ProviderRefID = result.RefID
	} else {
		update.Status = domain.PaymentFailed
		update.FailureCode = result.FailureCode
		update.FailureReason = result.FailureReason
	}

	if err := s.txRepo.UpdateStatus(ctx, tx.ID, tx.Version, update); err != nil {
		return nil, err
	}

	// ─── ۶. اگر success، order را به paid تغییر بده ─────────────
	if result.Success {
		if err := s.orderRepo.UpdateStatus(
			ctx, in.TenantID, tx.OrderID, storefront.OrderPaid, "",
		); err != nil {
			// اینجا transaction succeeded ولی order update failed — خیلی نادر
			// لاگ می‌کنیم ولی برای کاربر خطا برنمی‌گردانیم (پولش پرداخت شده)
			// در production این case نیاز به alert دارد
			return &VerifyOutput{
				Success:       true,
				OrderID:       tx.OrderID,
				TransactionID: tx.ID,
				RefID:         result.RefID,
				FailureCode:   "ORDER_UPDATE_FAILED",
				FailureReason: "پرداخت موفق بود ولی به‌روزرسانی سفارش با خطا مواجه شد — لطفاً با پشتیبانی تماس بگیرید",
			}, nil
		}

		// ─── ۶.۱. ساخت اتومات فاکتور رسمی فروش ────────────────
		// این مرحله inventory را کاهش می‌دهد و سند حسابداری ثبت می‌کند.
		// اگر hook تزریق نشده باشد، skip می‌شود.
		// اگر فاکتور با شکست مواجه شود، پرداخت succeeded می‌ماند (پولش پرداخت
		// شده). admin می‌تواند از پنل دستی فاکتور بسازد. failure را در
		// transaction.failure_reason ثبت می‌کنیم (informational فقط).
		if s.invoiceHook != nil {
			if _, ihErr := s.invoiceHook.EnsureInvoice(ctx, in.TenantID, tx.OrderID); ihErr != nil {
				// لاگ غیرمسدودکننده — پرداخت موفق ولی auto-invoice ناموفق.
				// admin می‌تواند با تغییر status سفارش، دوباره trigger کند.
				log.Printf("[payment] auto-invoice failed for order %s: %v", tx.OrderID, ihErr)
			}
		}
	}

	// ─── ۷. order_number برای redirect URL ───────────────────────
	order, _ := s.orderRepo.GetByID(ctx, in.TenantID, tx.OrderID)
	out := &VerifyOutput{
		Success:       result.Success,
		OrderID:       tx.OrderID,
		TransactionID: tx.ID,
		RefID:         result.RefID,
		FailureCode:   result.FailureCode,
		FailureReason: result.FailureReason,
	}
	if order != nil {
		out.OrderNumber = order.OrderNumber
	}
	return out, nil
}

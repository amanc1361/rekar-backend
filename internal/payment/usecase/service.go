// Package usecase — منطق business پرداخت
//
// طراحی:
//
//	InitiatePayment: order → transaction → gateway.Initiate → redirect_url
//	VerifyPayment:   callback → gateway.Verify → order.status=paid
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
	"github.com/shopspring/decimal"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ════════════════════════════════════════════════════════════════════
// PaymentService
// ════════════════════════════════════════════════════════════════════

// PayableOrder — اطلاعات سفارش برای پرداخت (فروشگاه آنلاین)
type PayableOrder struct {
	ID      uuid.UUID
	Number  string
	Amount  decimal.Decimal
	Mobile  string
	Email   string
	Payable bool // در انتظار پرداخت و در مهلت
	Paid    bool // قبلاً پرداخت شده
	Status  string
}

// OrderSource — سفارش‌های فروشگاه آنلاین: اطلاعات پرداخت و ثبت پرداخت موفق (که فاکتور و قبض را هم می‌سازد)
type OrderSource interface {
	PayableOrder(ctx context.Context, tenantID, orderID uuid.UUID) (*PayableOrder, error)
	MarkPaid(ctx context.Context, tenantID, orderID uuid.UUID, reference string) error
}

type PaymentService struct {
	gatewayRepo     domain.GatewayRepository
	txRepo          domain.TransactionRepository
	orders          OrderSource
	providers       map[string]domain.Provider
	defaultCallback string // base URL برای ساخت callback اگر در gateway تنظیم نشده
}

func NewPaymentService(
	gatewayRepo domain.GatewayRepository,
	txRepo domain.TransactionRepository,
	orders OrderSource,
	providers map[string]domain.Provider,
	defaultCallback string,
) *PaymentService {
	return &PaymentService{
		gatewayRepo:     gatewayRepo,
		txRepo:          txRepo,
		orders:          orders,
		providers:       providers,
		defaultCallback: defaultCallback,
	}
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
	// CallbackURL overrides the tenant gateway callback only for a trusted
	// server-side integration such as the Storefront Connector.
	CallbackURL string
	// ReturnURL is persisted with the transaction and is never sent by the
	// browser during callback verification.
	ReturnURL      string
	CustomerMobile string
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
	order, err := s.orders.PayableOrder(ctx, in.TenantID, in.OrderID)
	if err != nil {
		return nil, err
	}

	// ─── ۲. validate وضعیت سفارش ────────────────────────────────
	if !order.Payable {
		if order.Paid {
			return nil, apperror.New("ORDER_ALREADY_PAID", "این سفارش قبلاً پرداخت شده است", 400)
		}
		return nil, apperror.New("ORDER_NOT_PAYABLE", "این سفارش قابل پرداخت نیست (لغو شده یا مهلت پرداخت آن گذشته است)", 400)
	}

	if !order.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT",
			"مبلغ سفارش نامعتبر است", 400)
	}
	if in.CustomerMobile != "" && paymentMobile(in.CustomerMobile) != paymentMobile(order.Mobile) {
		return nil, apperror.New("ORDER_NOT_FOUND", "سفارش یافت نشد", 404)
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
	if in.CallbackURL != "" {
		callbackURL = in.CallbackURL
	}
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
		Amount:       order.Amount,
		CurrencyCode: "IRR",
		CallbackURL:  callbackURL,
		ReturnURL:    in.ReturnURL,
		ClientIP:     in.ClientIP,
		UserAgent:    in.UserAgent,
	}
	if err := s.txRepo.Create(ctx, tx); err != nil {
		return nil, err
	}

	// ─── ۶. gateway.Initiate صدا بزن ─────────────────────────────
	result, err := provider.Initiate(ctx, gw, &domain.InitiateInput{
		Amount:      order.Amount,
		CallbackURL: callbackURL,
		Description: fmt.Sprintf("سفارش %s", order.Number),
		Mobile:      order.Mobile,
		Email:       order.Email,
		OrderID:     order.Number,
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

func paymentMobile(value string) string {
	value = strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(value), " ", ""), "-", "")
	if strings.HasPrefix(value, "+98") {
		value = "0" + strings.TrimPrefix(value, "+98")
	}
	if strings.HasPrefix(value, "0098") {
		value = "0" + strings.TrimPrefix(value, "0098")
	}
	return value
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
	ReturnURL     string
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
		order, _ := s.orders.PayableOrder(ctx, in.TenantID, tx.OrderID)
		out := &VerifyOutput{
			Success:       tx.Status == domain.PaymentSucceeded,
			OrderID:       tx.OrderID,
			TransactionID: tx.ID,
			RefID:         tx.ProviderRefID,
			FailureCode:   tx.FailureCode,
			FailureReason: tx.FailureReason,
			ReturnURL:     tx.ReturnURL,
		}
		if order != nil {
			out.OrderNumber = order.Number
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

	// Zibal echoes the public order number supplied at initiation, not the UUID.
	orderReference := ""
	if gw.Provider == "zibal" {
		order, err := s.orders.PayableOrder(ctx, in.TenantID, tx.OrderID)
		if err != nil {
			return nil, err
		}
		if order == nil || order.Number == "" {
			return nil, apperror.New("ORDER_NOT_FOUND", "سفارش پرداخت یافت نشد", 404)
		}
		orderReference = order.Number
	}
	// ─── ۴. gateway.Verify ──────────────────────────────────────
	result, err := provider.Verify(ctx, gw, &domain.VerifyInput{
		OrderID:        orderReference,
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
		// ثبت پرداخت سفارش (فاکتور فروش + قبض دریافت). شکست ساخت سند پرداخت را باطل نمی‌کند (پول گرفته شده):
		// سفارش «پرداخت‌شده» می‌ماند و از پنل با رفتن به مرحله‌ی بعد تکمیل می‌شود.
		if err := s.orders.MarkPaid(ctx, in.TenantID, tx.OrderID, result.RefID); err != nil {
			log.Printf("[payment] mark paid / invoice failed for order %s: %v", tx.OrderID, err)
		}
	}

	// ─── ۷. order_number برای redirect URL ───────────────────────
	order, _ := s.orders.PayableOrder(ctx, in.TenantID, tx.OrderID)
	out := &VerifyOutput{
		Success:       result.Success,
		OrderID:       tx.OrderID,
		TransactionID: tx.ID,
		RefID:         result.RefID,
		FailureCode:   result.FailureCode,
		FailureReason: result.FailureReason,
		ReturnURL:     tx.ReturnURL,
	}
	if order != nil {
		out.OrderNumber = order.Number
	}
	return out, nil
}

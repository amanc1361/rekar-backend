package container

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	pricingcoupon "github.com/saas-accounting/backend/internal/pricing/usecase/coupon"
	salesdomain "github.com/saas-accounting/backend/internal/sales/domain"
	salesdocs "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	sfdomain "github.com/saas-accounting/backend/internal/storefront/domain"
	checkoutuc "github.com/saas-accounting/backend/internal/storefront/usecase/checkout"
	invoiceuc "github.com/saas-accounting/backend/internal/storefront/usecase/invoice"
	sessionuc "github.com/saas-accounting/backend/internal/storefront/usecase/session"
	tenantdom "github.com/saas-accounting/backend/internal/tenant/domain"
	treasurydomain "github.com/saas-accounting/backend/internal/treasurylegacy/domain"
	treasuryuc "github.com/saas-accounting/backend/internal/treasurylegacy/usecase"
)

// ════════════════════════════════════════════════════════════════════
// SalesIntegration adapter (POS → sales module)
// ════════════════════════════════════════════════════════════════════

type storefrontSalesAdapter struct {
	crud *salesdocs.CRUDUseCase
}

var _ checkoutuc.SalesIntegration = (*storefrontSalesAdapter)(nil)

func (a *storefrontSalesAdapter) CreateAndConfirm(
	ctx context.Context, in checkoutuc.CreateAndConfirmInput,
) (checkoutuc.CreateAndConfirmOutput, error) {
	// تبدیل line ها به sales domain
	lines := make([]salesdomain.SalesLineInput, 0, len(in.Lines))
	for _, l := range in.Lines {
		lines = append(lines, salesdomain.SalesLineInput{
			ProductID:      l.ProductID,
			Quantity:       l.Quantity,
			UnitPrice:      l.UnitPrice,
			DiscountAmount: l.DiscountAmt,
			TaxRate:        l.TaxRate,
			Description:    l.Description,
		})
	}

	createIn := &salesdomain.CreateSalesDocInput{
		TenantID:        in.TenantID,
		FiscalYearID:    in.FiscalYearID,
		DocumentType:    salesdomain.SalesDocInvoice,
		DocumentDate:    in.DocumentDate,
		CustomerID:      in.CustomerID,
		WarehouseID:     in.WarehouseID,
		Reference:       in.Reference,
		Description:     in.Description,
		OverallDiscount: in.OverallDiscount,
		Lines:           lines,
		CreatedBy:       in.CreatedBy,
	}

	// مرحله ۱: ساخت draft
	doc, err := a.crud.Create(ctx, createIn)
	if err != nil {
		return checkoutuc.CreateAndConfirmOutput{}, err
	}

	// مرحله ۲: Confirm (inventory + journal posting)
	confirmed, err := a.crud.Confirm(ctx, in.TenantID, doc.ID, in.CreatedBy)
	if err != nil {
		return checkoutuc.CreateAndConfirmOutput{}, err
	}

	return checkoutuc.CreateAndConfirmOutput{
		DocumentID:     confirmed.ID,
		DocumentNumber: confirmed.DocumentNumber,
		JournalEntryID: confirmed.JournalEntryID,
		Subtotal:       confirmed.Subtotal,
		DiscountAmount: confirmed.DiscountAmount,
		TaxAmount:      confirmed.TaxAmount,
		TotalAmount:    confirmed.TotalAmount,
	}, nil
}

func (a *storefrontSalesAdapter) Void(
	ctx context.Context, tenantID, documentID, userID uuid.UUID, reason string,
) error {
	return a.crud.Void(ctx, tenantID, documentID, userID, reason)
}

// ════════════════════════════════════════════════════════════════════
// CustomerIntegration adapter
// ════════════════════════════════════════════════════════════════════

type storefrontCustomerAdapter struct {
	repo salesdomain.CustomerRepository
}

var _ checkoutuc.CustomerIntegration = (*storefrontCustomerAdapter)(nil)

func (a *storefrontCustomerAdapter) EnsureExists(
	ctx context.Context, tenantID, customerID uuid.UUID,
) error {
	c, err := a.repo.GetByID(ctx, tenantID, customerID)
	if err != nil {
		return err
	}
	if c == nil {
		return apperror.New("CUSTOMER_NOT_FOUND", "مشتری یافت نشد", 404)
	}
	return nil
}

// GetDefaultCustomerID — مشتری "متفرقه" را برمی‌گرداند.
// اگر چنین مشتری در tenant موجود نباشد، یکی می‌سازد.
func (a *storefrontCustomerAdapter) GetDefaultCustomerID(
	ctx context.Context, tenantID uuid.UUID,
) (uuid.UUID, error) {
	results, err := a.repo.Search(ctx, tenantID, "مشتری متفرقه", 5)
	if err == nil {
		for _, r := range results {
			if r != nil && strings.TrimSpace(r.Name) == "مشتری متفرقه" {
				return r.ID, nil
			}
		}
	}
	// اگر نبود، می‌سازیم
	newC, err := a.repo.Create(ctx, &salesdomain.CreateCustomerInput{
		TenantID:     tenantID,
		Code:         "POS-WALK-IN",
		Name:         "مشتری متفرقه",
		CustomerType: salesdomain.CustomerTypePerson,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return newC.ID, nil
}

// ════════════════════════════════════════════════════════════════════
// FiscalYearProvider adapter
// ════════════════════════════════════════════════════════════════════

type storefrontFiscalAdapter struct {
	repo tenantdom.FiscalYearRepository
}

var _ checkoutuc.FiscalYearProvider = (*storefrontFiscalAdapter)(nil)

func (a *storefrontFiscalAdapter) GetActiveID(
	ctx context.Context, tenantID uuid.UUID, _ time.Time,
) (uuid.UUID, error) {
	fy, err := a.repo.GetActive(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	if fy == nil {
		return uuid.Nil, apperror.New("NO_ACTIVE_FISCAL_YEAR",
			"سال مالی فعالی وجود ندارد — قبل از فروش یک سال مالی فعال کنید", 400)
	}
	return fy.ID, nil
}

// ════════════════════════════════════════════════════════════════════
// WarehouseProvider adapter (online invoicer → sales settings)
// ════════════════════════════════════════════════════════════════════

type storefrontWarehouseAdapter struct {
	settings salesdomain.SettingsRepository
}

var _ invoiceuc.WarehouseProvider = (*storefrontWarehouseAdapter)(nil)

func (a *storefrontWarehouseAdapter) GetDefaultWarehouseID(
	ctx context.Context, tenantID uuid.UUID,
) (*uuid.UUID, error) {
	s, err := a.settings.Get(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return nil, nil
	}
	return s.DefaultWarehouseID, nil
}

// ════════════════════════════════════════════════════════════════════
// TenantOwnerProvider adapter (online invoicer → tenant repo)
// ════════════════════════════════════════════════════════════════════

type storefrontOwnerAdapter struct {
	repo tenantdom.TenantRepository
}

var _ invoiceuc.TenantOwnerProvider = (*storefrontOwnerAdapter)(nil)

func (a *storefrontOwnerAdapter) GetOwnerID(
	ctx context.Context, tenantID uuid.UUID,
) (uuid.UUID, error) {
	t, err := a.repo.GetByID(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	if t == nil {
		return uuid.Nil, apperror.New("TENANT_NOT_FOUND", "tenant یافت نشد", 404)
	}
	return t.OwnerID, nil
}

// ════════════════════════════════════════════════════════════════════
// SalesTotalsProvider adapter (session usecase → sale repo)
// ════════════════════════════════════════════════════════════════════

type storefrontSalesTotalsAdapter struct {
	repo sfdomain.SaleRepository
}

var _ sessionuc.SalesTotalsProvider = (*storefrontSalesTotalsAdapter)(nil)

func (a *storefrontSalesTotalsAdapter) GetSessionTotals(
	ctx context.Context, sessionID uuid.UUID,
) (sfdomain.SessionTotals, error) {
	return a.repo.GetSessionTotals(ctx, sessionID)
}

// ════════════════════════════════════════════════════════════════════
// TreasuryIntegration adapter (POS → treasury module)
// ════════════════════════════════════════════════════════════════════
//
// هر پرداخت نقد/کارت/چک فروشگاه را به‌صورت یک دریافت خزانه ثبت می‌کند:
//   بدهکار: صندوق (نقد) یا حساب بانکی (کارت) — توسط treasury resolve می‌شود
//   بستانکار: حساب مطالبات فاکتور (تسویه‌ی بدهی مشتری)
// نتیجه‌ی خالص با سند فروش: Dr صندوق/بانک ، Cr درآمد+مالیات (بدون double-count).

type storefrontTreasuryAdapter struct {
	txUC *treasuryuc.TransactionUseCase
	db   *pgxpool.Pool
}

var _ checkoutuc.TreasuryIntegration = (*storefrontTreasuryAdapter)(nil)

func (a *storefrontTreasuryAdapter) RecordPOSReceipt(
	ctx context.Context, in checkoutuc.POSReceiptInput,
) (uuid.UUID, error) {
	input := &treasurydomain.CreateTreasuryTxInput{
		TenantID:              in.TenantID,
		FiscalYearID:          in.FiscalYearID,
		TransactionDate:       in.Date,
		Direction:             treasurydomain.TreasuryIn,
		Amount:                in.Amount,
		CurrencyCode:          "IRR",
		CounterpartyAccountID: &in.ReceivableAccID,
		Reference:             in.Reference,
		Description:           in.Description,
		CreatedBy:             in.CreatedBy,
	}

	// resolve تفصیلی مشتری روی حساب مطالبات (در صورت نیاز حساب به آن)
	if in.CustomerID != nil {
		dim, ok := a.resolveCustomerDimension(ctx, in.TenantID, *in.CustomerID)
		if ok {
			input.CounterpartyDimensions = []treasurydomain.LineDimensionRef{dim}
		}
	}

	switch in.Method {
	case "cash":
		input.AccountType = treasurydomain.AccountCashBox
		input.Method = treasurydomain.MethodCash
		input.CashBoxID = in.CashBoxID
	case "card":
		input.AccountType = treasurydomain.AccountBank
		input.Method = treasurydomain.MethodPOS
		input.BankAccountID = in.BankAccountID
		// تفصیلی بانک روی خط بانک (در صورت نیاز حساب بانک)
		if in.BankAccountID != nil {
			if dim, ok := a.resolveBankDimension(ctx, in.TenantID, *in.BankAccountID); ok {
				input.TreasuryLineDimensions = []treasurydomain.LineDimensionRef{dim}
			}
		}
	case "cheque":
		// چک دریافتی فعلاً به صندوق ثبت می‌شود (در آینده: ماژول چک)
		input.AccountType = treasurydomain.AccountCashBox
		input.Method = treasurydomain.MethodCheque
		input.CashBoxID = in.CashBoxID
	default:
		return uuid.Nil, apperror.New("UNSUPPORTED_METHOD",
			"روش پرداخت برای واریز خزانه پشتیبانی نمی‌شود: "+in.Method, 400)
	}

	tx, err := a.txUC.Create(ctx, input)
	if err != nil {
		return uuid.Nil, err
	}
	return tx.ID, nil
}

// resolveCustomerDimension — نوع تفصیلی 'customer' و floating_sub مشتری را برمی‌گرداند.
// اگر تعریف نشده باشد، (zero,false) برمی‌گرداند تا بدون dimension ادامه دهیم.
func (a *storefrontTreasuryAdapter) resolveCustomerDimension(
	ctx context.Context, tenantID, customerID uuid.UUID,
) (treasurydomain.LineDimensionRef, bool) {
	var dimTypeID, floatingSubID *uuid.UUID
	_ = a.db.QueryRow(ctx,
		`SELECT id FROM dimension_types WHERE tenant_id=$1 AND code='customer'`,
		tenantID,
	).Scan(&dimTypeID)
	if dimTypeID == nil {
		return treasurydomain.LineDimensionRef{}, false
	}
	_ = a.db.QueryRow(ctx,
		`SELECT floating_sub_id FROM customers WHERE id=$1 AND tenant_id=$2`,
		customerID, tenantID,
	).Scan(&floatingSubID)
	if floatingSubID == nil {
		return treasurydomain.LineDimensionRef{}, false
	}
	return treasurydomain.LineDimensionRef{
		DimensionTypeID: *dimTypeID,
		FloatingSubID:   *floatingSubID,
	}, true
}

// resolveBankDimension — تفصیلی 'bank_account' برای یک حساب بانکی را برمی‌گرداند.
// اگر floating_sub برای این بانک وجود نداشته باشد، یکی می‌سازد (resolve-or-create)
// و با metadata.bank_account_id کلیدش می‌زند. اگر نوع تفصیلی تعریف نشده باشد،
// (zero,false) برمی‌گرداند تا بدون dimension ادامه دهیم.
func (a *storefrontTreasuryAdapter) resolveBankDimension(
	ctx context.Context, tenantID, bankAccountID uuid.UUID,
) (treasurydomain.LineDimensionRef, bool) {
	var dimTypeID *uuid.UUID
	_ = a.db.QueryRow(ctx,
		`SELECT id FROM dimension_types WHERE tenant_id=$1 AND code='bank_account'`,
		tenantID,
	).Scan(&dimTypeID)
	if dimTypeID == nil {
		return treasurydomain.LineDimensionRef{}, false
	}

	// آیا قبلاً floating_sub برای این بانک ساخته شده؟
	var subID *uuid.UUID
	_ = a.db.QueryRow(ctx, `
		SELECT id FROM floating_subs
		WHERE tenant_id=$1 AND dimension_type_id=$2
		  AND metadata->>'bank_account_id' = $3
		LIMIT 1`,
		tenantID, *dimTypeID, bankAccountID.String(),
	).Scan(&subID)

	if subID == nil {
		// ساخت floating_sub جدید برای این بانک
		var bankName, bankCode string
		_ = a.db.QueryRow(ctx,
			`SELECT name, code FROM bank_accounts WHERE id=$1 AND tenant_id=$2`,
			bankAccountID, tenantID,
		).Scan(&bankName, &bankCode)
		if bankName == "" {
			bankName = "حساب بانکی"
		}

		// کد یکتا برای floating_sub (بیشینه + 1)
		var nextSeq int
		_ = a.db.QueryRow(ctx, `
			SELECT COALESCE(MAX(CAST(NULLIF(regexp_replace(code, '\D', '', 'g'), '') AS INT)), 0) + 1
			FROM floating_subs WHERE tenant_id=$1 AND dimension_type_id=$2`,
			tenantID, *dimTypeID,
		).Scan(&nextSeq)
		newCode := fmt.Sprintf("%04d", nextSeq)

		newID := uuid.New()
		_, err := a.db.Exec(ctx, `
			INSERT INTO floating_subs
			  (id, tenant_id, dimension_type_id, code, name, description, is_active, metadata, created_at, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,true,$7,now(),now())`,
			newID, tenantID, *dimTypeID, newCode, bankName,
			"تفصیلی خودکار بانک "+bankCode,
			fmt.Sprintf(`{"bank_account_id":"%s"}`, bankAccountID.String()),
		)
		if err != nil {
			return treasurydomain.LineDimensionRef{}, false
		}
		subID = &newID
	}

	return treasurydomain.LineDimensionRef{
		DimensionTypeID: *dimTypeID,
		FloatingSubID:   *subID,
	}, true
}

type storefrontRegisterTreasuryAdapter struct {
	db *pgxpool.Pool
}

var _ checkoutuc.RegisterProvider = (*storefrontRegisterTreasuryAdapter)(nil)

func (a *storefrontRegisterTreasuryAdapter) GetTreasuryLinks(
	ctx context.Context, tenantID, registerID uuid.UUID,
) (cashBoxID, bankAccountID *uuid.UUID, err error) {
	err = a.db.QueryRow(ctx, `
		SELECT cash_box_id, bank_account_id
		FROM pos_registers WHERE id=$1 AND tenant_id=$2`,
		registerID, tenantID,
	).Scan(&cashBoxID, &bankAccountID)
	if err != nil {
		return nil, nil, err
	}
	return cashBoxID, bankAccountID, nil
}

// ════════════════════════════════════════════════════════════════════
// ReceivableProvider adapter — حساب مطالبات پیش‌فرض (طرف مقابل دریافت)
// ════════════════════════════════════════════════════════════════════

type storefrontReceivableAdapter struct {
	settings salesdomain.SettingsRepository
	db       *pgxpool.Pool
}

var _ checkoutuc.ReceivableProvider = (*storefrontReceivableAdapter)(nil)

func (a *storefrontReceivableAdapter) GetReceivableAccountID(
	ctx context.Context, tenantID uuid.UUID, customerID *uuid.UUID,
) (uuid.UUID, error) {
	// ابتدا override مشتری (در صورت وجود)
	if customerID != nil {
		var accID *uuid.UUID
		err := a.db.QueryRow(ctx,
			`SELECT receivable_account_id FROM customers WHERE id=$1 AND tenant_id=$2`,
			*customerID, tenantID,
		).Scan(&accID)
		if err == nil && accID != nil {
			return *accID, nil
		}
	}
	// در غیر این صورت، حساب مطالبات پیش‌فرض از تنظیمات فروش
	s, err := a.settings.Get(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	if s == nil || s.DefaultReceivableAccountID == nil {
		return uuid.Nil, apperror.New("NO_RECEIVABLE_ACCOUNT",
			"حساب مطالبات پیش‌فرض تنظیم نشده است", 400)
	}
	return *s.DefaultReceivableAccountID, nil
}

// ════════════════════════════════════════════════════════════════════
// UserResolver adapter — یافتن user_id معتبر برای created_by اسناد POS
// ════════════════════════════════════════════════════════════════════
//
// ترتیب: ۱) user_id لینک‌شده‌ی صندوقدار، ۲) مالک tenant، ۳) هر عضو فعال.
// لازم است چون journal_entries.created_by به users ارجاع FK دارد و
// cashier_id یک کاربر معتبر نیست.

type storefrontUserResolverAdapter struct {
	db *pgxpool.Pool
}

var _ checkoutuc.UserResolver = (*storefrontUserResolverAdapter)(nil)

func (a *storefrontUserResolverAdapter) ResolveCashierUser(
	ctx context.Context, tenantID, cashierID uuid.UUID,
) (uuid.UUID, error) {
	// ۱) user_id لینک‌شده‌ی صندوقدار
	var linked *uuid.UUID
	_ = a.db.QueryRow(ctx,
		`SELECT user_id FROM pos_cashiers WHERE id=$1 AND tenant_id=$2`,
		cashierID, tenantID,
	).Scan(&linked)
	if linked != nil {
		return *linked, nil
	}

	// ۲) مالک tenant، یا ۳) هر عضو فعال (اولویت با owner)
	var userID uuid.UUID
	err := a.db.QueryRow(ctx, `
		SELECT user_id FROM tenant_users
		WHERE tenant_id=$1 AND is_active=true
		ORDER BY is_owner DESC, joined_at ASC
		LIMIT 1`, tenantID,
	).Scan(&userID)
	if err != nil {
		return uuid.Nil, apperror.New("NO_USER",
			"کاربر معتبری برای ثبت سند یافت نشد", 400)
	}
	return userID, nil
}

// ════════════════════════════════════════════════════════════════════
// OrderSettlement adapter — تسویه‌ی پرداخت سفارش آنلاین به خزانه
// ════════════════════════════════════════════════════════════════════
//
// online_gateway/card_to_card → بانک پیش‌فرض ، cod → صندوق پیش‌فرض.
// مطالبات فاکتور را تسویه می‌کند (Cr مطالبات / Dr بانک یا صندوق).
// از همان منطق تفصیلی مشتری/بانک treasury adapter استفاده می‌کند.

type storefrontOrderSettlementAdapter struct {
	treasury *storefrontTreasuryAdapter
	settings salesdomain.SettingsRepository
	db       *pgxpool.Pool
}

var _ invoiceuc.OrderSettlement = (*storefrontOrderSettlementAdapter)(nil)

func (a *storefrontOrderSettlementAdapter) SettleOrderPayment(
	ctx context.Context, in invoiceuc.OrderSettlementInput,
) error {
	// حساب مطالبات (طرف مقابل)
	receivableAcc, err := a.resolveReceivable(ctx, in.TenantID, in.CustomerID)
	if err != nil {
		return err
	}

	// روش پرداخت → نوع حساب خزانه
	var method string
	var cashBoxID, bankAccountID *uuid.UUID
	switch in.PaymentMethod {
	case "cod":
		method = "cash"
		cashBoxID = a.defaultCashBox(ctx, in.TenantID)
		if cashBoxID == nil {
			return apperror.New("NO_CASH_BOX", "صندوق پیش‌فرض برای تسویه‌ی COD یافت نشد", 400)
		}
	case "online_gateway", "card_to_card", "manual":
		method = "card"
		bankAccountID = a.defaultBank(ctx, in.TenantID)
		if bankAccountID == nil {
			return apperror.New("NO_BANK_ACCOUNT", "حساب بانکی پیش‌فرض برای تسویه‌ی آنلاین یافت نشد", 400)
		}
	default:
		// روش نامشخص → تسویه نمی‌کنیم (non-fatal در فراخواننده)
		return apperror.New("UNSUPPORTED_PAYMENT", "روش پرداخت سفارش برای تسویه پشتیبانی نمی‌شود: "+in.PaymentMethod, 400)
	}

	custID := in.CustomerID
	_, err = a.treasury.RecordPOSReceipt(ctx, checkoutuc.POSReceiptInput{
		TenantID:        in.TenantID,
		FiscalYearID:    in.FiscalYearID,
		Date:            time.Now(),
		Method:          method,
		Amount:          in.Amount,
		CashBoxID:       cashBoxID,
		BankAccountID:   bankAccountID,
		ReceivableAccID: receivableAcc,
		CustomerID:      &custID,
		Reference:       in.Reference,
		Description:     "دریافت سفارش آنلاین " + in.Reference,
		CreatedBy:       in.CreatedBy,
	})
	return err
}

func (a *storefrontOrderSettlementAdapter) resolveReceivable(
	ctx context.Context, tenantID, customerID uuid.UUID,
) (uuid.UUID, error) {
	// override مشتری
	var accID *uuid.UUID
	_ = a.db.QueryRow(ctx,
		`SELECT receivable_account_id FROM customers WHERE id=$1 AND tenant_id=$2`,
		customerID, tenantID,
	).Scan(&accID)
	if accID != nil {
		return *accID, nil
	}
	s, err := a.settings.Get(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	if s == nil || s.DefaultReceivableAccountID == nil {
		return uuid.Nil, apperror.New("NO_RECEIVABLE_ACCOUNT", "حساب مطالبات پیش‌فرض تنظیم نشده است", 400)
	}
	return *s.DefaultReceivableAccountID, nil
}

func (a *storefrontOrderSettlementAdapter) defaultCashBox(ctx context.Context, tenantID uuid.UUID) *uuid.UUID {
	var id *uuid.UUID
	_ = a.db.QueryRow(ctx, `
		SELECT id FROM cash_boxes WHERE tenant_id=$1 AND is_active=true
		ORDER BY is_default DESC, created_at ASC LIMIT 1`, tenantID,
	).Scan(&id)
	return id
}

func (a *storefrontOrderSettlementAdapter) defaultBank(ctx context.Context, tenantID uuid.UUID) *uuid.UUID {
	var id *uuid.UUID
	_ = a.db.QueryRow(ctx, `
		SELECT id FROM bank_accounts WHERE tenant_id=$1 AND is_active=true
		ORDER BY is_default DESC, created_at ASC LIMIT 1`, tenantID,
	).Scan(&id)
	return id
}

// ════════════════════════════════════════════════════════════════════
// OrderNotifier adapter — اطلاع‌رسانی به مشتری هنگام تغییر وضعیت سفارش
// ════════════════════════════════════════════════════════════════════
//
// طراحی: پیام وضعیت را می‌سازد و لاگ می‌کند. برای production می‌توان یک
// template اختصاصی در SMS.ir تعریف کرد و این adapter را به آن وصل کرد.
// (sms.Sender فعلی فقط SendOTP دارد که برای کد تأیید است.)

type storefrontOrderNotifier struct{}

func newStorefrontOrderNotifier() *storefrontOrderNotifier {
	return &storefrontOrderNotifier{}
}

func (n *storefrontOrderNotifier) NotifyOrderStatus(
	ctx context.Context, phone, orderNumber, status, trackingCode string,
) {
	msg := orderStatusMessage(orderNumber, status, trackingCode)
	// در این نسخه پیام لاگ می‌شود؛ آماده برای اتصال به درگاه پیامک با template اختصاصی.
	slog.Info("storefront order notification",
		slog.String("phone", phone),
		slog.String("order", orderNumber),
		slog.String("status", status),
		slog.String("message", msg))
}

// orderStatusMessage — متن فارسی پیام بر اساس وضعیت
func orderStatusMessage(orderNumber, status, trackingCode string) string {
	switch status {
	case "preparing":
		return fmt.Sprintf("سفارش %s شما تأیید شد و در حال آماده‌سازی است.", orderNumber)
	case "shipped":
		if trackingCode != "" {
			return fmt.Sprintf("سفارش %s ارسال شد. کد رهگیری: %s", orderNumber, trackingCode)
		}
		return fmt.Sprintf("سفارش %s شما ارسال شد.", orderNumber)
	case "delivered":
		return fmt.Sprintf("سفارش %s با موفقیت تحویل داده شد. از خرید شما سپاسگزاریم.", orderNumber)
	case "cancelled":
		return fmt.Sprintf("سفارش %s لغو شد.", orderNumber)
	default:
		return fmt.Sprintf("وضعیت سفارش %s به‌روزرسانی شد.", orderNumber)
	}
}

// ════════════════════════════════════════════════════════════════════
// CouponValidator adapter — اتصال سبد آنلاین به ماژول pricing/coupon
// ════════════════════════════════════════════════════════════════════

type storefrontCouponAdapter struct {
	couponUC *pricingcoupon.UseCase
}

func newStorefrontCouponAdapter(uc *pricingcoupon.UseCase) *storefrontCouponAdapter {
	return &storefrontCouponAdapter{couponUC: uc}
}

func (a *storefrontCouponAdapter) ValidateCoupon(
	ctx context.Context, tenantID uuid.UUID, code string, customerID *uuid.UUID, cartAmount decimal.Decimal,
) (bool, decimal.Decimal, string) {
	cid := uuid.Nil
	if customerID != nil {
		cid = *customerID
	}
	res, err := a.couponUC.Validate(ctx, tenantID, code, cid, cartAmount)
	if err != nil {
		return false, decimal.Zero, "خطا در بررسی کد تخفیف"
	}
	if !res.Valid {
		return false, decimal.Zero, res.ErrorMessage
	}
	return true, res.CalculatedDiscount, ""
}

// shopNameResolver — نام نمایشی فروشگاه برای قالب پیامک مراحل
type shopNameResolver struct {
	settings sfdomain.StorefrontSettingsRepository
}

func (s *shopNameResolver) ShopName(ctx context.Context, tenantID uuid.UUID) string {
	st, err := s.settings.GetByTenant(ctx, tenantID)
	if err != nil || st == nil {
		return ""
	}
	return st.DisplayName
}

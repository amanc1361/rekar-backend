package checkout

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/storefront/domain"
	"github.com/shopspring/decimal"
)

// UseCase — منطق اصلی checkout POS
type UseCase struct {
	db         *pgxpool.Pool
	sales      SalesIntegration
	customers  CustomerIntegration
	fiscal     FiscalYearProvider
	saleRepo   domain.SaleRepository
	creditRepo domain.StoreCreditRepository
	sessions   domain.SessionRepository

	// اختیاری — اتصال به خزانه (با setter تزریق می‌شود)
	treasury    TreasuryIntegration
	registers   RegisterProvider
	receivables ReceivableProvider
	users       UserResolver
}

// RegisterProvider — برای یافتن صندوق/بانک خزانه‌ی مرتبط با یک register
type RegisterProvider interface {
	GetTreasuryLinks(ctx context.Context, tenantID, registerID uuid.UUID) (cashBoxID, bankAccountID *uuid.UUID, err error)
}

// ReceivableProvider — حساب مطالبات پیش‌فرض (طرف مقابل دریافت)
type ReceivableProvider interface {
	GetReceivableAccountID(ctx context.Context, tenantID uuid.UUID, customerID *uuid.UUID) (uuid.UUID, error)
}

// SetTreasuryIntegration — تزریق اختیاری اتصال خزانه
func (uc *UseCase) SetTreasuryIntegration(t TreasuryIntegration, r RegisterProvider, rec ReceivableProvider) {
	uc.treasury = t
	uc.registers = r
	uc.receivables = rec
}

// SetUserResolver — تزریق اختیاری resolver برای created_by معتبر
func (uc *UseCase) SetUserResolver(u UserResolver) {
	uc.users = u
}

// New سازنده
func New(
	db *pgxpool.Pool,
	sales SalesIntegration,
	customers CustomerIntegration,
	fiscal FiscalYearProvider,
	saleRepo domain.SaleRepository,
	creditRepo domain.StoreCreditRepository,
	sessions domain.SessionRepository,
) *UseCase {
	return &UseCase{
		db: db, sales: sales, customers: customers, fiscal: fiscal,
		saleRepo: saleRepo, creditRepo: creditRepo, sessions: sessions,
	}
}

// ════════════════════════════════════════════════════════════════════
// Execute — اجرای کامل checkout
// ════════════════════════════════════════════════════════════════════
//
// مراحل:
//   ۱. Validation ورودی
//   ۲. اطمینان از باز بودن شیفت
//   ۳. Resolve مشتری (متفرقه اگر nil)
//   ۴. Resolve سال مالی
//   ۵. ساخت فاکتور فروش (sales module — atomic با inventory + journal)
//   ۶. ساخت pos_sale + pos_payments + debit store credit
//      (در یک tx کوتاه دوم)
//
// در صورت خطا در مرحله ۶، فاکتور فروش معتبر باقی می‌ماند ولی pos_sale نه.
// این "مغایرت" ضعیف است ولی به‌سختی رخ می‌دهد و در سیستم‌های POS واقعی استاندارد است.
//
func (uc *UseCase) Execute(ctx context.Context, in *domain.CheckoutInput) (*domain.CheckoutResult, error) {
	// ──── ۱. Validation ─────────────────────────────────────────────
	if err := validateInput(in); err != nil {
		return nil, err
	}

	// ──── ۱.۵ Idempotency فروش آفلاین ──────────────────────────────
	// صندوق آفلاین فاکتور را با شناسه‌ی یکتای خودش در صف نگه می‌دارد.
	// اگر پاسخ سرور وسط ارسال گم شود، کلاینت دوباره می‌فرستد؛ اینجا
	// به‌جای ثبت تکراری، همان فروش قبلی برگردانده می‌شود.
	if in.ClientUUID != nil && *in.ClientUUID != uuid.Nil {
		if prev, err := uc.saleRepo.FindByClientUUID(ctx, in.TenantID, *in.ClientUUID); err == nil && prev != nil {
			return &domain.CheckoutResult{
				Sale:            prev,
				SaleNumber:      prev.SaleNumber,
				SalesDocumentID: prev.SalesDocumentID,
				ChangeAmount:    prev.ChangeAmount,
				Duplicate:       true,
			}, nil
		}
	}

	// ──── ۲. اطمینان از باز بودن شیفت ───────────────────────────────
	session, err := uc.sessions.GetByID(ctx, in.SessionID, in.TenantID)
	if err != nil {
		return nil, err
	}
	if !session.IsOpen {
		return nil, apperror.New("SESSION_CLOSED",
			"شیفت باز نیست — قبل از فروش شیفت را باز کنید", 400)
	}
	if session.CashierID != in.CashierID {
		return nil, apperror.New("NOT_OWNER",
			"این شیفت متعلق به صندوقدار دیگری است", 403)
	}

	// ──── ۳. Resolve مشتری ──────────────────────────────────────────
	customerID, customerName, err := uc.resolveCustomer(ctx, in)
	if err != nil {
		return nil, err
	}

	// ──── ۴. سال مالی ──────────────────────────────────────────────
	fiscalYearID := in.FiscalYearID
	if fiscalYearID == uuid.Nil {
		fiscalYearID, err = uc.fiscal.GetActiveID(ctx, in.TenantID, time.Now())
		if err != nil {
			return nil, err
		}
	}

	// ──── ۴.۵ تعیین کاربر معتبر برای created_by ─────────────────────
	// journal_entries.created_by به users ارجاع FK دارد؛ cashier_id معتبر نیست.
	createdByUser := in.CashierID
	if uc.users != nil {
		if uid, uerr := uc.users.ResolveCashierUser(ctx, in.TenantID, in.CashierID); uerr == nil && uid != uuid.Nil {
			createdByUser = uid
		} else if uerr != nil {
			slog.Warn("POS: cashier user resolve failed", slog.Any("error", uerr))
		}
	}

	// ──── ۵. ساخت فاکتور فروش (با inventory + journal) ──────────────
	salesOut, err := uc.createSalesDocument(ctx, in, fiscalYearID, customerID, createdByUser)
	if err != nil {
		return nil, err
	}

	// ──── ۶. ساخت pos_sale + pos_payments (در tx جداگانه کوتاه) ─────
	saleNumber, change, err := uc.persistPOSSale(ctx, in, salesOut, customerID, customerName)
	if err != nil {
		// در صورت خطا، فاکتور را void می‌کنیم تا inconsistency نباشد
		_ = uc.sales.Void(ctx, in.TenantID, salesOut.DocumentID, in.CashierID,
			"خطا در ثبت pos_sale — rollback خودکار")
		return nil, err
	}

	// ──── ۷. واریز پرداخت‌ها به خزانه (صندوق/بانک) — اختیاری ─────────
	// هر پرداخت نقد/کارت/چک را به‌صورت دریافت خزانه ثبت می‌کند و مطالبات
	// فاکتور را تسویه می‌کند. اگر اتصال خزانه تنظیم نشده باشد، رد می‌شود.
	uc.postPaymentsToTreasury(ctx, in, salesOut, customerID, saleNumber, fiscalYearID, createdByUser)

	// ──── ۸. خواندن sale ساخته‌شده برای خروجی ───────────────────────
	sale, err := uc.saleRepo.GetByDocumentID(ctx, salesOut.DocumentID, in.TenantID)
	if err != nil {
		// pos_sale ساخته شده — این خطا فقط در خواندن است
		return nil, err
	}

	result := &domain.CheckoutResult{
		Sale:            sale,
		SaleNumber:      saleNumber,
		SalesDocumentID: salesOut.DocumentID,
		ChangeAmount:    change,
	}
	if salesOut.JournalEntryID != nil {
		result.JournalEntryID = *salesOut.JournalEntryID
	}
	return result, nil
}

// ════════════════════════════════════════════════════════════════════
// مرحله ۳ — resolve مشتری
// ════════════════════════════════════════════════════════════════════

func (uc *UseCase) resolveCustomer(ctx context.Context, in *domain.CheckoutInput) (uuid.UUID, string, error) {
	if in.CustomerID != nil {
		if err := uc.customers.EnsureExists(ctx, in.TenantID, *in.CustomerID); err != nil {
			return uuid.Nil, "", err
		}
		return *in.CustomerID, strings.TrimSpace(in.CustomerName), nil
	}

	// مشتری متفرقه
	defaultID, err := uc.customers.GetDefaultCustomerID(ctx, in.TenantID)
	if err != nil {
		return uuid.Nil, "", err
	}
	name := strings.TrimSpace(in.CustomerName)
	if name == "" {
		name = "مشتری متفرقه"
	}
	return defaultID, name, nil
}

// ════════════════════════════════════════════════════════════════════
// مرحله ۵ — ساخت فاکتور با sales integration
// ════════════════════════════════════════════════════════════════════

func (uc *UseCase) createSalesDocument(
	ctx context.Context,
	in *domain.CheckoutInput,
	fiscalYearID, customerID, createdByUser uuid.UUID,
) (CreateAndConfirmOutput, error) {
	salesInput := CreateAndConfirmInput{
		TenantID:        in.TenantID,
		FiscalYearID:    fiscalYearID,
		DocumentDate:    time.Now(),
		CustomerID:      customerID,
		WarehouseID:     nil, // sales module از انبار پیش‌فرض tenant استفاده می‌کند
		Reference:       "POS",
		OverallDiscount: in.GlobalDiscount,
		Lines:           make([]SaleLine, 0, len(in.Items)),
		CreatedBy:       createdByUser,
	}

	// اگر همه‌ی items همان warehouse داشتند، آن را به document بدهیم
	if len(in.Items) > 0 && in.Items[0].WarehouseID != nil {
		uniformWH := *in.Items[0].WarehouseID
		uniform := true
		for _, it := range in.Items {
			if it.WarehouseID == nil || *it.WarehouseID != uniformWH {
				uniform = false
				break
			}
		}
		if uniform {
			salesInput.WarehouseID = &uniformWH
		}
	}

	for _, it := range in.Items {
		salesInput.Lines = append(salesInput.Lines, SaleLine{
			ProductID:   it.ProductID,
			Quantity:    it.Quantity,
			UnitPrice:   it.UnitPrice,
			DiscountAmt: it.DiscountAmt,
			TaxRate:     it.TaxRate,
			Description: it.Description,
		})
	}

	out, err := uc.sales.CreateAndConfirm(ctx, salesInput)
	if err != nil {
		return out, err
	}
	return out, nil
}

// ════════════════════════════════════════════════════════════════════
// مرحله ۶ — persistence در POS tables + store credit
// ════════════════════════════════════════════════════════════════════

func (uc *UseCase) persistPOSSale(
	ctx context.Context,
	in *domain.CheckoutInput,
	salesOut CreateAndConfirmOutput,
	customerID uuid.UUID,
	customerName string,
) (saleNumber string, change decimal.Decimal, err error) {
	tx, err := uc.db.Begin(ctx)
	if err != nil {
		return "", decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	// شماره فاکتور POS
	saleNumber, err = uc.saleRepo.NextSaleNumber(ctx, tx, in.TenantID)
	if err != nil {
		return "", decimal.Zero, err
	}

	// محاسبه‌ی paid، change، on_account
	totalAmount := salesOut.TotalAmount
	paidNonChange := decimal.Zero
	for _, p := range in.Payments {
		if p.Method == domain.PaymentChange {
			continue // change در sum پرداخت نیست (به مشتری برگشت)
		}
		paidNonChange = paidNonChange.Add(p.Amount)
	}
	// change = مبلغ اضافی که مشتری داده (فقط برای cash)
	change = paidNonChange.Sub(totalAmount)
	if change.IsNegative() {
		change = decimal.Zero
	}

	sale := &domain.Sale{
		TenantID:         in.TenantID,
		ClientUUID:       in.ClientUUID,
		OfflineCreatedAt: in.OfflineCreatedAt,
		SalesDocumentID:  salesOut.DocumentID,
		SessionID:       in.SessionID,
		RegisterID:      in.RegisterID,
		CashierID:       in.CashierID,
		Status:          domain.SaleCompleted,
		SaleNumber:      saleNumber,
		TotalAmount:     totalAmount,
		PaidAmount:      paidNonChange,
		ChangeAmount:    change,
		CustomerName:    customerName,
		Notes:           in.Notes,
	}
	if err = uc.saleRepo.CreateInTx(ctx, tx, sale); err != nil {
		return "", decimal.Zero, err
	}

	// درج پرداخت‌ها
	for i, p := range in.Payments {
		payment := &domain.Payment{
			TenantID:  in.TenantID,
			PosSaleID: sale.ID,
			SortOrder: i,
			Method:    p.Method,
			Amount:    p.Amount,
		}
		if len(p.Details) > 0 {
			detailsJSON, mErr := json.Marshal(p.Details)
			if mErr != nil {
				return "", decimal.Zero, apperror.New("INVALID_PAYMENT_DETAILS",
					"جزئیات پرداخت قابل پردازش نیست", 400).Wrap(mErr)
			}
			payment.Details = detailsJSON
		}
		if err = uc.saleRepo.AddPaymentInTx(ctx, tx, payment); err != nil {
			return "", decimal.Zero, err
		}
	}

	// اگر change داریم، یک ردیف change اضافه می‌کنیم برای حسابداری شیفت
	if change.IsPositive() {
		changeRow := &domain.Payment{
			TenantID:  in.TenantID,
			PosSaleID: sale.ID,
			SortOrder: len(in.Payments),
			Method:    domain.PaymentChange,
			Amount:    change,
		}
		if err = uc.saleRepo.AddPaymentInTx(ctx, tx, changeRow); err != nil {
			return "", decimal.Zero, err
		}
	}

	// کسر از store credit اگر استفاده شده
	if creditAmt := paymentSum(in.Payments, domain.PaymentStoreCredit); creditAmt.IsPositive() {
		if customerID == uuid.Nil {
			return "", decimal.Zero, apperror.New("STORE_CREDIT_REQUIRES_CUSTOMER",
				"استفاده از اعتبار فروشگاه نیازمند انتخاب مشتری است", 400)
		}
		err = uc.creditRepo.DebitInTx(ctx, tx,
			in.TenantID, customerID, creditAmt,
			sale.ID,
			fmt.Sprintf("پرداخت فاکتور %s", saleNumber),
		)
		if err != nil {
			return "", decimal.Zero, err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return "", decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	return saleNumber, change, nil
}

// ════════════════════════════════════════════════════════════════════
// Helpers
// ════════════════════════════════════════════════════════════════════

func validateInput(in *domain.CheckoutInput) error {
	if in == nil {
		return apperror.New("INVALID_INPUT", "ورودی خالی است", 400)
	}
	if in.TenantID == uuid.Nil || in.SessionID == uuid.Nil ||
		in.RegisterID == uuid.Nil || in.CashierID == uuid.Nil {
		return apperror.New("INVALID_INPUT",
			"شناسه شیفت/صندوق/صندوقدار باید مشخص باشد", 400)
	}
	if len(in.Items) == 0 {
		return apperror.New("EMPTY_CART",
			"سبد خرید خالی است", 400)
	}
	if len(in.Payments) == 0 {
		return apperror.New("NO_PAYMENT",
			"حداقل یک روش پرداخت لازم است", 400)
	}

	// validate هر item
	totalCalculated := decimal.Zero
	for i, it := range in.Items {
		if it.ProductID == uuid.Nil {
			return apperror.New("INVALID_ITEM",
				fmt.Sprintf("ردیف %d: محصول مشخص نشده", i+1), 400)
		}
		if !it.Quantity.IsPositive() {
			return apperror.New("INVALID_QUANTITY",
				fmt.Sprintf("ردیف %d: تعداد باید مثبت باشد", i+1), 400)
		}
		if it.UnitPrice.IsNegative() {
			return apperror.New("INVALID_PRICE",
				fmt.Sprintf("ردیف %d: قیمت نمی‌تواند منفی باشد", i+1), 400)
		}
		if it.DiscountAmt.IsNegative() {
			return apperror.New("INVALID_DISCOUNT",
				fmt.Sprintf("ردیف %d: تخفیف نمی‌تواند منفی باشد", i+1), 400)
		}
		lineTotal := it.Quantity.Mul(it.UnitPrice).Sub(it.DiscountAmt)
		if it.TaxRate.IsPositive() {
			lineTotal = lineTotal.Add(
				lineTotal.Mul(it.TaxRate).Div(decimal.NewFromInt(100)).Round(2),
			)
		}
		totalCalculated = totalCalculated.Add(lineTotal)
	}
	totalCalculated = totalCalculated.Sub(in.GlobalDiscount)
	if totalCalculated.IsNegative() {
		return apperror.New("DISCOUNT_TOO_LARGE",
			"تخفیف کلی بیشتر از مبلغ سبد است", 400)
	}

	// validate هر payment
	paid := decimal.Zero
	for i, p := range in.Payments {
		if !p.Method.IsValid() {
			return apperror.New("INVALID_PAYMENT_METHOD",
				fmt.Sprintf("روش پرداخت ردیف %d نامعتبر است", i+1), 400)
		}
		if p.Method == domain.PaymentChange {
			return apperror.New("INVALID_PAYMENT_METHOD",
				"روش 'change' در ورودی مجاز نیست — سیستم خودش محاسبه می‌کند", 400)
		}
		if !p.Amount.IsPositive() {
			return apperror.New("INVALID_PAYMENT_AMOUNT",
				fmt.Sprintf("مبلغ پرداخت ردیف %d باید مثبت باشد", i+1), 400)
		}
		paid = paid.Add(p.Amount)
	}

	// مجموع پرداخت‌ها باید حداقل مساوی مبلغ نهایی باشد
	// (اضافی به‌عنوان change به مشتری برگشت داده می‌شود)
	if paid.LessThan(totalCalculated) {
		return apperror.New("INSUFFICIENT_PAYMENT",
			fmt.Sprintf("مجموع پرداخت‌ها (%s) کمتر از مبلغ نهایی (%s) است",
				paid.StringFixed(0), totalCalculated.StringFixed(0)),
			400)
	}

	// اگر change داریم، فقط cash می‌تواند overpay کند
	if paid.GreaterThan(totalCalculated) {
		if !canOverpay(in.Payments) {
			return apperror.New("OVERPAYMENT_ONLY_CASH",
				"فقط پرداخت نقدی می‌تواند بیش از مبلغ فاکتور باشد", 400)
		}
	}

	return nil
}

// canOverpay — true اگر تنها روش پرداخت overpay شده cash است
func canOverpay(payments []domain.CheckoutPayment) bool {
	hasCash := false
	for _, p := range payments {
		if p.Method == domain.PaymentCash {
			hasCash = true
		}
	}
	return hasCash
}

func paymentSum(payments []domain.CheckoutPayment, method domain.PaymentMethod) decimal.Decimal {
	sum := decimal.Zero
	for _, p := range payments {
		if p.Method == method {
			sum = sum.Add(p.Amount)
		}
	}
	return sum
}

// Compile-time check: pgx.Tx implements pgx interface (used as type)
var _ pgx.Tx = (pgx.Tx)(nil)

// postPaymentsToTreasury — واریز پرداخت‌های نقد/کارت/چک به خزانه.
// non-fatal: اگر اتصال خزانه تنظیم نشده یا خطایی رخ دهد، فقط log می‌شود
// (فروش و سند حسابداری معتبر باقی می‌مانند). صندوقدار می‌تواند بعداً اصلاح کند.
func (uc *UseCase) postPaymentsToTreasury(
	ctx context.Context,
	in *domain.CheckoutInput,
	salesOut CreateAndConfirmOutput,
	customerID uuid.UUID,
	saleNumber string,
	fiscalYearID uuid.UUID,
	createdByUser uuid.UUID,
) {
	// اگر اتصال خزانه تنظیم نشده، رد شو
	if uc.treasury == nil || uc.registers == nil || uc.receivables == nil {
		return
	}

	// یافتن صندوق/بانک خزانه‌ی مرتبط با این register
	cashBoxID, bankAccountID, err := uc.registers.GetTreasuryLinks(ctx, in.TenantID, in.RegisterID)
	if err != nil {
		slog.Warn("POS treasury: register links lookup failed", slog.Any("error", err))
		return
	}

	// حساب مطالبات (طرف مقابل دریافت)
	var customerPtr *uuid.UUID
	if customerID != uuid.Nil {
		customerPtr = &customerID
	}
	receivableAcc, err := uc.receivables.GetReceivableAccountID(ctx, in.TenantID, customerPtr)
	if err != nil {
		slog.Warn("POS treasury: receivable account lookup failed", slog.Any("error", err))
		return
	}

	for _, p := range in.Payments {
		method := string(p.Method)
		// فقط نقد/کارت/چک به خزانه می‌روند. نسیه، اعتبار، امتیاز، و change نه.
		if method != "cash" && method != "card" && method != "cheque" {
			continue
		}
		if !p.Amount.IsPositive() {
			continue
		}
		// چک نیاز به صندوق دارد؛ کارت نیاز به بانک
		if (method == "cash" || method == "cheque") && cashBoxID == nil {
			slog.Warn("POS treasury: no cash box linked to register; skipping cash receipt")
			continue
		}
		if method == "card" && bankAccountID == nil {
			slog.Warn("POS treasury: no bank account linked to register; skipping card receipt")
			continue
		}

		_, err := uc.treasury.RecordPOSReceipt(ctx, POSReceiptInput{
			TenantID:        in.TenantID,
			FiscalYearID:    fiscalYearID,
			Date:            time.Now(),
			Method:          method,
			Amount:          p.Amount,
			CashBoxID:       cashBoxID,
			BankAccountID:   bankAccountID,
			ReceivableAccID: receivableAcc,
			CustomerID:      customerPtr,
			Reference:       saleNumber,
			Description:     fmt.Sprintf("دریافت فروش فروشگاهی %s", saleNumber),
			CreatedBy:       createdByUser,
		})
		if err != nil {
			slog.Warn("POS treasury: record receipt failed",
				slog.String("method", method), slog.Any("error", err))
		}
	}
}

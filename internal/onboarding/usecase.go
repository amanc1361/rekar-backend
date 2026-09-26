// Package onboarding — راه‌اندازی خودکار مستأجر جدید.
//
// هدف: کاربر غیرحسابدار (فروشگاه‌دار) بدون انتخاب هیچ حسابی، بلافاصله بتواند
// فاکتور بزند. با یک فراخوانی:
//  1. کدینگ استاندارد (۲۳۰ سرفصل) seed می‌شود — اگر خالی باشد.
//  2. یک انبار پیش‌فرض ساخته می‌شود — اگر انباری نباشد.
//  3. همه‌ی حساب‌های تنظیمات فروش/انبار/خرید/خزانه به سرفصل‌های استاندارد وصل
//     می‌شوند — فقط جاهای خالی (تنظیمات دستی کاربر دست‌نخورده می‌ماند).
//  4. نوع کسب‌وکار و نمای UI روی tenant ثبت می‌شود.
//
// idempotent است: چند بار اجرا شود، نتیجه یکسان است.
package onboarding

import (
	"context"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	purdomain "github.com/saas-accounting/backend/internal/purchases/domain"
	salesdomain "github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	tenantdomain "github.com/saas-accounting/backend/internal/tenant/domain"
	treasdomain "github.com/saas-accounting/backend/internal/treasury/domain"
)

// ChartSeeder — seed کدینگ استاندارد (SeedDefaultUseCase حسابداری)
type ChartSeeder interface {
	Execute(ctx context.Context, tenantID uuid.UUID) error
}

type UseCase struct {
	tenants    tenantdomain.TenantRepository
	accounts   accdomain.AccountRepository
	seeder     ChartSeeder
	warehouses invdomain.WarehouseRepository
	salesSet   salesdomain.SettingsRepository
	invSet     invdomain.SettingsRepository
	purSet     purdomain.PurchasesSettingsRepository
	treasSet   treasdomain.TreasurySettingsRepository
}

func NewUseCase(
	tenants tenantdomain.TenantRepository,
	accounts accdomain.AccountRepository,
	seeder ChartSeeder,
	warehouses invdomain.WarehouseRepository,
	salesSet salesdomain.SettingsRepository,
	invSet invdomain.SettingsRepository,
	purSet purdomain.PurchasesSettingsRepository,
	treasSet treasdomain.TreasurySettingsRepository,
) *UseCase {
	return &UseCase{
		tenants: tenants, accounts: accounts, seeder: seeder, warehouses: warehouses,
		salesSet: salesSet, invSet: invSet, purSet: purSet, treasSet: treasSet,
	}
}

// Input — ورودی راه‌اندازی
type Input struct {
	TenantID     uuid.UUID
	BusinessType string // retail | service | company | manufacturing
	UIMode       string // simple | full (اگر خالی: retail/service → simple، بقیه → full)
}

// Result — گزارش کارهای انجام‌شده (برای نمایش به کاربر)
type Result struct {
	ChartSeeded      bool
	WarehouseCreated bool
	LinkedAccounts   int
	UIMode           string
}

// نگاشت نقش‌های حسابداری به کد استاندارد معین (default_accounts.json)
const (
	codeCash             = "1011" // صندوق ریال
	codeBank             = "1013" // بانک‌ها — حساب جاری ریال
	codeReceivable       = "1021" // بدهکاران تجاری
	codeChequeReceivable = "1022" // اسناد دریافتنی — چک‌های دریافتی
	codeSupplierPrepay   = "1027" // پیش‌پرداخت خرید
	codeInventory        = "1031" // موجودی کالای آماده فروش
	codePayable          = "2011" // بستانکاران تجاری
	codeChequePayable    = "2012" // اسناد پرداختنی — چک‌های پرداختی
	codeVAT              = "2021" // مالیات بر ارزش افزوده
	codeCommissionPay    = "2015" // هزینه‌های پرداختنی (کمیسیون قابل پرداخت)
	codeSalesRevenue     = "4011" // فروش کالا داخلی
	codeServiceRevenue   = "4021" // درآمد خدمات
	codeSalesDiscount    = "4032" // تخفیفات فروش
	codeCOGS             = "5011" // بهای تمام‌شده کالای فروش‌رفته
	codeBankFee          = "5165" // کارمزد بانکی
	codeCommissionExp    = "5232" // کمیسیون فروش
	codeInventoryLoss    = "543"  // هزینه کسری انبار
	codeOtherIncome      = "4125" // سایر درآمدهای متفرقه (اضافه انبار)
)

// Execute — راه‌اندازی خودکار
func (uc *UseCase) Execute(ctx context.Context, in Input) (*Result, error) {
	if !tenantdomain.IsValidBusinessType(in.BusinessType) {
		return nil, apperror.New("INVALID_BUSINESS_TYPE", "نوع کسب‌وکار نامعتبر است", 400)
	}
	uiMode := in.UIMode
	if uiMode == "" {
		if in.BusinessType == tenantdomain.BusinessTypeRetail || in.BusinessType == tenantdomain.BusinessTypeService {
			uiMode = tenantdomain.UIModeSimple
		} else {
			uiMode = tenantdomain.UIModeFull
		}
	}
	if uiMode != tenantdomain.UIModeSimple && uiMode != tenantdomain.UIModeFull {
		uiMode = tenantdomain.UIModeFull
	}

	res := &Result{UIMode: uiMode}

	// ── ۱. کدینگ ──
	// گروه «۱ — دارایی‌های جاری» در کدینگ پیش‌فرض همیشه هست؛ نبودنش یعنی
	// شرکت هنوز سرفصل ندارد. (seed خودش هم تکرارپذیر است.)
	if _, err := uc.accounts.GetByCode(ctx, in.TenantID, "1"); err != nil {
		// کدینگ خالی است → seed
		if err := uc.seeder.Execute(ctx, in.TenantID); err != nil {
			return nil, err
		}
		res.ChartSeeded = true
	}

	// ── ۲. انبار پیش‌فرض ──
	var defaultWarehouseID *uuid.UUID
	whs, err := uc.warehouses.List(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	if len(whs) == 0 {
		wh, err := uc.warehouses.Create(ctx, &invdomain.CreateWarehouseInput{
			TenantID: in.TenantID, Code: "WH-01", Name: "انبار اصلی", IsDefault: true,
		})
		if err != nil {
			return nil, err
		}
		defaultWarehouseID = &wh.ID
		res.WarehouseCreated = true
	} else {
		for _, w := range whs {
			if w.IsDefault {
				id := w.ID
				defaultWarehouseID = &id
				break
			}
		}
		if defaultWarehouseID == nil {
			id := whs[0].ID
			defaultWarehouseID = &id
		}
	}

	// ── ۳. اتصال حساب‌ها ──
	acc := func(code string) *uuid.UUID {
		a, err := uc.accounts.GetByCode(ctx, in.TenantID, code)
		if err != nil || a == nil {
			return nil
		}
		id := a.ID
		return &id
	}
	fill := func(dst **uuid.UUID, code string) {
		if *dst == nil {
			if id := acc(code); id != nil {
				*dst = id
				res.LinkedAccounts++
			}
		}
	}

	// درآمد اصلی بر اساس نوع کسب‌وکار
	revenueCode := codeSalesRevenue
	if in.BusinessType == tenantdomain.BusinessTypeService {
		revenueCode = codeServiceRevenue
	}

	// فروش
	ss, err := uc.salesSet.Get(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	salesIn := &salesdomain.UpdateSalesSettingsInput{
		DefaultTaxRate: decimal.NewFromInt(10), AutoPostJournal: true, AutoCreateInventoryDoc: true,
	}
	if ss != nil {
		salesIn.DefaultWarehouseID = ss.DefaultWarehouseID
		salesIn.DefaultReceivableAccountID = ss.DefaultReceivableAccountID
		salesIn.DefaultRevenueAccountID = ss.DefaultRevenueAccountID
		salesIn.DefaultTaxPayableAccountID = ss.DefaultTaxPayableAccountID
		salesIn.DefaultDiscountAccountID = ss.DefaultDiscountAccountID
		salesIn.DefaultCashAccountID = ss.DefaultCashAccountID
		salesIn.CommissionExpenseAccountID = ss.CommissionExpenseAccountID
		salesIn.CommissionPayableAccountID = ss.CommissionPayableAccountID
		salesIn.DefaultTaxRate = ss.DefaultTaxRate
		salesIn.AutoPostJournal = ss.AutoPostJournal
		salesIn.AutoCreateInventoryDoc = ss.AutoCreateInventoryDoc
	}
	if salesIn.DefaultWarehouseID == nil {
		salesIn.DefaultWarehouseID = defaultWarehouseID
	}
	fill(&salesIn.DefaultReceivableAccountID, codeReceivable)
	fill(&salesIn.DefaultRevenueAccountID, revenueCode)
	fill(&salesIn.DefaultTaxPayableAccountID, codeVAT)
	fill(&salesIn.DefaultDiscountAccountID, codeSalesDiscount)
	fill(&salesIn.DefaultCashAccountID, codeCash)
	fill(&salesIn.CommissionExpenseAccountID, codeCommissionExp)
	fill(&salesIn.CommissionPayableAccountID, codeCommissionPay)
	if _, err := uc.salesSet.Upsert(ctx, in.TenantID, salesIn); err != nil {
		return nil, err
	}

	// انبار
	is, err := uc.invSet.Get(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	invIn := &invdomain.UpdateInventorySettingsInput{AutoPostJournal: true}
	if is != nil {
		invIn.DefaultInventoryAccountID = is.DefaultInventoryAccountID
		invIn.DefaultCOGSAccountID = is.DefaultCOGSAccountID
		invIn.DefaultRevenueAccountID = is.DefaultRevenueAccountID
		invIn.DefaultPurchasePayableAccountID = is.DefaultPurchasePayableAccountID
		invIn.DefaultSalesReceivableAccountID = is.DefaultSalesReceivableAccountID
		invIn.DefaultCashAccountID = is.DefaultCashAccountID
		invIn.DefaultInventoryGainAccountID = is.DefaultInventoryGainAccountID
		invIn.DefaultInventoryLossAccountID = is.DefaultInventoryLossAccountID
		invIn.AutoPostJournal = is.AutoPostJournal
		invIn.RequireCounterparty = is.RequireCounterparty
		invIn.AllowNegativeStock = is.AllowNegativeStock
	}
	fill(&invIn.DefaultInventoryAccountID, codeInventory)
	fill(&invIn.DefaultCOGSAccountID, codeCOGS)
	fill(&invIn.DefaultRevenueAccountID, revenueCode)
	fill(&invIn.DefaultPurchasePayableAccountID, codePayable)
	fill(&invIn.DefaultSalesReceivableAccountID, codeReceivable)
	fill(&invIn.DefaultCashAccountID, codeCash)
	fill(&invIn.DefaultInventoryGainAccountID, codeOtherIncome)
	fill(&invIn.DefaultInventoryLossAccountID, codeInventoryLoss)
	if _, err := uc.invSet.Upsert(ctx, in.TenantID, invIn); err != nil {
		return nil, err
	}

	// خرید
	ps, err := uc.purSet.Get(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	if ps == nil {
		ps = &purdomain.PurchasesSettings{TenantID: in.TenantID, DefaultTaxRate: decimal.NewFromInt(10)}
	}
	if ps.DefaultWarehouseID == nil {
		ps.DefaultWarehouseID = defaultWarehouseID
	}
	fill(&ps.DefaultPayableAccountID, codePayable)
	fill(&ps.DefaultCashAccountID, codeCash)
	fill(&ps.DefaultPurchaseAccountID, codeInventory)
	fill(&ps.DefaultTaxAccountID, codeVAT)
	if err := uc.purSet.Upsert(ctx, ps); err != nil {
		return nil, err
	}

	// خزانه
	ts, err := uc.treasSet.Get(ctx, in.TenantID)
	if err != nil {
		return nil, err
	}
	if ts == nil {
		ts = &treasdomain.TreasurySettings{TenantID: in.TenantID}
	}
	fill(&ts.DefaultChequeReceivableAccountID, codeChequeReceivable)
	fill(&ts.DefaultChequePayableAccountID, codeChequePayable)
	fill(&ts.DefaultBankFeeAccountID, codeBankFee)
	if err := uc.treasSet.Upsert(ctx, ts); err != nil {
		return nil, err
	}

	// ── ۴. ثبت روی tenant ──
	if err := uc.tenants.SetOnboarding(ctx, in.TenantID, in.BusinessType, uiMode, true); err != nil {
		return nil, err
	}

	return res, nil
}

// SetUIMode — سوییچ نمای ساده/کامل (بدون راه‌اندازی مجدد)
func (uc *UseCase) SetUIMode(ctx context.Context, tenantID uuid.UUID, uiMode string) error {
	if uiMode != tenantdomain.UIModeSimple && uiMode != tenantdomain.UIModeFull {
		return apperror.New("INVALID_UI_MODE", "نمای رابط نامعتبر است", 400)
	}
	return uc.tenants.SetUIMode(ctx, tenantID, uiMode)
}

// Package invoicing — هسته‌ی مشترک فاکتورهای فروشگاه (خرید، فروش، …): انواع ورودی،
// اعتبارسنجی و غنی‌سازی ردیف‌ها، محاسبات و شماره‌گذاری. هر نوع فاکتور فقط اثرهای
// خودش (رسید/حواله، قالب سند) را دارد؛ قواعد مشترک یک‌جا هستند.
package invoicing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/saas-accounting/backend/internal/shared/numbering"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ── خطاها ──────────────────────────────────────────────────────────────

func RuleErr(code, msg string) error { return apperror.New(code, msg, 400) }
func LineErr(i int, msg string) error {
	return RuleErr("PURCHASE_LINE_INVALID", fmt.Sprintf("ردیف %d: %s", i+1, msg))
}
func ChargeErr(k ChargeKind, i int, msg string) error {
	title := map[ChargeKind]string{Addition: "اضافات", Deduction: "کسورات"}[k]
	return RuleErr("PURCHASE_CHARGE_INVALID", fmt.Sprintf("%s ردیف %d: %s", title, i+1, msg))
}

// ── ورودی ──────────────────────────────────────────────────────────────

type LineType string

const (
	LineGoods   LineType = "goods"
	LineService LineType = "service"
)

type Settlement string

const (
	SettleCash   Settlement = "cash"
	SettleCredit Settlement = "credit"
	SettleMixed  Settlement = "mixed"
)

type LineInput struct {
	LineType                        LineType        `json:"line_type"`
	VariantID                       *uuid.UUID      `json:"variant_id"`
	WarehouseID                     *uuid.UUID      `json:"warehouse_id"`
	UnitID                          *uuid.UUID      `json:"unit_id"`
	ServiceID                       *uuid.UUID      `json:"service_id"`
	Quantity                        decimal.Decimal `json:"quantity"`
	UnitPrice                       decimal.Decimal `json:"unit_price"`
	DiscountMode                    DiscountMode    `json:"discount_mode"` // percent | amount
	DiscountPercent                 decimal.Decimal `json:"discount_percent"`
	DiscountAmount                  decimal.Decimal `json:"discount_amount"`
	Description                     string          `json:"description"`
	ReceiptSpecificationValues      json.RawMessage `json:"receipt_specification_values,omitempty"`
	ReceiptSpecificationDefinitions json.RawMessage `json:"receipt_specification_definitions,omitempty"`
	// سهم کارکن انجام‌دهنده‌ی خدمت — فقط ردیف خدمت فاکتور فروش (سایر اسناد نادیده می‌گیرند)
	PerformedByPartyID   *uuid.UUID      `json:"performed_by_party_id,omitempty"`
	EmployeeShareType    string          `json:"employee_share_type,omitempty"` // percentage | fixed_amount
	EmployeeSharePercent decimal.Decimal `json:"employee_share_percent"`
	EmployeeShareAmount  decimal.Decimal `json:"employee_share_amount"`
	// ابعاد ردیف کالای فاکتور فروش با واحد سطحی: مقدار = طول × عرض × تعداد (سایر اسناد نادیده می‌گیرند)
	Length     *decimal.Decimal `json:"length,omitempty"`
	Width      *decimal.Decimal `json:"width,omitempty"`
	PieceCount *decimal.Decimal `json:"piece_count,omitempty"`
}

type ChargeInput struct {
	Kind        ChargeKind      `json:"kind"`
	Description string          `json:"description"`
	CalcType    CalcType        `json:"calc_type"`
	Percent     decimal.Decimal `json:"percent"`
	Amount      decimal.Decimal `json:"amount"`
}

// resolved — ورودی پس از اعتبارسنجی و غنی‌سازی (نام‌ها، نرخ مالیات، تفصیلی طرف حساب)
type Resolved struct {
	Date        time.Time
	PartyDetail uuid.UUID
	PartyName   string
	Lines       []ResolvedLine
	Totals      *Totals
	NoWarehouse bool
}

type ResolvedLine struct {
	In               LineInput
	Code, Name, Unit string
	VATRate          decimal.Decimal
	CostSource       *uuid.UUID // مرجع بها در Inventory (برگشت‌ها: ردیف سند انبار اصلی)
}

// Header — ورودی مشترک اعتبارسنجی هر نوع فاکتور (خرید، فروش، …)
type Header struct {
	FiscalYearID   uuid.UUID
	InvoiceDate    string
	PartyID        uuid.UUID
	SettlementType Settlement
	VATEnabled     bool
	Lines          []LineInput
	Charges        []ChargeInput
	// NoWarehouse — سند بدون اثر انباری (پیش‌فاکتور): ردیف کالا انبار ندارد
	NoWarehouse bool
	// MoneyPrecision controls monetary precision; sale invoices use 4 for tax reporting.
	MoneyPrecision int32
}

// Resolve — اعتبارسنجی سرفاکتور (دوره مالی فعال، طرف حساب)، ردیف‌ها (کالا با انبار و واحد
// همان کالا، خدمت بدون انبار) و اضافات/کسورات، غنی‌سازی (نام‌ها، نرخ مالیات) و محاسبه‌ی مبالغ
func Resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *Header) (*Resolved, error) {
	r := &Resolved{NoWarehouse: in.NoWarehouse}
	var err error
	if r.Date, err = time.Parse("2006-01-02", strings.TrimSpace(in.InvoiceDate)); err != nil {
		return nil, RuleErr("PURCHASE_DATE_REQUIRED", "تاریخ فاکتور الزامی است")
	}
	if in.PartyID == uuid.Nil {
		return nil, RuleErr("PURCHASE_PARTY_REQUIRED", "طرف حساب را انتخاب کنید")
	}
	switch in.SettlementType {
	case SettleCash, SettleCredit, SettleMixed:
	default:
		return nil, RuleErr("PURCHASE_SETTLEMENT_REQUIRED", "نوع تسویه را انتخاب کنید")
	}
	if len(in.Lines) == 0 {
		return nil, RuleErr("PURCHASE_LINES_REQUIRED", "فاکتور دست‌کم یک ردیف لازم دارد")
	}
	// دوره مالی فعال: باز و شامل تاریخ فاکتور (سند بی‌اثر مالی مثل پیش‌فاکتور: FiscalYearID خالی ← بدون این قاعده)
	if in.FiscalYearID != uuid.Nil {
		var start, end time.Time
		var status string
		err = tx.QueryRow(ctx, `SELECT start_date, end_date, status FROM fiscal_years WHERE id = $1 AND tenant_id = $2`, in.FiscalYearID, tenantID).Scan(&start, &end, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, RuleErr("FISCAL_YEAR_REQUIRED", "دوره مالی فعال مشخص نیست")
		}
		if err != nil {
			return nil, err
		}
		if status != "open" {
			return nil, RuleErr("FISCAL_YEAR_CLOSED", "دوره مالی فعال بسته است")
		}
		if r.Date.Before(start) || r.Date.After(end) {
			return nil, RuleErr("DATE_OUTSIDE_FISCAL_YEAR", "تاریخ فاکتور در محدوده‌ی دوره مالی فعال نیست")
		}
	}
	// طرف حساب: همین شرکت و فعال؛ همه‌ی انواع مجاز
	var active bool
	err = tx.QueryRow(ctx, `SELECT accounting_detail_id, name, is_active FROM parties WHERE id = $1 AND tenant_id = $2`, in.PartyID, tenantID).
		Scan(&r.PartyDetail, &r.PartyName, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, RuleErr("PURCHASE_PARTY_INVALID", "طرف حساب یافت نشد")
	}
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, RuleErr("PURCHASE_PARTY_INACTIVE", "طرف حساب غیرفعال است")
	}
	// نرخ مالیات پیش‌فرض (تنظیمات مالیاتی موجود: tax_profiles)
	var defaultRate *decimal.Decimal
	_ = tx.QueryRow(ctx, `SELECT rate FROM tax_profiles WHERE tenant_id = $1 AND is_default AND is_active LIMIT 1`, tenantID).Scan(&defaultRate)

	calcLines := make([]CalcLine, 0, len(in.Lines))
	for i, l := range in.Lines {
		if in.MoneyPrecision > 0 {
			// Match the persisted sale precision and the taxpayer payload: quantity
			// has four decimals and unit fee has eight.
			l.Quantity = l.Quantity.Truncate(4)
			l.UnitPrice = l.UnitPrice.Truncate(8)
			l.DiscountPercent = l.DiscountPercent.Truncate(4)
		}
		l.Description = strings.TrimSpace(l.Description)
		if len([]rune(l.Description)) > 300 {
			return nil, LineErr(i, "شرح ردیف حداکثر ۳۰۰ نویسه است")
		}
		if !l.Quantity.IsPositive() {
			return nil, LineErr(i, "مقدار باید بیشتر از صفر باشد")
		}
		if l.UnitPrice.IsNegative() {
			return nil, LineErr(i, "فی نمی‌تواند منفی باشد")
		}
		rl := ResolvedLine{In: l}
		var rate *decimal.Decimal
		switch l.LineType {
		case LineGoods:
			if l.VariantID == nil {
				return nil, LineErr(i, "کالا را انتخاب کنید")
			}
			if in.NoWarehouse {
				rl.In.WarehouseID = nil
			} else if l.WarehouseID == nil {
				return nil, LineErr(i, "انبار ردیف کالا الزامی است")
			}
			if l.ServiceID != nil {
				return nil, LineErr(i, "ردیف کالا نمی‌تواند خدمت داشته باشد")
			}
			var tracking string
			var productActive bool
			var unitName *string
			err := tx.QueryRow(ctx, `
				SELECT c.code, c.display_name, c.tracking_type::text, c.is_active,
				       (SELECT tp.rate FROM products p JOIN tax_profiles tp ON tp.id = p.tax_profile_id AND tp.is_active WHERE p.id = c.product_id),
				       (SELECT u.name FROM product_units pu JOIN units u ON u.id = pu.unit_id
				         WHERE pu.product_id = c.product_id AND pu.is_active AND pu.unit_id = COALESCE($3, c.base_unit_id))
				  FROM variant_catalog c WHERE c.variant_id = $1 AND c.tenant_id = $2`,
				*l.VariantID, tenantID, l.UnitID).Scan(&rl.Code, &rl.Name, &tracking, &productActive, &rate, &unitName)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, LineErr(i, "کالا یافت نشد")
			}
			if err != nil {
				return nil, err
			}
			if !productActive {
				return nil, LineErr(i, "کالا غیرفعال است")
			}
			if tracking != "none" {
				return nil, LineErr(i, "کالای دارای ردیابی بچ/سریال فعلاً با فاکتور خرید ثبت نمی‌شود؛ از رسید انبار استفاده کنید")
			}
			if unitName == nil {
				return nil, LineErr(i, "واحد انتخاب‌شده متعلق به این کالا نیست")
			}
			rl.Unit = *unitName
			if l.UnitID == nil {
				var base uuid.UUID
				_ = tx.QueryRow(ctx, `SELECT base_unit_id FROM variant_catalog WHERE variant_id = $1`, *l.VariantID).Scan(&base)
				rl.In.UnitID = &base
			}
			if !in.NoWarehouse {
				var whOK bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2 AND is_active)`, *l.WarehouseID, tenantID).Scan(&whOK); err != nil {
					return nil, err
				}
				if !whOK {
					return nil, LineErr(i, "انبار نامعتبر یا غیرفعال است")
				}
			}
		case LineService:
			if l.ServiceID == nil {
				return nil, LineErr(i, "خدمت را انتخاب کنید")
			}
			if l.VariantID != nil || l.WarehouseID != nil || l.UnitID != nil {
				return nil, LineErr(i, "ردیف خدمت کالا، انبار یا واحد کالا ندارد")
			}
			var svcActive bool
			err := tx.QueryRow(ctx, `SELECT code, description, unit, is_active FROM services WHERE id = $1 AND tenant_id = $2`, *l.ServiceID, tenantID).
				Scan(&rl.Code, &rl.Name, &rl.Unit, &svcActive)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, LineErr(i, "خدمت یافت نشد")
			}
			if err != nil {
				return nil, err
			}
			if !svcActive {
				return nil, LineErr(i, "خدمت غیرفعال است")
			}
		default:
			return nil, LineErr(i, "نوع ردیف باید کالا یا خدمت باشد")
		}
		// A product without a tax profile is explicitly tax-free. Only services,
		// which have no individual tax profile, inherit the company default.
		if l.LineType == LineService && rate == nil {
			rate = defaultRate
		}
		if in.VATEnabled && l.LineType == LineService && rate == nil {
			return nil, RuleErr("VAT_NOT_CONFIGURED", "پروفایل مالیاتی پیش‌فرض تعریف نشده است؛ نرخ ارزش افزوده نامعلوم است")
		}
		if rate != nil {
			rl.VATRate = *rate
		}
		mode := l.DiscountMode
		if mode == "" {
			mode = DiscountByAmount
			if l.DiscountPercent.IsPositive() && l.DiscountAmount.IsZero() {
				mode = DiscountByPercent
			}
		}
		calcLines = append(calcLines, CalcLine{Goods: l.LineType == LineGoods, Quantity: l.Quantity, UnitPrice: l.UnitPrice,
			DiscountMode: mode, DiscountPercent: l.DiscountPercent, DiscountAmount: l.DiscountAmount, VATRate: rl.VATRate})
		r.Lines = append(r.Lines, rl)
	}
	calcCharges := make([]CalcCharge, 0, len(in.Charges))
	for i := range in.Charges {
		c := &in.Charges[i]
		if in.MoneyPrecision > 0 {
			c.Percent = c.Percent.Truncate(4)
		}
		c.Description = strings.TrimSpace(c.Description)
		if c.Kind != Addition && c.Kind != Deduction {
			return nil, RuleErr("PURCHASE_CHARGE_INVALID", "نوع ردیف باید اضافه یا کسر باشد")
		}
		if len([]rune(c.Description)) > 200 {
			return nil, ChargeErr(c.Kind, i, "شرح حداکثر ۲۰۰ نویسه است")
		}
		calcCharges = append(calcCharges, CalcCharge{Kind: c.Kind, CalcType: c.CalcType, Percent: c.Percent, Amount: c.Amount})
	}
	if r.Totals, err = CalculateAtPrecision(calcLines, calcCharges, in.VATEnabled, in.MoneyPrecision); err != nil {
		return nil, err
	}
	return r, nil
}

// NextNumber — بیشترین شماره + ۱ در شرکت، با قفل مشورتی (دو ثبت هم‌زمان یک شماره نگیرند)
func NextNumber(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, table string) (int64, error) {
	return NextNumberOf(ctx, tx, tenantID, table, "invoice_number")
}

// NextNumberOf — همان، برای ستون شماره‌ی دلخواه (مثلاً return_number) — زیرساخت مشترک شماره‌گذاری
func NextNumberOf(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, table, column string) (int64, error) {
	return numbering.Next(ctx, tx, tenantID, table, column, "", "")
}

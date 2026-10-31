package party

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
)

// CustomersSpec imports every supported party type and creates the matching
// linked accounting detail through the same transactional path as the form.
var CustomersSpec = x.Spec{Key: "customers", Title: "طرف حساب‌ها", Description: "ورود طرف حساب؛ کد خالی و تفصیلی حسابداری به‌صورت خودکار ساخته می‌شوند. برای مانده قبلی، سند حسابداری در ابتدای دوره مالی باز ثبت می‌شود. طرف حساب‌های دارای کد تکراری بدون تغییر رد می‌شوند.", Fields: []x.Field{
	{Key: "code", Title: "کد مشتری", Aliases: []string{"کد", "کد طرف حساب", "CustomerCode"}, Help: "اختیاری؛ اگر خالی باشد کد بعدی خودکار ساخته می‌شود", Example: "1001"},
	{Key: "name", Title: "نام طرف حساب", Required: true, Aliases: []string{"نام", "نام مشتری", "عنوان", "CustomerName"}, Example: "فروشگاه نمونه"},
	{Key: "party_type", Title: "نوع طرف حساب", Aliases: []string{"نوع مشتری", "نوع حساب", "PartyType"}, Help: "خریدار/فروشنده، بازاریاب یا کارکن؛ خالی یعنی خریدار/فروشنده", Example: "خریدار/فروشنده"},
	{Key: "legal_kind", Title: "نوع شخصیت", Aliases: []string{"شخصیت", "نوع شخص"}, Help: "حقیقی یا حقوقی؛ خالی یعنی حقیقی", Example: "حقوقی"},
	{Key: "national_id", Title: "شناسه یا کد ملی", Aliases: []string{"کد ملی", "شناسه ملی"}, Example: "10101234567"},
	{Key: "economic_code", Title: "کد اقتصادی", Example: "411111111111"},
	{Key: "mobile", Title: "موبایل", Aliases: []string{"شماره همراه", "تلفن همراه"}, Example: "09121234567"},
	{Key: "phone", Title: "تلفن", Example: "02188776655"},
	{Key: "email", Title: "ایمیل", Example: "info@example.com"},
	{Key: "country", Title: "کشور", Aliases: []string{"نام کشور", "Country"}, Help: "نام کشور یا کد دوحرفی؛ خالی یعنی ایران", Example: "ایران"},
	{Key: "province", Title: "استان", Aliases: []string{"نام استان", "Province", "State"}, Help: "استان باید متعلق به کشور باشد", Example: "تهران"},
	{Key: "city", Title: "شهر", Aliases: []string{"نام شهر", "City"}, Help: "شهر باید متعلق به استان باشد؛ با استان خالی فقط شهر یکتا پذیرفته می‌شود", Example: "تهران"},
	{Key: "address", Title: "نشانی", Aliases: []string{"آدرس", "آدرس کامل", "نشانی کامل", "Address"}, Example: "تهران، خیابان نمونه"},
	{Key: "postal_code", Title: "کد پستی", Example: "1234567890"},
	{Key: "send_activity", Title: "ارسال گردش حساب", Aliases: []string{"روش ارسال گردش حساب", "ارسال صورتحساب"}, Help: "خیر، پیامک، ایمیل یا هر دو", Example: "پیامک"},
	{Key: "opening_status", Title: "وضعیت قبلی مشتری", Aliases: []string{"وضعیت قبلی", "مانده قبلی", "وضعیت مانده اول دوره"}, Help: "بی حساب، بدهکار یا بستانکار؛ خالی یعنی بی حساب", Example: "بدهکار"},
	{Key: "opening_amount", Title: "مبلغ وضعیت قبلی", Aliases: []string{"مبلغ مانده قبلی", "مانده اول دوره", "مبلغ بدهی یا بستانکاری"}, Help: "برای بدهکار یا بستانکار الزامی؛ به ریال", Example: "25000000"},
	{Key: "active", Title: "فعال", Help: "بله/خیر؛ خالی یعنی بله", Example: "بله"},
	{Key: "description", Title: "توضیحات", Aliases: []string{"شرح"}, Example: "منتقل‌شده از نرم‌افزار قبلی"},
}}

func legalKind(s string) (LegalKind, bool) {
	switch x.Normalize(s) {
	case "", "حقیقی", "individual":
		return LegalIndividual, true
	case "حقوقی", "legal":
		return LegalEntity, true
	default:
		return "", false
	}
}

func partyType(s string) (Type, bool) {
	s = strings.NewReplacer("‌", " ", "-", " ", "_", " ", "/", " ").Replace(x.Normalize(s))
	s = strings.Join(strings.Fields(s), " ")
	switch s {
	case "", "خریدار فروشنده", "خریدار و فروشنده", "مشتری", "buyer seller", "buyerseller":
		return TypeBuyerSeller, true
	case "بازاریاب", "marketer":
		return TypeMarketer, true
	case "کارکن", "کارمند", "پرسنل", "employee":
		return TypeEmployee, true
	default:
		return "", false
	}
}

func openingStatus(s string) (OpeningStatus, bool) {
	s = strings.ReplaceAll(x.Normalize(s), "‌", " ")
	s = strings.Join(strings.Fields(s), " ")
	switch s {
	case "", "بی حساب", "بیحساب", "بدون مانده", "صفر", "none", "zero":
		return OpeningNone, true
	case "بدهکار", "debtor", "debit":
		return OpeningDebtor, true
	case "بستانکار", "creditor", "credit":
		return OpeningCreditor, true
	default:
		return "", false
	}
}

func activityChannels(value, mobile, email string) (sms, mail bool, ok bool) {
	s := strings.NewReplacer("‌", " ", "،", " ", ",", " ", "/", " ", "+", " ").Replace(x.Normalize(value))
	s = strings.Join(strings.Fields(s), " ")
	switch s {
	case "", "خیر", "نه", "ندارد", "هیچکدام", "none", "no", "false", "0":
		return false, false, true
	case "پیامک", "sms":
		return true, false, true
	case "ایمیل", "email":
		return false, true, true
	case "هر دو", "هردو", "هر دو طریق", "پیامک و ایمیل", "پیامک ایمیل", "both", "all":
		return true, true, true
	case "بله", "yes", "true", "1":
		// برای فایل‌های قدیمیِ بله/خیر، تمام راه‌های تماس موجود فعال می‌شوند.
		return mobile != "", email != "", mobile != "" || email != ""
	default:
		return false, false, false
	}
}

func importErrMessage(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Message
	}
	return "خطای داخلی: " + err.Error()
}

// ImportCustomers validates all rows and commits all-or-nothing. Existing
// explicit codes are skipped, matching the non-destructive product import.
func (s *Service) ImportCustomers(ctx context.Context, tenantID, userID uuid.UUID, rows []x.Row, dryRun bool) (*x.Result, error) {
	res := &x.Result{DryRun: dryRun, TotalRows: len(rows), Errors: []x.RowError{}, Info: map[string]any{"accounting_details": 0}}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	geo, err := loadImportGeo(ctx, tx)
	if err != nil {
		return nil, fmt.Errorf("load import geography: %w", err)
	}
	seen := map[string]bool{}
	var openFiscalYearID uuid.UUID
	openFiscalYearLoaded := false
	loadOpenFiscalYear := func() error {
		if openFiscalYearLoaded {
			return nil
		}
		openFiscalYearLoaded = true
		return tx.QueryRow(ctx, `SELECT id FROM fiscal_years WHERE tenant_id=$1 AND status='open'
			ORDER BY CASE WHEN CURRENT_DATE BETWEEN start_date AND end_date THEN 0 ELSE 1 END, start_date DESC LIMIT 1`, tenantID).Scan(&openFiscalYearID)
	}
	for _, row := range rows {
		active, boolErr := row.Bool("active", true)
		lk, legalOK := legalKind(row.Str("legal_kind"))
		pt, typeOK := partyType(row.Str("party_type"))
		opening, openingOK := openingStatus(row.Str("opening_status"))
		if boolErr != nil {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "active", Message: boolErr.Error()})
			continue
		}
		if !legalOK {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "legal_kind", Message: "نوع شخصیت باید حقیقی یا حقوقی باشد"})
			continue
		}
		if !typeOK {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "party_type", Message: "نوع طرف حساب باید خریدار/فروشنده، بازاریاب یا کارکن باشد"})
			continue
		}
		if !openingOK {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "opening_status", Message: "وضعیت قبلی باید بی حساب، بدهکار یا بستانکار باشد"})
			continue
		}
		amount, hasAmount, amountErr := row.Decimal("opening_amount")
		if amountErr != nil || amount.IsNegative() {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "opening_amount", Message: "مبلغ وضعیت قبلی باید عدد نامنفی باشد"})
			continue
		}
		if opening != OpeningNone && (!hasAmount || !amount.IsPositive()) {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "opening_amount", Message: "برای وضعیت بدهکار یا بستانکار، مبلغ مثبت الزامی است"})
			continue
		}
		if opening == OpeningNone && hasAmount && !amount.IsZero() {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "opening_amount", Message: "برای وضعیت بی حساب، مبلغ باید خالی یا صفر باشد"})
			continue
		}
		mobile, email := row.Str("mobile"), row.Str("email")
		sms, mail, activityOK := activityChannels(row.Str("send_activity"), mobile, email)
		if !activityOK {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "send_activity", Message: "ارسال گردش حساب باید خیر، پیامک، ایمیل یا هر دو باشد"})
			continue
		}
		in := &Input{Code: row.Str("code"), Name: row.Str("name"), Type: pt, LegalKind: lk,
			NationalID: row.Str("national_id"), EconomicCode: row.Str("economic_code"), Mobile: row.Str("mobile"),
			Phone: row.Str("phone"), Email: row.Str("email"), Address: row.Str("address"), PostalCode: row.Str("postal_code"),
			SendActivityBySMS: sms, SendActivityByEmail: mail, IsActive: &active, OpeningStatus: opening,
			OpeningAmount: amount, Description: row.Str("description")}
		if field, err := geo.resolve(row, in); err != nil {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: field, Message: importErrMessage(err)})
			continue
		}
		if opening != OpeningNone {
			if err := loadOpenFiscalYear(); errors.Is(err, pgx.ErrNoRows) {
				res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "opening_status", Message: "برای ثبت وضعیت قبلی، دوره مالی باز تعریف نشده است"})
				continue
			} else if err != nil {
				return nil, fmt.Errorf("find open fiscal year: %w", err)
			}
			in.FiscalYearID = openFiscalYearID
		}
		if err := normalize(in); err != nil {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Message: importErrMessage(err)})
			continue
		}
		if in.Code != "" {
			if seen[in.Code] {
				res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "code", Message: "کد مشتری در همین فایل تکراری است"})
				continue
			}
			seen[in.Code] = true
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM parties WHERE tenant_id = $1 AND code = $2)`, tenantID, in.Code).Scan(&exists); err != nil {
				return nil, err
			}
			if exists {
				res.Skipped++
				continue
			}
		}
		sp, err := tx.Begin(ctx)
		if err != nil {
			return nil, err
		}
		if _, err := s.createTx(ctx, sp, tenantID, userID, in); err != nil {
			_ = sp.Rollback(ctx)
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Message: importErrMessage(wrap(err))})
			continue
		}
		if err := sp.Commit(ctx); err != nil {
			return nil, err
		}
		res.Created++
	}
	if len(res.Errors) > 0 || dryRun {
		res.Info["valid_customers"] = res.Created
		res.Info["accounting_details"] = res.Created
		res.Created = 0
		return res, nil
	}
	if err := tx.Commit(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return nil, err
	}
	res.Info["accounting_details"] = res.Created
	return res, nil
}

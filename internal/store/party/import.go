package party

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
)

// CustomersSpec is intentionally customer-focused: every imported row becomes
// a buyer/seller party and receives a linked type-11 accounting detail.
var CustomersSpec = x.Spec{Key: "customers", Title: "مشتریان", Description: "ورود مشتریان فروشگاه؛ کد خالی و تفصیلی حسابداری به‌صورت خودکار ساخته می‌شوند. مشتریان دارای کد تکراری بدون تغییر رد می‌شوند.", Fields: []x.Field{
	{Key: "code", Title: "کد مشتری", Aliases: []string{"کد", "کد طرف حساب", "CustomerCode"}, Help: "اختیاری؛ اگر خالی باشد کد بعدی خودکار ساخته می‌شود", Example: "1001"},
	{Key: "name", Title: "نام مشتری", Required: true, Aliases: []string{"نام", "نام طرف حساب", "عنوان", "CustomerName"}, Example: "فروشگاه نمونه"},
	{Key: "legal_kind", Title: "نوع شخصیت", Aliases: []string{"شخصیت", "نوع شخص"}, Help: "حقیقی یا حقوقی؛ خالی یعنی حقیقی", Example: "حقوقی"},
	{Key: "national_id", Title: "شناسه یا کد ملی", Aliases: []string{"کد ملی", "شناسه ملی"}, Example: "10101234567"},
	{Key: "economic_code", Title: "کد اقتصادی", Example: "411111111111"},
	{Key: "mobile", Title: "موبایل", Aliases: []string{"شماره همراه", "تلفن همراه"}, Example: "09121234567"},
	{Key: "phone", Title: "تلفن", Example: "02188776655"},
	{Key: "email", Title: "ایمیل", Example: "info@example.com"},
	{Key: "address", Title: "نشانی", Aliases: []string{"آدرس"}, Example: "تهران، خیابان نمونه"},
	{Key: "postal_code", Title: "کد پستی", Example: "1234567890"},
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

	seen := map[string]bool{}
	for _, row := range rows {
		active, boolErr := row.Bool("active", true)
		lk, legalOK := legalKind(row.Str("legal_kind"))
		if boolErr != nil {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "active", Message: boolErr.Error()})
			continue
		}
		if !legalOK {
			res.Errors = append(res.Errors, x.RowError{Row: row.No, Field: "legal_kind", Message: "نوع شخصیت باید حقیقی یا حقوقی باشد"})
			continue
		}
		in := &Input{Code: row.Str("code"), Name: row.Str("name"), Type: TypeBuyerSeller, LegalKind: lk,
			NationalID: row.Str("national_id"), EconomicCode: row.Str("economic_code"), Mobile: row.Str("mobile"),
			Phone: row.Str("phone"), Email: row.Str("email"), Address: row.Str("address"), PostalCode: row.Str("postal_code"),
			IsActive: &active, OpeningStatus: OpeningNone, Description: row.Str("description")}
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

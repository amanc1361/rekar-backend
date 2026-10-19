// Package treasury — خزانه‌داری: حساب‌های نقدی (بانک، صندوق، تنخواه)، قبض دریافت/پرداخت، چک‌ها، انتقال وجه
// داخلی و تطبیق بانکی. خزانه منطق حسابداری اختصاصی ندارد: هر اثر مالی فقط از راه موتور سند مرکزی
// (قرارداد postingcontract) ثبت یا ابطال می‌شود؛ مانده‌ی حساب‌ها و طرف حساب‌ها فقط از Accounting خوانده می‌شود.
package treasury

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// SourceModule — ماژول مبدأ اسناد خزانه در موتور سند
const SourceModule = "TREASURY"

// Poster — موتور سند Accounting (در تراکنش فراخوان)
type Poster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Reverse(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID string, date time.Time, reason string) (string, *uuid.UUID, error)
}

// DetailProvisioner — تفصیلی حساب نقدی در Accounting
type DetailProvisioner interface {
	Provision(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind posting.EntityKind, name string) (uuid.UUID, error)
	Update(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID, kind posting.EntityKind, name string, active bool) error
	Remove(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID) error
}

// Balances — مانده‌ی تفصیلی‌ها از Accounting (بدهکار − بستانکار)
type Balances interface {
	Balances(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID) (map[uuid.UUID]decimal.Decimal, error)
}

func ruleErr(code, msg string) error  { return apperror.New(code, msg, 400) }
func notFound(msg string) error       { return apperror.New("TREASURY_NOT_FOUND", msg, 404) }
func conflict(code, msg string) error { return apperror.New(code, msg, 409) }

func wrap(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		switch pe.ConstraintName {
		case "treasury_cheques_sayad_unique":
			return conflict("CHEQUE_SAYAD_DUPLICATE", "چکی با این شناسه‌ی صیادی قبلاً ثبت شده است")
		case "treasury_cheques_issued_unique":
			return conflict("CHEQUE_NUMBER_DUPLICATE", "چکی با این شماره از همین حساب بانکی قبلاً صادر شده است")
		case "cash_accounts_code_unique":
			return conflict("CASH_ACCOUNT_CODE_DUPLICATE", "کد حساب نقدی تکراری است")
		case "treasury_vouchers_number_unique":
			return conflict("VOUCHER_NUMBER_CONFLICT", "شماره‌ی قبض هم‌زمان گرفته شد؛ دوباره ذخیره کنید")
		}
	}
	return apperror.ErrInternal.Wrap(err)
}

func parseDate(s, label string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return t, ruleErr("TREASURY_DATE_INVALID", label+" نامعتبر است")
	}
	return t, nil
}

// party — طرف حساب فعال همین شرکت و تفصیلی آن
type partyRef struct {
	ID, Detail uuid.UUID
	Name       string
}

func loadParty(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) (*partyRef, error) {
	p := &partyRef{ID: id}
	var active bool
	err := tx.QueryRow(ctx, `SELECT accounting_detail_id, name, is_active FROM parties WHERE id = $1 AND tenant_id = $2`, id, tenantID).Scan(&p.Detail, &p.Name, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ruleErr("TREASURY_PARTY_INVALID", "طرف حساب یافت نشد")
	}
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, ruleErr("TREASURY_PARTY_INACTIVE", "طرف حساب «"+p.Name+"» غیرفعال است")
	}
	return p, nil
}

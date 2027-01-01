// Package fixedassets — ماژول دارایی ثابت.
//
// مرز ماژول: Fixed Assets → Accounting (فقط از راه سرویس تفصیلی موجودیت‌ها و موتور مرکزی ثبت). هیچ وابستگی‌ای به
// فروشگاه، انبار، خزانه‌داری، تولید یا حقوق ندارد و هیچ ماژولی به این ماژول وابسته نیست.
//
// مالکیت: چرخه‌ی عمر دارایی، تاریخچه‌ی بها، محاسبه‌ی استهلاک، ارزش دفتری و سود/زیان واگذاری متعلق به این ماژول است؛
// حسابداری فقط آثار مالی را از راه موتور ثبت (AmountKey/DetailKey؛ بدون کد حساب در کد) ثبت می‌کند و منبع حقیقت سند است.
//
// سرفصل‌ها: هر گروه دارایی تفصیلی خودش را دارد (نوع ۶۱)؛ ردیف‌های بهای دارایی، استهلاک انباشته، در جریان تکمیل، کاهش ارزش
// و مازاد تجدید ارزیابی با تفصیلی گروه ثبت می‌شوند؛ شرکت سرفصل هر ردیف را در «حساب‌های سند خودکار» تغییر می‌دهد.
package fixedassets

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	moduleCode = "fixed_assets"
	// tafsiliTypeAssetCategory — نوع تفصیلی «گروه دارایی ثابت» (جدول نوع‌های حسابداری)
	tafsiliTypeAssetCategory posting.EntityKind = 61
)

// DetailProvisioner — سرویس تفصیلی موجودیت‌های حسابداری (posting.DetailProvisioning)؛ در تراکنش فراخوان
type DetailProvisioner interface {
	Provision(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind posting.EntityKind, name string) (uuid.UUID, error)
	Update(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID, kind posting.EntityKind, name string, active bool) error
	Remove(ctx context.Context, tx pgx.Tx, tenantID, detailID uuid.UUID) error
}

// Poster — موتور مرکزی ثبت (سند موقت، هم‌زمان و در همان تراکنش؛ یکتا برای هر مدرک مبدأ)
type Poster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error
}

type Service struct {
	db      *pgxpool.Pool
	details DetailProvisioner
	poster  Poster
	atts    attachmentStore // فقط تست واحد؛ در اجرا از db ساخته می‌شود
}

func NewService(db *pgxpool.Pool, details DetailProvisioner, poster Poster) *Service {
	return &Service{db: db, details: details, poster: poster}
}

// ── وضعیت‌ها و نوع‌ها ─────────────────────────────────────────────────────

type Status string

const (
	StatusDraft            Status = "draft"             // کارت ساخته شده، هنوز تحصیل ثبت نشده
	StatusCIP              Status = "cip"               // در جریان تکمیل (بهره‌برداری نشده)
	StatusActive           Status = "active"            // در حال بهره‌برداری
	StatusFullyDepreciated Status = "fully_depreciated" // کاملاً مستهلک (همچنان تحت کنترل تا خروج)
	StatusSold             Status = "sold"
	StatusDisposed         Status = "disposed"
	StatusInactive         Status = "inactive"
)

type Method string

const (
	MethodStraightLine     Method = "straight_line"
	MethodDecliningBalance Method = "declining_balance"
	MethodNone             Method = "none" // زمین و مانند آن
)

func (m Method) Valid() bool {
	return m == MethodStraightLine || m == MethodDecliningBalance || m == MethodNone
}

type AcquisitionType string

const (
	AcqPurchase          AcquisitionType = "purchase"
	AcqOpening           AcquisitionType = "opening"
	AcqOwnerContribution AcquisitionType = "owner_contribution"
	AcqFree              AcquisitionType = "free"
	AcqTransferIn        AcquisitionType = "transfer_in"
	AcqCIP               AcquisitionType = "cip"
	AcqOther             AcquisitionType = "other"
)

var acquisitionTypes = map[AcquisitionType]bool{AcqPurchase: true, AcqOpening: true, AcqOwnerContribution: true, AcqFree: true,
	AcqTransferIn: true, AcqCIP: true, AcqOther: true}

// ── کمکی‌ها ──────────────────────────────────────────────────────────────

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

func notFound(what string) error { return apperror.New("NOT_FOUND", what+" یافت نشد", 404) }

func (s *Service) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// checkDetail — تفصیلی فعال همین شرکت با یکی از نوع‌های مجاز (ارجاع میان‌شرکتی ممنوع)
func checkDetail(ctx context.Context, q querier, tenantID uuid.UUID, id *uuid.UUID, types []int16, what string) error {
	if id == nil {
		return nil
	}
	var t int16
	var active bool
	err := q.QueryRow(ctx, `SELECT type_id, is_active FROM tafsili_accounts WHERE id = $1 AND tenant_id = $2`, *id, tenantID).Scan(&t, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return bad("INVALID_DETAIL", what+" یافت نشد")
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for _, x := range types {
		if x == t {
			if !active {
				return bad("INACTIVE_DETAIL", what+" غیرفعال است")
			}
			return nil
		}
	}
	return bad("INVALID_DETAIL", what+" از نوع مجاز نیست")
}

// نوع‌های تفصیلی مجاز
var (
	personDetailTypes     = []int16{11, 12, 13, 14, 15, 16} // اشخاص (فروشنده، خریدار، شریک، کارکن…)
	costCenterDetailTypes = []int16{31, 32, 33}             // مرکز هزینه
)

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

var zero = decimal.Zero

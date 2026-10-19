// Package services — تعریف خدمات در ماژول فروشگاه (Store).
//
// خدمت آیتم تجاری غیرانبارداری و فقط داده‌ی پایه است: موجودی، رسید/حواله و حرکت
// انبار ندارد و تعریف/ویرایش/حذف آن سند حسابداری نمی‌سازد. اثر مالی فقط هنگام
// استفاده در خرید/فروش و توسط همان عملیات (از راه موتور سند Accounting) ثبت می‌شود؛
// سرفصل درآمد/هزینه‌ی خدمات در قالب موتور تعیین می‌شود، نه در خدمت.
// کد: پیشنهاد «بیشترین کد عددی + ۱»، قابل ویرایش (مثل طرف حساب). واحد شمارش متن آزاد است.
package services

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

const (
	maxCodeLen = 30
	maxUnitLen = 50
)

// Service — خدمت
type Service struct {
	ID          uuid.UUID       `json:"id"`
	Code        string          `json:"code"`
	Description string          `json:"description"`
	UnitPrice   decimal.Decimal `json:"unit_price"` // فی پیش‌فرض؛ در خرید/فروش قابل تغییر
	Unit        string          `json:"unit"`       // واحد شمارش (متن آزاد)
	IsActive    bool            `json:"is_active"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Input — ساخت/ویرایش. Code خالی = خودکار (بیشترین کد عددی + ۱)؛ در ویرایش خالی = همان کد
type Input struct {
	Code        string          `json:"code"`
	Description string          `json:"description"`
	UnitPrice   decimal.Decimal `json:"unit_price"`
	Unit        string          `json:"unit"`
	IsActive    *bool           `json:"is_active"`
}

type Manager struct{ db *pgxpool.Pool }

func NewManager(db *pgxpool.Pool) *Manager { return &Manager{db: db} }

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

var digits = strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9")
var letters = strings.NewReplacer("ي", "ی", "ك", "ک")

// normalize — همان قواعد سرور برای هر ورودی (اعتبارسنجی فقط فرانت نیست)
func normalize(in *Input) error {
	in.Description = strings.TrimSpace(letters.Replace(in.Description))
	in.Unit = strings.TrimSpace(letters.Replace(in.Unit))
	in.Code = strings.TrimSpace(digits.Replace(in.Code))
	if in.Description == "" {
		return bad("SERVICE_DESCRIPTION_REQUIRED", "شرح خدمت الزامی است")
	}
	if len([]rune(in.Description)) > 300 {
		return bad("SERVICE_DESCRIPTION_TOO_LONG", "شرح خدمت حداکثر ۳۰۰ نویسه است")
	}
	if in.UnitPrice.IsNegative() {
		return bad("SERVICE_PRICE_NEGATIVE", "فی خدمت نمی‌تواند منفی باشد")
	}
	if in.Unit == "" {
		return bad("SERVICE_UNIT_REQUIRED", "واحد شمارش را وارد کنید")
	}
	if len([]rune(in.Unit)) > maxUnitLen {
		return bad("SERVICE_UNIT_TOO_LONG", "واحد شمارش حداکثر ۵۰ نویسه است")
	}
	if len([]rune(in.Code)) > maxCodeLen {
		return bad("SERVICE_CODE_TOO_LONG", "کد خدمت حداکثر ۳۰ نویسه است")
	}
	return nil
}

// nextCode — بیشترین کد عددی + ۱؛ قفل مشورتی هر شرکت تا دو ساخت هم‌زمان یک کد نگیرند
func nextCode(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (string, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('services:' || $1::text))`, tenantID); err != nil {
		return "", err
	}
	var n int64
	err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(code::bigint) FILTER (WHERE code ~ '^[0-9]{1,18}$'), 0) + 1 FROM services WHERE tenant_id = $1`, tenantID).Scan(&n)
	return fmt.Sprint(n), err
}

// NextCode — پیشنهاد کد برای فرم (قابل ویرایش)
func (m *Manager) NextCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var code string
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var err error
		code, err = nextCode(ctx, tx, tenantID)
		return err
	})
	return code, wrap(err)
}

func wrap(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch {
		case pe.Code == "23505" && pe.ConstraintName == "services_code_unique":
			return apperror.New("SERVICE_CODE_DUPLICATE", "این کد خدمت قبلاً استفاده شده است", 409)
		case pe.Code == "23503":
			return apperror.New("SERVICE_IN_USE", "این خدمت در اسناد استفاده شده و حذف نمی‌شود؛ آن را غیرفعال کنید", 409)
		}
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (m *Manager) Create(ctx context.Context, tenantID, userID uuid.UUID, in *Input) (*Service, error) {
	if err := normalize(in); err != nil {
		return nil, err
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		code := in.Code
		if code == "" {
			var err error
			if code, err = nextCode(ctx, tx, tenantID); err != nil {
				return err
			}
		}
		active := in.IsActive == nil || *in.IsActive
		return tx.QueryRow(ctx, `
			INSERT INTO services (tenant_id, code, description, unit_price, unit, is_active, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $7) RETURNING id`,
			tenantID, code, in.Description, in.UnitPrice, in.Unit, active, userID).Scan(&id)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// Update — کد قابل ویرایش؛ کد خالی = همان کد قبلی
func (m *Manager) Update(ctx context.Context, tenantID, userID, id uuid.UUID, in *Input) (*Service, error) {
	if err := normalize(in); err != nil {
		return nil, err
	}
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var code string
		var active bool
		err := tx.QueryRow(ctx, `SELECT code, is_active FROM services WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&code, &active)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SERVICE_NOT_FOUND", "خدمت یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if in.Code != "" {
			code = in.Code
		}
		if in.IsActive != nil {
			active = *in.IsActive
		}
		_, err = tx.Exec(ctx, `
			UPDATE services SET code = $3, description = $4, unit_price = $5, unit = $6, is_active = $7, updated_by = $8, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, code, in.Description, in.UnitPrice, in.Unit, active, userID)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// Delete — حذف فیزیکی؛ خدمتِ استفاده‌شده در اسناد (ارجاع FK) حذف نمی‌شود و باید غیرفعال شود
func (m *Manager) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := m.db.Exec(ctx, `DELETE FROM services WHERE id = $1 AND tenant_id = $2`, id, tenantID)
	if err != nil {
		return wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.New("SERVICE_NOT_FOUND", "خدمت یافت نشد", 404)
	}
	return nil
}

const cols = `s.id, s.code, s.description, s.unit_price, s.unit, s.is_active, s.created_at`

const from = ` FROM services s`

func scan(row pgx.Row) (*Service, error) {
	s := &Service{}
	err := row.Scan(&s.ID, &s.Code, &s.Description, &s.UnitPrice, &s.Unit, &s.IsActive, &s.CreatedAt)
	return s, err
}

func (m *Manager) Get(ctx context.Context, tenantID, id uuid.UUID) (*Service, error) {
	s, err := scan(m.db.QueryRow(ctx, `SELECT `+cols+from+` WHERE s.id = $1 AND s.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("SERVICE_NOT_FOUND", "خدمت یافت نشد", 404)
	}
	if err != nil {
		return nil, wrap(err)
	}
	return s, nil
}

// ListSpec — ستون‌های فهرست (پروتکل مشترک listquery / ServerDataTable)
var ListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"code":        {SQL: "s.code", Kind: listquery.Text},
		"description": {SQL: "s.description", Kind: listquery.Text},
		"unit_price":  {SQL: "s.unit_price", Kind: listquery.Number},
		"unit":        {SQL: "s.unit", Kind: listquery.Text},
		"is_active":   {SQL: "CASE WHEN s.is_active THEN 'yes' ELSE 'no' END", Kind: listquery.Enum},
	},
	DefaultSort: "code",
	TieBreaker:  "s.id",
}

// ListFilter — وضعیت (همه/فعال/غیرفعال) و جست‌وجو روی کد و شرح
type ListFilter struct {
	Status string // "" | active | inactive
	Search string
}

func (m *Manager) List(ctx context.Context, tenantID uuid.UUID, q *listquery.Query, f ListFilter) ([]*Service, int64, error) {
	conds, args := q.Where(2)
	where := ` WHERE s.tenant_id = $1`
	args = append([]any{tenantID}, args...)
	for _, c := range conds {
		where += " AND " + c
	}
	switch f.Status {
	case "":
	case "active":
		where += " AND s.is_active"
	case "inactive":
		where += " AND NOT s.is_active"
	default:
		return nil, 0, bad("SERVICE_STATUS_INVALID", "وضعیت نامعتبر است")
	}
	if s := strings.TrimSpace(letters.Replace(digits.Replace(f.Search))); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(" AND (s.code ILIKE $%[1]d OR s.description ILIKE $%[1]d)", len(args))
	}
	var total int64
	if err := m.db.QueryRow(ctx, `SELECT count(*)`+from+where, args...).Scan(&total); err != nil {
		return nil, 0, wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := m.db.Query(ctx, `SELECT `+cols+from+where+q.OrderBy()+` `+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*Service{}
	for rows.Next() {
		s, err := scan(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, s)
	}
	return out, total, rows.Err()
}

// Units — پیشنهاد واحد: واحدهای ثبت‌شده‌ی قبلی خدمات این شرکت (پرکاربردتر اول)
func (m *Manager) Units(ctx context.Context, tenantID uuid.UUID) ([]string, error) {
	rows, err := m.db.Query(ctx, `SELECT unit FROM services WHERE tenant_id = $1 GROUP BY unit ORDER BY count(*) DESC, unit LIMIT 100`, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, wrap(err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

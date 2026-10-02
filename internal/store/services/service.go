// Package services — تعریف خدمات در ماژول فروشگاه (Store).
//
// خدمت آیتم تجاری غیرانبارداری و فقط داده‌ی پایه است: موجودی، رسید/حواله و حرکت
// انبار ندارد و تعریف/ویرایش/حذف آن سند حسابداری نمی‌سازد. اثر مالی فقط هنگام
// استفاده در خرید/فروش و توسط همان عملیات (از راه موتور سند Accounting) ثبت می‌شود؛
// سرفصل درآمد/هزینه‌ی خدمات در قالب موتور تعیین می‌شود، نه در خدمت.
// واحد شمارش از registry مشترک units (همان واحدهای کالا در Inventory) است.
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

// CodeMode — نحوه‌ی تعیین کد خدمت
type CodeMode string

const (
	CodeAuto   CodeMode = "auto"   // سیستم کد می‌دهد
	CodeManual CodeMode = "manual" // کاربر کد را وارد می‌کند
)

const maxCodeLen = 30

// Service — خدمت
type Service struct {
	ID          uuid.UUID       `json:"id"`
	Code        string          `json:"code"`
	CodeMode    CodeMode        `json:"code_mode"`
	Description string          `json:"description"`
	UnitPrice   decimal.Decimal `json:"unit_price"` // فی پیش‌فرض؛ در خرید/فروش قابل تغییر
	UnitID      uuid.UUID       `json:"unit_id"`
	UnitName    string          `json:"unit_name"`
	IsActive    bool            `json:"is_active"`
	CreatedAt   time.Time       `json:"created_at"`
}

// Input — ساخت/ویرایش
type Input struct {
	CodeMode    CodeMode        `json:"code_mode"`
	Code        string          `json:"code"` // فقط در حالت دستی
	Description string          `json:"description"`
	UnitPrice   decimal.Decimal `json:"unit_price"`
	UnitID      uuid.UUID       `json:"unit_id"`
	IsActive    *bool           `json:"is_active"`
}

// Unit — واحد شمارش فعال از registry مشترک
type Unit struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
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
	if in.UnitID == uuid.Nil {
		return bad("SERVICE_UNIT_REQUIRED", "واحد شمارش را انتخاب کنید")
	}
	switch in.CodeMode {
	case CodeAuto:
		in.Code = ""
	case CodeManual:
		if in.Code == "" {
			return bad("SERVICE_CODE_REQUIRED", "در حالت دستی، کد خدمت الزامی است")
		}
		if len([]rune(in.Code)) > maxCodeLen {
			return bad("SERVICE_CODE_TOO_LONG", "کد خدمت حداکثر ۳۰ نویسه است")
		}
	default:
		return bad("SERVICE_CODE_MODE_INVALID", "نوع تولید کد باید اتوماتیک یا دستی باشد")
	}
	return nil
}

// checkUnit — واحد باید در registry مشترکِ همین شرکت و فعال باشد
func checkUnit(ctx context.Context, tx pgx.Tx, tenantID, unitID uuid.UUID) error {
	var active bool
	err := tx.QueryRow(ctx, `SELECT is_active FROM units WHERE id = $1 AND tenant_id = $2`, unitID, tenantID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return bad("SERVICE_UNIT_INVALID", "واحد شمارش نامعتبر است")
	}
	if err != nil {
		return err
	}
	if !active {
		return bad("SERVICE_UNIT_INACTIVE", "واحد شمارش غیرفعال است")
	}
	return nil
}

// nextCode — شماره‌ی بعدی (جدول شمارنده‌ی هر موجودیت)؛ اگر کد دستی‌ای هم‌شماره باشد، شماره‌ی بعد
func nextCode(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (string, error) {
	for {
		var n int64
		if err := tx.QueryRow(ctx, `INSERT INTO service_sequences (tenant_id, last_number) VALUES ($1, 1)
		                            ON CONFLICT (tenant_id) DO UPDATE SET last_number = service_sequences.last_number + 1 RETURNING last_number`,
			tenantID).Scan(&n); err != nil {
			return "", err
		}
		code := fmt.Sprint(n)
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM services WHERE tenant_id = $1 AND code = $2)`, tenantID, code).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return code, nil
		}
	}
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
		if err := checkUnit(ctx, tx, tenantID, in.UnitID); err != nil {
			return err
		}
		code := in.Code
		if in.CodeMode == CodeAuto {
			var err error
			if code, err = nextCode(ctx, tx, tenantID); err != nil {
				return err
			}
		}
		active := in.IsActive == nil || *in.IsActive
		return tx.QueryRow(ctx, `
			INSERT INTO services (tenant_id, code, code_mode, description, unit_price, unit_id, is_active, created_by, updated_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8) RETURNING id`,
			tenantID, code, in.CodeMode, in.Description, in.UnitPrice, in.UnitID, active, userID).Scan(&id)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// Update — حالت اتوماتیک: کد قبلی می‌ماند (و اگر از دستی به اتوماتیک برگشت، کد تازه)
func (m *Manager) Update(ctx context.Context, tenantID, userID, id uuid.UUID, in *Input) (*Service, error) {
	if err := normalize(in); err != nil {
		return nil, err
	}
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var code string
		var mode CodeMode
		var active bool
		err := tx.QueryRow(ctx, `SELECT code, code_mode, is_active FROM services WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).
			Scan(&code, &mode, &active)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("SERVICE_NOT_FOUND", "خدمت یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if err := checkUnit(ctx, tx, tenantID, in.UnitID); err != nil {
			return err
		}
		switch {
		case in.CodeMode == CodeManual:
			code = in.Code
		case mode == CodeManual: // دستی ← اتوماتیک
			if code, err = nextCode(ctx, tx, tenantID); err != nil {
				return err
			}
		}
		if in.IsActive != nil {
			active = *in.IsActive
		}
		_, err = tx.Exec(ctx, `
			UPDATE services SET code = $3, code_mode = $4, description = $5, unit_price = $6, unit_id = $7, is_active = $8,
			       updated_by = $9, updated_at = NOW()
			 WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, code, in.CodeMode, in.Description, in.UnitPrice, in.UnitID, active, userID)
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

const cols = `s.id, s.code, s.code_mode, s.description, s.unit_price, s.unit_id, u.name, s.is_active, s.created_at`

// واحد با JOIN در همان کوئری (بدون کوئری جدا برای هر ردیف)
const from = ` FROM services s JOIN units u ON u.id = s.unit_id`

func scan(row pgx.Row) (*Service, error) {
	s := &Service{}
	err := row.Scan(&s.ID, &s.Code, &s.CodeMode, &s.Description, &s.UnitPrice, &s.UnitID, &s.UnitName, &s.IsActive, &s.CreatedAt)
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
		"unit_name":   {SQL: "u.name", Kind: listquery.Text},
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

// Units — واحدهای فعال registry مشترک (برای فرم خدمت)
func (m *Manager) Units(ctx context.Context, tenantID uuid.UUID) ([]Unit, error) {
	rows, err := m.db.Query(ctx, `SELECT id, name FROM units WHERE tenant_id = $1 AND is_active ORDER BY name`, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []Unit{}
	for rows.Next() {
		var u Unit
		if err := rows.Scan(&u.ID, &u.Name); err != nil {
			return nil, wrap(err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

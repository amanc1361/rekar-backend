package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type tafsiliRepo struct{ db *pgxpool.Pool }

func NewTafsiliRepo(db *pgxpool.Pool) domain.TafsiliRepository {
	return &tafsiliRepo{db: db}
}

var (
	errTafsiliInUse = apperror.New("TAFSILI_IN_USE",
		"این تفصیلی در سند حسابداری استفاده شده و قابل حذف نیست؛ می‌توانید غیرفعالش کنید", 409)
	errTafsiliCodeTaken = apperror.New("TAFSILI_CODE_TAKEN", "این کد تفصیلی قبلاً استفاده شده است", 409)
	errNotMoen          = apperror.New("NOT_A_MOEN",
		"سرفصل انتخاب‌شده معین این شرکت نیست؛ تفصیلی فقط زیر معین تعریف می‌شود", 400)
	errTafsiliScope = apperror.New("TAFSILI_SCOPE",
		"تفصیلی وابسته باید معین داشته باشد و تفصیلی نوع‌دار نباید معین داشته باشد", 400)
)

const tafsiliSelect = `
	SELECT t.id, t.tenant_id, t.type_id, ty.name,
	       t.moen_id, COALESCE(m.code, ''), COALESCE(m.name, ''),
	       t.code, t.name, t.rsv, t.is_active, t.created_at, t.updated_at
	  FROM tafsili_accounts t
	  JOIN tafsili_types ty ON ty.id = t.type_id
	  LEFT JOIN ledger_accounts m ON m.id = t.moen_id`

// ensureMoen — شناسه‌ی معین از ورودی کاربر می‌آید؛ باید متعلق به همین شرکت و
// در سطح معین (سطح ۲) باشد. بدون این، کاربر یک شرکت می‌توانست زیر معین
// شرکت دیگری تفصیلی بسازد.
func ensureMoen(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, tenantID, moenID uuid.UUID) error {
	var ok bool
	err := q.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM ledger_accounts
		                WHERE id = $2 AND tenant_id = $1 AND level = 2)`, tenantID, moenID).Scan(&ok)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !ok {
		return errNotMoen
	}
	return nil
}

func scanTafsili(row pgx.Row) (*domain.Tafsili, error) {
	t := &domain.Tafsili{}
	err := row.Scan(&t.ID, &t.TenantID, &t.TypeID, &t.TypeName,
		&t.MoenID, &t.MoenCode, &t.MoenName,
		&t.Code, &t.Name, &t.Rsv, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

func collectTafsilis(rows pgx.Rows) ([]*domain.Tafsili, error) {
	defer rows.Close()
	out := []*domain.Tafsili{}
	for rows.Next() {
		t, err := scanTafsili(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *tafsiliRepo) ListTypes(ctx context.Context) ([]*domain.TafsiliType, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name, sort_order FROM tafsili_types ORDER BY sort_order, id`)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.TafsiliType{}
	for rows.Next() {
		t := &domain.TafsiliType{}
		if err := rows.Scan(&t.ID, &t.Name, &t.SortOrder); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *tafsiliRepo) List(ctx context.Context, tenantID uuid.UUID, f domain.TafsiliFilter) ([]*domain.Tafsili, error) {
	where := []string{"t.tenant_id = $1"}
	args := []any{tenantID}
	if f.TypeID != nil {
		args = append(args, *f.TypeID)
		where = append(where, fmt.Sprintf("t.type_id = $%d", len(args)))
	}
	if f.MoenID != nil {
		args = append(args, *f.MoenID)
		where = append(where, fmt.Sprintf("t.moen_id = $%d", len(args)))
	}
	if s := strings.TrimSpace(f.Search); s != "" {
		args = append(args, "%"+s+"%")
		where = append(where, fmt.Sprintf("(t.code ILIKE $%d OR t.name ILIKE $%d)", len(args), len(args)))
	}
	if f.ActiveOnly {
		where = append(where, "t.is_active")
	}
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	rows, err := r.db.Query(ctx, tafsiliSelect+" WHERE "+strings.Join(where, " AND ")+
		fmt.Sprintf(" ORDER BY t.type_id, m.code NULLS FIRST, t.code LIMIT %d", limit), args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return collectTafsilis(rows)
}

// شرط دسترسی یک معین به تفصیلی — در سه متد زیر مشترک است
const moenAccessCond = `(
	(t.type_id = 0 AND t.moen_id = $2)
	OR t.type_id IN (SELECT mt.type_id FROM moen_tafsili_types mt WHERE mt.moen_id = $2)
)`

func (r *tafsiliRepo) ListAccessibleForMoen(
	ctx context.Context, tenantID, moenID uuid.UUID, search string, limit int,
) ([]*domain.Tafsili, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	args := []any{tenantID, moenID}
	cond := ""
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		cond = " AND (t.code ILIKE $3 OR t.name ILIKE $3)"
	}
	rows, err := r.db.Query(ctx, tafsiliSelect+
		" WHERE t.tenant_id = $1 AND t.is_active AND "+moenAccessCond+cond+
		fmt.Sprintf(" ORDER BY t.type_id, t.code LIMIT %d", limit), args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return collectTafsilis(rows)
}

func (r *tafsiliRepo) AccessibleTypes(
	ctx context.Context, tenantID, moenID uuid.UUID, ids []uuid.UUID,
) (map[uuid.UUID]int16, error) {
	out := make(map[uuid.UUID]int16, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT t.id, t.type_id FROM tafsili_accounts t
		 WHERE t.tenant_id = $1 AND t.is_active AND t.id = ANY($3) AND `+moenAccessCond,
		tenantID, moenID, ids)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var typ int16
		if err := rows.Scan(&id, &typ); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out[id] = typ
	}
	return out, rows.Err()
}

func (r *tafsiliRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Tafsili, error) {
	t, err := scanTafsili(r.db.QueryRow(ctx, tafsiliSelect+" WHERE t.tenant_id = $1 AND t.id = $2", tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrNotFound
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return t, nil
}

// nextCode — کد بعدی:
//   - نوع‌دار: دو رقم نوع + پنج رقم سریال (مثل ۱۱۰۰۰۰۳)
//   - وابسته: سریال هفت‌رقمی داخل همان معین (مثل ۰۰۰۰۰۱۰)
//
// nextCode — تابع SQL next_tafsili_code تنها منبع الگوریتم کد است (ساخت
// پیش‌فرض‌ها در SQL هم همان را صدا می‌زند)
func (r *tafsiliRepo) nextCode(ctx context.Context, tx pgx.Tx, in *domain.CreateTafsiliInput) (string, error) {
	var code *string
	if err := tx.QueryRow(ctx, `SELECT next_tafsili_code($1, $2, $3)`, in.TenantID, in.TypeID, in.MoenID).Scan(&code); err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	if code == nil {
		return "", apperror.New("TAFSILI_CODE_EXHAUSTED", "ظرفیت کد این نوع تفصیلی پر شده است", 409)
	}
	return *code, nil
}

func (r *tafsiliRepo) Create(ctx context.Context, in *domain.CreateTafsiliInput) (*domain.Tafsili, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := r.CreateTx(ctx, tx, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return r.GetByID(ctx, in.TenantID, id)
}

// CreateTx — ساخت تفصیلی داخل تراکنش فراخوان (مثلاً ساخت مشتری)، تا موجودیت
// و تفصیلی‌اش با هم commit یا با هم rollback شوند. کد بعدی با قفل advisory
// داخل همان تراکنش گرفته می‌شود تا دو ثبت هم‌زمان یک کد نگیرند.
func (r *tafsiliRepo) CreateTx(ctx context.Context, tx pgx.Tx, in *domain.CreateTafsiliInput) (uuid.UUID, error) {
	if (in.TypeID == domain.TafsiliTypeDependent) != (in.MoenID != nil) {
		return uuid.Nil, errTafsiliScope
	}
	if in.MoenID != nil {
		if err := ensureMoen(ctx, tx, in.TenantID, *in.MoenID); err != nil {
			return uuid.Nil, err
		}
	}
	lockKey := in.TenantID.String() + fmt.Sprint(in.TypeID)
	if in.MoenID != nil {
		lockKey = in.MoenID.String()
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "tafsili:"+lockKey); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		var err error
		if code, err = r.nextCode(ctx, tx, in); err != nil {
			return uuid.Nil, err
		}
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO tafsili_accounts (tenant_id, type_id, moen_id, code, name, rsv)
		VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		in.TenantID, in.TypeID, in.MoenID, code, strings.TrimSpace(in.Name), in.Rsv).Scan(&id)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) {
			switch pe.Code {
			case "23505":
				return uuid.Nil, errTafsiliCodeTaken
			case "23514":
				return uuid.Nil, apperror.New("TAFSILI_INVALID", "کد تفصیلی باید هفت رقم باشد", 400)
			}
		}
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	return id, nil
}

func (r *tafsiliRepo) Update(ctx context.Context, tenantID, id uuid.UUID, name string, isActive bool) (*domain.Tafsili, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE tafsili_accounts SET name = $3, is_active = $4, updated_at = NOW()
		 WHERE tenant_id = $1 AND id = $2`, tenantID, id, strings.TrimSpace(name), isActive)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, apperror.ErrNotFound
	}
	return r.GetByID(ctx, tenantID, id)
}

func (r *tafsiliRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM tafsili_accounts WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23503" {
			return errTafsiliInUse
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() == 0 {
		return apperror.ErrNotFound
	}
	return nil
}

func (r *tafsiliRepo) MoenTypes(ctx context.Context, tenantID, moenID uuid.UUID) ([]int16, error) {
	rows, err := r.db.Query(ctx,
		`SELECT type_id FROM moen_tafsili_types WHERE tenant_id = $1 AND moen_id = $2 ORDER BY type_id`,
		tenantID, moenID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []int16{}
	for rows.Next() {
		var t int16
		if err := rows.Scan(&t); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *tafsiliRepo) SetMoenTypes(ctx context.Context, tenantID, moenID uuid.UUID, types []int16) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := ensureMoen(ctx, tx, tenantID, moenID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM moen_tafsili_types WHERE tenant_id = $1 AND moen_id = $2`, tenantID, moenID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for _, t := range types {
		if t == domain.TafsiliTypeDependent {
			continue // «وابسته به معین» نوع مجاز نیست؛ همیشه در دسترس است
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO moen_tafsili_types (tenant_id, moen_id, type_id) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, tenantID, moenID, t); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// SetMoenTypesTx — انواع تفصیلی مجاز معین در تراکنش فراخوان (ورود گروهی اتمی)
func (r *tafsiliRepo) SetMoenTypesTx(ctx context.Context, tx pgx.Tx, tenantID, moenID uuid.UUID, types []int16) error {
	if _, err := tx.Exec(ctx, `DELETE FROM moen_tafsili_types WHERE tenant_id = $1 AND moen_id = $2`, tenantID, moenID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	for _, t := range types {
		if t == domain.TafsiliTypeDependent {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO moen_tafsili_types (tenant_id, moen_id, type_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			tenantID, moenID, t); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return nil
}

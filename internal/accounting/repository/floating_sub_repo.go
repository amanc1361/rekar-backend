package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type floatingSubRepo struct{ db *pgxpool.Pool }

func NewFloatingSubRepo(db *pgxpool.Pool) domain.FloatingSubRepository {
	return &floatingSubRepo{db: db}
}

const subSelectCols = `id, tenant_id, dimension_type_id, code, name, COALESCE(description,''),
	is_active, parent_id, COALESCE(level, 0), COALESCE(path, code), metadata, created_at, updated_at`

func scanFloatingSub(row pgx.Row) (*domain.FloatingSub, error) {
	s := &domain.FloatingSub{}
	var meta []byte
	err := row.Scan(
		&s.ID, &s.TenantID, &s.DimensionTypeID,
		&s.Code, &s.Name, &s.Description,
		&s.IsActive, &s.ParentID, &s.Level, &s.Path,
		&meta, &s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	s.Metadata = parseJSONMap(meta)
	return s, nil
}

func (r *floatingSubRepo) Create(ctx context.Context, in *domain.CreateFloatingSubInput) (*domain.FloatingSub, error) {
	// محاسبه level و path بر اساس parent
	level := 0
	path := in.Code
	if in.ParentID != nil {
		var pLevel int
		var pPath string
		if err := r.db.QueryRow(ctx,
			`SELECT COALESCE(level,0), COALESCE(path,code) FROM floating_subs WHERE id=$1 AND tenant_id=$2`,
			*in.ParentID, in.TenantID).Scan(&pLevel, &pPath); err != nil {
			return nil, apperror.New("PARENT_NOT_FOUND", "تفصیلی والد یافت نشد", 404)
		}
		level = pLevel + 1
		path = pPath + "/" + in.Code
	}

	row := r.db.QueryRow(ctx, `
		INSERT INTO floating_subs (tenant_id, dimension_type_id, code, name, description, parent_id, level, path, metadata)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		RETURNING `+subSelectCols,
		in.TenantID, in.DimensionTypeID, in.Code, in.Name, in.Description,
		in.ParentID, level, path, jsonbMap(in.Metadata))
	s, err := scanFloatingSub(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("FLOATING_SUB_CODE_DUPLICATE",
				"تفصیلی با این کد قبلاً در این نوع ثبت شده است", 409)
		}
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create floating sub: %w", err))
	}
	return s, nil
}

func (r *floatingSubRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.FloatingSub, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+subSelectCols+` FROM floating_subs WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	s, err := scanFloatingSub(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("FLOATING_SUB_NOT_FOUND", "تفصیلی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *floatingSubRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateFloatingSubInput) (*domain.FloatingSub, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE floating_subs SET
			name = COALESCE(NULLIF($1,''), name),
			description = COALESCE(NULLIF($2,''), description),
			is_active = $3,
			metadata = $4,
			updated_at = NOW()
		WHERE id=$5 AND tenant_id=$6
		RETURNING `+subSelectCols,
		in.Name, in.Description, in.IsActive, jsonbMap(in.Metadata), id, tenantID)
	s, err := scanFloatingSub(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("FLOATING_SUB_NOT_FOUND", "تفصیلی یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *floatingSubRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM floating_subs WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("FLOATING_SUB_NOT_FOUND", "تفصیلی یافت نشد", 404)
	}
	return nil
}

func (r *floatingSubRepo) List(
	ctx context.Context, tenantID, dimensionTypeID uuid.UUID, page, perPage int, search string,
) ([]*domain.FloatingSub, int64, error) {
	args := []any{tenantID}
	where := []string{"tenant_id = $1"}
	i := 2
	if dimensionTypeID != uuid.Nil {
		where = append(where, fmt.Sprintf("dimension_type_id = $%d", i))
		args = append(args, dimensionTypeID)
		i++
	}
	if search != "" {
		where = append(where, fmt.Sprintf("(name ILIKE $%d OR code ILIKE $%d)", i, i))
		args = append(args, "%"+search+"%")
		i++
	}
	whereClause := strings.Join(where, " AND ")

	var total int64
	err := r.db.QueryRow(ctx,
		"SELECT COUNT(*) FROM floating_subs WHERE "+whereClause, args...).Scan(&total)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	args = append(args, perPage, (page-1)*perPage)
	q := "SELECT " + subSelectCols + " FROM floating_subs WHERE " + whereClause +
		fmt.Sprintf(" ORDER BY code LIMIT $%d OFFSET $%d", i, i+1)
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	results := []*domain.FloatingSub{}
	for rows.Next() {
		s, err := scanFloatingSub(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, s)
	}
	return results, total, nil
}

func (r *floatingSubRepo) HasJournalUsage(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM journal_line_dimensions jld
		JOIN journal_lines jl ON jl.id = jld.line_id
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE jld.floating_sub_id=$1 AND je.tenant_id=$2 LIMIT 1`,
		id, tenantID).Scan(&n)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return n > 0, nil
}

// NextSubCode — کد ترتیبی ۴ رقمی بعدی در سطح dimension_type
func (r *floatingSubRepo) NextSubCode(
	ctx context.Context, tenantID, dimensionTypeID uuid.UUID,
) (string, error) {
	var maxCode string
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(code), '')
		FROM floating_subs
		WHERE tenant_id=$1 AND dimension_type_id=$2
		  AND code ~ '^[0-9]+$'`,
		tenantID, dimensionTypeID,
	).Scan(&maxCode)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	next := 1
	if maxCode != "" {
		n := 0
		for _, c := range maxCode {
			if c < '0' || c > '9' {
				n = 0
				break
			}
			n = n*10 + int(c-'0')
		}
		next = n + 1
	}
	return fmt.Sprintf("%04d", next), nil
}

// ListChildren — فرزندان مستقیم یک تفصیلی
func (r *floatingSubRepo) ListChildren(
	ctx context.Context, tenantID, parentID uuid.UUID,
) ([]*domain.FloatingSub, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+subSelectCols+` FROM floating_subs
		 WHERE tenant_id=$1 AND parent_id=$2 ORDER BY code`,
		tenantID, parentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.FloatingSub{}
	for rows.Next() {
		s, err := scanFloatingSub(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, nil
}

// ListDescendants — همه فرزندان مستقیم و غیرمستقیم (با path)
func (r *floatingSubRepo) ListDescendants(
	ctx context.Context, tenantID, parentID uuid.UUID,
) ([]*domain.FloatingSub, error) {
	// ابتدا path والد را بگیر
	var parentPath string
	if err := r.db.QueryRow(ctx,
		`SELECT COALESCE(path, code) FROM floating_subs WHERE id=$1 AND tenant_id=$2`,
		parentID, tenantID).Scan(&parentPath); err != nil {
		return nil, apperror.New("PARENT_NOT_FOUND", "تفصیلی والد یافت نشد", 404)
	}
	// همه با path شروع‌شده با parentPath/
	rows, err := r.db.Query(ctx,
		`SELECT `+subSelectCols+` FROM floating_subs
		 WHERE tenant_id=$1 AND path LIKE $2 ORDER BY path`,
		tenantID, parentPath+"/%")
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	result := []*domain.FloatingSub{}
	for rows.Next() {
		s, err := scanFloatingSub(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result = append(result, s)
	}
	return result, nil
}

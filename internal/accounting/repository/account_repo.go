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

type accountRepo struct{ db *pgxpool.Pool }

func NewAccountRepo(db *pgxpool.Pool) domain.AccountRepository {
	return &accountRepo{db: db}
}

const accountSelectCols = `
	id, tenant_id, parent_id, code, name, COALESCE(description,''),
	account_type, nature, level, path, is_postable, is_system, is_active,
	COALESCE(is_cash, FALSE), COALESCE(cash_flow_category, 'none'),
	required_dimensions, allowed_dimensions, currency_code, metadata,
	created_at, updated_at, atr, rsv
`

func (r *accountRepo) scanAccount(row pgx.Row) (*domain.LedgerAccount, error) {
	a := &domain.LedgerAccount{}
	var reqDims, allDims, meta []byte
	err := row.Scan(
		&a.ID, &a.TenantID, &a.ParentID, &a.Code, &a.Name, &a.Description,
		&a.AccountType, &a.Nature, &a.Level, &a.Path, &a.IsPostable, &a.IsSystem, &a.IsActive,
		&a.IsCash, &a.CashFlowCategory,
		&reqDims, &allDims, &a.CurrencyCode, &meta,
		&a.CreatedAt, &a.UpdatedAt, &a.Atr, &a.Rsv,
	)
	if err != nil {
		return nil, err
	}
	a.RequiredDimensions = parseStringArray(reqDims)
	a.AllowedDimensions = parseStringArray(allDims)
	a.Metadata = parseJSONMap(meta)
	return a, nil
}

// computePath ساخت path با ترکیب parent.path/code
func computeAccountPath(parentPath, code string) string {
	if parentPath == "" {
		return code
	}
	return parentPath + "/" + code
}

func (r *accountRepo) Create(ctx context.Context, in *domain.CreateAccountInput) (*domain.LedgerAccount, error) {
	return r.create(ctx, r.db, in)
}

// CreateTx — همان Create در تراکنش فراخوان (ورود گروهی اتمی)
func (r *accountRepo) CreateTx(ctx context.Context, tx pgx.Tx, in *domain.CreateAccountInput) (*domain.LedgerAccount, error) {
	return r.create(ctx, tx, in)
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *accountRepo) create(ctx context.Context, q rowQuerier, in *domain.CreateAccountInput) (*domain.LedgerAccount, error) {
	level := 0
	path := in.Code

	if in.ParentID != nil {
		var parentLevel int
		var parentPath string
		err := q.QueryRow(ctx,
			`SELECT level, path FROM ledger_accounts WHERE id=$1 AND tenant_id=$2`,
			*in.ParentID, in.TenantID,
		).Scan(&parentLevel, &parentPath)
		if err != nil {
			return nil, apperror.New("PARENT_NOT_FOUND", "حساب والد یافت نشد", 400)
		}
		level = parentLevel + 1
		path = computeAccountPath(parentPath, in.Code)
	}

	row := q.QueryRow(ctx, `
		INSERT INTO ledger_accounts (
			tenant_id, parent_id, code, name, description,
			account_type, nature, level, path, is_postable, is_system, is_active,
			required_dimensions, allowed_dimensions, currency_code, metadata, atr, rsv
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,true,$12,$13,$14,$15,$16,$17)
		RETURNING `+accountSelectCols,
		in.TenantID, in.ParentID, in.Code, in.Name, in.Description,
		in.AccountType, in.Nature, level, path, in.IsPostable, in.IsSystem,
		jsonbStringArray(in.RequiredDimensions), jsonbStringArray(in.AllowedDimensions),
		in.CurrencyCode, jsonbMap(nil), in.Atr, in.Rsv,
	)

	acc, err := r.scanAccount(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return nil, apperror.New("ACCOUNT_CODE_DUPLICATE",
				"حسابی با این کد از قبل وجود دارد", 409)
		}
		return nil, apperror.ErrInternal.Wrap(fmt.Errorf("create account: %w", err))
	}
	return acc, nil
}

func (r *accountRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.LedgerAccount, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+accountSelectCols+` FROM ledger_accounts WHERE id=$1 AND tenant_id=$2`,
		id, tenantID)
	acc, err := r.scanAccount(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ACCOUNT_NOT_FOUND", "حساب یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return acc, nil
}

func (r *accountRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.LedgerAccount, error) {
	row := r.db.QueryRow(ctx,
		`SELECT `+accountSelectCols+` FROM ledger_accounts WHERE code=$1 AND tenant_id=$2`,
		code, tenantID)
	acc, err := r.scanAccount(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ACCOUNT_NOT_FOUND", "حساب یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return acc, nil
}

func (r *accountRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAccountInput) (*domain.LedgerAccount, error) {
	row := r.db.QueryRow(ctx, `
		UPDATE ledger_accounts SET
			name = COALESCE(NULLIF($1,''), name),
			description = COALESCE(NULLIF($2,''), description),
			is_active = $3,
			required_dimensions = $4,
			allowed_dimensions = $5,
			atr = COALESCE($8, atr),
			updated_at = NOW()
		WHERE id=$6 AND tenant_id=$7
		RETURNING `+accountSelectCols,
		in.Name, in.Description, in.IsActive,
		jsonbStringArray(in.RequiredDimensions), jsonbStringArray(in.AllowedDimensions),
		id, tenantID, in.Atr)
	acc, err := r.scanAccount(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ACCOUNT_NOT_FOUND", "حساب یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return acc, nil
}

func (r *accountRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	cmd, err := r.db.Exec(ctx,
		`DELETE FROM ledger_accounts WHERE id=$1 AND tenant_id=$2`, id, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if cmd.RowsAffected() == 0 {
		return apperror.New("ACCOUNT_NOT_FOUND", "حساب یافت نشد", 404)
	}
	return nil
}

func (r *accountRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.AccountFilter) ([]*domain.LedgerAccount, error) {
	args := []any{tenantID}
	where := []string{"tenant_id = $1"}
	i := 2

	if filter.ParentID != nil {
		where = append(where, fmt.Sprintf("parent_id = $%d", i))
		args = append(args, *filter.ParentID)
		i++
	}
	if filter.AccountType != nil {
		where = append(where, fmt.Sprintf("account_type = $%d", i))
		args = append(args, *filter.AccountType)
		i++
	}
	if filter.IsPostable != nil {
		where = append(where, fmt.Sprintf("is_postable = $%d", i))
		args = append(args, *filter.IsPostable)
		i++
	}
	if filter.IsActive != nil {
		where = append(where, fmt.Sprintf("is_active = $%d", i))
		args = append(args, *filter.IsActive)
		i++
	}
	if filter.Level != nil {
		where = append(where, fmt.Sprintf("level = $%d", i))
		args = append(args, *filter.Level)
		i++
	}
	if filter.SearchQuery != "" {
		where = append(where, fmt.Sprintf("(name ILIKE $%d OR code ILIKE $%d)", i, i))
		args = append(args, "%"+filter.SearchQuery+"%")
		i++
	}

	q := `SELECT ` + accountSelectCols + ` FROM ledger_accounts WHERE ` +
		strings.Join(where, " AND ") + ` ORDER BY code`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	results := []*domain.LedgerAccount{}
	for rows.Next() {
		acc, err := r.scanAccount(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, acc)
	}
	return results, nil
}

func (r *accountRepo) GetTree(ctx context.Context, tenantID uuid.UUID) ([]*domain.LedgerAccount, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+accountSelectCols+` FROM ledger_accounts WHERE tenant_id=$1 ORDER BY level, code`,
		tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	results := []*domain.LedgerAccount{}
	for rows.Next() {
		acc, err := r.scanAccount(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, acc)
	}
	return results, nil
}

func (r *accountRepo) Search(ctx context.Context, tenantID uuid.UUID, query string, level *int, limit int) ([]*domain.LedgerAccount, error) {
	q := strings.TrimSpace(query)
	rows, err := r.db.Query(ctx,
		`SELECT `+accountSelectCols+` FROM ledger_accounts
		 WHERE tenant_id=$1 AND is_active=true
		   AND ($2 = '' OR code ILIKE $2 || '%' OR name ILIKE '%' || $2 || '%')
		   AND ($4::int IS NULL OR level=$4)
		 ORDER BY
		   CASE WHEN code = $2 THEN 0
		        WHEN code ILIKE $2 || '%' THEN 1
		        WHEN name ILIKE $2 || '%' THEN 2
		        ELSE 3 END,
		   code
		 LIMIT $3`,
		tenantID, q, limit, level)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	results := []*domain.LedgerAccount{}
	for rows.Next() {
		acc, err := r.scanAccount(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		results = append(results, acc)
	}
	return results, nil
}

func (r *accountRepo) HasChildren(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM ledger_accounts WHERE parent_id=$1 AND tenant_id=$2 LIMIT 1`,
		id, tenantID).Scan(&n)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return n > 0, nil
}

func (r *accountRepo) HasJournalLines(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		WHERE jl.account_id=$1 AND je.tenant_id=$2
		LIMIT 1`, id, tenantID).Scan(&n)
	if err != nil {
		return false, apperror.ErrInternal.Wrap(err)
	}
	return n > 0, nil
}

// NextChildCode — کد بعدی زیر یک والد در کدینگ چهارسطحی:
//
//	گروه (۱ رقم) → کل  = کد گروه + دو رقم  (مثل ۱ → ۱۰۱، ۱۰۲)
//	کل  (۳ رقم) → معین = کد کل + دو رقم    (مثل ۱۰۱ → ۱۰۱۰۱، ۱۰۱۰۲)
//
// گروه‌ها ثابت‌اند و والد ندارند؛ زیر معین هم سرفصلی ساخته نمی‌شود
// (سطح چهارم، تفصیلی، موجودیت جداست).
func (r *accountRepo) NextChildCode(
	ctx context.Context, tenantID uuid.UUID, parentID *uuid.UUID,
) (string, error) {
	if parentID == nil {
		return "", apperror.New("GROUPS_FIXED", "گروه‌های حساب ثابت‌اند و گروه جدید تعریف نمی‌شود", 400)
	}
	var parentCode string
	var parentLevel int
	err := r.db.QueryRow(ctx,
		`SELECT code, level FROM ledger_accounts WHERE id = $1 AND tenant_id = $2`,
		*parentID, tenantID).Scan(&parentCode, &parentLevel)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperror.New("PARENT_NOT_FOUND", "حساب والد یافت نشد", 400)
	}
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	if parentLevel > 1 {
		return "", apperror.New("MOEN_HAS_NO_CHILDREN", "زیر معین سرفصلی ساخته نمی‌شود؛ تفصیلی را از بخش تفصیلی تعریف کنید", 400)
	}
	var maxCode *string
	if err := r.db.QueryRow(ctx,
		`SELECT MAX(code) FROM ledger_accounts WHERE tenant_id = $1 AND parent_id = $2 AND length(code) = $3`,
		tenantID, *parentID, len(parentCode)+2).Scan(&maxCode); err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	next := 1
	if maxCode != nil {
		var n int
		fmt.Sscanf((*maxCode)[len(parentCode):], "%d", &n)
		next = n + 1
	}
	if next > 99 {
		return "", apperror.New("CODE_EXHAUSTED", "ظرفیت ۹۹ زیرحساب این سرفصل پر شده است", 409)
	}
	return fmt.Sprintf("%s%02d", parentCode, next), nil
}

// SeedDefaultChart — کدینگ پیش‌فرض از تنها منبعش: تابع SQL.
// تریگر ثبت شرکت، onboarding و دکمه‌ی «بارگذاری سرفصل‌های پیش‌فرض» همه
// از همین مسیر می‌آیند تا دو کدینگ متفاوت هیچ‌وقت کنار هم ساخته نشوند.
func (r *accountRepo) SeedDefaultChart(ctx context.Context, tenantID uuid.UUID) (int, error) {
	var n int
	if err := r.db.QueryRow(ctx, `SELECT seed_default_chart_of_accounts($1)`, tenantID).Scan(&n); err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	return n, nil
}

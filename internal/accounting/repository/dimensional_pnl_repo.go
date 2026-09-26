package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// DimensionalPnLRepo — repository ویژه برای گزارش‌های P&L به تفکیک بُعد
type DimensionalPnLRepo struct {
	db *pgxpool.Pool
}

func NewDimensionalPnLRepo(db *pgxpool.Pool) *DimensionalPnLRepo {
	return &DimensionalPnLRepo{db: db}
}

// AccountDimSum — مجموع debit/credit برای ترکیب (account, dimension)
type AccountDimSum struct {
	FloatingSubID   uuid.UUID
	FloatingSubCode string
	FloatingSubName string
	AccountID       uuid.UUID
	AccountCode     string
	AccountName     string
	AccountType     domain.AccountType
	TotalDebit      decimal.Decimal
	TotalCredit     decimal.Decimal
}

// SumByDimensionAndAccount — برای دوره خاص، مجموع debit/credit هر (sub, account)
// در نوع dimension مشخص (مثلاً همه پروژه‌ها یا همه مراکز هزینه)
//
// مفید برای: گزارش سود/زیان به تفکیک پروژه
func (r *DimensionalPnLRepo) SumByDimensionAndAccount(
	ctx context.Context,
	tenantID, fyID, dimensionTypeID uuid.UUID,
	fromDate, toDate string,
	accountTypes []domain.AccountType,
) ([]*AccountDimSum, error) {
	// ساخت IN clause برای account types
	typeParams := []any{}
	typePlaceholders := []string{}
	for i, t := range accountTypes {
		typeParams = append(typeParams, string(t))
		typePlaceholders = append(typePlaceholders, fmt.Sprintf("$%d", 6+i))
	}
	typeIn := strings.Join(typePlaceholders, ",")
	if typeIn == "" {
		typeIn = "''" // نتیجه خالی
	}

	args := []any{tenantID, fyID, dimensionTypeID, fromDate, toDate}
	args = append(args, typeParams...)

	q := fmt.Sprintf(`
		SELECT
			fs.id, fs.code, fs.name,
			a.id, a.code, a.name, a.account_type,
			COALESCE(SUM(jl.debit), 0) AS total_debit,
			COALESCE(SUM(jl.credit), 0) AS total_credit
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN ledger_accounts a ON a.id = jl.account_id
		JOIN journal_line_dimensions jld ON jld.line_id = jl.id
		JOIN floating_subs fs ON fs.id = jld.floating_sub_id
		WHERE je.tenant_id = $1
		  AND je.fiscal_year_id = $2
		  AND jld.dimension_type_id = $3
		  AND je.entry_date BETWEEN $4 AND $5
		  AND je.status = 'final'
		  AND je.deleted_at IS NULL
		  AND a.account_type IN (%s)
		GROUP BY fs.id, fs.code, fs.name, a.id, a.code, a.name, a.account_type
		ORDER BY fs.code, a.code
	`, typeIn)

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := []*AccountDimSum{}
	for rows.Next() {
		s := &AccountDimSum{}
		var accType string
		if err := rows.Scan(
			&s.FloatingSubID, &s.FloatingSubCode, &s.FloatingSubName,
			&s.AccountID, &s.AccountCode, &s.AccountName, &accType,
			&s.TotalDebit, &s.TotalCredit,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		s.AccountType = domain.AccountType(accType)
		result = append(result, s)
	}
	return result, nil
}

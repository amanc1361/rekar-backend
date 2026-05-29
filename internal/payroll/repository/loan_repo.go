package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type LoanRepo struct{ db *pgxpool.Pool }

func NewLoanRepo(db *pgxpool.Pool) *LoanRepo { return &LoanRepo{db: db} }

const loanSelectColumns = `l.id, l.tenant_id, l.employee_id, l.loan_no, l.loan_type,
	l.principal_amount, l.installment_amount, l.installment_count, l.paid_installments,
	l.start_date, l.status, COALESCE(l.notes,''), l.created_at, l.updated_at,
	COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
	COALESCE(e.personnel_code,'')`

const loanJoins = `FROM pay_loans l
	LEFT JOIN pay_employees e ON e.id = l.employee_id`

func scanLoan(row pgx.Row) (*domain.Loan, error) {
	l := &domain.Loan{}
	err := row.Scan(
		&l.ID, &l.TenantID, &l.EmployeeID, &l.LoanNo, &l.LoanType,
		&l.PrincipalAmount, &l.InstallmentAmount, &l.InstallmentCount, &l.PaidInstallments,
		&l.StartDate, &l.Status, &l.Notes, &l.CreatedAt, &l.UpdatedAt,
		&l.EmployeeName, &l.EmployeePersonnelCode,
	)
	if err != nil {
		return nil, err
	}
	l.EmployeeName = strings.TrimSpace(l.EmployeeName)
	return l, nil
}

func (r *LoanRepo) Create(ctx context.Context, l *domain.Loan) error {
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO pay_loans (
			id, tenant_id, employee_id, loan_no, loan_type,
			principal_amount, installment_amount, installment_count, paid_installments,
			start_date, status, notes
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,''))`,
		l.ID, l.TenantID, l.EmployeeID, l.LoanNo, l.LoanType,
		l.PrincipalAmount, l.InstallmentAmount, l.InstallmentCount, l.PaidInstallments,
		l.StartDate, l.Status, l.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("LOAN_NO_TAKEN", "این شماره وام قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *LoanRepo) Update(ctx context.Context, l *domain.Loan) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_loans SET
			loan_type=$3, installment_amount=$4, installment_count=$5,
			start_date=$6, notes=NULLIF($7,''), updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		l.TenantID, l.ID,
		l.LoanType, l.InstallmentAmount, l.InstallmentCount,
		l.StartDate, l.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("LOAN_NOT_FOUND", "وام یافت نشد", 404)
	}
	return nil
}

func (r *LoanRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک: نباید قسطی پرداخت شده باشد
	var paid int
	err := r.db.QueryRow(ctx,
		`SELECT paid_installments FROM pay_loans WHERE tenant_id=$1 AND id=$2`,
		tenantID, id).Scan(&paid)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("LOAN_NOT_FOUND", "وام یافت نشد", 404)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	if paid > 0 {
		return apperror.New("LOAN_HAS_INSTALLMENTS",
			"این وام دارای اقساط پرداختی است — می‌توانید آن را لغو کنید", 409)
	}
	_, err = r.db.Exec(ctx, `DELETE FROM pay_loans WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *LoanRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Loan, error) {
	l, err := scanLoan(r.db.QueryRow(ctx,
		`SELECT `+loanSelectColumns+` `+loanJoins+` WHERE l.tenant_id=$1 AND l.id=$2`,
		tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("LOAN_NOT_FOUND", "وام یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return l, nil
}

func (r *LoanRepo) GetByLoanNo(ctx context.Context, tenantID uuid.UUID, loanNo string) (*domain.Loan, error) {
	l, err := scanLoan(r.db.QueryRow(ctx,
		`SELECT `+loanSelectColumns+` `+loanJoins+` WHERE l.tenant_id=$1 AND l.loan_no=$2`,
		tenantID, loanNo))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return l, nil
}

func (r *LoanRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.LoanListFilter) ([]*domain.Loan, int64, error) {
	args := []any{tenantID}
	conds := []string{"l.tenant_id=$1"}
	if filter.EmployeeID != nil {
		args = append(args, *filter.EmployeeID)
		conds = append(conds, "l.employee_id=$"+itoa(len(args)))
	}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "l.status=$"+itoa(len(args)))
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_loans l LEFT JOIN pay_employees e ON e.id=l.employee_id WHERE `+where,
		args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	per := filter.PerPage
	if per < 1 || per > 200 {
		per = 50
	}
	args = append(args, per, (page-1)*per)
	q := `SELECT ` + loanSelectColumns + ` ` + loanJoins + `
		WHERE ` + where + `
		ORDER BY l.start_date DESC, l.created_at DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Loan, 0)
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, total, nil
}

func (r *LoanRepo) ListActiveByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) ([]*domain.Loan, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+loanSelectColumns+` `+loanJoins+`
		 WHERE l.tenant_id=$1 AND l.employee_id=$2 AND l.status='active'
		 ORDER BY l.start_date`,
		tenantID, employeeID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Loan, 0)
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, l)
	}
	return out, nil
}

// IncrementPaidInstallments — افزایش paid_installments و اتومات تغییر به paid_off اگر کامل شد
func (r *LoanRepo) IncrementPaidInstallments(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_loans SET
			paid_installments = paid_installments + 1,
			status = CASE
				WHEN paid_installments + 1 >= installment_count THEN 'paid_off'::loan_status
				ELSE status
			END,
			updated_at = NOW()
		WHERE tenant_id=$1 AND id=$2 AND status='active'`,
		tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("LOAN_NOT_ACTIVE", "وام فعال نیست یا یافت نشد", 404)
	}
	return nil
}

func (r *LoanRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.LoanStatus) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE pay_loans SET status=$3, updated_at=NOW() WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("LOAN_NOT_FOUND", "وام یافت نشد", 404)
	}
	return nil
}

func (r *LoanRepo) NextLoanNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const prefix = "LN-"
	var maxNum int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(loan_no FROM 4)::int), 0)
		FROM pay_loans
		WHERE tenant_id=$1 AND loan_no ~ '^LN-[0-9]+$'`,
		tenantID).Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxNum+1), nil
}

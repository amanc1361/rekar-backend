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

type EmployeeRepo struct{ db *pgxpool.Pool }

func NewEmployeeRepo(db *pgxpool.Pool) *EmployeeRepo { return &EmployeeRepo{db: db} }

const employeeSelectColumns = `e.id, e.tenant_id, e.personnel_code, e.national_id,
	e.first_name, e.last_name, COALESCE(e.father_name,''),
	e.birth_date, e.gender, e.marital_status,
	e.dependent_count, e.child_count,
	COALESCE(e.phone,''), COALESCE(e.email,''), COALESCE(e.address,''),
	COALESCE(e.bank_name,''), COALESCE(e.bank_account_no,''), COALESCE(e.bank_sheba,''),
	COALESCE(e.insurance_no,''), COALESCE(e.tax_file_no,''),
	e.hire_date, e.termination_date, COALESCE(e.termination_reason,''),
	e.status, e.department_id, e.position_id, COALESCE(e.notes,''),
	e.created_at, e.updated_at,
	COALESCE(d.name,''), COALESCE(p.title,'')`

func scanEmployee(row pgx.Row) (*domain.Employee, error) {
	e := &domain.Employee{}
	err := row.Scan(
		&e.ID, &e.TenantID, &e.PersonnelCode, &e.NationalID,
		&e.FirstName, &e.LastName, &e.FatherName,
		&e.BirthDate, &e.Gender, &e.MaritalStatus,
		&e.DependentCount, &e.ChildCount,
		&e.Phone, &e.Email, &e.Address,
		&e.BankName, &e.BankAccountNo, &e.BankSheba,
		&e.InsuranceNo, &e.TaxFileNo,
		&e.HireDate, &e.TerminationDate, &e.TerminationReason,
		&e.Status, &e.DepartmentID, &e.PositionID, &e.Notes,
		&e.CreatedAt, &e.UpdatedAt,
		&e.DepartmentName, &e.PositionTitle,
	)
	if err != nil {
		return nil, err
	}
	e.FullName = strings.TrimSpace(e.FirstName + " " + e.LastName)
	return e, nil
}

const employeeJoins = `FROM pay_employees e
	LEFT JOIN pay_departments d ON d.id = e.department_id
	LEFT JOIN pay_positions p ON p.id = e.position_id`

func (r *EmployeeRepo) Create(ctx context.Context, e *domain.Employee) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO pay_employees (
			id, tenant_id, personnel_code, national_id,
			first_name, last_name, father_name,
			birth_date, gender, marital_status,
			dependent_count, child_count,
			phone, email, address,
			bank_name, bank_account_no, bank_sheba,
			insurance_no, tax_file_no,
			hire_date, status, department_id, position_id, notes
		) VALUES (
			$1,$2,$3,$4,$5,$6,NULLIF($7,''),$8,$9,$10,$11,$12,
			NULLIF($13,''),NULLIF($14,''),NULLIF($15,''),
			NULLIF($16,''),NULLIF($17,''),NULLIF($18,''),
			NULLIF($19,''),NULLIF($20,''),
			$21,$22,$23,$24,NULLIF($25,'')
		)`,
		e.ID, e.TenantID, e.PersonnelCode, e.NationalID,
		e.FirstName, e.LastName, e.FatherName,
		e.BirthDate, e.Gender, e.MaritalStatus,
		e.DependentCount, e.ChildCount,
		e.Phone, e.Email, e.Address,
		e.BankName, e.BankAccountNo, e.BankSheba,
		e.InsuranceNo, e.TaxFileNo,
		e.HireDate, e.Status, e.DepartmentID, e.PositionID, e.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "personnel_code") {
			return apperror.New("CODE_TAKEN", "کد پرسنلی تکراری است", 409)
		}
		if strings.Contains(err.Error(), "national_id") {
			return apperror.New("NATIONAL_ID_TAKEN", "این کد ملی قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *EmployeeRepo) Update(ctx context.Context, e *domain.Employee) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_employees SET
			first_name=$3, last_name=$4, father_name=NULLIF($5,''),
			birth_date=$6, gender=$7, marital_status=$8,
			dependent_count=$9, child_count=$10,
			phone=NULLIF($11,''), email=NULLIF($12,''), address=NULLIF($13,''),
			bank_name=NULLIF($14,''), bank_account_no=NULLIF($15,''), bank_sheba=NULLIF($16,''),
			insurance_no=NULLIF($17,''), tax_file_no=NULLIF($18,''),
			department_id=$19, position_id=$20, notes=NULLIF($21,''),
			updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		e.TenantID, e.ID,
		e.FirstName, e.LastName, e.FatherName,
		e.BirthDate, e.Gender, e.MaritalStatus,
		e.DependentCount, e.ChildCount,
		e.Phone, e.Email, e.Address,
		e.BankName, e.BankAccountNo, e.BankSheba,
		e.InsuranceNo, e.TaxFileNo,
		e.DepartmentID, e.PositionID, e.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("EMPLOYEE_NOT_FOUND", "پرسنل یافت نشد", 404)
	}
	return nil
}

func (r *EmployeeRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.EmployeeStatus) error {
	ct, err := r.db.Exec(ctx,
		`UPDATE pay_employees SET status=$3, updated_at=NOW() WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, status)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("EMPLOYEE_NOT_FOUND", "پرسنل یافت نشد", 404)
	}
	return nil
}

func (r *EmployeeRepo) Terminate(ctx context.Context, tenantID, id uuid.UUID, in domain.TerminateEmployeeInput) error {
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_employees SET
			status='terminated',
			termination_date=$3,
			termination_reason=NULLIF($4,''),
			updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		tenantID, id, in.TerminationDate, in.TerminationReason)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("EMPLOYEE_NOT_FOUND", "پرسنل یافت نشد", 404)
	}
	return nil
}

func (r *EmployeeRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک اگر فیش حقوقی دارد، حذف نمی‌شود
	var count int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_slips WHERE tenant_id=$1 AND employee_id=$2`,
		tenantID, id).Scan(&count); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if count > 0 {
		return apperror.New("EMPLOYEE_HAS_SLIPS",
			"این پرسنل فیش حقوقی دارد و قابل حذف نیست. می‌توانید آن را غیرفعال یا اخراج‌شده ثبت کنید.", 409)
	}
	ct, err := r.db.Exec(ctx, `DELETE FROM pay_employees WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("EMPLOYEE_NOT_FOUND", "پرسنل یافت نشد", 404)
	}
	return nil
}

func (r *EmployeeRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Employee, error) {
	e, err := scanEmployee(r.db.QueryRow(ctx,
		`SELECT `+employeeSelectColumns+` `+employeeJoins+` WHERE e.tenant_id=$1 AND e.id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("EMPLOYEE_NOT_FOUND", "پرسنل یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return e, nil
}

func (r *EmployeeRepo) GetByPersonnelCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.Employee, error) {
	e, err := scanEmployee(r.db.QueryRow(ctx,
		`SELECT `+employeeSelectColumns+` `+employeeJoins+` WHERE e.tenant_id=$1 AND e.personnel_code=$2`, tenantID, code))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return e, nil
}

func (r *EmployeeRepo) GetByNationalID(ctx context.Context, tenantID uuid.UUID, nationalID string) (*domain.Employee, error) {
	e, err := scanEmployee(r.db.QueryRow(ctx,
		`SELECT `+employeeSelectColumns+` `+employeeJoins+` WHERE e.tenant_id=$1 AND e.national_id=$2`, tenantID, nationalID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return e, nil
}

func (r *EmployeeRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.EmployeeListFilter) ([]*domain.Employee, int64, error) {
	args := []any{tenantID}
	conds := []string{"e.tenant_id = $1"}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "e.status = $"+itoa(len(args)))
	}
	if filter.DepartmentID != nil {
		args = append(args, *filter.DepartmentID)
		conds = append(conds, "e.department_id = $"+itoa(len(args)))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(e.personnel_code ILIKE $"+i+" OR e.national_id ILIKE $"+i+" OR e.first_name ILIKE $"+i+" OR e.last_name ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_employees e WHERE `+where, args...).Scan(&total); err != nil {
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
	q := `SELECT ` + employeeSelectColumns + ` ` + employeeJoins + `
		WHERE ` + where + `
		ORDER BY e.personnel_code
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.Employee, 0)
	for rows.Next() {
		e, err := scanEmployee(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, e)
	}
	return out, total, nil
}

// NextPersonnelCode — تولید کد پرسنلی به فرمت EMP-NNNN
func (r *EmployeeRepo) NextPersonnelCode(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const prefix = "EMP-"
	var maxNum int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(personnel_code FROM 5)::int), 0)
		FROM pay_employees
		WHERE tenant_id=$1 AND personnel_code ~ '^EMP-[0-9]+$'`,
		tenantID).Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxNum+1), nil
}

// helper itoa برای ساخت placeholder های SQL
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	digits := []byte{}
	for n := i; n > 0; n /= 10 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
	}
	return string(digits)
}

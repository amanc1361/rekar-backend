package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type ContractRepo struct{ db *pgxpool.Pool }

func NewContractRepo(db *pgxpool.Pool) *ContractRepo { return &ContractRepo{db: db} }

const contractSelectColumns = `c.id, c.tenant_id, c.employee_id, c.contract_no, c.contract_type,
	c.position_id, c.start_date, c.end_date,
	c.working_days_per_month, c.working_hours_per_day,
	c.base_salary, c.housing_allowance, c.food_allowance,
	c.child_allowance_per_child, c.transportation_allowance, c.other_allowances,
	c.insurance_includes, c.tax_includes, c.is_active,
	COALESCE(c.notes,''), c.created_at, c.updated_at,
	COALESCE(e.first_name,'') || ' ' || COALESCE(e.last_name,''),
	COALESCE(e.personnel_code,''),
	COALESCE(p.title,'')`

func scanContract(row pgx.Row) (*domain.EmploymentContract, error) {
	c := &domain.EmploymentContract{}
	var otherJSON []byte
	err := row.Scan(
		&c.ID, &c.TenantID, &c.EmployeeID, &c.ContractNo, &c.ContractType,
		&c.PositionID, &c.StartDate, &c.EndDate,
		&c.WorkingDaysPerMonth, &c.WorkingHoursPerDay,
		&c.BaseSalary, &c.HousingAllowance, &c.FoodAllowance,
		&c.ChildAllowancePerChild, &c.TransportationAllowance, &otherJSON,
		&c.InsuranceIncludes, &c.TaxIncludes, &c.IsActive,
		&c.Notes, &c.CreatedAt, &c.UpdatedAt,
		&c.EmployeeName, &c.EmployeePersonnelCode, &c.PositionTitle,
	)
	if err != nil {
		return nil, err
	}
	c.EmployeeName = strings.TrimSpace(c.EmployeeName)
	if len(otherJSON) > 0 {
		_ = json.Unmarshal(otherJSON, &c.OtherAllowances)
	}
	if c.OtherAllowances == nil {
		c.OtherAllowances = []domain.OtherAllowance{}
	}
	return c, nil
}

const contractJoins = `FROM pay_contracts c
	LEFT JOIN pay_employees e ON e.id = c.employee_id
	LEFT JOIN pay_positions p ON p.id = c.position_id`

func (r *ContractRepo) Create(ctx context.Context, c *domain.EmploymentContract) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	otherJSON, _ := json.Marshal(c.OtherAllowances)
	if len(otherJSON) == 0 {
		otherJSON = []byte("[]")
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO pay_contracts (
			id, tenant_id, employee_id, contract_no, contract_type, position_id,
			start_date, end_date, working_days_per_month, working_hours_per_day,
			base_salary, housing_allowance, food_allowance,
			child_allowance_per_child, transportation_allowance, other_allowances,
			insurance_includes, tax_includes, is_active, notes
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,NULLIF($20,'')
		)`,
		c.ID, c.TenantID, c.EmployeeID, c.ContractNo, c.ContractType, c.PositionID,
		c.StartDate, c.EndDate, c.WorkingDaysPerMonth, c.WorkingHoursPerDay,
		c.BaseSalary, c.HousingAllowance, c.FoodAllowance,
		c.ChildAllowancePerChild, c.TransportationAllowance, otherJSON,
		c.InsuranceIncludes, c.TaxIncludes, c.IsActive, c.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") && strings.Contains(err.Error(), "contract_no") {
			return apperror.New("CONTRACT_NO_TAKEN", "این شماره حکم قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *ContractRepo) Update(ctx context.Context, c *domain.EmploymentContract) error {
	otherJSON, _ := json.Marshal(c.OtherAllowances)
	if len(otherJSON) == 0 {
		otherJSON = []byte("[]")
	}
	ct, err := r.db.Exec(ctx, `
		UPDATE pay_contracts SET
			contract_type=$3, position_id=$4,
			start_date=$5, end_date=$6,
			working_days_per_month=$7, working_hours_per_day=$8,
			base_salary=$9, housing_allowance=$10, food_allowance=$11,
			child_allowance_per_child=$12, transportation_allowance=$13, other_allowances=$14,
			insurance_includes=$15, tax_includes=$16, is_active=$17,
			notes=NULLIF($18,''), updated_at=NOW()
		WHERE tenant_id=$1 AND id=$2`,
		c.TenantID, c.ID,
		c.ContractType, c.PositionID,
		c.StartDate, c.EndDate,
		c.WorkingDaysPerMonth, c.WorkingHoursPerDay,
		c.BaseSalary, c.HousingAllowance, c.FoodAllowance,
		c.ChildAllowancePerChild, c.TransportationAllowance, otherJSON,
		c.InsuranceIncludes, c.TaxIncludes, c.IsActive, c.Notes,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("CONTRACT_NOT_FOUND", "حکم یافت نشد", 404)
	}
	return nil
}

func (r *ContractRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	// چک کن آیا این حکم در فیشی استفاده شده است
	var count int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_slips WHERE tenant_id=$1 AND contract_id=$2`,
		tenantID, id).Scan(&count); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if count > 0 {
		return apperror.New("CONTRACT_HAS_SLIPS",
			"این حکم در فیش‌های حقوقی استفاده شده و قابل حذف نیست. می‌توانید آن را غیرفعال کنید.", 409)
	}
	ct, err := r.db.Exec(ctx, `DELETE FROM pay_contracts WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("CONTRACT_NOT_FOUND", "حکم یافت نشد", 404)
	}
	return nil
}

func (r *ContractRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.EmploymentContract, error) {
	c, err := scanContract(r.db.QueryRow(ctx,
		`SELECT `+contractSelectColumns+` `+contractJoins+` WHERE c.tenant_id=$1 AND c.id=$2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("CONTRACT_NOT_FOUND", "حکم یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *ContractRepo) GetByContractNo(ctx context.Context, tenantID uuid.UUID, contractNo string) (*domain.EmploymentContract, error) {
	c, err := scanContract(r.db.QueryRow(ctx,
		`SELECT `+contractSelectColumns+` `+contractJoins+` WHERE c.tenant_id=$1 AND c.contract_no=$2`, tenantID, contractNo))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

func (r *ContractRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.ContractListFilter) ([]*domain.EmploymentContract, int64, error) {
	args := []any{tenantID}
	conds := []string{"c.tenant_id = $1"}
	if filter.EmployeeID != nil {
		args = append(args, *filter.EmployeeID)
		conds = append(conds, "c.employee_id = $"+itoa(len(args)))
	}
	if filter.Type != nil {
		args = append(args, *filter.Type)
		conds = append(conds, "c.contract_type = $"+itoa(len(args)))
	}
	if filter.OnlyActive {
		conds = append(conds, "c.is_active = TRUE")
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(c.contract_no ILIKE $"+i+" OR e.first_name ILIKE $"+i+" OR e.last_name ILIKE $"+i+" OR e.personnel_code ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM pay_contracts c LEFT JOIN pay_employees e ON e.id = c.employee_id WHERE `+where,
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
	q := `SELECT ` + contractSelectColumns + ` ` + contractJoins + `
		WHERE ` + where + `
		ORDER BY c.start_date DESC, c.created_at DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.EmploymentContract, 0)
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, total, nil
}

func (r *ContractRepo) ListByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) ([]*domain.EmploymentContract, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+contractSelectColumns+` `+contractJoins+`
		 WHERE c.tenant_id=$1 AND c.employee_id=$2
		 ORDER BY c.start_date DESC, c.created_at DESC`,
		tenantID, employeeID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.EmploymentContract, 0)
	for rows.Next() {
		c, err := scanContract(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *ContractRepo) GetActiveByEmployee(ctx context.Context, tenantID, employeeID uuid.UUID) (*domain.EmploymentContract, error) {
	c, err := scanContract(r.db.QueryRow(ctx,
		`SELECT `+contractSelectColumns+` `+contractJoins+`
		 WHERE c.tenant_id=$1 AND c.employee_id=$2 AND c.is_active=TRUE
		 ORDER BY c.start_date DESC LIMIT 1`,
		tenantID, employeeID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return c, nil
}

// DeactivateOthers — هنگام فعال کردن یک حکم، سایر احکام پرسنل غیرفعال شوند
func (r *ContractRepo) DeactivateOthers(ctx context.Context, tenantID, employeeID, exceptContractID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE pay_contracts SET is_active=FALSE, updated_at=NOW()
		WHERE tenant_id=$1 AND employee_id=$2 AND id != $3 AND is_active=TRUE`,
		tenantID, employeeID, exceptContractID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// NextContractNo — فرمت CON-YYYYMMDD-NNN
func (r *ContractRepo) NextContractNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	const prefix = "CON-"
	var maxNum int
	err := r.db.QueryRow(ctx, `
		SELECT COALESCE(MAX(SUBSTRING(contract_no FROM 5)::int), 0)
		FROM pay_contracts
		WHERE tenant_id=$1 AND contract_no ~ '^CON-[0-9]+$'`,
		tenantID).Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxNum+1), nil
}

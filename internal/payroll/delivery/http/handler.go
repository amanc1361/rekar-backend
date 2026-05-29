package http

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/payroll/delivery/dto"
	"github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/payroll/usecase"
	"github.com/saas-accounting/backend/internal/payroll/usecase/reports"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/pkg/validator"
)

type Handler struct {
	dept       *usecase.DepartmentUseCase
	position   *usecase.PositionUseCase
	employee   *usecase.EmployeeUseCase
	contract   *usecase.ContractUseCase
	settings   *usecase.SettingsUseCase
	calculator *usecase.CalculatorUseCase
	period     *usecase.PeriodUseCase
	slip       *usecase.SlipUseCase
	loan       *usecase.LoanUseCase
	reports    *reports.UseCase
}

func NewHandler(
	dept *usecase.DepartmentUseCase,
	position *usecase.PositionUseCase,
	employee *usecase.EmployeeUseCase,
	contract *usecase.ContractUseCase,
	settings *usecase.SettingsUseCase,
	calculator *usecase.CalculatorUseCase,
	period *usecase.PeriodUseCase,
	slip *usecase.SlipUseCase,
	loan *usecase.LoanUseCase,
	reports *reports.UseCase,
) *Handler {
	return &Handler{
		dept: dept, position: position, employee: employee,
		contract: contract, settings: settings, calculator: calculator,
		period: period, slip: slip, loan: loan, reports: reports,
	}
}

func tenantFromCtx(r *http.Request) (uuid.UUID, error) {
	t := contextkey.TenantID(r.Context())
	if t == uuid.Nil {
		return uuid.Nil, apperror.New("NO_TENANT", "تنانت در درخواست یافت نشد", 400)
	}
	return t, nil
}

func uuidParam(r *http.Request, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		return uuid.Nil, apperror.New("INVALID_ID", "شناسه نامعتبر", 400)
	}
	return id, nil
}

// ── Departments ──────────────────────────────────────────────────

func (h *Handler) ListDepartments(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	includeInactive, _ := strconv.ParseBool(r.URL.Query().Get("include_inactive"))
	items, err := h.dept.List(r.Context(), tenantID, includeInactive)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.DepartmentResponse, 0, len(items))
	for _, d := range items {
		out = append(out, dto.ToDepartmentResponse(d))
	}
	response.OK(w, out)
}

func (h *Handler) GetDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	d, err := h.dept.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDepartmentResponse(d))
}

func (h *Handler) CreateDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateDepartmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	d, err := h.dept.Create(r.Context(), tenantID, domain.CreateDepartmentInput{
		Code: req.Code, Name: req.Name, Description: req.Description, IsActive: req.IsActive,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToDepartmentResponse(d))
}

func (h *Handler) UpdateDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateDepartmentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	d, err := h.dept.Update(r.Context(), tenantID, id, domain.UpdateDepartmentInput{
		Name: req.Name, Description: req.Description, IsActive: req.IsActive,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDepartmentResponse(d))
}

func (h *Handler) DeleteDepartment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.dept.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── Positions ────────────────────────────────────────────────────

func (h *Handler) ListPositions(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	includeInactive, _ := strconv.ParseBool(r.URL.Query().Get("include_inactive"))
	items, err := h.position.List(r.Context(), tenantID, includeInactive)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.PositionResponse, 0, len(items))
	for _, p := range items {
		out = append(out, dto.ToPositionResponse(p))
	}
	response.OK(w, out)
}

func (h *Handler) GetPosition(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.position.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPositionResponse(p))
}

func (h *Handler) CreatePosition(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreatePositionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	p, err := h.position.Create(r.Context(), tenantID, domain.CreatePositionInput{
		Code: req.Code, Title: req.Title, DepartmentID: req.DepartmentID,
		Description: req.Description, IsActive: req.IsActive,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToPositionResponse(p))
}

func (h *Handler) UpdatePosition(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdatePositionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	p, err := h.position.Update(r.Context(), tenantID, id, domain.UpdatePositionInput{
		Title: req.Title, DepartmentID: req.DepartmentID,
		Description: req.Description, IsActive: req.IsActive,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPositionResponse(p))
}

func (h *Handler) DeletePosition(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.position.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── Employees ────────────────────────────────────────────────────

func (h *Handler) ListEmployees(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.EmployeeListFilter{Search: q.Get("search")}
	if s := q.Get("status"); s != "" {
		st := domain.EmployeeStatus(s)
		filter.Status = &st
	}
	if d := q.Get("department_id"); d != "" {
		if u, err := uuid.Parse(d); err == nil {
			filter.DepartmentID = &u
		}
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.employee.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.EmployeeResponse, 0, len(items))
	for _, e := range items {
		out = append(out, dto.ToEmployeeResponse(e))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) GetEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	e, err := h.employee.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToEmployeeResponse(e))
}

func (h *Handler) CreateEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateEmployeeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	e, err := h.employee.Create(r.Context(), tenantID, domain.CreateEmployeeInput{
		PersonnelCode: req.PersonnelCode, NationalID: req.NationalID,
		FirstName: req.FirstName, LastName: req.LastName, FatherName: req.FatherName,
		BirthDate: req.BirthDate, Gender: req.Gender, MaritalStatus: req.MaritalStatus,
		DependentCount: req.DependentCount, ChildCount: req.ChildCount,
		Phone: req.Phone, Email: req.Email, Address: req.Address,
		BankName: req.BankName, BankAccountNo: req.BankAccountNo, BankSheba: req.BankSheba,
		InsuranceNo: req.InsuranceNo, TaxFileNo: req.TaxFileNo,
		HireDate: req.HireDate, DepartmentID: req.DepartmentID, PositionID: req.PositionID,
		Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToEmployeeResponse(e))
}

func (h *Handler) UpdateEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateEmployeeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	e, err := h.employee.Update(r.Context(), tenantID, id, domain.UpdateEmployeeInput{
		FirstName: req.FirstName, LastName: req.LastName, FatherName: req.FatherName,
		BirthDate: req.BirthDate, Gender: req.Gender, MaritalStatus: req.MaritalStatus,
		DependentCount: req.DependentCount, ChildCount: req.ChildCount,
		Phone: req.Phone, Email: req.Email, Address: req.Address,
		BankName: req.BankName, BankAccountNo: req.BankAccountNo, BankSheba: req.BankSheba,
		InsuranceNo: req.InsuranceNo, TaxFileNo: req.TaxFileNo,
		DepartmentID: req.DepartmentID, PositionID: req.PositionID, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToEmployeeResponse(e))
}

func (h *Handler) TerminateEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.TerminateEmployeeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	if err := h.employee.Terminate(r.Context(), tenantID, id, domain.TerminateEmployeeInput{
		TerminationDate: req.TerminationDate, TerminationReason: req.TerminationReason,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "terminated"})
}

func (h *Handler) ActivateEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.employee.Activate(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "active"})
}

func (h *Handler) DeactivateEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.employee.Deactivate(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "inactive"})
}

func (h *Handler) DeleteEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.employee.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── Settings ─────────────────────────────────────────────────────

func (h *Handler) GetSettings(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	yearStr := r.URL.Query().Get("year")
	year, _ := strconv.Atoi(yearStr)
	if year == 0 {
		year = 1404
	}
	s, err := h.settings.GetOrInit(r.Context(), tenantID, year)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettingsResponse(s))
}

func (h *Handler) SaveSettings(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	yearStr := chi.URLParam(r, "year")
	year, _ := strconv.Atoi(yearStr)
	if year == 0 {
		response.Error(w, apperror.New("INVALID_YEAR", "سال نامعتبر", 400))
		return
	}
	var req dto.UpdateSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	brackets := make([]domain.TaxBracket, 0, len(req.TaxBrackets))
	for _, b := range req.TaxBrackets {
		brackets = append(brackets, domain.TaxBracket{UpToAmount: b.UpToAmount, Rate: b.Rate})
	}
	s, err := h.settings.Save(r.Context(), tenantID, year, domain.UpdatePayrollSettingsInput{
		MinimumWageMonthly:         req.MinimumWageMonthly,
		MinimumHousing:             req.MinimumHousing,
		MinimumFood:                req.MinimumFood,
		ChildAllowanceDefault:      req.ChildAllowanceDefault,
		InsuranceEmployeeRate:      req.InsuranceEmployeeRate,
		InsuranceEmployerRate:      req.InsuranceEmployerRate,
		UnemploymentRate:           req.UnemploymentRate,
		TaxExemptionMonthly:        req.TaxExemptionMonthly,
		TaxBrackets:                brackets,
		OvertimeRateMultiplier:     req.OvertimeRateMultiplier,
		SalaryExpenseAccountID:     req.SalaryExpenseAccountID,
		EmployerInsuranceAccountID: req.EmployerInsuranceAccountID,
		SalaryPayableAccountID:     req.SalaryPayableAccountID,
		InsurancePayableAccountID:  req.InsurancePayableAccountID,
		TaxPayableAccountID:        req.TaxPayableAccountID,
		LoanReceivableAccountID:    req.LoanReceivableAccountID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettingsResponse(s))
}

func (h *Handler) ListSettings(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.settings.List(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.SettingsResponse, 0, len(items))
	for _, s := range items {
		out = append(out, dto.ToSettingsResponse(s))
	}
	response.OK(w, out)
}

// ── Contracts ────────────────────────────────────────────────────

func (h *Handler) ListContracts(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.ContractListFilter{Search: q.Get("search")}
	if e := q.Get("employee_id"); e != "" {
		if u, err := uuid.Parse(e); err == nil {
			filter.EmployeeID = &u
		}
	}
	if t := q.Get("type"); t != "" {
		ct := domain.ContractType(t)
		filter.Type = &ct
	}
	if oa := q.Get("only_active"); oa == "true" || oa == "1" {
		filter.OnlyActive = true
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.contract.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ContractResponse, 0, len(items))
	for _, c := range items {
		out = append(out, dto.ToContractResponse(c))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) ListContractsByEmployee(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	employeeID, err := uuidParam(r, "employeeID")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.contract.ListByEmployee(r.Context(), tenantID, employeeID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.ContractResponse, 0, len(items))
	for _, c := range items {
		out = append(out, dto.ToContractResponse(c))
	}
	response.OK(w, out)
}

func (h *Handler) GetContract(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.contract.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToContractResponse(c))
}

func (h *Handler) CreateContract(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateContractRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	other := make([]domain.OtherAllowance, 0, len(req.OtherAllowances))
	for _, o := range req.OtherAllowances {
		other = append(other, domain.OtherAllowance{Title: o.Title, Amount: o.Amount})
	}

	c, err := h.contract.Create(r.Context(), tenantID, domain.CreateContractInput{
		EmployeeID:              req.EmployeeID,
		ContractNo:              req.ContractNo,
		ContractType:            req.ContractType,
		PositionID:              req.PositionID,
		StartDate:               req.StartDate,
		EndDate:                 req.EndDate,
		WorkingDaysPerMonth:     req.WorkingDaysPerMonth,
		WorkingHoursPerDay:      req.WorkingHoursPerDay,
		BaseSalary:              req.BaseSalary,
		HousingAllowance:        req.HousingAllowance,
		FoodAllowance:           req.FoodAllowance,
		ChildAllowancePerChild:  req.ChildAllowancePerChild,
		TransportationAllowance: req.TransportationAllowance,
		OtherAllowances:         other,
		InsuranceIncludes:       req.InsuranceIncludes,
		TaxIncludes:             req.TaxIncludes,
		IsActive:                req.IsActive,
		Notes:                   req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToContractResponse(c))
}

func (h *Handler) UpdateContract(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateContractRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	other := make([]domain.OtherAllowance, 0, len(req.OtherAllowances))
	for _, o := range req.OtherAllowances {
		other = append(other, domain.OtherAllowance{Title: o.Title, Amount: o.Amount})
	}

	c, err := h.contract.Update(r.Context(), tenantID, id, domain.UpdateContractInput{
		ContractType:            req.ContractType,
		PositionID:              req.PositionID,
		StartDate:               req.StartDate,
		EndDate:                 req.EndDate,
		WorkingDaysPerMonth:     req.WorkingDaysPerMonth,
		WorkingHoursPerDay:      req.WorkingHoursPerDay,
		BaseSalary:              req.BaseSalary,
		HousingAllowance:        req.HousingAllowance,
		FoodAllowance:           req.FoodAllowance,
		ChildAllowancePerChild:  req.ChildAllowancePerChild,
		TransportationAllowance: req.TransportationAllowance,
		OtherAllowances:         other,
		InsuranceIncludes:       req.InsuranceIncludes,
		TaxIncludes:             req.TaxIncludes,
		IsActive:                req.IsActive,
		Notes:                   req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToContractResponse(c))
}

func (h *Handler) ActivateContract(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.contract.Activate(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"active": true})
}

func (h *Handler) DeactivateContract(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.contract.Deactivate(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"active": false})
}

func (h *Handler) DeleteContract(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.contract.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── Calculator (Preview) ─────────────────────────────────────────

func (h *Handler) PreviewCalculation(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CalculatorPreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.calculator.Preview(r.Context(), tenantID, usecase.PreviewInput{
		EmployeeID:       req.EmployeeID,
		ContractID:       req.ContractID,
		Year:             req.Year,
		WorkingDays:      req.WorkingDays,
		VacationDays:     req.VacationDays,
		SickDays:         req.SickDays,
		UnpaidLeaveDays:  req.UnpaidLeaveDays,
		OvertimeHours:    req.OvertimeHours,
		Bonus:            req.Bonus,
		LoanDeduction:    req.LoanDeduction,
		AdvanceDeduction: req.AdvanceDeduction,
		OtherDeductions:  req.OtherDeductions,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	res := out.Result
	resp := dto.CalculatorPreviewResponse{
		EmployeeID:              out.Employee.ID.String(),
		EmployeeName:            out.Employee.FullName,
		EmployeePersonnelCode:   out.Employee.PersonnelCode,
		ContractID:              out.Contract.ID.String(),
		ContractNo:              out.Contract.ContractNo,
		WorkingDays:             res.WorkingDays,
		PayableDays:             res.PayableDays,
		OvertimeHours:           res.OvertimeHours,
		BaseSalaryActual:        res.BaseSalaryActual,
		HousingAllowance:        res.HousingAllowance,
		FoodAllowance:           res.FoodAllowance,
		ChildAllowance:          res.ChildAllowance,
		TransportationAllowance: res.TransportationAllowance,
		OtherAllowancesTotal:    res.OtherAllowancesTotal,
		OvertimeAmount:          res.OvertimeAmount,
		Bonus:                   res.Bonus,
		TotalEarnings:           res.TotalEarnings,
		HourlyRate:              res.HourlyRate,
		InsuranceBase:           res.InsuranceBase,
		TaxableIncome:           res.TaxableIncome,
		InsuranceEmployeeShare:  res.InsuranceEmployeeShare,
		InsuranceEmployerShare:  res.InsuranceEmployerShare,
		UnemploymentInsurance:   res.UnemploymentInsurance,
		Tax:                     res.Tax,
		LoanDeduction:           res.LoanDeduction,
		AdvanceDeduction:        res.AdvanceDeduction,
		OtherDeductions:         res.OtherDeductions,
		TotalDeductions:         res.TotalDeductions,
		NetPayable:              res.NetPayable,
	}
	response.OK(w, resp)
}

// ── Periods ──────────────────────────────────────────────────────

func (h *Handler) ListPeriods(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.PeriodListFilter{}
	if y := q.Get("year"); y != "" {
		yi, _ := strconv.Atoi(y)
		if yi > 0 {
			filter.YearJalali = &yi
		}
	}
	if s := q.Get("status"); s != "" {
		st := domain.PayrollPeriodStatus(s)
		filter.Status = &st
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.period.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.PeriodResponse, 0, len(items))
	for _, p := range items {
		out = append(out, dto.ToPeriodResponse(p))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) GetPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	p, err := h.period.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPeriodResponse(p))
}

func (h *Handler) CreatePeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreatePeriodRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	p, err := h.period.Create(r.Context(), tenantID, domain.CreatePeriodInput{
		YearJalali: req.YearJalali, MonthJalali: req.MonthJalali,
		StartDate: req.StartDate, EndDate: req.EndDate, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToPeriodResponse(p))
}

func (h *Handler) UpdatePeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdatePeriodRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	p, err := h.period.Update(r.Context(), tenantID, id, domain.UpdatePeriodInput{
		StartDate: req.StartDate, EndDate: req.EndDate, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToPeriodResponse(p))
}

func (h *Handler) DeletePeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.period.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) FinalizePeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	userID := contextkey.UserID(r.Context())
	if err := h.period.Finalize(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "finalized"})
}

func (h *Handler) ReopenPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	userID := contextkey.UserID(r.Context())
	if err := h.period.Reopen(r.Context(), tenantID, id, userID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "calculated"})
}

func (h *Handler) BatchCalculatePeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.slip.BatchCalculate(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.BatchCalculateResponse{
		PeriodID: res.PeriodID.String(),
		Created:  res.Created,
		Skipped:  res.Skipped,
		Errors:   res.Errors,
	})
}

// ── Slips ────────────────────────────────────────────────────────

func (h *Handler) ListSlips(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.SlipListFilter{Search: q.Get("search")}
	if p := q.Get("period_id"); p != "" {
		if u, err := uuid.Parse(p); err == nil {
			filter.PeriodID = &u
		}
	}
	if e := q.Get("employee_id"); e != "" {
		if u, err := uuid.Parse(e); err == nil {
			filter.EmployeeID = &u
		}
	}
	if s := q.Get("status"); s != "" {
		st := domain.PayrollSlipStatus(s)
		filter.Status = &st
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.slip.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.SlipResponse, 0, len(items))
	for _, s := range items {
		out = append(out, dto.ToSlipResponse(s))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) ListSlipsByPeriod(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.slip.ListByPeriod(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.SlipResponse, 0, len(items))
	for _, s := range items {
		out = append(out, dto.ToSlipResponse(s))
	}
	response.OK(w, out)
}

func (h *Handler) GetSlip(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	s, err := h.slip.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSlipResponse(s))
}

func (h *Handler) CreateSlip(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateSlipRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	ods := make([]domain.OtherDeductionEntry, 0, len(req.OtherDeductions))
	for _, d := range req.OtherDeductions {
		ods = append(ods, domain.OtherDeductionEntry{Title: d.Title, Amount: d.Amount})
	}
	s, err := h.slip.Create(r.Context(), tenantID, domain.CreateSlipInput{
		PeriodID: req.PeriodID, EmployeeID: req.EmployeeID, ContractID: req.ContractID,
		WorkingDays: req.WorkingDays, VacationDays: req.VacationDays,
		SickDays: req.SickDays, UnpaidLeaveDays: req.UnpaidLeaveDays,
		OvertimeHours: req.OvertimeHours, Bonus: req.Bonus,
		LoanDeduction: req.LoanDeduction, AdvanceDeduction: req.AdvanceDeduction,
		OtherDeductions: ods, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToSlipResponse(s))
}

func (h *Handler) UpdateSlip(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateSlipRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	ods := make([]domain.OtherDeductionEntry, 0, len(req.OtherDeductions))
	for _, d := range req.OtherDeductions {
		ods = append(ods, domain.OtherDeductionEntry{Title: d.Title, Amount: d.Amount})
	}
	s, err := h.slip.Update(r.Context(), tenantID, id, domain.UpdateSlipInput{
		WorkingDays: req.WorkingDays, VacationDays: req.VacationDays,
		SickDays: req.SickDays, UnpaidLeaveDays: req.UnpaidLeaveDays,
		OvertimeHours: req.OvertimeHours, Bonus: req.Bonus,
		LoanDeduction: req.LoanDeduction, AdvanceDeduction: req.AdvanceDeduction,
		OtherDeductions: ods, Notes: req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSlipResponse(s))
}

func (h *Handler) DeleteSlip(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.slip.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) PaySlip(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.PaySlipRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	if err := h.slip.MarkPaid(r.Context(), tenantID, id, domain.PaySlipInput{
		PaymentMethod: req.PaymentMethod, PaymentDate: req.PaymentDate, PaymentRef: req.PaymentRef,
	}); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "paid"})
}

// ── Loans ────────────────────────────────────────────────────────

func (h *Handler) ListLoans(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	filter := domain.LoanListFilter{}
	if e := q.Get("employee_id"); e != "" {
		if u, err := uuid.Parse(e); err == nil {
			filter.EmployeeID = &u
		}
	}
	if s := q.Get("status"); s != "" {
		st := domain.LoanStatus(s)
		filter.Status = &st
	}
	filter.Page, _ = strconv.Atoi(q.Get("page"))
	filter.PerPage, _ = strconv.Atoi(q.Get("per_page"))

	items, total, err := h.loan.List(r.Context(), tenantID, filter)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]dto.LoanResponse, 0, len(items))
	for _, l := range items {
		out = append(out, dto.ToLoanResponse(l))
	}
	response.OK(w, map[string]any{"data": out, "total": total})
}

func (h *Handler) GetLoan(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	l, err := h.loan.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToLoanResponse(l))
}

func (h *Handler) CreateLoan(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CreateLoanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	l, err := h.loan.Create(r.Context(), tenantID, domain.CreateLoanInput{
		EmployeeID:        req.EmployeeID,
		LoanNo:            req.LoanNo,
		LoanType:          req.LoanType,
		PrincipalAmount:   req.PrincipalAmount,
		InstallmentAmount: req.InstallmentAmount,
		InstallmentCount:  req.InstallmentCount,
		StartDate:         req.StartDate,
		Notes:             req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToLoanResponse(l))
}

func (h *Handler) UpdateLoan(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateLoanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه نامعتبر", 400))
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}
	l, err := h.loan.Update(r.Context(), tenantID, id, domain.UpdateLoanInput{
		LoanType:          req.LoanType,
		InstallmentAmount: req.InstallmentAmount,
		InstallmentCount:  req.InstallmentCount,
		StartDate:         req.StartDate,
		Notes:             req.Notes,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToLoanResponse(l))
}

func (h *Handler) CancelLoan(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.loan.Cancel(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]string{"status": "cancelled"})
}

func (h *Handler) DeleteLoan(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.loan.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── Reports ──────────────────────────────────────────────────────

func (h *Handler) ReportPeriodSummary(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.PeriodSummary(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rows)
}

func (h *Handler) ReportAnnualSummary(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	yearStr := r.URL.Query().Get("year")
	year, _ := strconv.Atoi(yearStr)
	if year == 0 {
		year = 1404
	}
	rows, err := h.reports.AnnualSummary(r.Context(), tenantID, year)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"year": year, "data": rows})
}

func (h *Handler) ReportInsurance(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.Insurance(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rows)
}

func (h *Handler) ReportTax(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.Tax(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rows)
}

func (h *Handler) ReportBankPayment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.BankPayment(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rows)
}

// ── CSV Exports ──────────────────────────────────────────────────

func (h *Handler) ExportDSKInsurance(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	// دریافت دوره برای نام فایل
	period, err := h.period.Get(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.Insurance(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	data, err := reports.ExportDSKInsuranceCSV(period.PeriodNo, rows)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		"attachment; filename=\"insurance-"+period.PeriodNo+".csv\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) ExportTaxCSV(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	period, err := h.period.Get(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.Tax(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	data, err := reports.ExportTaxCSV(period.PeriodNo, rows)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		"attachment; filename=\"tax-"+period.PeriodNo+".csv\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (h *Handler) ExportBankPayment(w http.ResponseWriter, r *http.Request) {
	tenantID, err := tenantFromCtx(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	periodID, err := uuidParam(r, "periodID")
	if err != nil {
		response.Error(w, err)
		return
	}
	formatStr := r.URL.Query().Get("format")
	format := reports.BankFormatGeneric
	if formatStr == "mellat" {
		format = reports.BankFormatMellat
	} else if formatStr == "tejarat" {
		format = reports.BankFormatTejarat
	}

	period, err := h.period.Get(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	rows, err := h.reports.BankPayment(r.Context(), tenantID, periodID)
	if err != nil {
		response.Error(w, err)
		return
	}
	data, err := reports.ExportBankPaymentCSV(period.PeriodNo, rows, format)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		"attachment; filename=\"bank-payment-"+period.PeriodNo+"-"+string(format)+".csv\"")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

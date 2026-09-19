package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/saas-accounting/backend/internal/shared/middleware"
)

func (h *Handler) RegisterRoutes(r chi.Router, authMW, tenantMW func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(authMW, tenantMW)
		// دسترسی ماژولی: بدون اشتراک، هیچ endpointی پاسخ نمی‌دهد
		r.Use(middleware.RequireModule("PAY"))

		// Departments
		r.With(middleware.RequirePermission("pay:employee:read")).Get("/payroll/departments", h.ListDepartments)
		r.With(middleware.RequirePermission("pay:employee:read")).Get("/payroll/departments/{id}", h.GetDepartment)
		r.With(middleware.RequirePermission("pay:employee:create")).Post("/payroll/departments", h.CreateDepartment)
		r.With(middleware.RequirePermission("pay:employee:update")).Put("/payroll/departments/{id}", h.UpdateDepartment)
		r.With(middleware.RequirePermission("pay:employee:delete")).Delete("/payroll/departments/{id}", h.DeleteDepartment)

		// Positions
		r.With(middleware.RequirePermission("pay:employee:read")).Get("/payroll/positions", h.ListPositions)
		r.With(middleware.RequirePermission("pay:employee:read")).Get("/payroll/positions/{id}", h.GetPosition)
		r.With(middleware.RequirePermission("pay:employee:create")).Post("/payroll/positions", h.CreatePosition)
		r.With(middleware.RequirePermission("pay:employee:update")).Put("/payroll/positions/{id}", h.UpdatePosition)
		r.With(middleware.RequirePermission("pay:employee:delete")).Delete("/payroll/positions/{id}", h.DeletePosition)

		// Employees
		r.With(middleware.RequirePermission("pay:employee:read")).Get("/payroll/employees", h.ListEmployees)
		r.With(middleware.RequirePermission("pay:employee:read")).Get("/payroll/employees/{id}", h.GetEmployee)
		r.With(middleware.RequirePermission("pay:employee:create")).Post("/payroll/employees", h.CreateEmployee)
		r.With(middleware.RequirePermission("pay:employee:update")).Put("/payroll/employees/{id}", h.UpdateEmployee)
		r.With(middleware.RequirePermission("pay:employee:update")).Post("/payroll/employees/{id}/terminate", h.TerminateEmployee)
		r.With(middleware.RequirePermission("pay:employee:update")).Post("/payroll/employees/{id}/activate", h.ActivateEmployee)
		r.With(middleware.RequirePermission("pay:employee:update")).Post("/payroll/employees/{id}/deactivate", h.DeactivateEmployee)
		r.With(middleware.RequirePermission("pay:employee:delete")).Delete("/payroll/employees/{id}", h.DeleteEmployee)

		// Contracts (احکام استخدام)
		r.With(middleware.RequirePermission("pay:contract:read")).Get("/payroll/contracts", h.ListContracts)
		r.With(middleware.RequirePermission("pay:contract:read")).Get("/payroll/employees/{employeeID}/contracts", h.ListContractsByEmployee)
		r.With(middleware.RequirePermission("pay:contract:read")).Get("/payroll/contracts/{id}", h.GetContract)
		r.With(middleware.RequirePermission("pay:contract:create")).Post("/payroll/contracts", h.CreateContract)
		r.With(middleware.RequirePermission("pay:contract:update")).Put("/payroll/contracts/{id}", h.UpdateContract)
		r.With(middleware.RequirePermission("pay:contract:update")).Post("/payroll/contracts/{id}/activate", h.ActivateContract)
		r.With(middleware.RequirePermission("pay:contract:update")).Post("/payroll/contracts/{id}/deactivate", h.DeactivateContract)
		r.With(middleware.RequirePermission("pay:contract:delete")).Delete("/payroll/contracts/{id}", h.DeleteContract)

		// Settings
		r.With(middleware.RequirePermission("pay:settings:read")).Get("/payroll/settings", h.GetSettings)
		r.With(middleware.RequirePermission("pay:settings:read")).Get("/payroll/settings/list", h.ListSettings)
		r.With(middleware.RequirePermission("pay:settings:update")).Put("/payroll/settings/{year}", h.SaveSettings)

		// Calculator (preview محاسبه فیش - بدون ذخیره)
		r.With(middleware.RequirePermission("pay:slip:read")).Post("/payroll/calculator/preview", h.PreviewCalculation)

		// Periods
		r.With(middleware.RequirePermission("pay:period:read")).Get("/payroll/periods", h.ListPeriods)
		r.With(middleware.RequirePermission("pay:period:read")).Get("/payroll/periods/{id}", h.GetPeriod)
		r.With(middleware.RequirePermission("pay:period:create")).Post("/payroll/periods", h.CreatePeriod)
		r.With(middleware.RequirePermission("pay:period:read")).Put("/payroll/periods/{id}", h.UpdatePeriod)
		r.With(middleware.RequirePermission("pay:period:read")).Delete("/payroll/periods/{id}", h.DeletePeriod)
		r.With(middleware.RequirePermission("pay:period:calculate")).Post("/payroll/periods/{id}/calculate", h.BatchCalculatePeriod)
		r.With(middleware.RequirePermission("pay:period:finalize")).Post("/payroll/periods/{id}/finalize", h.FinalizePeriod)
		r.With(middleware.RequirePermission("pay:period:finalize")).Post("/payroll/periods/{id}/reopen", h.ReopenPeriod)

		// Slips
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/slips", h.ListSlips)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/periods/{periodID}/slips", h.ListSlipsByPeriod)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/slips/{id}", h.GetSlip)
		r.With(middleware.RequirePermission("pay:slip:update")).Post("/payroll/slips", h.CreateSlip)
		r.With(middleware.RequirePermission("pay:slip:update")).Put("/payroll/slips/{id}", h.UpdateSlip)
		r.With(middleware.RequirePermission("pay:slip:update")).Delete("/payroll/slips/{id}", h.DeleteSlip)
		r.With(middleware.RequirePermission("pay:slip:pay")).Post("/payroll/slips/{id}/pay", h.PaySlip)

		// Loans
		r.With(middleware.RequirePermission("pay:loan:read")).Get("/payroll/loans", h.ListLoans)
		r.With(middleware.RequirePermission("pay:loan:read")).Get("/payroll/loans/{id}", h.GetLoan)
		r.With(middleware.RequirePermission("pay:loan:create")).Post("/payroll/loans", h.CreateLoan)
		r.With(middleware.RequirePermission("pay:loan:update")).Put("/payroll/loans/{id}", h.UpdateLoan)
		r.With(middleware.RequirePermission("pay:loan:update")).Post("/payroll/loans/{id}/cancel", h.CancelLoan)
		r.With(middleware.RequirePermission("pay:loan:update")).Delete("/payroll/loans/{id}", h.DeleteLoan)

		// Reports (همه با pay:slip:read — گزارش‌ها)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/periods/{periodID}/summary", h.ReportPeriodSummary)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/annual", h.ReportAnnualSummary)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/periods/{periodID}/insurance", h.ReportInsurance)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/periods/{periodID}/tax", h.ReportTax)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/periods/{periodID}/bank-payment", h.ReportBankPayment)

		// CSV Exports — خروجی فایل قانونی/بانکی
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/periods/{periodID}/insurance.csv", h.ExportDSKInsurance)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/periods/{periodID}/tax.csv", h.ExportTaxCSV)
		r.With(middleware.RequirePermission("pay:slip:read")).Get("/payroll/reports/periods/{periodID}/bank-payment.csv", h.ExportBankPayment)
	})
}

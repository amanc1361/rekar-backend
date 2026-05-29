// Package posting — تولید سند حسابداری از دوره حقوقی قطعی‌شده
//
// منطق صدور سند برای یک دوره (Aggregated):
//
//   هنگام Finalize دوره:
//     Dr  ۵۱۱۱ حقوق پایه                  TotalEarnings (جمع همه دریافتی‌ها)
//     Dr  ۵۱۱۵ حق بیمه سهم کارفرما        InsuranceEmployerShare + UnemploymentInsurance
//     Cr  ۲۰۳۱ حقوق پرسنل پرداختنی        TotalNetPayable (خالص پرداختی به همه)
//     Cr  ۲۰۲۵ بیمه تأمین اجتماعی پرداختنی   SumEmployeeIns + SumEmployerIns + SumUnemployment
//     Cr  ۲۰۲۳ مالیات حقوق و دستمزد        SumTax
//
// چک تعادل: مجموع debit == مجموع credit
//   debit  = TotalEarnings + (Emp_Share + Unemp)
//   credit = NetPayable + (EmpEmp + Emp_Share + Unemp) + Tax
//   NetPayable = TotalEarnings - EmpEmp - Tax  →  بنابراین debit == credit ✓
package posting

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	paydomain "github.com/saas-accounting/backend/internal/payroll/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// کدهای پیش‌فرض سرفصل برای payroll
const (
	AccSalaryBase     = "5111" // حقوق پایه (هزینه)
	AccEmployerIns    = "5115" // حق بیمه سهم کارفرما (هزینه)
	AccSalaryPayable  = "2031" // حقوق پرسنل پرداختنی
	AccInsurancePay   = "2025" // بیمه تأمین اجتماعی پرداختنی
	AccTaxPayable     = "2023" // مالیات حقوق و دستمزد
)

// FiscalYearFinder — یافتن سال مالی فعال
type FiscalYearFinder interface {
	GetActive(ctx context.Context, tenantID uuid.UUID) (*FYRef, error)
}

type FYRef struct {
	ID uuid.UUID
}

// PostingEngine — موتور صدور سند برای payroll
type PostingEngine struct {
	accounts    accdomain.AccountRepository
	createDraft *accjournal.CreateDraftUseCase
	postFinal   *accjournal.PostFinalUseCase
	reverse     *accjournal.ReverseEntryUseCase
	fyFinder    FiscalYearFinder
}

func NewPostingEngine(
	accounts accdomain.AccountRepository,
	createDraft *accjournal.CreateDraftUseCase,
	postFinal *accjournal.PostFinalUseCase,
	reverse *accjournal.ReverseEntryUseCase,
	fyFinder FiscalYearFinder,
) *PostingEngine {
	return &PostingEngine{
		accounts:    accounts,
		createDraft: createDraft,
		postFinal:   postFinal,
		reverse:     reverse,
		fyFinder:    fyFinder,
	}
}

func (e *PostingEngine) resolveAccount(ctx context.Context, tenantID uuid.UUID, code string) (uuid.UUID, error) {
	acc, err := e.accounts.GetByCode(ctx, tenantID, code)
	if err != nil || acc == nil {
		return uuid.Nil, apperror.New("ACCOUNT_NOT_FOUND",
			fmt.Sprintf("سرفصل پیش‌فرض با کد %s یافت نشد — لطفاً سرفصل‌های پیش‌فرض را بارگذاری کنید", code), 400)
	}
	return acc.ID, nil
}

func (e *PostingEngine) resolveFY(ctx context.Context, tenantID uuid.UUID) (uuid.UUID, error) {
	fy, err := e.fyFinder.GetActive(ctx, tenantID)
	if err != nil {
		return uuid.Nil, err
	}
	if fy == nil {
		return uuid.Nil, apperror.New("NO_ACTIVE_FY",
			"سال مالی فعالی وجود ندارد", 400)
	}
	return fy.ID, nil
}

// PostPeriod — صدور سند حسابداری Aggregated برای دوره
//
//   Dr  ۵۱۱۱ حقوق پایه                  ← Σ total_earnings
//   Dr  ۵۱۱۵ حق بیمه سهم کارفرما         ← Σ (employer_share + unemployment)
//   Cr  ۲۰۳۱ حقوق پرسنل پرداختنی        ← Σ net_payable
//   Cr  ۲۰۲۵ بیمه پرداختنی               ← Σ (employee_share + employer_share + unemployment)
//   Cr  ۲۰۲۳ مالیات حقوق                ← Σ tax
func (e *PostingEngine) PostPeriod(
	ctx context.Context,
	period *paydomain.PayrollPeriod,
	slips []*paydomain.PayrollSlip,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if len(slips) == 0 {
		return nil, apperror.New("NO_SLIPS",
			"دوره فاقد فیش است — هیچ سندی صادر نشد", 400)
	}

	// جمع‌بست
	totalEarnings := decimal.Zero
	totalNetPayable := decimal.Zero
	sumEmpIns := decimal.Zero
	sumEmprIns := decimal.Zero
	sumUnemp := decimal.Zero
	sumTax := decimal.Zero

	for _, s := range slips {
		totalEarnings = totalEarnings.Add(s.TotalEarnings)
		totalNetPayable = totalNetPayable.Add(s.NetPayable)
		sumEmpIns = sumEmpIns.Add(s.InsuranceEmployeeShare)
		sumEmprIns = sumEmprIns.Add(s.InsuranceEmployerShare)
		sumUnemp = sumUnemp.Add(s.UnemploymentInsurance)
		sumTax = sumTax.Add(s.Tax)
	}

	if totalEarnings.IsZero() {
		return nil, apperror.New("ZERO_EARNINGS",
			"جمع کل دریافتی‌های دوره صفر است", 400)
	}

	totalEmprBurden := sumEmprIns.Add(sumUnemp)
	totalInsurancePay := sumEmpIns.Add(sumEmprIns).Add(sumUnemp)

	// resolve fiscal year
	fyID, err := e.resolveFY(ctx, period.TenantID)
	if err != nil {
		return nil, err
	}

	// resolve accounts
	salaryBaseID, err := e.resolveAccount(ctx, period.TenantID, AccSalaryBase)
	if err != nil {
		return nil, err
	}
	emprInsID, err := e.resolveAccount(ctx, period.TenantID, AccEmployerIns)
	if err != nil {
		return nil, err
	}
	salaryPayableID, err := e.resolveAccount(ctx, period.TenantID, AccSalaryPayable)
	if err != nil {
		return nil, err
	}
	insurancePayID, err := e.resolveAccount(ctx, period.TenantID, AccInsurancePay)
	if err != nil {
		return nil, err
	}
	taxPayableID, err := e.resolveAccount(ctx, period.TenantID, AccTaxPayable)
	if err != nil {
		return nil, err
	}

	desc := fmt.Sprintf("سند حقوق و دستمزد — دوره %s (%d فیش)", period.PeriodNo, len(slips))

	lines := []accdomain.CreateLineInput{
		// Debit lines
		{
			AccountID:   salaryBaseID,
			Description: fmt.Sprintf("جمع دریافتی حقوق دوره %s", period.PeriodNo),
			Debit:       totalEarnings,
			Credit:      decimal.Zero,
		},
	}
	// سهم کارفرما ممکن است صفر باشد (وقتی همه احکام بدون بیمه باشند)
	if totalEmprBurden.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   emprInsID,
			Description: fmt.Sprintf("حق بیمه سهم کارفرما دوره %s", period.PeriodNo),
			Debit:       totalEmprBurden,
			Credit:      decimal.Zero,
		})
	}
	// Credit lines
	lines = append(lines, accdomain.CreateLineInput{
		AccountID:   salaryPayableID,
		Description: fmt.Sprintf("خالص حقوق پرسنل دوره %s", period.PeriodNo),
		Debit:       decimal.Zero,
		Credit:      totalNetPayable,
	})
	if totalInsurancePay.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   insurancePayID,
			Description: fmt.Sprintf("بیمه تأمین اجتماعی دوره %s", period.PeriodNo),
			Debit:       decimal.Zero,
			Credit:      totalInsurancePay,
		})
	}
	if sumTax.IsPositive() {
		lines = append(lines, accdomain.CreateLineInput{
			AccountID:   taxPayableID,
			Description: fmt.Sprintf("مالیات حقوق دوره %s", period.PeriodNo),
			Debit:       decimal.Zero,
			Credit:      sumTax,
		})
	}

	in := &accdomain.CreateJournalInput{
		TenantID:        period.TenantID,
		FiscalYearID:    fyID,
		EntryDate:       period.EndDate,
		Description:     desc,
		ReferenceNumber: period.PeriodNo,
		Source:          accdomain.SourceAggregated,
		SourceRef:       &period.ID,
		Lines:           lines,
	}

	entry, err := e.createDraft.Execute(ctx, in, userID)
	if err != nil {
		return nil, err
	}

	if err := e.postFinal.Execute(ctx, period.TenantID, entry.ID, userID); err != nil {
		return nil, err
	}

	return &entry.ID, nil
}

// ReversePeriod — معکوس‌سازی سند مرتبط با دوره (هنگام Reopen)
func (e *PostingEngine) ReversePeriod(
	ctx context.Context,
	period *paydomain.PayrollPeriod,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if period.JournalEntryID == nil {
		return nil, nil // بدون سند → کاری نیست
	}

	rev, err := e.reverse.Execute(ctx, period.TenantID, &accjournal.ReverseEntryInput{
		SourceEntryID: *period.JournalEntryID,
		ReversalDate:  period.EndDate,
		Reason:        fmt.Sprintf("بازگشایی دوره حقوق %s", period.PeriodNo),
	}, userID)
	if err != nil {
		return nil, err
	}
	return &rev.ID, nil
}

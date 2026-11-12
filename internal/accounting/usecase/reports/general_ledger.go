package reports

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// GeneralLedgerUseCase دفتر کل (per account)
type GeneralLedgerUseCase struct {
	reports  domain.ReportRepository
	accounts domain.AccountRepository
}

func NewGeneralLedgerUseCase(
	reports domain.ReportRepository,
	accounts domain.AccountRepository,
) *GeneralLedgerUseCase {
	return &GeneralLedgerUseCase{reports: reports, accounts: accounts}
}

func (uc *GeneralLedgerUseCase) Execute(
	ctx context.Context,
	filter domain.ReportFilter,
	accountID uuid.UUID,
) (*domain.GeneralLedgerReport, error) {
	acc, err := uc.accounts.GetByID(ctx, filter.TenantID, accountID)
	if err != nil {
		return nil, err
	}
	if acc.Level != 1 {
		return nil, apperror.New("GENERAL_LEDGER_REQUIRES_KOL", "در دفتر کل فقط حساب سطح کل قابل انتخاب است", http.StatusBadRequest)
	}

	openingBalance := decimal.Zero
	if filter.FromDate != nil {
		debit, credit, err := uc.reports.OpeningBalance(
			ctx, filter.TenantID, filter.FiscalYearID, accountID, *filter.FromDate,
		)
		if err != nil {
			return nil, err
		}
		openingBalance = debit.Sub(credit)
	}

	lines, err := uc.reports.GeneralLedgerLines(ctx, filter, accountID)
	if err != nil {
		return nil, err
	}

	report := &domain.GeneralLedgerReport{
		AccountID:      acc.ID,
		AccountCode:    acc.Code,
		AccountName:    acc.Name,
		OpeningBalance: openingBalance,
		Rows:           lines,
	}

	running := openingBalance
	for _, ln := range lines {
		running = running.Add(ln.Debit).Sub(ln.Credit)
		ln.RunningBalance = running
		report.TotalDebit = report.TotalDebit.Add(ln.Debit)
		report.TotalCredit = report.TotalCredit.Add(ln.Credit)
	}
	report.ClosingBalance = running
	return report, nil
}

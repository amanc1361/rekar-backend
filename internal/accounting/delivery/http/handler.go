package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/adjusting"
	"github.com/saas-accounting/backend/internal/accounting/usecase/aggregation"
	"github.com/saas-accounting/backend/internal/accounting/usecase/bank"
	"github.com/saas-accounting/backend/internal/accounting/usecase/budget"
	"github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
	"github.com/saas-accounting/backend/internal/accounting/usecase/cheque"
	"github.com/saas-accounting/backend/internal/accounting/usecase/closing"
	"github.com/saas-accounting/backend/internal/accounting/usecase/cost_center"
	currencyusecase "github.com/saas-accounting/backend/internal/accounting/usecase/currency"
	"github.com/saas-accounting/backend/internal/accounting/usecase/dashboard"
	"github.com/saas-accounting/backend/internal/accounting/usecase/fiscal_year"
	"github.com/saas-accounting/backend/internal/accounting/usecase/floating_subs"
	"github.com/saas-accounting/backend/internal/accounting/usecase/fx"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/saas-accounting/backend/internal/accounting/usecase/project"
	"github.com/saas-accounting/backend/internal/accounting/usecase/recurring"
	"github.com/saas-accounting/backend/internal/accounting/usecase/reports"
	"github.com/saas-accounting/backend/internal/accounting/usecase/templates"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// Handler ماژول حسابداری
type Handler struct {
	// chart of accounts
	createAcc   *chart_of_accounts.CreateUseCase
	updateAcc   *chart_of_accounts.UpdateUseCase
	deleteAcc   *chart_of_accounts.DeleteUseCase
	getAcc      *chart_of_accounts.GetUseCase
	listAcc     *chart_of_accounts.ListUseCase
	treeAcc     *chart_of_accounts.GetTreeUseCase
	searchAcc   *chart_of_accounts.SearchUseCase
	seedAcc     *chart_of_accounts.SeedDefaultUseCase
	nextCodeAcc *chart_of_accounts.NextCodeUseCase

	subsCRUD *floating_subs.CRUDUseCase
	subRepo  domain.FloatingSubRepository

	createDraft    *journal.CreateDraftUseCase
	updateDraft    *journal.UpdateDraftUseCase
	deleteDraft    *journal.DeleteDraftUseCase
	promoteTemp    *journal.PromoteToTempUseCase
	postFinal      *journal.PostFinalUseCase
	bulkPromote    *journal.BulkPromoteUseCase
	downgradeDraft *journal.DowngradeToDraftUseCase
	voidEntry      *journal.VoidUseCase
	listJournal    *journal.ListUseCase
	getJournal     *journal.GetUseCase

	copyEntry    *journal.CopyEntryUseCase
	reverseEntry *journal.ReverseEntryUseCase

	// Soft Delete + Renumber
	softDelete   *journal.SoftDeleteUseCase
	restoreEntry *journal.RestoreUseCase
	listDeleted  *journal.ListDeletedUseCase
	detectGaps   *journal.DetectGapsUseCase
	compactNums  *journal.CompactNumbersUseCase

	templatesCRUD  *templates.CRUDUseCase
	expandTemplate *templates.ExpandUseCase

	recurringCRUD *recurring.CRUDUseCase
	runDue        *recurring.RunDueUseCase

	aggregate *aggregation.AggregateUseCase

	fiscalYear    *fiscal_year.CRUDUseCase
	closingEngine *closing.Engine

	// Phase 3 — Reports
	trialBalance     *reports.TrialBalanceUseCase
	generalLedger    *reports.GeneralLedgerUseCase
	subsidiaryLedger *reports.SubsidiaryLedgerUseCase
	floatingTB       *reports.FloatingTrialBalanceUseCase // SetAdvancedReports
	aging            *reports.AgingUseCase                // SetAdvancedReports
	journalLedger    *reports.JournalLedgerUseCase
	balanceSheet     *reports.BalanceSheetUseCase
	profitLoss       *reports.ProfitLossUseCase
	cashFlow         *reports.CashFlowUseCase
	accountBrowse    *reports.AccountBrowseUseCase
	accountBalance   *reports.AccountBalanceUseCase
	excelExport      *reports.ExcelExporter
	// Cost Centers + Projects
	projectCRUD    *project.CRUDUseCase
	costCenterCRUD *cost_center.CRUDUseCase
	dimPnL         *reports.DimensionalPnLUseCase
	// Adjusting Entries
	adjustingCRUD    *adjusting.CRUDUseCase
	adjustingExecute *adjusting.ExecuteUseCase
	adjustingReverse *adjusting.ReverseUseCase
	// Currencies + FX
	currencyCRUD  *currencyusecase.CRUDUseCase
	fxRevaluation *fx.RevaluationUseCase
	// Budgeting
	budgetCRUD *budget.CRUDUseCase
	// Banking
	bankCRUD *bank.CRUDUseCase
	// Dashboard
	dashboardSnapshot *dashboard.SnapshotUseCase
	// Cheque
	chequeCRUD *cheque.CRUDUseCase

	// ── حفظ‌شده از مخزن ──
	floatingSubLedger *reports.FloatingSubLedgerUseCase
}

func NewHandler(
	createAcc *chart_of_accounts.CreateUseCase,
	updateAcc *chart_of_accounts.UpdateUseCase,
	deleteAcc *chart_of_accounts.DeleteUseCase,
	getAcc *chart_of_accounts.GetUseCase,
	listAcc *chart_of_accounts.ListUseCase,
	treeAcc *chart_of_accounts.GetTreeUseCase,
	searchAcc *chart_of_accounts.SearchUseCase,
	seedAcc *chart_of_accounts.SeedDefaultUseCase,
	nextCodeAcc *chart_of_accounts.NextCodeUseCase,
	subsCRUD *floating_subs.CRUDUseCase,
	subRepo domain.FloatingSubRepository,
	createDraft *journal.CreateDraftUseCase,
	updateDraft *journal.UpdateDraftUseCase,
	deleteDraft *journal.DeleteDraftUseCase,
	promoteTemp *journal.PromoteToTempUseCase,
	postFinal *journal.PostFinalUseCase,
	downgradeDraft *journal.DowngradeToDraftUseCase,
	voidEntry *journal.VoidUseCase,
	listJournal *journal.ListUseCase,
	getJournal *journal.GetUseCase,
	copyEntry *journal.CopyEntryUseCase,
	reverseEntry *journal.ReverseEntryUseCase,
	softDelete *journal.SoftDeleteUseCase,
	restoreEntry *journal.RestoreUseCase,
	listDeleted *journal.ListDeletedUseCase,
	detectGaps *journal.DetectGapsUseCase,
	compactNums *journal.CompactNumbersUseCase,
	templatesCRUD *templates.CRUDUseCase,
	expandTemplate *templates.ExpandUseCase,
	recurringCRUD *recurring.CRUDUseCase,
	runDue *recurring.RunDueUseCase,
	aggregate *aggregation.AggregateUseCase,
	fiscalYear *fiscal_year.CRUDUseCase,
	closingEngine *closing.Engine,
	trialBalance *reports.TrialBalanceUseCase,
	generalLedger *reports.GeneralLedgerUseCase,
	subsidiaryLedger *reports.SubsidiaryLedgerUseCase,
	journalLedger *reports.JournalLedgerUseCase,
	balanceSheet *reports.BalanceSheetUseCase,
	profitLoss *reports.ProfitLossUseCase,
	cashFlow *reports.CashFlowUseCase,
	accountBrowse *reports.AccountBrowseUseCase,
	accountBalance *reports.AccountBalanceUseCase,
	excelExport *reports.ExcelExporter,
	projectCRUD *project.CRUDUseCase,
	costCenterCRUD *cost_center.CRUDUseCase,
	dimPnL *reports.DimensionalPnLUseCase,
	adjustingCRUD *adjusting.CRUDUseCase,
	adjustingExecute *adjusting.ExecuteUseCase,
	adjustingReverse *adjusting.ReverseUseCase,
	currencyCRUD *currencyusecase.CRUDUseCase,
	fxRevaluation *fx.RevaluationUseCase,
	budgetCRUD *budget.CRUDUseCase,
	bankCRUD *bank.CRUDUseCase,
	dashboardSnapshot *dashboard.SnapshotUseCase,
	chequeCRUD *cheque.CRUDUseCase,
	bulkPromote *journal.BulkPromoteUseCase,
) *Handler {
	return &Handler{
		createAcc: createAcc, updateAcc: updateAcc, deleteAcc: deleteAcc,
		listAcc: listAcc, getAcc: getAcc, treeAcc: treeAcc, searchAcc: searchAcc, seedAcc: seedAcc, nextCodeAcc: nextCodeAcc,
		subsCRUD:    subsCRUD,
		subRepo:     subRepo,
		createDraft: createDraft, updateDraft: updateDraft, deleteDraft: deleteDraft,
		promoteTemp: promoteTemp, postFinal: postFinal, downgradeDraft: downgradeDraft,
		bulkPromote: bulkPromote,
		voidEntry: voidEntry, listJournal: listJournal, getJournal: getJournal,
		copyEntry: copyEntry, reverseEntry: reverseEntry,
		softDelete: softDelete, restoreEntry: restoreEntry, listDeleted: listDeleted,
		detectGaps: detectGaps, compactNums: compactNums,
		templatesCRUD: templatesCRUD, expandTemplate: expandTemplate,
		recurringCRUD: recurringCRUD, runDue: runDue,
		aggregate:     aggregate,
		fiscalYear:    fiscalYear,
		closingEngine: closingEngine,
		trialBalance:  trialBalance, generalLedger: generalLedger,
		subsidiaryLedger: subsidiaryLedger, journalLedger: journalLedger,
		balanceSheet: balanceSheet, profitLoss: profitLoss,
		cashFlow:      cashFlow,
		accountBrowse: accountBrowse, excelExport: excelExport,
		accountBalance: accountBalance,
		projectCRUD: projectCRUD, costCenterCRUD: costCenterCRUD, dimPnL: dimPnL,
		adjustingCRUD: adjustingCRUD, adjustingExecute: adjustingExecute, adjustingReverse: adjustingReverse,
		currencyCRUD: currencyCRUD, fxRevaluation: fxRevaluation,
		budgetCRUD:        budgetCRUD,
		bankCRUD:          bankCRUD,
		dashboardSnapshot: dashboardSnapshot,
		chequeCRUD:        chequeCRUD,
	}
}

func decode(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}

func uuidParam(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

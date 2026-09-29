package http

import (
	"encoding/json"
	"github.com/saas-accounting/backend/pkg/storage"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/usecase/aggregation"
	"github.com/saas-accounting/backend/internal/accounting/usecase/budget"
	"github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
	"github.com/saas-accounting/backend/internal/accounting/usecase/cheque"
	"github.com/saas-accounting/backend/internal/accounting/usecase/closing"
	"github.com/saas-accounting/backend/internal/accounting/usecase/cost_center"
	currencyusecase "github.com/saas-accounting/backend/internal/accounting/usecase/currency"
	"github.com/saas-accounting/backend/internal/accounting/usecase/dashboard"
	"github.com/saas-accounting/backend/internal/accounting/usecase/fiscal_year"
	"github.com/saas-accounting/backend/internal/accounting/usecase/floating_subs"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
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
	costCenterCRUD *cost_center.CRUDUseCase
	dimPnL         *reports.DimensionalPnLUseCase
	// Adjusting Entries
	// Currencies + FX
	currencyCRUD *currencyusecase.CRUDUseCase
	// Budgeting
	budgetCRUD *budget.CRUDUseCase
	// Banking
	// Dashboard
	dashboardSnapshot *dashboard.SnapshotUseCase
	// Cheque
	chequeCRUD *cheque.CRUDUseCase

	// ── حفظ‌شده از مخزن ──
	floatingSubLedger *reports.FloatingSubLedgerUseCase
	tafsilis          domain.TafsiliRepository // SetTafsilis — سرفصل تفصیلی
	// پیوست سند — SetJournalAttachments (nil-safe)
	attStorage  storage.Storage
	attachments domain.JournalAttachmentRepository
	journalRepo domain.JournalRepository
	// extraRoutes — مسیرهای زیربخش‌ها داخل گروه احراز و شرکت حسابداری
	extraRoutes []func(chi.Router)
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
	costCenterCRUD *cost_center.CRUDUseCase,
	dimPnL *reports.DimensionalPnLUseCase,
	currencyCRUD *currencyusecase.CRUDUseCase,
	budgetCRUD *budget.CRUDUseCase,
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
		voidEntry:   voidEntry, listJournal: listJournal, getJournal: getJournal,
		copyEntry: copyEntry, reverseEntry: reverseEntry,
		softDelete: softDelete, restoreEntry: restoreEntry, listDeleted: listDeleted,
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
		accountBalance: accountBalance, costCenterCRUD: costCenterCRUD, dimPnL: dimPnL,
		currencyCRUD:      currencyCRUD,
		budgetCRUD:        budgetCRUD,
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

// AddRoutes — ثبت مسیرهای یک زیربخش داخل گروه احراز و شرکت حسابداری
func (h *Handler) AddRoutes(register func(chi.Router)) {
	h.extraRoutes = append(h.extraRoutes, register)
}

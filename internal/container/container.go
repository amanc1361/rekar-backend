package container

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	authhttp "github.com/saas-accounting/backend/internal/auth/delivery/http"
	authdomain "github.com/saas-accounting/backend/internal/auth/domain"
	authrepo "github.com/saas-accounting/backend/internal/auth/repository"
	authusecase "github.com/saas-accounting/backend/internal/auth/usecase"

	rbachttp "github.com/saas-accounting/backend/internal/rbac/delivery/http"
	rbacrepo "github.com/saas-accounting/backend/internal/rbac/repository"
	rbacusecase "github.com/saas-accounting/backend/internal/rbac/usecase"

	"github.com/saas-accounting/backend/internal/shared/middleware"
	tenanthttp "github.com/saas-accounting/backend/internal/tenant/delivery/http"
	tenantdomain "github.com/saas-accounting/backend/internal/tenant/domain"
	tenantrepo "github.com/saas-accounting/backend/internal/tenant/repository"
	tenantusecase "github.com/saas-accounting/backend/internal/tenant/usecase"

	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/database"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
	"github.com/saas-accounting/backend/pkg/sms"

	accountinghttp "github.com/saas-accounting/backend/internal/accounting/delivery/http"
	accountingrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	accountingadapter "github.com/saas-accounting/backend/internal/accounting/adapter"
	accountingaggregation "github.com/saas-accounting/backend/internal/accounting/usecase/aggregation"
	accountingcoa "github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
	accountingclosing "github.com/saas-accounting/backend/internal/accounting/usecase/closing"
	accountingfy "github.com/saas-accounting/backend/internal/accounting/usecase/fiscal_year"
	accountingsubs "github.com/saas-accounting/backend/internal/accounting/usecase/floating_subs"
	accountingjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	accountingrecurring "github.com/saas-accounting/backend/internal/accounting/usecase/recurring"
	accountingreports "github.com/saas-accounting/backend/internal/accounting/usecase/reports"
	accountingproject "github.com/saas-accounting/backend/internal/accounting/usecase/project"
	accountingcostcenter "github.com/saas-accounting/backend/internal/accounting/usecase/cost_center"
	accountingadjusting "github.com/saas-accounting/backend/internal/accounting/usecase/adjusting"
	accountingbudget "github.com/saas-accounting/backend/internal/accounting/usecase/budget"
	accountingcurrency "github.com/saas-accounting/backend/internal/accounting/usecase/currency"
	accountingfx "github.com/saas-accounting/backend/internal/accounting/usecase/fx"

	inventoryhttp "github.com/saas-accounting/backend/internal/inventory/delivery/http"

	saleshttp "github.com/saas-accounting/backend/internal/sales/delivery/http"
	salesrepo "github.com/saas-accounting/backend/internal/sales/repository"
	salescustomers "github.com/saas-accounting/backend/internal/sales/usecase/customers"
	salesdocuments "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	salespayments "github.com/saas-accounting/backend/internal/sales/usecase/payments"
	salesposting "github.com/saas-accounting/backend/internal/sales/usecase/posting"
	salesreports "github.com/saas-accounting/backend/internal/sales/usecase/reports"
	salessettings "github.com/saas-accounting/backend/internal/sales/usecase/settings"
	salesstatements "github.com/saas-accounting/backend/internal/sales/usecase/statements"

	purchaseshttp "github.com/saas-accounting/backend/internal/purchases/delivery/http"
	purchasesdomain "github.com/saas-accounting/backend/internal/purchases/domain"
	purchasesposting "github.com/saas-accounting/backend/internal/purchases/posting"
	purchasesrepo "github.com/saas-accounting/backend/internal/purchases/repository"
	purchasesuc "github.com/saas-accounting/backend/internal/purchases/usecase"
	purchasesreports "github.com/saas-accounting/backend/internal/purchases/usecase/reports"
	purchasesstatements "github.com/saas-accounting/backend/internal/purchases/usecase/statements"

	moadianclient "github.com/saas-accounting/backend/internal/moadian/client"
	moadiandelivery "github.com/saas-accounting/backend/internal/moadian/delivery/http"
	moadianrepo "github.com/saas-accounting/backend/internal/moadian/repository"
	moadianuc "github.com/saas-accounting/backend/internal/moadian/usecase"

	subdelivery "github.com/saas-accounting/backend/internal/subscription/delivery/http"
	backupdelivery "github.com/saas-accounting/backend/internal/backup/delivery/http"
	backuprepo "github.com/saas-accounting/backend/internal/backup/repository"
	backupsvc "github.com/saas-accounting/backend/internal/backup/service"
	backupuc "github.com/saas-accounting/backend/internal/backup/usecase"
	platformadminhttp "github.com/saas-accounting/backend/internal/platformadmin/delivery/http"
	platformadminrepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	platformadminuc "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	mfghttp "github.com/saas-accounting/backend/internal/manufacturing/delivery/http"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	mfguc "github.com/saas-accounting/backend/internal/manufacturing/usecase"
	mfgposting "github.com/saas-accounting/backend/internal/manufacturing/usecase/posting"
	payhttp "github.com/saas-accounting/backend/internal/payroll/delivery/http"
	payrepo "github.com/saas-accounting/backend/internal/payroll/repository"
	payuc "github.com/saas-accounting/backend/internal/payroll/usecase"
	payposting "github.com/saas-accounting/backend/internal/payroll/usecase/posting"
	payreports "github.com/saas-accounting/backend/internal/payroll/usecase/reports"
	fahttp "github.com/saas-accounting/backend/internal/fixedassets/delivery/http"
	farepo "github.com/saas-accounting/backend/internal/fixedassets/repository"
	fauc "github.com/saas-accounting/backend/internal/fixedassets/usecase"
	faposting "github.com/saas-accounting/backend/internal/fixedassets/usecase/posting"
	fareports "github.com/saas-accounting/backend/internal/fixedassets/usecase/reports"
	submw "github.com/saas-accounting/backend/internal/subscription/middleware"
	subrepo "github.com/saas-accounting/backend/internal/subscription/repository"
	subuc "github.com/saas-accounting/backend/internal/subscription/usecase"

	treasurydelivery "github.com/saas-accounting/backend/internal/treasury/delivery/http"
	treasuryposting "github.com/saas-accounting/backend/internal/treasury/posting"
	treasuryrepo "github.com/saas-accounting/backend/internal/treasury/repository"
	treasuryuc "github.com/saas-accounting/backend/internal/treasury/usecase"

	accountingtemplates "github.com/saas-accounting/backend/internal/accounting/usecase/templates"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	inventoryrepo "github.com/saas-accounting/backend/internal/inventory/repository"
	invcategories "github.com/saas-accounting/backend/internal/inventory/usecase/categories"
	invdocuments "github.com/saas-accounting/backend/internal/inventory/usecase/documents"
	invdocuments2 "github.com/saas-accounting/backend/internal/inventory/usecase/documents"
	invposting "github.com/saas-accounting/backend/internal/inventory/usecase/posting"
	invproducts "github.com/saas-accounting/backend/internal/inventory/usecase/products"
	invreports "github.com/saas-accounting/backend/internal/inventory/usecase/reports"
	invsettings "github.com/saas-accounting/backend/internal/inventory/usecase/settings"
	invstock "github.com/saas-accounting/backend/internal/inventory/usecase/stock"
	invvaluation "github.com/saas-accounting/backend/internal/inventory/usecase/valuation"
	invwarehouses "github.com/saas-accounting/backend/internal/inventory/usecase/warehouses"
	"github.com/shopspring/decimal"
)

// Container نگهداری تمام dependencies
type Container struct {
	DB    *pgxpool.Pool
	redis *redis.Client

	AuthHandler         *authhttp.Handler
	AccountingHandler   *accountinghttp.Handler
	InventoryHandler    *inventoryhttp.Handler
	SalesHandler        *saleshttp.Handler
	PurchasesHandler    *purchaseshttp.Handler
	TreasuryHandler     *treasurydelivery.Handler
	MoadianHandler      *moadiandelivery.Handler
	SubscriptionHandler *subdelivery.Handler
	BackupHandler       *backupdelivery.Handler
	PlatformAdminHandler *platformadminhttp.Handler
	ManufacturingHandler *mfghttp.Handler
	PayrollHandler       *payhttp.Handler
	FixedAssetsHandler   *fahttp.Handler
	TenantHandler       *tenanthttp.Handler
	RBACHandler         *rbachttp.Handler

	AuthMW         func(http.Handler) http.Handler
	TenantMW       func(http.Handler) http.Handler
	VerifiedMW     func(http.Handler) http.Handler
	SubscriptionMW func(http.Handler) http.Handler

	HealthHandler http.HandlerFunc
}

func Build(cfg *config.Config) (*Container, error) {
	c := &Container{}

	// ── Infrastructure ────────────────────────────────────────────
	db, err := database.NewPostgresPool(cfg.DB)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	c.DB = db

	rdb, err := database.NewRedisClient(cfg.Redis)
	if err != nil {
		return nil, fmt.Errorf("redis: %w", err)
	}
	c.redis = rdb

	jwtSvc := jwtpkg.NewService(cfg.JWT)

	// ── SMS Sender — provider انتخاب می‌شود ───────────────────────
	smsSender := buildSMSSender(cfg.SMS)

	otpCfg := authusecase.OTPConfig{
		CodeTTL:        cfg.OTP.CodeTTL,
		ResendCooldown: cfg.OTP.ResendCooldown,
		HourlyLimit:    cfg.OTP.HourlyLimit,
	}

	// ── Auth ──────────────────────────────────────────────────────
	userRepo := authrepo.NewPostgresUserRepo(db)
	tokenStore := authrepo.NewRedisTokenStore(rdb)
	otpStore := authrepo.NewRedisOTPStore(rdb)
	resetStore := authrepo.NewRedisPasswordResetStore(rdb)

	c.AuthHandler = authhttp.NewHandler(
		authusecase.NewRegisterUseCase(userRepo, otpStore, smsSender, otpCfg),
		authusecase.NewVerifyOTPUseCase(userRepo, otpStore, tokenStore, jwtSvc),
		authusecase.NewResendOTPUseCase(userRepo, otpStore, smsSender, otpCfg),
		authusecase.NewLoginUseCase(userRepo, tokenStore, jwtSvc),
		authusecase.NewRefreshUseCase(userRepo, tokenStore, jwtSvc),
		authusecase.NewLogoutUseCase(tokenStore, jwtSvc),
		authusecase.NewChangePasswordUseCase(userRepo),
		authusecase.NewUpdateProfileUseCase(userRepo),
		authusecase.NewGetMeUseCase(userRepo),
		authusecase.NewForgotPasswordRequestUseCase(userRepo, otpStore, smsSender, otpCfg),
		authusecase.NewForgotPasswordVerifyUseCase(userRepo, otpStore, resetStore),
		authusecase.NewResetPasswordUseCase(userRepo, resetStore, tokenStore),
	)

	// ── RBAC ──────────────────────────────────────────────────────
	roleRepo := rbacrepo.NewRoleRepo(db)
	memberRoleRepo := rbacrepo.NewMemberRoleRepo(db)
	permRepo := rbacrepo.NewPermissionRepo(db)
	memberPermRepo := rbacrepo.NewMemberPermissionRepo(db)
	roleInitializer := rbacrepo.NewRoleInitializerAdapter(memberRoleRepo)

	c.RBACHandler = rbachttp.NewHandler(
		rbacusecase.NewListRolesUseCase(roleRepo),
		rbacusecase.NewCreateRoleUseCase(roleRepo),
		rbacusecase.NewDeleteRoleUseCase(roleRepo),
		rbacusecase.NewUpdateRoleUseCase(roleRepo),
		rbacusecase.NewGetRoleUseCase(roleRepo),
		rbacusecase.NewAssignPermissionsUseCase(roleRepo),
		rbacusecase.NewAssignRolesToMemberUseCase(memberRoleRepo),
		rbacusecase.NewGetMemberRolesUseCase(memberRoleRepo, roleRepo),
		rbacusecase.NewListPermissionsUseCase(permRepo),
		rbacusecase.NewSetMemberPermissions(memberPermRepo),
		rbacusecase.NewGetEffectivePermissions(memberPermRepo),
		rbacusecase.NewGetPermissionMatrix(memberPermRepo),
	)

	// ── Tenant repos (handler ساخته می‌شود بعد از accounting init) ──
	tenantRepo := tenantrepo.NewTenantRepo(db)
	memberRepo := tenantrepo.NewMemberRepo(db)
	fiscalYearRepo := tenantrepo.NewFiscalYearRepo(db)
	userLookup := &userLookupAdapter{users: userRepo}

	// ── Accounting Module ─────────────────────────────────────────
	accountRepo := accountingrepo.NewAccountRepo(db)
	dimTypeRepo := accountingrepo.NewDimensionTypeRepo(db)
	floatingSubRepo := accountingrepo.NewFloatingSubRepo(db)
	projectRepo := accountingrepo.NewProjectRepo(db)
	costCenterRepo := accountingrepo.NewCostCenterRepo(db)
	dimPnLRepo := accountingrepo.NewDimensionalPnLRepo(db)
	adjustingRepo := accountingrepo.NewAdjustingEntryRepo(db)
	budgetRepo := accountingrepo.NewBudgetRepo(db)
	journalRepo := accountingrepo.NewJournalRepo(db)
	fiscalYearAccRepo := accountingrepo.NewFiscalYearRepo(db)
	auditRepo := accountingrepo.NewAuditLogRepo(db)
	txMgr := accountingrepo.NewTxManager(db)
	currencyRepo := accountingrepo.NewCurrencyRepo(db)
	fxRepo := accountingrepo.NewFxRepo(db)

	// Phase 2 repositories
	templateRepo := accountingrepo.NewTemplateRepo(db)
	recurringRepo := accountingrepo.NewRecurringRepo(db)
	aggregationRepo := accountingrepo.NewAggregationRepo(db)

	// Phase 3 repositories
	reportRepo := accountingrepo.NewReportRepo(db)

	// Phase 2 use cases
	expandTemplate := accountingtemplates.NewExpandUseCase(
		templateRepo, journalRepo, accountRepo, dimTypeRepo, floatingSubRepo, fiscalYearAccRepo, auditRepo,
	)

	// Journal use cases (extracted for reuse by inventory posting engine)
	journalCreateDraft := accountingjournal.NewCreateDraftUseCase(journalRepo, accountRepo, dimTypeRepo, fiscalYearAccRepo, auditRepo)
	journalPromoteTemp := accountingjournal.NewPromoteToTempUseCase(journalRepo, auditRepo)
	journalPostFinal := accountingjournal.NewPostFinalUseCase(journalRepo, auditRepo)
	journalReverseEntry := accountingjournal.NewReverseEntryUseCase(journalRepo, accountRepo, dimTypeRepo, fiscalYearAccRepo, auditRepo)

	// Seed UseCase — استفاده مشترک بین Handler و AccountingInitializer
	seedDefaultUC := accountingcoa.NewSeedDefaultUseCase(accountRepo, dimTypeRepo)

	// ── Tenant Handler — حالا با accounting initializer ──
	accountingInit := accountingadapter.NewAccountingInitializer(seedDefaultUC)
	c.TenantHandler = tenanthttp.NewHandler(
		tenantusecase.NewCreateTenantUseCase(tenantRepo, memberRepo, roleInitializer, accountingInit),
		tenantusecase.NewGetTenantUseCase(tenantRepo, memberRepo, fiscalYearRepo),
		tenantusecase.NewListTenantsUseCase(tenantRepo),
		tenantusecase.NewUpdateTenantUseCase(tenantRepo, memberRepo),
		tenantusecase.NewUpdateSettingsUseCase(tenantRepo, memberRepo),
		tenantusecase.NewCreateFiscalYearUseCase(fiscalYearRepo, memberRepo),
		tenantusecase.NewListFiscalYearsUseCase(fiscalYearRepo, memberRepo),
		tenantusecase.NewCloseFiscalYearUseCase(fiscalYearRepo, memberRepo),
		tenantusecase.NewInviteUserUseCase(memberRepo, userLookup, roleInitializer),
		tenantusecase.NewListMembersUseCase(memberRepo),
		tenantusecase.NewRemoveMemberUseCase(memberRepo),
	)

	c.AccountingHandler = accountinghttp.NewHandler(
		accountingcoa.NewCreateUseCase(accountRepo, auditRepo),
		accountingcoa.NewUpdateUseCase(accountRepo, auditRepo),
		accountingcoa.NewDeleteUseCase(accountRepo, auditRepo),
		accountingcoa.NewGetUseCase(accountRepo),
		accountingcoa.NewListUseCase(accountRepo),
		accountingcoa.NewGetTreeUseCase(accountRepo),
		accountingcoa.NewSearchUseCase(accountRepo),
		seedDefaultUC,
		accountingcoa.NewNextCodeUseCase(accountRepo),
		accountingsubs.NewCRUDUseCase(floatingSubRepo, dimTypeRepo, auditRepo),
		floatingSubRepo,
		journalCreateDraft,
		accountingjournal.NewUpdateDraftUseCase(journalRepo, accountRepo, dimTypeRepo, fiscalYearAccRepo, auditRepo),
		accountingjournal.NewDeleteDraftUseCase(journalRepo, auditRepo),
		journalPromoteTemp,
		journalPostFinal,
		accountingjournal.NewDowngradeToDraftUseCase(journalRepo, auditRepo),
		accountingjournal.NewVoidUseCase(journalRepo, auditRepo),
		accountingjournal.NewListUseCase(journalRepo),
		accountingjournal.NewGetUseCase(journalRepo),
		// Phase 2
		accountingjournal.NewCopyEntryUseCase(journalRepo, accountRepo, dimTypeRepo, fiscalYearAccRepo, auditRepo),
		journalReverseEntry,
		// Soft Delete + Renumber
		accountingjournal.NewSoftDeleteUseCase(journalRepo, fiscalYearAccRepo, auditRepo),
		accountingjournal.NewRestoreUseCase(journalRepo, fiscalYearAccRepo, auditRepo),
		accountingjournal.NewListDeletedUseCase(journalRepo),
		accountingjournal.NewDetectGapsUseCase(journalRepo),
		accountingjournal.NewCompactNumbersUseCase(journalRepo, fiscalYearAccRepo, txMgr, auditRepo),
		accountingtemplates.NewCRUDUseCase(templateRepo, auditRepo),
		expandTemplate,
		accountingrecurring.NewCRUDUseCase(recurringRepo, templateRepo, auditRepo),
		accountingrecurring.NewRunDueUseCase(recurringRepo, expandTemplate, fiscalYearAccRepo),
		accountingaggregation.NewAggregateUseCase(journalRepo, aggregationRepo, accountRepo, fiscalYearAccRepo, auditRepo),
		accountingfy.NewCRUDUseCase(fiscalYearAccRepo, auditRepo),
		accountingclosing.NewEngine(
			fiscalYearAccRepo, accountRepo, reportRepo, journalRepo,
			journalCreateDraft, journalPromoteTemp, journalPostFinal,
		),
		// Phase 3 — Reports
		accountingreports.NewTrialBalanceUseCase(reportRepo),
		accountingreports.NewGeneralLedgerUseCase(reportRepo, accountRepo),
		accountingreports.NewSubsidiaryLedgerUseCase(reportRepo, accountRepo, dimTypeRepo),
		accountingreports.NewJournalLedgerUseCase(reportRepo),
		accountingreports.NewBalanceSheetUseCase(reportRepo, accountRepo, fiscalYearAccRepo),
		accountingreports.NewProfitLossUseCase(reportRepo, accountRepo),
		accountingreports.NewCashFlowUseCase(reportRepo, accountRepo),
		accountingreports.NewAccountBrowseUseCase(reportRepo, accountRepo),
		accountingreports.NewExcelExporter(),
		// Cost Centers + Projects
		accountingproject.NewCRUDUseCase(floatingSubRepo, dimTypeRepo, projectRepo),
		accountingcostcenter.NewCRUDUseCase(floatingSubRepo, dimTypeRepo, costCenterRepo),
		accountingreports.NewDimensionalPnLUseCase(dimPnLRepo, floatingSubRepo, dimTypeRepo),
		// Adjusting Entries
		accountingadjusting.NewCRUDUseCase(adjustingRepo, accountRepo, fiscalYearAccRepo),
		accountingadjusting.NewExecuteUseCase(adjustingRepo, journalCreateDraft, journalPromoteTemp, journalPostFinal),
		accountingadjusting.NewReverseUseCase(adjustingRepo, fiscalYearAccRepo, journalCreateDraft, journalPromoteTemp, journalPostFinal),
		// Currencies + FX
		accountingcurrency.NewCRUDUseCase(currencyRepo, fxRepo),
		accountingfx.NewRevaluationUseCase(fxRepo, currencyRepo, accountRepo, fiscalYearAccRepo,
			journalCreateDraft, journalPromoteTemp, journalPostFinal),
		// Budgeting
		accountingbudget.NewCRUDUseCase(budgetRepo, accountRepo, fiscalYearAccRepo),
	)

	// ── Inventory module ─────────────────────────────────────────
	categoryRepo := inventoryrepo.NewCategoryRepo(db)
	productRepo := inventoryrepo.NewProductRepo(db)
	warehouseRepo := inventoryrepo.NewWarehouseRepo(db)
	stockRepo := inventoryrepo.NewStockRepo(db)
	docRepo := inventoryrepo.NewDocumentRepo(db)
	docLineRepo := inventoryrepo.NewDocumentLineRepo(db)
	movementRepo := inventoryrepo.NewMovementRepo(db)
	layerRepo := inventoryrepo.NewValuationLayerRepo(db)
	invSettingsRepo := inventoryrepo.NewSettingsRepo(db)

	valuationEngine := invvaluation.NewEngine(stockRepo, layerRepo, productRepo)

	// Posting engine — wires inventory documents to accounting journal
	postingEngine := invposting.NewPostingEngine(
		invSettingsRepo,
		productRepo,
		journalCreateDraft,
		journalPromoteTemp,
		journalPostFinal,
		journalReverseEntry,
	)

	c.InventoryHandler = inventoryhttp.NewHandler(
		invcategories.NewCRUDUseCase(categoryRepo),
		invproducts.NewCRUDUseCase(productRepo),
		invwarehouses.NewCRUDUseCase(warehouseRepo),
		invdocuments.NewCRUDUseCase(
			docRepo, docLineRepo, movementRepo, stockRepo,
			productRepo, warehouseRepo, valuationEngine, postingEngine,
		),
		invstock.NewUseCase(stockRepo, movementRepo),
		invreports.NewUseCase(stockRepo, movementRepo),
		invsettings.NewUseCase(invSettingsRepo),
	)

	// ── Sales module ─────────────────────────────────────────────
	salesCustomerRepo := salesrepo.NewCustomerRepo(db)
	salesDocRepo := salesrepo.NewSalesDocumentRepo(db)
	salesPaymentRepo := salesrepo.NewPaymentRepo(db)
	salesSettingsRepo := salesrepo.NewSettingsRepo(db)

	salesPostingEngine := salesposting.NewPostingEngine(
		salesSettingsRepo, salesCustomerRepo,
		journalCreateDraft, journalPromoteTemp, journalPostFinal, journalReverseEntry,
	)

	// Inventory integration adapter for sales — wraps inventory doc use case
	invDocUseCase := invdocuments2.NewCRUDUseCase(
		docRepo, docLineRepo, movementRepo, stockRepo,
		productRepo, warehouseRepo, valuationEngine, postingEngine,
	)
	invAdapter := &inventoryAdapter{inv: invDocUseCase}

	salesDocsUseCase := salesdocuments.NewCRUDUseCase(
		salesDocRepo, salesCustomerRepo, salesSettingsRepo,
		salesPostingEngine, invAdapter,
	)

	c.SalesHandler = saleshttp.NewHandler(
		salescustomers.NewCRUDUseCase(salesCustomerRepo),
		salesDocsUseCase,
		salespayments.NewUseCase(salesPaymentRepo, salesDocRepo, salesCustomerRepo, salesSettingsRepo, salesPostingEngine),
		salessettings.NewUseCase(salesSettingsRepo),
		salesreports.NewUseCase(db),
		salesstatements.NewUseCase(db),
	)
	_ = invdomain.InvDocReceipt // keep import used

	// ── Purchases module ──────────────────────────────────────────
	purchSupplierRepo := purchasesrepo.NewSupplierRepo(db)
	purchDocRepo := purchasesrepo.NewPurchaseDocumentRepo(db)
	purchPaymentRepo := purchasesrepo.NewPurchasePaymentRepo(db)
	purchSettingsRepo := purchasesrepo.NewPurchasesSettingsRepo(db)

	// purchases inventory adapter — creates receipt docs (incoming inventory)
	purchInvAdapter := &purchasesInventoryAdapter{inv: invDocUseCase}

	purchPostingEngine := purchasesposting.NewPostingEngine(
		purchSettingsRepo, purchSupplierRepo, purchInvAdapter,
		journalCreateDraft, journalPromoteTemp, journalPostFinal, journalReverseEntry,
	)

	purchDocsUseCase := purchasesuc.NewDocumentCRUD(purchDocRepo, purchPostingEngine)
	purchPaymentsUseCase := purchasesuc.NewPaymentCRUD(purchPaymentRepo, purchDocRepo, purchPostingEngine)
	purchSuppliersUseCase := purchasesuc.NewSupplierCRUD(purchSupplierRepo, purchSettingsRepo)

	c.PurchasesHandler = purchaseshttp.NewHandler(
		purchSuppliersUseCase, purchDocsUseCase, purchPaymentsUseCase,
		purchasesuc.NewSettings(purchSettingsRepo),
		purchasesreports.NewUseCase(db),
		purchasesstatements.NewUseCase(db),
	)
	_ = purchasesdomain.SupplierTypePerson // keep import used

	// ── Treasury ─────────────────────────────────────────────────
	treasCashBoxRepo := treasuryrepo.NewCashBoxRepo(db)
	treasBankRepo := treasuryrepo.NewBankAccountRepo(db)
	treasChequeRepo := treasuryrepo.NewChequeRepo(db)
	treasChequeBookRepo := treasuryrepo.NewChequeBookRepo(db)
	treasTxRepo := treasuryrepo.NewTreasuryTxRepo(db)
	treasTransferRepo := treasuryrepo.NewInternalTransferRepo(db)
	treasStmtRepo := treasuryrepo.NewBankStatementRepo(db)
	treasSettingsRepo := treasuryrepo.NewTreasurySettingsRepo(db)

	treasPosting := treasuryposting.NewEngine(
		treasSettingsRepo, treasCashBoxRepo, treasBankRepo, accountRepo,
		journalCreateDraft, journalPromoteTemp, journalPostFinal, journalReverseEntry,
	)

	treasCashBoxUC := treasuryuc.NewCashBoxUseCase(treasCashBoxRepo)
	treasBankUC := treasuryuc.NewBankAccountUseCase(treasBankRepo)
	treasChequeUC := treasuryuc.NewChequeUseCase(treasChequeRepo, treasPosting)
	treasChequeBookUC := treasuryuc.NewChequeBookUseCase(treasChequeBookRepo)
	treasTxUC := treasuryuc.NewTransactionUseCase(treasTxRepo, treasPosting)
	treasTransferUC := treasuryuc.NewTransferUseCase(treasTransferRepo, treasTxRepo, treasPosting)
	treasStmtUC := treasuryuc.NewStatementUseCase(treasStmtRepo, treasTxRepo)
	treasSettingsUC := treasuryuc.NewSettingsUseCase(treasSettingsRepo)

	c.TreasuryHandler = treasurydelivery.NewHandler(
		treasCashBoxUC, treasBankUC, treasChequeUC, treasChequeBookUC,
		treasTxUC, treasTransferUC, treasStmtUC, treasSettingsUC,
	)

	// ── Moadian (سامانه مؤدیان مالیاتی) ──────────────────────────
	moadianConfigRepo := moadianrepo.NewConfigRepo(db)
	moadianSubmissionRepo := moadianrepo.NewSubmissionRepo(db)
	moadianClient := moadianclient.NewClient()

	moadianConfigUC := moadianuc.NewConfigUseCase(moadianConfigRepo)
	moadianSubmissionUC := moadianuc.NewSubmissionUseCase(
		moadianConfigRepo, moadianSubmissionRepo, moadianClient, db,
	)
	c.MoadianHandler = moadiandelivery.NewHandler(moadianConfigUC, moadianSubmissionUC)

	// ── Subscription (پلن، اشتراک، خرید) ─────────────────
	subPlanRepo := subrepo.NewPlanRepo(db)
	subSubRepo := subrepo.NewSubscriptionRepo(db)
	subPayRepo := subrepo.NewPaymentRepo(db)
	subCfgRepo := subrepo.NewConfigRepo(db)

	subPlanUC := subuc.NewPlanUseCase(subPlanRepo)
	subSubUC := subuc.NewSubscriptionUseCase(subSubRepo)
	subCfgUC := subuc.NewConfigUseCase(subCfgRepo)

	// frontend URL برای ساخت callback
	frontendURL := cfg.App.FrontendURL
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}
	subPayUC := subuc.NewPaymentUseCase(subPayRepo, subPlanRepo, subSubRepo, subCfgRepo, subSubUC, frontendURL)

	c.SubscriptionHandler = subdelivery.NewHandler(subPlanUC, subSubUC, subPayUC, subCfgUC)

	// ── Backup / Restore ─────────────────────────────────────────
	backupDataDir := cfg.App.BackupDataDir
	if backupDataDir == "" {
		backupDataDir = "/data/backups"
	}
	bkBackupRepo := backuprepo.NewBackupRepo(db)
	bkScheduleRepo := backuprepo.NewScheduleRepo(db)
	bkExporter := backupsvc.NewExporter(db, backupDataDir)
	bkRestorer := backupsvc.NewRestorer(db)
	bkSMTP := backupuc.SMTPConfig{
		Host:     cfg.App.SMTPHost,
		Port:     cfg.App.SMTPPort,
		User:     cfg.App.SMTPUser,
		Password: cfg.App.SMTPPass,
		From:     cfg.App.SMTPFrom,
	}
	bkBackupUC := backupuc.NewBackupUseCase(bkBackupRepo, bkScheduleRepo, bkExporter, bkRestorer, bkSMTP)
	bkScheduleUC := backupuc.NewScheduleUseCase(bkScheduleRepo, bkBackupUC)
	c.BackupHandler = backupdelivery.NewHandler(bkBackupUC, bkScheduleUC)

	// ── Platform Admin ───────────────────────────────────────────
	paAdminRepo := platformadminrepo.NewAdminRepo(db)
	paContactRepo := platformadminrepo.NewContactRepo(db)
	paStatsRepo := platformadminrepo.NewStatsRepo(db)
	paCatalogRepo := platformadminrepo.NewCatalogRepo(db)
	paUC := platformadminuc.NewAdminUseCase(paAdminRepo, paContactRepo, paStatsRepo, jwtSvc)
	paCatalogUC := platformadminuc.NewCatalogUseCase(subPlanRepo, paCatalogRepo)
	c.PlatformAdminHandler = platformadminhttp.NewHandler(paUC, paCatalogUC, jwtSvc)

	// ── Manufacturing ────────────────────────────────────────────
	mfgBOMRepo := mfgrepo.NewBOMRepo(db)
	mfgOrderRepo := mfgrepo.NewProductionOrderRepo(db)
	mfgIssueRepo := mfgrepo.NewMaterialIssueRepo(db)
	mfgReceiptRepo := mfgrepo.NewProductionReceiptRepo(db)
	mfgBOMUC := mfguc.NewBOMUseCase(mfgBOMRepo)
	mfgOrderUC := mfguc.NewProductionOrderUseCase(mfgOrderRepo, mfgBOMRepo)

	// موتور حسابداری برای manufacturing
	mfgFYFinder := mfgposting.NewFYFinder(fiscalYearAccRepo)
	mfgPostingEngine := mfgposting.NewPostingEngine(accountRepo, journalCreateDraft, journalPostFinal, mfgFYFinder)

	mfgIssueUC := mfguc.NewMaterialIssueUseCase(mfgIssueRepo, mfgOrderRepo, mfgBOMRepo).
		WithPosting(mfgPostingEngine)
	mfgReceiptUC := mfguc.NewProductionReceiptUseCase(mfgReceiptRepo, mfgOrderRepo, mfgIssueRepo).
		WithPosting(mfgPostingEngine)

	mfgReportsRepo := mfgrepo.NewReportsRepo(db)
	mfgReportsUC := mfguc.NewReportsUseCase(mfgReportsRepo)

	c.ManufacturingHandler = mfghttp.NewHandler(mfgBOMUC, mfgOrderUC, mfgIssueUC, mfgReceiptUC, mfgReportsUC)

	// ── Payroll ──────────────────────────────────────────────────
	payDeptRepo := payrepo.NewDepartmentRepo(db)
	payPositionRepo := payrepo.NewPositionRepo(db)
	payEmployeeRepo := payrepo.NewEmployeeRepo(db)
	payContractRepo := payrepo.NewContractRepo(db)
	paySettingsRepo := payrepo.NewSettingsRepo(db)
	payPeriodRepo := payrepo.NewPeriodRepo(db)
	paySlipRepo := payrepo.NewSlipRepo(db)
	payLoanRepo := payrepo.NewLoanRepo(db)
	payDeptUC := payuc.NewDepartmentUseCase(payDeptRepo)
	payPositionUC := payuc.NewPositionUseCase(payPositionRepo)
	payEmployeeUC := payuc.NewEmployeeUseCase(payEmployeeRepo)
	payContractUC := payuc.NewContractUseCase(payContractRepo, payEmployeeRepo)
	paySettingsUC := payuc.NewSettingsUseCase(paySettingsRepo)
	payCalculatorUC := payuc.NewCalculatorUseCase(payContractRepo, payEmployeeRepo, paySettingsRepo)
	payLoanUC := payuc.NewLoanUseCase(payLoanRepo, payEmployeeRepo)
	paySlipUC := payuc.NewSlipUseCase(paySlipRepo, payPeriodRepo, payContractRepo, payEmployeeRepo, paySettingsRepo, payLoanRepo)
	// PostingEngine — صدور سند Aggregated برای دوره
	payFYFinder := payposting.NewFYFinder(fiscalYearAccRepo)
	payPostingEngine := payposting.NewPostingEngine(accountRepo, journalCreateDraft, journalPostFinal, journalReverseEntry, payFYFinder)
	payPeriodUC := payuc.NewPeriodUseCase(payPeriodRepo, paySlipRepo, payPostingEngine)
	// Reports
	payReportsRepo := payreports.New(db)
	payReportsUC := payreports.NewUseCase(payReportsRepo)
	c.PayrollHandler = payhttp.NewHandler(payDeptUC, payPositionUC, payEmployeeUC, payContractUC, paySettingsUC, payCalculatorUC, payPeriodUC, paySlipUC, payLoanUC, payReportsUC)

	// ── Fixed Assets ─────────────────────────────────────────────
	faCategoryRepo := farepo.NewCategoryRepo(db)
	faAssetRepo := farepo.NewAssetRepo(db)
	faDepPeriodRepo := farepo.NewDepPeriodRepo(db)
	faDepLineRepo := farepo.NewDepLineRepo(db)
	faDisposalRepo := farepo.NewDisposalRepo(db)
	faMaintenanceRepo := farepo.NewMaintenanceRepo(db)
	faCategoryUC := fauc.NewCategoryUseCase(faCategoryRepo)
	faAssetUC := fauc.NewAssetUseCase(faAssetRepo, faCategoryRepo)
	// FA PostingEngine — reuse fyFinder pattern
	faFYFinder := faposting.NewFYFinder(fiscalYearAccRepo)
	faPostingEngine := faposting.NewPostingEngine(accountRepo, journalCreateDraft, journalPostFinal, journalReverseEntry, faFYFinder)
	faDepPeriodUC := fauc.NewDepPeriodUseCase(faDepPeriodRepo, faDepLineRepo, faAssetRepo, faPostingEngine)
	faDisposalUC := fauc.NewDisposalUseCase(faDisposalRepo, faAssetRepo, faPostingEngine)
	faMaintenanceUC := fauc.NewMaintenanceUseCase(faMaintenanceRepo, faAssetRepo, faPostingEngine)
	faReportsRepo := fareports.New(db)
	faReportsUC := fareports.NewUseCase(faReportsRepo)
	c.FixedAssetsHandler = fahttp.NewHandler(faCategoryUC, faAssetUC, faDepPeriodUC, faDisposalUC, faMaintenanceUC, faReportsUC)
	c.SubscriptionMW = submw.EnforceSubscription(subSubUC)

	// ── Middleware ────────────────────────────────────────────────
	c.AuthMW = middleware.NewAuth(jwtSvc, func(token string) bool {
		return tokenStore.IsBlacklisted(context.Background(), token)
	})
	c.TenantMW = middleware.TenantContext(&tenantLoader{repo: memberRepo})
	c.VerifiedMW = middleware.RequireVerified(&verifiedChecker{users: userRepo})

	// ── Health ────────────────────────────────────────────────────
	c.HealthHandler = buildHealthHandler(db)

	return c, nil
}

func MustBuild(cfg *config.Config) *Container {
	c, err := Build(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "container build failed: %v\n", err)
		os.Exit(1)
	}
	return c
}

func (c *Container) Close() {
	if c.DB != nil {
		c.DB.Close()
	}
	if c.redis != nil {
		_ = c.redis.Close()
	}
}

// ── Helpers ───────────────────────────────────────────────────────

func buildSMSSender(cfg config.SMSConfig) sms.Sender {
	switch cfg.Provider {
	case "smsir":
		return sms.NewSMSIRSender(sms.SMSIRConfig{
			APIKey:     cfg.APIKey,
			TemplateID: cfg.TemplateID,
			ParamName:  cfg.ParamName,
		})
	default:
		return sms.NewMockSender()
	}
}

func buildHealthHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		status, code := "healthy", http.StatusOK
		if err := db.Ping(ctx); err != nil {
			status, code = "unhealthy", http.StatusServiceUnavailable
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		fmt.Fprintf(w, `{"status":%q,"time":%q}`, status, time.Now().Format(time.RFC3339))
	}
}

// ── Adapters ──────────────────────────────────────────────────────

// userLookupAdapter — implementer of tenantusecase.UserLookup
// از UserRepository استفاده می‌کند، بدون SQL خام
type userLookupAdapter struct{ users authdomain.UserRepository }

func (u *userLookupAdapter) GetByPhone(ctx context.Context, phone string) (uuid.UUID, error) {
	user, err := u.users.GetByPhone(ctx, phone)
	if err != nil {
		return uuid.Nil, err
	}
	return user.ID, nil
}

func (u *userLookupAdapter) GetByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	user, err := u.users.GetByEmail(ctx, email)
	if err != nil {
		return uuid.Nil, err
	}
	return user.ID, nil
}

// tenantLoader — implementer of middleware.TenantLoader
type tenantLoader struct{ repo tenantdomain.MemberRepository }

func (l *tenantLoader) LoadTenantContext(ctx context.Context, tenantID, userID uuid.UUID) (*middleware.TenantCtxData, error) {
	data, err := l.repo.LoadContextData(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	return &middleware.TenantCtxData{
		TenantUserID:  data.MemberID,
		IsOwner:       data.IsOwner,
		IsActive:      data.IsActive,
		ActiveModules: data.ActiveModules,
		FiscalYearID:  data.FiscalYearID,
		Permissions:   data.Permissions,
	}, nil
}

// verifiedChecker — implements middleware.VerifiedChecker
type verifiedChecker struct{ users authdomain.UserRepository }

func (v *verifiedChecker) IsUserVerified(ctx context.Context, userID uuid.UUID) (bool, error) {
	user, err := v.users.GetByID(ctx, userID)
	if err != nil {
		return false, err
	}
	return user.IsPhoneVerified(), nil
}

// ── Inventory Integration Adapter ─────────────────────────────────
// adapts inventory.CRUDUseCase to sales documents.InventoryIntegration

type inventoryAdapter struct {
	inv *invdocuments2.CRUDUseCase
}

func (a *inventoryAdapter) CreateAndConfirmIssue(
	ctx context.Context,
	tenantID, fiscalYearID, warehouseID, customerID, userID uuid.UUID,
	documentDate string,
	reference string,
	lines []salesdocuments.IssueLineInput,
) (uuid.UUID, error) {
	docDate, err := time.Parse("2006-01-02", documentDate)
	if err != nil {
		return uuid.Nil, err
	}

	invLines := make([]invdomain.DocumentLineInput, 0, len(lines))
	for _, l := range lines {
		invLines = append(invLines, invdomain.DocumentLineInput{
			ProductID: l.ProductID,
			Quantity:  l.Quantity,
			UnitCost:  decimal.Zero, // calculated at confirm via valuation engine
		})
	}

	in := &invdomain.CreateDocumentInput{
		TenantID:          tenantID,
		FiscalYearID:      fiscalYearID,
		DocumentType:      invdomain.DocTypeIssue,
		DocumentDate:      docDate,
		SourceWarehouseID: &warehouseID,
		Reference:         reference,
		CounterpartyID:    &customerID,
		Lines:             invLines,
		CreatedBy:         userID,
	}

	doc, err := a.inv.Create(ctx, in, userID)
	if err != nil {
		return uuid.Nil, err
	}
	confirmed, err := a.inv.Confirm(ctx, tenantID, doc.ID, userID)
	if err != nil {
		return uuid.Nil, err
	}
	return confirmed.ID, nil
}

func (a *inventoryAdapter) ReverseIssue(ctx context.Context, tenantID, invDocID, userID uuid.UUID, reason string) error {
	return a.inv.Void(ctx, tenantID, invDocID, reason, userID)
}

// ── Purchases Inventory Adapter ───────────────────────────────────
// adapts inventory.CRUDUseCase to purchases posting.InventoryAdapter
// — purchase invoice creates an inventory RECEIPT (incoming stock)
// — purchase return creates an inventory ISSUE (outgoing stock back to supplier)

type purchasesInventoryAdapter struct {
	inv *invdocuments2.CRUDUseCase
}

func (a *purchasesInventoryAdapter) CreateDocFromPurchase(
	ctx context.Context,
	doc *purchasesdomain.PurchaseDocument,
	userID uuid.UUID,
) (*uuid.UUID, error) {
	if doc.WarehouseID == nil {
		return nil, nil
	}

	invLines := make([]invdomain.DocumentLineInput, 0, len(doc.Lines))
	for _, l := range doc.Lines {
		invLines = append(invLines, invdomain.DocumentLineInput{
			ProductID: l.ProductID,
			Quantity:  l.Quantity,
			UnitCost:  l.UnitPrice, // purchase price IS the unit cost
		})
	}

	var docType invdomain.InvDocType
	var warehouseField *uuid.UUID
	switch doc.DocumentType {
	case purchasesdomain.PurchaseDocInvoice:
		docType = invdomain.DocTypeReceipt // incoming
		warehouseField = doc.WarehouseID
	case purchasesdomain.PurchaseDocReturn:
		docType = invdomain.DocTypeIssue // outgoing back to supplier
	default:
		return nil, nil
	}

	in := &invdomain.CreateDocumentInput{
		TenantID:       doc.TenantID,
		FiscalYearID:   doc.FiscalYearID,
		DocumentType:   docType,
		DocumentDate:   doc.DocumentDate,
		Reference:      doc.Reference,
		CounterpartyID: &doc.SupplierID,
		Lines:          invLines,
		CreatedBy:      userID,
	}
	if docType == invdomain.DocTypeReceipt {
		in.DestinationWarehouseID = warehouseField
	} else {
		in.SourceWarehouseID = doc.WarehouseID
	}

	created, err := a.inv.Create(ctx, in, userID)
	if err != nil {
		return nil, err
	}
	confirmed, err := a.inv.Confirm(ctx, doc.TenantID, created.ID, userID)
	if err != nil {
		return nil, err
	}
	return &confirmed.ID, nil
}

func (a *purchasesInventoryAdapter) ReverseDoc(
	ctx context.Context,
	tenantID, invDocID, userID uuid.UUID,
	reason string,
) error {
	return a.inv.Void(ctx, tenantID, invDocID, reason, userID)
}

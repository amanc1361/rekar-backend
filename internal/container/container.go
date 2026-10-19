package container

import (
	"log/slog"
	parenewal "github.com/saas-accounting/backend/internal/platformadmin/scheduler"
	"context"
	"fmt"
	"github.com/saas-accounting/backend/internal/onboarding"
	storefrontstages "github.com/saas-accounting/backend/internal/storefront/usecase/stages"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	authhttp "github.com/saas-accounting/backend/internal/auth/delivery/http"
	authdomain "github.com/saas-accounting/backend/internal/auth/domain"
	authrepo "github.com/saas-accounting/backend/internal/auth/repository"
	authusecase "github.com/saas-accounting/backend/internal/auth/usecase"

	agentshttp "github.com/saas-accounting/backend/internal/agents/delivery/http"
	agentsrepo "github.com/saas-accounting/backend/internal/agents/repository"
	agentuc "github.com/saas-accounting/backend/internal/agents/usecase/agent"
	attributionuc "github.com/saas-accounting/backend/internal/agents/usecase/attribution"
	commissionuc "github.com/saas-accounting/backend/internal/agents/usecase/commission"
	visituc "github.com/saas-accounting/backend/internal/agents/usecase/visit"

	// Phase 4: Visitor Portal
	notifhttp "github.com/saas-accounting/backend/internal/notification/delivery/http"
	notifrepo "github.com/saas-accounting/backend/internal/notification/repository"
	notifscheduler "github.com/saas-accounting/backend/internal/notification/scheduler"
	notifcrud "github.com/saas-accounting/backend/internal/notification/usecase/crud"
	notifengine "github.com/saas-accounting/backend/internal/notification/usecase/engine"
	poshttp "github.com/saas-accounting/backend/internal/pos/delivery/http"
	posrepo "github.com/saas-accounting/backend/internal/pos/repository"
	posdevice "github.com/saas-accounting/backend/internal/pos/usecase/device"
	possettlement "github.com/saas-accounting/backend/internal/pos/usecase/settlement"
	postransaction "github.com/saas-accounting/backend/internal/pos/usecase/transaction"
	pricinghttp "github.com/saas-accounting/backend/internal/pricing/delivery/http"
	pricingrepo "github.com/saas-accounting/backend/internal/pricing/repository"
	pricingcoupon "github.com/saas-accounting/backend/internal/pricing/usecase/coupon"
	pricinglist "github.com/saas-accounting/backend/internal/pricing/usecase/pricelist"
	rbachttp "github.com/saas-accounting/backend/internal/rbac/delivery/http"
	rbacrepo "github.com/saas-accounting/backend/internal/rbac/repository"
	rbacusecase "github.com/saas-accounting/backend/internal/rbac/usecase"
	visitorauthhttp "github.com/saas-accounting/backend/internal/visitor_auth/delivery/http"
	visitorauthrepo "github.com/saas-accounting/backend/internal/visitor_auth/repository"
	credentialuc "github.com/saas-accounting/backend/internal/visitor_auth/usecase/credential"
	sessionuc "github.com/saas-accounting/backend/internal/visitor_auth/usecase/session"
	visitorportalhttp "github.com/saas-accounting/backend/internal/visitor_portal/delivery/http"
	"github.com/saas-accounting/backend/pkg/storage"
	"github.com/saas-accounting/backend/pkg/visitorjwt"

	"github.com/saas-accounting/backend/internal/container/adapter"

	"github.com/saas-accounting/backend/internal/shared/middleware"
	tenanthttp "github.com/saas-accounting/backend/internal/tenant/delivery/http"
	tenantdomain "github.com/saas-accounting/backend/internal/tenant/domain"
	tenantrepo "github.com/saas-accounting/backend/internal/tenant/repository"
	tenantusecase "github.com/saas-accounting/backend/internal/tenant/usecase"

	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/database"
	jwtpkg "github.com/saas-accounting/backend/pkg/jwt"
	"github.com/saas-accounting/backend/pkg/sms"

	accountingadapter "github.com/saas-accounting/backend/internal/accounting/adapter"
	accountinghttp "github.com/saas-accounting/backend/internal/accounting/delivery/http"
	accountingrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	accountinguc "github.com/saas-accounting/backend/internal/accounting/usecase"
	accountingadjusting "github.com/saas-accounting/backend/internal/accounting/usecase/adjusting"
	accountingaggregation "github.com/saas-accounting/backend/internal/accounting/usecase/aggregation"
	accountingbank "github.com/saas-accounting/backend/internal/accounting/usecase/bank"
	accountingbudget "github.com/saas-accounting/backend/internal/accounting/usecase/budget"
	accountingcoa "github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
	accountingcheque "github.com/saas-accounting/backend/internal/accounting/usecase/cheque"
	accountingclosing "github.com/saas-accounting/backend/internal/accounting/usecase/closing"
	accountingcostcenter "github.com/saas-accounting/backend/internal/accounting/usecase/cost_center"
	accountingcurrency "github.com/saas-accounting/backend/internal/accounting/usecase/currency"
	accountingdashboard "github.com/saas-accounting/backend/internal/accounting/usecase/dashboard"
	accountingfy "github.com/saas-accounting/backend/internal/accounting/usecase/fiscal_year"
	accountingsubs "github.com/saas-accounting/backend/internal/accounting/usecase/floating_subs"
	accountingfx "github.com/saas-accounting/backend/internal/accounting/usecase/fx"
	accountingjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	accountingproject "github.com/saas-accounting/backend/internal/accounting/usecase/project"
	accountingrecurring "github.com/saas-accounting/backend/internal/accounting/usecase/recurring"
	accountingreports "github.com/saas-accounting/backend/internal/accounting/usecase/reports"

	inventoryhttp "github.com/saas-accounting/backend/internal/inventory/delivery/http"
	searchpkg "github.com/saas-accounting/backend/internal/search"

	purchsuppliers "github.com/saas-accounting/backend/internal/purchases/usecase/suppliers"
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

	activityhttp "github.com/saas-accounting/backend/internal/activity/delivery/http"
	activityrepo "github.com/saas-accounting/backend/internal/activity/repository"
	activityuc "github.com/saas-accounting/backend/internal/activity/usecase"
	backupdelivery "github.com/saas-accounting/backend/internal/backup/delivery/http"
	backuprepo "github.com/saas-accounting/backend/internal/backup/repository"
	backupsvc "github.com/saas-accounting/backend/internal/backup/service"
	backupuc "github.com/saas-accounting/backend/internal/backup/usecase"
	fahttp "github.com/saas-accounting/backend/internal/fixedassets/delivery/http"
	farepo "github.com/saas-accounting/backend/internal/fixedassets/repository"
	fauc "github.com/saas-accounting/backend/internal/fixedassets/usecase"
	faposting "github.com/saas-accounting/backend/internal/fixedassets/usecase/posting"
	fareports "github.com/saas-accounting/backend/internal/fixedassets/usecase/reports"
	tickethttp "github.com/saas-accounting/backend/internal/ticketing/delivery/http"
	ticketrepo "github.com/saas-accounting/backend/internal/ticketing/repository"
	ticketuc "github.com/saas-accounting/backend/internal/ticketing/usecase"
	mfghttp "github.com/saas-accounting/backend/internal/manufacturing/delivery/http"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	mfguc "github.com/saas-accounting/backend/internal/manufacturing/usecase"
	mfgposting "github.com/saas-accounting/backend/internal/manufacturing/usecase/posting"
	payhttp "github.com/saas-accounting/backend/internal/payroll/delivery/http"
	payrepo "github.com/saas-accounting/backend/internal/payroll/repository"
	payuc "github.com/saas-accounting/backend/internal/payroll/usecase"
	payposting "github.com/saas-accounting/backend/internal/payroll/usecase/posting"
	payreports "github.com/saas-accounting/backend/internal/payroll/usecase/reports"
	platformadminhttp "github.com/saas-accounting/backend/internal/platformadmin/delivery/http"
	platformadminrepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	platformadminuc "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	subdelivery "github.com/saas-accounting/backend/internal/subscription/delivery/http"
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
	invstockcount "github.com/saas-accounting/backend/internal/inventory/usecase/stockcount"
	invtracking "github.com/saas-accounting/backend/internal/inventory/usecase/tracking"
	invvaluation "github.com/saas-accounting/backend/internal/inventory/usecase/valuation"
	invwarehouses "github.com/saas-accounting/backend/internal/inventory/usecase/warehouses"

	// Phase 5 (Storefront/POS)
	storefronthttp "github.com/saas-accounting/backend/internal/storefront/delivery/http"
	storefrontrepo "github.com/saas-accounting/backend/internal/storefront/repository"
	"github.com/saas-accounting/backend/internal/storefront/usecase/cashier"
	checkoutuc "github.com/saas-accounting/backend/internal/storefront/usecase/checkout"
	invoiceuc "github.com/saas-accounting/backend/internal/storefront/usecase/invoice"
	orderuc "github.com/saas-accounting/backend/internal/storefront/usecase/order"
	"github.com/saas-accounting/backend/internal/storefront/usecase/session"

	// Phase E (Payment Gateway)
	paymenthttp "github.com/saas-accounting/backend/internal/payment/delivery/http"
	paymentdomain "github.com/saas-accounting/backend/internal/payment/domain"
	paymentprovider "github.com/saas-accounting/backend/internal/payment/provider"
	paymentrepo "github.com/saas-accounting/backend/internal/payment/repository"
	paymentuc "github.com/saas-accounting/backend/internal/payment/usecase"

	"github.com/shopspring/decimal"
)

// Container نگهداری تمام dependencies
type Container struct {
	DB    *pgxpool.Pool
	redis *redis.Client

	AuthHandler             *authhttp.Handler
	AccountingHandler       *accountinghttp.Handler
	AccountingImportHandler *accountinghttp.ImportHandler
	InventoryHandler        *inventoryhttp.Handler
	InventoryImportHandler  *inventoryhttp.ImportHandler
	SearchHandler           *searchpkg.Handler
	SalesHandler            *saleshttp.Handler
	PurchasesHandler        *purchaseshttp.Handler
	TreasuryHandler         *treasurydelivery.Handler
	MoadianHandler          *moadiandelivery.Handler
	SubscriptionHandler     *subdelivery.Handler
	BackupHandler           *backupdelivery.Handler
	PlatformAdminHandler    *platformadminhttp.Handler
	ManufacturingHandler    *mfghttp.Handler
	PayrollHandler          *payhttp.Handler
	FixedAssetsHandler      *fahttp.Handler
	TicketingHandler        *tickethttp.Handler
	TenantHandler           *tenanthttp.Handler
	RBACHandler             *rbachttp.Handler

	NotificationHandler   *notifhttp.Handler
	NotificationScheduler *notifscheduler.Scheduler
	RenewalScheduler      *parenewal.RenewalScheduler

	POSHandler *poshttp.Handler

	PricingHandler *pricinghttp.Handler
	AgentsHandler  *agentshttp.Handler

	// Phase 4: Visitor Portal
	VisitorAuthHandler   *visitorauthhttp.Handler
	VisitorPortalHandler *visitorportalhttp.Handler
	VisitorMW            func(http.Handler) http.Handler

	AuthMW         func(http.Handler) http.Handler
	TenantMW       func(http.Handler) http.Handler
	VerifiedMW     func(http.Handler) http.Handler
	SubscriptionMW func(http.Handler) http.Handler

	// Phase 5 (Storefront/POS)
	StorefrontHandler *storefronthttp.Handler
	OnlineHandler     *storefronthttp.OnlineHandler
	StagesHandler     *storefronthttp.StagesHandler
	CashierAuthMW     func(http.Handler) http.Handler

	// Phase E (Payment Gateway)
	PaymentHandler *paymenthttp.PaymentHandler

	// لاگ فعالیت سطح شرکت
	ActivityHandler *activityhttp.Handler
	ActivityUC      *activityuc.ActivityUseCase

	HealthHandler http.HandlerFunc

	// Phase 4.2: file storage برای serve static files
	fileStorage storage.Storage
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

	// ── Auth (بدون AuthHandler — موقت — بعد از tenant repos ساخته می‌شود) ──
	userRepo := authrepo.NewPostgresUserRepo(db)
	tokenStore := authrepo.NewRedisTokenStore(rdb)
	otpStore := authrepo.NewRedisOTPStore(rdb)
	resetStore := authrepo.NewRedisPasswordResetStore(rdb)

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
		memberRoleRepo, // بررسی تعلق عضو به شرکت (scope guard)
	)

	// ── Tenant repos (handler ساخته می‌شود بعد از accounting init) ──
	tenantRepo := tenantrepo.NewTenantRepo(db)
	memberRepo := tenantrepo.NewMemberRepo(db)
	fiscalYearRepo := tenantrepo.NewFiscalYearRepo(db)
	invitationRepo := tenantrepo.NewInvitationRepo(db)
	userLookup := &userLookupAdapter{users: userRepo}

	// ── حالا AuthHandler با AcceptInvitation که به invitationRepo نیاز دارد ──
	invitationStore := adapter.NewInvitationStoreAdapter(invitationRepo)
	tenantAdder := adapter.NewTenantAdderAdapter(memberRepo, roleInitializer)
	acceptInvitationUC := authusecase.NewAcceptInvitationUseCase(
		userRepo, invitationStore, tenantAdder, jwtSvc,
	)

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
		acceptInvitationUC,
	)

	// ── Accounting Module ─────────────────────────────────────────
	accountRepo := accountingrepo.NewAccountRepo(db)
	dimTypeRepo := accountingrepo.NewDimensionTypeRepo(db)
	floatingSubRepo := accountingrepo.NewFloatingSubRepo(db)
	projectRepo := accountingrepo.NewProjectRepo(db)
	costCenterRepo := accountingrepo.NewCostCenterRepo(db)
	dimPnLRepo := accountingrepo.NewDimensionalPnLRepo(db)
	adjustingRepo := accountingrepo.NewAdjustingEntryRepo(db)
	budgetRepo := accountingrepo.NewBudgetRepo(db)
	bankRepo := accountingrepo.NewBankRepo(db)
	dashboardRepo := accountingrepo.NewDashboardRepo(db)
	chequeRepo := accountingrepo.NewChequeRepo(db)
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
	journalBulkPromote := accountingjournal.NewBulkPromoteUseCase(journalRepo, journalPromoteTemp, journalPostFinal)
	journalReverseEntry := accountingjournal.NewReverseEntryUseCase(journalRepo, accountRepo, dimTypeRepo, fiscalYearAccRepo, auditRepo)

	// Seed UseCase — استفاده مشترک بین Handler و AccountingInitializer
	seedDefaultUC := accountingcoa.NewSeedDefaultUseCase(accountRepo, dimTypeRepo)

	// ── Tenant Handler — حالا با accounting initializer ──
	accountingInit := accountingadapter.NewAccountingInitializer(seedDefaultUC)

	// Phase 4.7: SmartInvite + Accept Invitation
	inviteSender := adapter.NewInviteSenderAdapter(smsSender)
	tenantInfo := adapter.NewTenantInfoAdapter(tenantRepo, userRepo)
	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}
	smartInviteUC := tenantusecase.NewSmartInviteUseCase(
		memberRepo, userLookup, invitationRepo, roleInitializer,
		inviteSender, tenantInfo, frontendURL,
	)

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
		smartInviteUC,
		tenantusecase.NewListMembersUseCase(memberRepo),
		tenantusecase.NewRemoveMemberUseCase(memberRepo),
		invitationRepo,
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
		accountingreports.NewAccountBalanceUseCase(reportRepo),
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
		// Banking
		accountingbank.NewCRUDUseCase(bankRepo, accountRepo),
		// Dashboard
		accountingdashboard.NewSnapshotUseCase(dashboardRepo, fiscalYearAccRepo),
		// Cheque
		accountingcheque.NewCRUDUseCase(chequeRepo, bankRepo, accountRepo, fiscalYearAccRepo,
			journalCreateDraft, journalPromoteTemp, journalPostFinal),
		// Bulk promote (تبدیل گروهی وضعیت اسناد)
		journalBulkPromote,
	)
	// گزارش‌های پیشرفته: تراز تفصیلی شناور + سن مطالبات/بدهی‌ها
	c.AccountingHandler.SetAdvancedReports(
		accountingreports.NewFloatingTrialBalanceUseCase(reportRepo, accountRepo, dimTypeRepo),
		accountingreports.NewAgingUseCase(reportRepo, accountRepo, dimTypeRepo),
	)

	// هندلر ایمپورت سپیدار (مستقل)
	c.AccountingImportHandler = accountinghttp.NewImportHandler(
		accountinguc.NewSepidarImportUseCase(accountRepo, floatingSubRepo, dimTypeRepo, journalRepo, fiscalYearAccRepo, auditRepo),
		journalCreateDraft,
		accountinguc.NewJournalPromoter(journalPromoteTemp, journalPostFinal),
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

	// Phase 4.2: Storage برای upload عکس‌ها
	// Provider configurable: "local" (default) یا "s3"
	var fileStorage storage.Storage
	switch cfg.Storage.Provider {
	case "s3":
		s3st, s3Err := storage.NewS3(context.Background(), storage.S3Config{
			Endpoint:       cfg.Storage.S3Endpoint,
			Region:         cfg.Storage.S3Region,
			Bucket:         cfg.Storage.S3Bucket,
			Prefix:         cfg.Storage.S3Prefix,
			AccessKey:      cfg.Storage.S3AccessKey,
			SecretKey:      cfg.Storage.S3SecretKey,
			ForcePathStyle: cfg.Storage.S3ForcePathStyle,
			PublicRead:     cfg.Storage.S3PublicRead,
			PublicURL:      cfg.Storage.PublicURL,
		})
		if s3Err != nil {
			// non-fatal: continue without storage
			fileStorage = nil
		} else {
			fileStorage = s3st
		}
	default: // "local" یا empty
		localSt, localErr := storage.NewLocal(cfg.Storage.LocalDir, cfg.Storage.PublicURL)
		if localErr != nil {
			fileStorage = nil
		} else {
			fileStorage = localSt
		}
	}
	c.fileStorage = fileStorage

	productsUseCase := invproducts.NewCRUDUseCase(productRepo)
	productUnitRepo := inventoryrepo.NewProductUnitRepo(db)
	productsUseCase.SetUnitRepo(productUnitRepo)
	productsUseCase.SetOptionRepo(inventoryrepo.NewProductOptionRepo(db))
	productsUseCase.SetCategoryRepo(categoryRepo)
	importDocsUC := invdocuments.NewCRUDUseCase(
		docRepo, docLineRepo, movementRepo, stockRepo,
		productRepo, warehouseRepo, invSettingsRepo, valuationEngine, postingEngine,
	)
	c.InventoryImportHandler = inventoryhttp.NewImportHandler(
		invproducts.NewImportUseCase(productRepo, categoryRepo),
		invproducts.NewOpeningStockUseCase(productRepo, importDocsUC),
		invproducts.NewWarehouseDocUseCase(productRepo, importDocsUC),
	)
	c.SearchHandler = searchpkg.NewHandler(searchpkg.NewRepository(db))

	invReportsUseCase := invreports.NewUseCase(stockRepo, movementRepo)
	invReportsUseCase.SetReorderRepo(inventoryrepo.NewReorderRepo(db)) // پیشنهاد سفارش خرید

	c.InventoryHandler = inventoryhttp.NewHandler(
		invcategories.NewCRUDUseCase(categoryRepo),
		productsUseCase,
		invwarehouses.NewCRUDUseCase(warehouseRepo),
		invdocuments.NewCRUDUseCase(
			docRepo, docLineRepo, movementRepo, stockRepo,
			productRepo, warehouseRepo, invSettingsRepo, valuationEngine, postingEngine,
		),
		invstock.NewUseCase(stockRepo, movementRepo),
		invReportsUseCase,
		invsettings.NewUseCase(invSettingsRepo),
		fileStorage,
	)
	// بچ/سری ساخت و شماره سریال
	batchRepo := inventoryrepo.NewBatchRepo(db)
	serialRepo := inventoryrepo.NewSerialRepo(db)
	c.InventoryHandler.SetImageRepo(inventoryrepo.NewProductImageRepo(db))
	c.InventoryHandler.SetTrackingUseCase(
		invtracking.NewUseCase(batchRepo, serialRepo, productRepo),
	)
	// انبارگردانی
	stockCountRepo := inventoryrepo.NewStockCountRepo(db)
	invDocsUC := invdocuments.NewCRUDUseCase(
		docRepo, docLineRepo, movementRepo, stockRepo,
		productRepo, warehouseRepo, invSettingsRepo, valuationEngine, postingEngine,
	)
	c.InventoryHandler.SetStockCountUseCase(
		invstockcount.NewUseCase(stockCountRepo, invDocsUC, invSettingsRepo,
			func(ctx context.Context, tenantID uuid.UUID, _ time.Time) (uuid.UUID, error) {
				fy, err := fiscalYearRepo.GetActive(ctx, tenantID)
				if err != nil {
					return uuid.Nil, err
				}
				return fy.ID, nil
			},
		),
	)

	// ── Sales module ─────────────────────────────────────────────
	salesCustomerRepo := salesrepo.NewCustomerRepo(db)
	salesDocRepo := salesrepo.NewSalesDocumentRepo(db)
	salesPaymentRepo := salesrepo.NewPaymentRepo(db)
	salesSettingsRepo := salesrepo.NewSettingsRepo(db)

	salesPostingEngine := salesposting.NewPostingEngine(
		salesSettingsRepo, salesCustomerRepo,
		journalCreateDraft, journalPromoteTemp, journalPostFinal, journalReverseEntry,
		accountRepo, dimTypeRepo, floatingSubRepo,
	)

	// Inventory integration adapter for sales — wraps inventory doc use case
	invDocUseCase := invdocuments2.NewCRUDUseCase(
		docRepo, docLineRepo, movementRepo, stockRepo,
		productRepo, warehouseRepo, invSettingsRepo, valuationEngine, postingEngine,
	)
	invAdapter := &inventoryAdapter{inv: invDocUseCase}

	// ── Pricing (Phase 1: Price Lists & Coupons) ───────────────────
	// قبل از sales init می‌شود تا بتوانیم adapter را به sales پاس بدهیم.
	pricingRepository := pricingrepo.New(db)
	priceListUC := pricinglist.New(pricingRepository)
	couponUC := pricingcoupon.New(pricingRepository)
	c.PricingHandler = pricinghttp.NewHandler(priceListUC, couponUC)

	// adapter: pricing module را به interface مورد نیاز sales تبدیل می‌کند
	salesPricingAdapter := &pricingAdapter{
		priceListUC: priceListUC,
		couponUC:    couponUC,
		repo:        pricingRepository,
	}

	// ── Agents (Phase 3: Sales Agents, Commissions, Visits) ────────
	agentsRepository := agentsrepo.New(db)
	agentUseCase := agentuc.New(agentsRepository)
	commissionUseCase := commissionuc.New(agentsRepository)
	attributionUseCase := attributionuc.New(agentsRepository)
	visitUseCase := visituc.New(agentsRepository)
	c.AgentsHandler = agentshttp.NewHandler(
		agentUseCase, commissionUseCase, attributionUseCase, visitUseCase,
	)

	// adapter: agents/commission را به interface مورد نیاز sales تبدیل می‌کند
	salesCommissionAdapter := &commissionAdapter{
		commissionUC: commissionUseCase,
		repo:         agentsRepository,
	}

	// Phase 3.1: posting adapter برای ساخت journal entries هنگام approve/pay کمیسیون
	commissionPostAdapter := &commissionPostingAdapter{
		salesSettings: salesSettingsRepo,
		fiscalYears:   fiscalYearAccRepo,
		createDraft:   journalCreateDraft,
		promoteTemp:   journalPromoteTemp,
		postFinal:     journalPostFinal,
	}
	commissionUseCase.SetPosting(commissionPostAdapter)

	// ── Phase 4: Visitor Portal Authentication ────────────────────
	// از همان JWT secret اصلی استفاده می‌کنیم، با expiry طولانی‌تر (یک هفته)
	visitorJwtService := visitorjwt.NewService(cfg.JWT.Secret, 7*24*time.Hour)
	visitorAuthRepo := visitorauthrepo.New(db)
	credentialUseCase := credentialuc.New(visitorAuthRepo, agentsRepository)
	visitorSessionUC := sessionuc.New(visitorAuthRepo, agentsRepository, visitorJwtService)
	c.VisitorAuthHandler = visitorauthhttp.NewHandler(credentialUseCase, visitorSessionUC)
	c.VisitorMW = middleware.VisitorAuth(visitorSessionUC)

	salesDocsUseCase := salesdocuments.NewCRUDUseCase(
		salesDocRepo, salesCustomerRepo, salesSettingsRepo,
		salesPostingEngine, invAdapter, salesPricingAdapter, salesCommissionAdapter,
	)

	salesCustomersUseCase := salescustomers.NewCRUDUseCase(salesCustomerRepo)
	salesPaymentsUseCase := salespayments.NewUseCase(salesPaymentRepo, salesDocRepo, salesCustomerRepo, salesSettingsRepo, salesPostingEngine, salesCommissionAdapter)
	// تسویه‌ی خودکار فاکتور نقدی/کارت هنگام تأیید
	salesDocsUseCase.SetPaymentIntegration(salesPaymentsUseCase)

	c.SalesHandler = saleshttp.NewHandler(
		salesCustomersUseCase,
		salesDocsUseCase,
		salesPaymentsUseCase,
		salessettings.NewUseCase(salesSettingsRepo),
		salesreports.NewUseCase(db),
		salesstatements.NewUseCase(db),
	)
	// پیوست فایل روی خط فاکتور (طرح بنر / مشخصات سفارش)
	c.SalesHandler.SetAttachments(fileStorage, salesrepo.NewAttachmentRepo(db))
	// تفصیلی مشتری on-demand برای انتخاب‌گر تفصیلی سند دستی
	c.SalesHandler.SetEnsureSubUseCase(
		salescustomers.NewEnsureSubUseCase(salesCustomerRepo, dimTypeRepo, floatingSubRepo),
	)

	// Phase 4: Visitor Portal handlers (پس از sales تا UC ها در دسترس باشند)
	visitorProductsAdapter := &visitorProductAdapter{productsUC: productsUseCase}
	visitorVisitsAdapter := &visitorVisitAdapter{visitUC: visitUseCase}
	c.VisitorPortalHandler = visitorportalhttp.NewHandler(
		salesCustomersUseCase, salesDocsUseCase, visitorProductsAdapter, visitorVisitsAdapter,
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
	// تفصیلی تأمین‌کننده on-demand
	c.PurchasesHandler.SetEnsureSubUseCase(
		purchsuppliers.NewEnsureSubUseCase(purchSupplierRepo, dimTypeRepo, floatingSubRepo),
	)
	_ = purchasesdomain.SupplierTypePerson // keep import used

	// ── Treasury ─────────────────────────────────────────────────
	treasCashBoxRepo := treasuryrepo.NewCashBoxRepo(db)
	treasBankRepo := treasuryrepo.NewBankAccountRepo(db)
	treasChequeBookRepo := treasuryrepo.NewChequeBookRepo(db)
	treasTxRepo := treasuryrepo.NewTreasuryTxRepo(db)
	treasTransferRepo := treasuryrepo.NewInternalTransferRepo(db)
	treasStmtRepo := treasuryrepo.NewBankStatementRepo(db)
	treasSettingsRepo := treasuryrepo.NewTreasurySettingsRepo(db)

	// ── راه‌اندازی خودکار مستأجر (onboarding) ──
	// همه‌ی repoهای لازم تا اینجا تعریف شده‌اند؛ با setter به TenantHandler تزریق می‌شود.
	onboardingUC := onboarding.NewUseCase(
		tenantRepo, accountRepo, seedDefaultUC, warehouseRepo,
		salesSettingsRepo, invSettingsRepo, purchSettingsRepo, treasSettingsRepo,
	)
	c.TenantHandler.SetOnboardingUseCase(onboardingUC)

	treasPosting := treasuryposting.NewEngine(
		treasSettingsRepo, treasCashBoxRepo, treasBankRepo, accountRepo,
		journalCreateDraft, journalPromoteTemp, journalPostFinal, journalReverseEntry,
	)

	treasCashBoxUC := treasuryuc.NewCashBoxUseCase(treasCashBoxRepo)
	treasBankUC := treasuryuc.NewBankAccountUseCase(treasBankRepo)
	treasChequeBookUC := treasuryuc.NewChequeBookUseCase(treasChequeBookRepo)
	treasTxUC := treasuryuc.NewTransactionUseCase(treasTxRepo, treasPosting)
	treasTransferUC := treasuryuc.NewTransferUseCase(treasTransferRepo, treasTxRepo, treasPosting)
	treasStmtUC := treasuryuc.NewStatementUseCase(treasStmtRepo, treasTxRepo)
	treasSettingsUC := treasuryuc.NewSettingsUseCase(treasSettingsRepo)
	treasDashboardUC := treasuryuc.NewDashboardUseCase(treasTxRepo, treasCashBoxRepo, treasBankRepo)

	c.TreasuryHandler = treasurydelivery.NewHandler(
		treasCashBoxUC, treasBankUC, treasChequeBookUC,
		treasTxUC, treasTransferUC, treasStmtUC, treasSettingsUC,
		treasDashboardUC,
	)

	// ── Moadian (سامانه مؤدیان مالیاتی) ──────────────────────────
	moadianConfigRepo := moadianrepo.NewConfigRepo(db)
	moadianSubmissionRepo := moadianrepo.NewSubmissionRepo(db)
	moadianClient := moadianclient.NewClient()

	moadianConfigUC := moadianuc.NewConfigUseCase(moadianConfigRepo)
	moadianSubmissionUC := moadianuc.NewSubmissionUseCase(
		moadianConfigRepo, moadianSubmissionRepo, moadianClient, db,
	)
	moadianSeasonalUC := moadianuc.NewSeasonalReportUseCase(db)
	moadianVATUC := moadianuc.NewVATReturnUseCase(db)
	c.MoadianHandler = moadiandelivery.NewHandler(moadianConfigUC, moadianSubmissionUC, moadianSeasonalUC, moadianVATUC)

	// ── Subscription (پلن، اشتراک، خرید) ─────────────────
	subPlanRepo := subrepo.NewPlanRepo(db)
	subSubRepo := subrepo.NewSubscriptionRepo(db)
	subPayRepo := subrepo.NewPaymentRepo(db)
	subCfgRepo := subrepo.NewConfigRepo(db)

	subPlanUC := subuc.NewPlanUseCase(subPlanRepo)
	subSubUC := subuc.NewSubscriptionUseCase(subSubRepo)
	subCfgUC := subuc.NewConfigUseCase(subCfgRepo)

	// frontend URL برای ساخت callback (از env یا config)
	frontendURL = cfg.App.FrontendURL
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
	// آپلود backup ها به storage (S3) در صورت پیکربندی
	if fileStorage != nil {
		bkBackupUC.SetStorage(fileStorage)
	}
	bkScheduleUC := backupuc.NewScheduleUseCase(bkScheduleRepo, bkBackupUC)
	c.BackupHandler = backupdelivery.NewHandler(bkBackupUC, bkScheduleUC)

	// لاگ فعالیت سطح شرکت
	activityRepo := activityrepo.NewActivityRepo(db)
	c.ActivityUC = activityuc.NewActivityUseCase(activityRepo)
	c.ActivityHandler = activityhttp.NewHandler(c.ActivityUC)

	// ── Platform Admin ───────────────────────────────────────────
	paAdminRepo := platformadminrepo.NewAdminRepo(db)
	paContactRepo := platformadminrepo.NewContactRepo(db)
	paStatsRepo := platformadminrepo.NewStatsRepo(db)
	paCatalogRepo := platformadminrepo.NewCatalogRepo(db)

	// خرید ماژولی: همان موتور قیمت پنل ادمین، تا قیمت مشتری و قیمت
	// پشتیبان یکی باشد.
	subPayUC.SetModulePurchase(subuc.NewModulePurchaseUseCase(
		platformadminuc.NewBillingUseCase(paCatalogRepo), subPayRepo))
	c.SubscriptionHandler.SetModulePurchase(subuc.NewModulePurchaseUseCase(
		platformadminuc.NewBillingUseCase(paCatalogRepo), subPayRepo))
	c.SubscriptionHandler.SetModuleCatalog(platformadminuc.NewBillingUseCase(paCatalogRepo))
	c.SubscriptionHandler.SetStatusProvider(paCatalogRepo)
	c.SubscriptionHandler.SetAutoRenewSetter(paCatalogRepo)
	c.SubscriptionHandler.SetAutoRenewReader(paCatalogRepo)

	// تمدید خودکار اشتراک‌های نزدیک انقضا (روزی یک بار)
	c.RenewalScheduler = parenewal.New(
		platformadminuc.NewRenewalUseCase(
			paCatalogRepo,
			platformadminuc.NewBillingUseCase(paCatalogRepo),
			slog.Default(),
		),
		24*time.Hour,
		slog.Default(),
	)
	paUC := platformadminuc.NewAdminUseCase(paAdminRepo, paContactRepo, paStatsRepo, jwtSvc)
	// تزریق مدیریت دستی اشتراک (آداپتور برای تطبیق امضای any)
	paUC.SetSubscriptionManager(&platformAdminSubAdapter{sub: subSubUC})
	paCatalogUC := platformadminuc.NewCatalogUseCase(subPlanRepo, paCatalogRepo)
	paCatalogUC.SetBilling(platformadminuc.NewBillingUseCase(paCatalogRepo)) // قیمت در لندینگ
	c.PlatformAdminHandler = platformadminhttp.NewHandler(paUC, paCatalogUC, jwtSvc)
	c.PlatformAdminHandler.SetBilling(platformadminuc.NewBillingUseCase(paCatalogRepo)) // قیمت‌گذاری ماژولی
	c.PlatformAdminHandler.SetRenewal(platformadminuc.NewRenewalUseCase(
		paCatalogRepo, platformadminuc.NewBillingUseCase(paCatalogRepo), slog.Default()))
	c.PlatformAdminHandler.SetModuleStats(paStatsRepo)

	// تزریق provider محاسبه‌ی entitlements به subscription handler (برای endpoint فرانت‌اند)
	if c.SubscriptionHandler != nil {
		c.SubscriptionHandler.SetEntitlementsProvider(
			func(ctx context.Context, tenantID uuid.UUID) (any, error) {
				return paCatalogUC.EffectiveModules(ctx, tenantID)
			},
		)
	}

	// ── Manufacturing ────────────────────────────────────────────
	mfgBOMRepo := mfgrepo.NewBOMRepo(db)
	mfgOrderRepo := mfgrepo.NewProductionOrderRepo(db)
	mfgIssueRepo := mfgrepo.NewMaterialIssueRepo(db)
	mfgReceiptRepo := mfgrepo.NewProductionReceiptRepo(db)
	mfgBOMUC := mfguc.NewBOMUseCase(mfgBOMRepo)
	mfgOrderUC := mfguc.NewProductionOrderUseCase(mfgOrderRepo, mfgBOMRepo)

	// ساخت بر اساس سفارش: فروش کالای تولیدی/سفارشی → سفارش تولید خودکار
	salesDocsUseCase.SetSettlementLines(salesrepo.NewSettlementLineRepo(db)) // تسویه‌ی ترکیبی
	salesDocsUseCase.SetMTOIntegration(
		newMTOAdapter(productRepo, mfgBOMRepo, mfgOrderRepo, mfgOrderUC),
	)

	// موتور حسابداری برای manufacturing
	mfgFYFinder := mfgposting.NewFYFinder(fiscalYearAccRepo)
	mfgPostingEngine := mfgposting.NewPostingEngine(accountRepo, journalCreateDraft, journalPromoteTemp, journalPostFinal, mfgFYFinder)

	mfgIssueUC := mfguc.NewMaterialIssueUseCase(mfgIssueRepo, mfgOrderRepo, mfgBOMRepo).
		WithPosting(mfgPostingEngine)
	mfgCostRepo := mfgrepo.NewProductionCostRepo(db)
	mfgSettingsRepo := mfgrepo.NewManufacturingSettingsRepo(db)
	mfgReceiptUC := mfguc.NewProductionReceiptUseCase(mfgReceiptRepo, mfgOrderRepo, mfgIssueRepo).
		WithPosting(mfgPostingEngine).
		WithCosts(mfgCostRepo)
	mfgCostingUC := mfguc.NewCostingUseCase(mfgCostRepo, mfgSettingsRepo, mfgOrderRepo, mfgIssueRepo)

	mfgReportsRepo := mfgrepo.NewReportsRepo(db)
	mfgReportsUC := mfguc.NewReportsUseCase(mfgReportsRepo)

	c.ManufacturingHandler = mfghttp.NewHandler(mfgBOMUC, mfgOrderUC, mfgIssueUC, mfgReceiptUC, mfgReportsUC)
	c.ManufacturingHandler.SetCostingUseCase(mfgCostingUC)
	c.ManufacturingHandler.SetExplodeUseCase(mfguc.NewExplodeUseCase(mfgBOMRepo))
	c.ManufacturingHandler.SetVarianceUseCase(mfguc.NewVarianceUseCase(mfgOrderRepo, mfgBOMRepo, mfgIssueRepo, mfgCostRepo))
	// تحلیل کفایت مواد: explode + موجودی انبار
	mfgAvailExplode := mfguc.NewExplodeUseCase(mfgBOMRepo)
	c.ManufacturingHandler.SetAvailabilityUseCase(
		mfguc.NewAvailabilityUseCase(mfgAvailExplode, newMfgStockAdapter(db)),
	)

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

	// ── Notification System ───────────────────────────────────────
	notifRepo := notifrepo.New(db)
	notifCRUD := notifcrud.New(notifRepo)
	notifEngine := notifengine.New(db, notifRepo)
	c.NotificationHandler = notifhttp.NewHandler(notifCRUD, notifEngine)
	// scheduler با interval ۱۵ دقیقه — قابل override با env
	notifInterval := 15 * time.Minute
	if v := os.Getenv("NOTIF_SCHEDULER_INTERVAL_MIN"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			notifInterval = time.Duration(n) * time.Minute
		}
	}
	c.NotificationScheduler = notifscheduler.New(notifEngine, notifInterval)

	// ── Ticketing / Support ───────────────────────────────────────
	// بعد از Notification ساخته می‌شود چون اعلان تیکت به notifCRUD نیاز دارد.
	ticketRepo := ticketrepo.NewTicketRepo(db)
	ticketMsgRepo := ticketrepo.NewMessageRepo(db)
	ticketPartRepo := ticketrepo.NewParticipantRepo(db)
	ticketEventRepo := ticketrepo.NewEventRepo(db)
	ticketSLARepo := ticketrepo.NewSLARepo(db)
	ticketCatRepo := ticketrepo.NewCategoryRepo(db)
	ticketDeptRepo := ticketrepo.NewDepartmentRepo(db)
	ticketAttRepo := ticketrepo.NewAttachmentRepo(db)

	ticketUC := ticketuc.NewTicketUseCase(
		ticketRepo, ticketMsgRepo, ticketPartRepo, ticketEventRepo,
		ticketSLARepo, ticketCatRepo, ticketDeptRepo,
	)
	ticketUC.SetAttachments(ticketAttRepo)
	ticketUC.SetNotifier(newTicketNotifier(notifCRUD))
	ticketSettingsUC := ticketuc.NewSettingsUseCase(ticketDeptRepo, ticketCatRepo, ticketSLARepo)

	c.TicketingHandler = tickethttp.NewHandler(ticketUC, ticketSettingsUC)
	if fileStorage != nil {
		c.TicketingHandler.SetStorage(fileStorage)
	}

	// ── POS System ─────────────────────────────────────────────────
	posRepository := posrepo.New(db)
	posDeviceUC := posdevice.New(posRepository, dimTypeRepo, floatingSubRepo)
	posTxUC := postransaction.New(posRepository, fiscalYearAccRepo, dimTypeRepo,
		journalCreateDraft, journalPromoteTemp, journalPostFinal)
	posSettleUC := possettlement.New(posRepository, fiscalYearAccRepo, dimTypeRepo,
		bankRepo, journalCreateDraft, journalPromoteTemp, journalPostFinal)
	c.POSHandler = poshttp.NewHandler(posRepository, posDeviceUC, posTxUC, posSettleUC)

	// ── Storefront / POS Terminal (Phase 5) ────────────────────────
	cashierRepo := storefrontrepo.NewCashierRepo(db)
	storefrontRegisterRepo := storefrontrepo.NewRegisterRepo(db)
	storefrontSessionRepo := storefrontrepo.NewSessionRepo(db)
	storefrontSaleRepo := storefrontrepo.NewSaleRepo(db)
	storefrontCreditRepo := storefrontrepo.NewStoreCreditRepo(db)
	storefrontProductRepo := storefrontrepo.NewPOSProductRepo(db)
	storefrontReceiptRepo := storefrontrepo.NewReceiptRepo(db)

	cashierJWTAdapter := adapter.NewCashierJWTAdapter(jwtSvc)
	cashierManageUC := cashier.NewManageUseCase(cashierRepo)
	cashierLoginUC := cashier.NewLoginUseCase(cashierRepo, cashierJWTAdapter)

	sessionUC := session.NewUseCase(
		storefrontSessionRepo, storefrontRegisterRepo, cashierRepo,
		&storefrontSalesTotalsAdapter{repo: storefrontSaleRepo},
	)

	// adapters برای checkout
	checkoutSalesAdapter := &storefrontSalesAdapter{crud: salesDocsUseCase}
	checkoutCustomerAdapter := &storefrontCustomerAdapter{repo: salesCustomerRepo}
	checkoutFiscalAdapter := &storefrontFiscalAdapter{repo: fiscalYearRepo}

	checkoutUC := checkoutuc.New(
		db,
		checkoutSalesAdapter,
		checkoutCustomerAdapter,
		checkoutFiscalAdapter,
		storefrontSaleRepo,
		storefrontCreditRepo,
		storefrontSessionRepo,
	)

	// اتصال خزانه: واریز پرداخت‌های POS به صندوق/بانک + تسویه مطالبات
	checkoutUC.SetTreasuryIntegration(
		&storefrontTreasuryAdapter{txUC: treasTxUC, db: db},
		&storefrontRegisterTreasuryAdapter{db: db},
		&storefrontReceivableAdapter{settings: salesSettingsRepo, db: db},
	)
	// resolver کاربر معتبر برای created_by اسناد (journal به users ارجاع FK دارد)
	checkoutUC.SetUserResolver(&storefrontUserResolverAdapter{db: db})

	c.StorefrontHandler = storefronthttp.NewHandler(
		cashierManageUC, cashierLoginUC, sessionUC, storefrontRegisterRepo,
		checkoutUC, storefrontSaleRepo, storefrontProductRepo, storefrontReceiptRepo,
	)
	c.CashierAuthMW = middleware.CashierAuth(jwtSvc)

	// ── Phase D: Online Storefront ────────────────────────────────
	storefrontSettingsRepo := storefrontrepo.NewStorefrontSettingsRepo(db)
	publicProductRepo := storefrontrepo.NewPublicProductRepo(db)
	customerOrderRepo := storefrontrepo.NewCustomerOrderRepo(db)
	shippingMethodRepo := storefrontrepo.NewShippingMethodRepo(db)
	createOrderUC := orderuc.NewCreate(storefrontSettingsRepo, publicProductRepo, customerOrderRepo)
	createOrderUC.SetShipping(shippingMethodRepo)
	createOrderUC.SetCoupons(newStorefrontCouponAdapter(couponUC))

	// Online Order Invoicer — تبدیل اتومات سفارش آنلاین به فاکتور رسمی.
	// از همان adapter های POS استفاده می‌کند که در بالا ساخته شده‌اند.
	onlineInvoicer := invoiceuc.NewInvoicer(
		customerOrderRepo,
		checkoutSalesAdapter,
		checkoutCustomerAdapter,
		checkoutFiscalAdapter,
		&storefrontWarehouseAdapter{settings: salesSettingsRepo},
		&storefrontOwnerAdapter{repo: tenantRepo},
	)
	// تسویه‌ی پرداخت سفارش آنلاین به خزانه (online→بانک، COD→صندوق)
	onlineInvoicer.SetSettlement(&storefrontOrderSettlementAdapter{
		treasury: &storefrontTreasuryAdapter{txUC: treasTxUC, db: db},
		settings: salesSettingsRepo,
		db:       db,
	})

	c.OnlineHandler = storefronthttp.NewOnlineHandler(
		storefrontSettingsRepo, publicProductRepo, customerOrderRepo, createOrderUC,
	)
	c.OnlineHandler.SetInvoiceHook(onlineInvoicer)
	c.OnlineHandler.SetShipping(shippingMethodRepo)
	c.OnlineHandler.SetNotifier(newStorefrontOrderNotifier())
	c.StorefrontHandler.SetQuickProduct(productsUseCase)                  // تعریف سریع کالا از صندوق
	c.OnlineHandler.SetOptionRepo(inventoryrepo.NewProductOptionRepo(db)) // محصول پارامتری در سایت

	// ── مراحل کار قابل‌تعریف + پیامک (چاپ/خدمات/تولیدی) ──
	c.StagesHandler = storefronthttp.NewStagesHandler(
		storefrontstages.NewUseCase(
			storefrontrepo.NewStageRepo(db),
			smsSender,
			&shopNameResolver{settings: storefrontSettingsRepo},
		),
	)
	createOrderUC.SetOptionRepo(inventoryrepo.NewProductOptionRepo(db))

	// ── Phase E: Payment Gateway ──────────────────────────────────
	gatewayRepo := paymentrepo.NewGatewayRepo(db)
	txRepo := paymentrepo.NewTransactionRepo(db)
	providers := map[string]paymentdomain.Provider{
		"zarinpal": paymentprovider.NewZarinpal(),
		"zibal":    paymentprovider.NewZibal(),
		"payping":  paymentprovider.NewPayPing(),
	}
	defaultCallback := os.Getenv("REKAR_PAYMENT_CALLBACK_URL")
	frontendBaseURL := os.Getenv("REKAR_SHOP_BASE_URL")
	paymentSvc := paymentuc.NewPaymentService(
		gatewayRepo, txRepo, customerOrderRepo, providers, defaultCallback,
	)
	// تزریق invoicer به PaymentService — بعد از پرداخت موفق، اتومات
	// فاکتور رسمی فروش ساخته می‌شود.
	paymentSvc.SetInvoiceHook(onlineInvoicer)
	c.PaymentHandler = paymenthttp.NewPaymentHandler(
		paymentSvc, gatewayRepo, storefrontSettingsRepo, frontendBaseURL,
	)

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
	if c.NotificationScheduler != nil {
		c.NotificationScheduler.Stop()
	}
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
			LineNumber: cfg.LineNumber,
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

// CreateAndConfirmReceipt — برای برگشت از فروش (Phase 2): موجودی را افزایش می‌دهد
func (a *inventoryAdapter) CreateAndConfirmReceipt(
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
		TenantID:               tenantID,
		FiscalYearID:           fiscalYearID,
		DocumentType:           invdomain.DocTypeReceipt,
		DocumentDate:           docDate,
		DestinationWarehouseID: &warehouseID,
		Reference:              reference,
		CounterpartyID:         &customerID,
		Lines:                  invLines,
		CreatedBy:              userID,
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

// FileStorage — خودِ storage، برای استریم کردن فایل‌ها از router
// وقتی provider=s3 و باکت خصوصی است.
func (c *Container) FileStorage() storage.Storage {
	return c.fileStorage
}

// FileStorageRootDir — برای serve کردن استاتیک از طریق router
// اگر storage موجود نباشد، رشته خالی برمی‌گرداند
func (c *Container) FileStorageRootDir() string {
	if c.fileStorage == nil {
		return ""
	}
	if ls, ok := c.fileStorage.(interface{ RootDir() string }); ok {
		return ls.RootDir()
	}
	return ""
}

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

func (u *userCreatorAdapter) CreateVerifiedUser(ctx context.Context, phone, email, fullName, passwordHash string) (uuid.UUID, error) {
	user, err := u.users.CreateVerified(ctx, &authdomain.CreateUserInput{
		Phone:        phone,
		Email:        email,
		PasswordHash: passwordHash,
		FullName:     fullName,
	})
	if err != nil {
		return uuid.Nil, err
	}
	return user.ID, nil
}

// userCreatorAdapter — implementer of tenantusecase.UserCreator
// ساخت کاربر تاییدشده با رمز عبور (برای ساخت مستقیم کاربر توسط مالک شرکت)
type userCreatorAdapter struct{ users authdomain.UserRepository }

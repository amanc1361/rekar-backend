package container

import (
	"context"
	"fmt"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	accimporter "github.com/saas-accounting/backend/internal/accounting/usecase/importer"
	"github.com/saas-accounting/backend/internal/admincrm"
	"github.com/saas-accounting/backend/internal/container/adapter"
	"github.com/saas-accounting/backend/internal/customfields"
	"github.com/saas-accounting/backend/internal/docshare"
	"github.com/saas-accounting/backend/internal/fixedassets"
	"github.com/saas-accounting/backend/internal/imports"
	"github.com/saas-accounting/backend/internal/inventory/costreport"
	invimporter "github.com/saas-accounting/backend/internal/inventory/usecase/importer"
	"github.com/saas-accounting/backend/internal/messaging"
	"github.com/saas-accounting/backend/internal/onboarding"
	"github.com/saas-accounting/backend/internal/platformadmin/entitlement"
	"github.com/saas-accounting/backend/internal/printtemplate"
	"github.com/saas-accounting/backend/internal/shared/geo"
	"github.com/saas-accounting/backend/internal/store/party"
	"github.com/saas-accounting/backend/internal/store/partynotify"
	"github.com/saas-accounting/backend/internal/store/partyreports"
	storepos "github.com/saas-accounting/backend/internal/store/pos"
	storeproforma "github.com/saas-accounting/backend/internal/store/proforma"
	storepurchase "github.com/saas-accounting/backend/internal/store/purchase"
	storereports "github.com/saas-accounting/backend/internal/store/reports"
	"github.com/saas-accounting/backend/internal/store/retaildraft"
	storereturns "github.com/saas-accounting/backend/internal/store/returns"
	storesale "github.com/saas-accounting/backend/internal/store/sale"
	storesales "github.com/saas-accounting/backend/internal/store/salesreports"
	storeservices "github.com/saas-accounting/backend/internal/store/services"
	"github.com/saas-accounting/backend/internal/store/shop"
	storefrontstages "github.com/saas-accounting/backend/internal/storefront/usecase/stages"
	taxbooks "github.com/saas-accounting/backend/internal/taxsystem/books"
	taxmoadian "github.com/saas-accounting/backend/internal/taxsystem/moadian"
	taxofficial "github.com/saas-accounting/backend/internal/taxsystem/moadian/official"
	"github.com/saas-accounting/backend/internal/treasury"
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
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accountingrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	accountingaggregation "github.com/saas-accounting/backend/internal/accounting/usecase/aggregation"
	accountingbudget "github.com/saas-accounting/backend/internal/accounting/usecase/budget"
	accountingcoa "github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
	accountingclosing "github.com/saas-accounting/backend/internal/accounting/usecase/closing"
	accountingcostcenter "github.com/saas-accounting/backend/internal/accounting/usecase/cost_center"
	accountingcurrency "github.com/saas-accounting/backend/internal/accounting/usecase/currency"
	accountingdashboard "github.com/saas-accounting/backend/internal/accounting/usecase/dashboard"
	accountingfy "github.com/saas-accounting/backend/internal/accounting/usecase/fiscal_year"
	accountingsubs "github.com/saas-accounting/backend/internal/accounting/usecase/floating_subs"
	accountingjournal "github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	accountingrecurring "github.com/saas-accounting/backend/internal/accounting/usecase/recurring"
	accountingreports "github.com/saas-accounting/backend/internal/accounting/usecase/reports"

	inventoryhttp "github.com/saas-accounting/backend/internal/inventory/delivery/http"
	searchpkg "github.com/saas-accounting/backend/internal/search"

	saleshttp "github.com/saas-accounting/backend/internal/sales/delivery/http"
	salesrepo "github.com/saas-accounting/backend/internal/sales/repository"
	salescustomers "github.com/saas-accounting/backend/internal/sales/usecase/customers"
	salesdocuments "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	salespayments "github.com/saas-accounting/backend/internal/sales/usecase/payments"
	salesposting "github.com/saas-accounting/backend/internal/sales/usecase/posting"
	salesreports "github.com/saas-accounting/backend/internal/sales/usecase/reports"
	salessettings "github.com/saas-accounting/backend/internal/sales/usecase/settings"
	salesstatements "github.com/saas-accounting/backend/internal/sales/usecase/statements"

	activityhttp "github.com/saas-accounting/backend/internal/activity/delivery/http"
	activityrepo "github.com/saas-accounting/backend/internal/activity/repository"
	activityuc "github.com/saas-accounting/backend/internal/activity/usecase"
	backupdelivery "github.com/saas-accounting/backend/internal/backup/delivery/http"
	backuprepo "github.com/saas-accounting/backend/internal/backup/repository"
	backupsvc "github.com/saas-accounting/backend/internal/backup/service"
	backupuc "github.com/saas-accounting/backend/internal/backup/usecase"
	mfghttp "github.com/saas-accounting/backend/internal/manufacturing/delivery/http"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	mfguc "github.com/saas-accounting/backend/internal/manufacturing/usecase"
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
	tickethttp "github.com/saas-accounting/backend/internal/ticketing/delivery/http"
	ticketrepo "github.com/saas-accounting/backend/internal/ticketing/repository"
	ticketuc "github.com/saas-accounting/backend/internal/ticketing/usecase"

	accountingtemplates "github.com/saas-accounting/backend/internal/accounting/usecase/templates"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	inventoryrepo "github.com/saas-accounting/backend/internal/inventory/repository"
	invcatalog "github.com/saas-accounting/backend/internal/inventory/usecase/catalog"
	invcategories "github.com/saas-accounting/backend/internal/inventory/usecase/categories"
	invreports "github.com/saas-accounting/backend/internal/inventory/usecase/reports"
	invsettings "github.com/saas-accounting/backend/internal/inventory/usecase/settings"
	invstock "github.com/saas-accounting/backend/internal/inventory/usecase/stock"
	invstockcount "github.com/saas-accounting/backend/internal/inventory/usecase/stockcount"
	invtransactions "github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	invwarehouses "github.com/saas-accounting/backend/internal/inventory/usecase/warehouses"

	// Phase 5 (Storefront/POS)
	storefronthttp "github.com/saas-accounting/backend/internal/storefront/delivery/http"
	storefrontrepo "github.com/saas-accounting/backend/internal/storefront/repository"

	// Phase E (Payment Gateway)
	paymenthttp "github.com/saas-accounting/backend/internal/payment/delivery/http"
	paymentdomain "github.com/saas-accounting/backend/internal/payment/domain"
	paymentprovider "github.com/saas-accounting/backend/internal/payment/provider"
	paymentrepo "github.com/saas-accounting/backend/internal/payment/repository"
	paymentuc "github.com/saas-accounting/backend/internal/payment/usecase"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// Container نگهداری تمام dependencies
type Container struct {
	DB    *pgxpool.Pool
	redis *redis.Client

	AuthHandler       *authhttp.Handler
	AccountingHandler *accountinghttp.Handler
	// PostingEngine — موتور ثبت سند؛ ماژول‌ها در آینده از این استفاده می‌کنند
	PostingEngine               *posting.Engine
	InventoryHandler            *inventoryhttp.Handler
	PartyHandler                *party.Handler         // طرف حساب (Store)
	ServiceHandler              *storeservices.Handler // تعریف خدمات (Store)
	PurchaseInvoiceHandler      *storepurchase.Handler // فاکتور خرید (Store)
	SaleInvoiceHandler          *storesale.Handler     // فاکتور فروش (Store)
	PurchaseReturnHandler       *storereturns.Handler  // برگشت از خرید
	SaleReturnHandler           *storereturns.Handler  // برگشت از فروش
	ProformaHandler             *storeproforma.Handler // پیش‌فاکتور (بدون هیچ اثر)
	StoreReportsHandler         *storereports.Handler  // پیشخوان و گزارش‌های فروشگاه
	PartyReportsHandler         *partyreports.Handler  // گزارش‌های طرف حساب (مالی از دفتر، تحلیل مشتری از فروش)
	InvCostReportsHandler       *costreport.Handler    // گزارش‌های حسابداری انبار (میانگین موزون و FIFO)
	SalesReportsHandler         *storesales.Handler    // گزارش‌های فروش، خرید، خدمات و سود/زیان فروشگاه
	TreasuryV2Handler           *treasury.Handler      // خزانه‌داری (موتور سند مرکزی)
	TaxMoadianHandler           *taxmoadian.Handler    // سامانه مالیاتی ← سامانه مودیان
	TaxMoadianReconciler        *taxmoadian.Reconciler // پیگیری خودکار پاسخ های غیرهمگام سامانه
	TaxBooksHandler             *taxbooks.Handler      // سامانه مالیاتی ← گزارش دفاتر تجاری
	GeoHandler                  *geo.Handler           // کشور/استان/شهر
	MessagingHandler            *messaging.Handler     // پیامک و ایمیل با provider شرکت
	PartyActivityNotifier       *partynotify.Notifier  // ارسال گردش حساب به طرف حساب‌ها
	ImportHandler               *imports.Handler       // ورود از اکسل (حسابداری و انبار)
	SearchHandler               *searchpkg.Handler
	SalesHandler                *saleshttp.Handler
	SubscriptionHandler         *subdelivery.Handler
	BackupHandler               *backupdelivery.Handler
	PlatformAdminHandler        *platformadminhttp.Handler
	ManufacturingHandler        *mfghttp.Handler
	PayrollHandler              *payhttp.Handler
	FixedAssetsHandler          *fixedassets.Handler
	PrintTemplateHandler        *printtemplate.Handler
	CustomFieldsHandler         *customfields.Handler
	DocShareHandler             *docshare.Handler
	ShopHandler                 *shop.Handler
	StorefrontWebhookDispatcher *shop.WebhookDispatcher
	StorefrontOrderReconciler   *shop.Reconciler
	POSHandler                  *storepos.Handler
	RetailDraftHandler          *retaildraft.Handler
	TicketingHandler            *tickethttp.Handler
	TenantHandler               *tenanthttp.Handler
	RBACHandler                 *rbachttp.Handler

	NotificationHandler   *notifhttp.Handler
	NotificationScheduler *notifscheduler.Scheduler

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
	OnlineHandler *storefronthttp.OnlineHandler
	StagesHandler *storefronthttp.StagesHandler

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
	// ضد افزایش دسترسی: هیچ‌کس به خودش/مالک نقش نمی‌دهد و فراتر از مجوزهای خودش اعطا نمی‌کند
	grantGuard := rbacusecase.NewGrantGuard(db)
	c.RBACHandler.SetGrantGuard(grantGuard)

	// ── Tenant repos (handler ساخته می‌شود بعد از accounting init) ──
	tenantRepo := tenantrepo.NewTenantRepo(db)
	memberRepo := tenantrepo.NewMemberRepo(db)
	fiscalYearRepo := tenantrepo.NewFiscalYearRepo(db)
	invitationRepo := tenantrepo.NewInvitationRepo(db)
	userLookup := &userLookupAdapter{users: userRepo}

	// ── حالا AuthHandler با AcceptInvitation که به invitationRepo نیاز دارد ──
	invitationStore := adapter.NewInvitationStoreAdapter(invitationRepo)
	tenantAdder := adapter.NewTenantAdderAdapter(memberRepo, roleInitializer)
	loginGuard := authrepo.NewRedisLoginGuard(rdb)
	acceptInvitationUC := authusecase.NewAcceptInvitationUseCase(
		userRepo, invitationStore, tenantAdder, jwtSvc,
		authusecase.AcceptInvitationDeps{Tokens: tokenStore, Guard: loginGuard},
	)

	c.AuthHandler = authhttp.NewHandler(
		authusecase.NewRegisterUseCase(userRepo, otpStore, smsSender, otpCfg),
		authusecase.NewVerifyOTPUseCase(userRepo, otpStore, tokenStore, jwtSvc),
		authusecase.NewResendOTPUseCase(userRepo, otpStore, smsSender, otpCfg),
		authusecase.NewLoginUseCase(userRepo, tokenStore, jwtSvc, loginGuard),
		authusecase.NewRefreshUseCase(userRepo, tokenStore, jwtSvc),
		authusecase.NewLogoutUseCase(tokenStore, jwtSvc),
		authusecase.NewChangePasswordUseCase(userRepo, authusecase.ChangePasswordDeps{Tokens: tokenStore, SessionTTL: jwtSvc.RefreshTTL()}),
		authusecase.NewUpdateProfileUseCase(userRepo),
		authusecase.NewGetMeUseCase(userRepo),
		authusecase.NewForgotPasswordRequestUseCase(userRepo, otpStore, smsSender, otpCfg),
		authusecase.NewForgotPasswordVerifyUseCase(userRepo, otpStore, resetStore),
		authusecase.NewResetPasswordUseCase(userRepo, resetStore, tokenStore, jwtSvc.RefreshTTL()),
		acceptInvitationUC,
	)

	// ── Accounting Module ─────────────────────────────────────────
	accountRepo := accountingrepo.NewAccountRepo(db)
	dimTypeRepo := accountingrepo.NewDimensionTypeRepo(db)
	floatingSubRepo := accountingrepo.NewFloatingSubRepo(db)
	tafsiliRepo := accountingrepo.NewTafsiliRepo(db)
	costCenterRepo := accountingrepo.NewCostCenterRepo(db, tafsiliRepo)
	dimPnLRepo := accountingrepo.NewDimensionalPnLRepo(db)
	budgetRepo := accountingrepo.NewBudgetRepo(db)
	dashboardRepo := accountingrepo.NewDashboardRepo(db)
	journalRepo := accountingrepo.NewJournalRepo(db)
	fiscalYearAccRepo := accountingrepo.NewFiscalYearRepo(db)
	auditRepo := accountingrepo.NewAuditLogRepo(db)
	currencyRepo := accountingrepo.NewCurrencyRepo(db)

	// Phase 2 repositories
	templateRepo := accountingrepo.NewTemplateRepo(db)
	recurringRepo := accountingrepo.NewRecurringRepo(db)
	aggregationRepo := accountingrepo.NewAggregationRepo(db)

	// Phase 3 repositories
	reportRepo := accountingrepo.NewReportRepo(db)

	// Phase 2 use cases
	expandTemplate := accountingtemplates.NewExpandUseCase(
		templateRepo, journalRepo, accountRepo, tafsiliRepo, fiscalYearAccRepo, auditRepo,
	)

	// Journal use cases (extracted for reuse by inventory posting engine)
	journalCreateDraft := accountingjournal.NewCreateDraftUseCase(journalRepo, accountRepo, tafsiliRepo, fiscalYearAccRepo, auditRepo)
	journalPromoteTemp := accountingjournal.NewPromoteToTempUseCase(journalRepo, auditRepo)
	journalPostFinal := accountingjournal.NewPostFinalUseCase(journalRepo, auditRepo)
	journalBulkPromote := accountingjournal.NewBulkPromoteUseCase(journalRepo, journalPromoteTemp, journalPostFinal)
	journalReverseEntry := accountingjournal.NewReverseEntryUseCase(journalRepo, accountRepo, tafsiliRepo, fiscalYearAccRepo, auditRepo)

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

	removeMemberUC := tenantusecase.NewRemoveMemberUseCase(memberRepo)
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
		removeMemberUC,
		invitationRepo,
	)
	deleteTenantUC := tenantusecase.NewDeleteTenantUseCase(db, tenantRepo, memberRepo)
	c.TenantHandler.SetDeleteTenant(deleteTenantUC)
	// ساخت مستقیم کاربر توسط مالک و ظرفیت کاربران (پیش‌تر وصل نشده بودند: ۵۰۱ / ظرفیت بی‌مخزن)
	c.TenantHandler.SetCreateMember(tenantusecase.NewCreateMemberUseCase(memberRepo, userLookup, &userCreatorAdapter{users: userRepo}, roleInitializer))
	c.TenantHandler.SetMemberRepo(memberRepo)
	c.TenantHandler.SetRoleGuard(grantGuard) // نقش اجباری و ضد افزایش دسترسی در ساخت/دعوت کاربر
	c.TenantHandler.SetCompanyAccess(tenantrepo.NewCompanyAccessRepository(db))

	c.AccountingHandler = accountinghttp.NewHandler(
		accountingcoa.NewCreateUseCase(accountRepo, tafsiliRepo, auditRepo),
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
		accountingjournal.NewUpdateDraftUseCase(journalRepo, accountRepo, tafsiliRepo, fiscalYearAccRepo, auditRepo),
		accountingjournal.NewDeleteDraftUseCase(journalRepo, auditRepo),
		journalPromoteTemp,
		journalPostFinal,
		accountingjournal.NewDowngradeToDraftUseCase(journalRepo, auditRepo),
		accountingjournal.NewVoidUseCase(journalRepo, auditRepo),
		accountingjournal.NewListUseCase(journalRepo),
		accountingjournal.NewGetUseCase(journalRepo),
		// Phase 2
		accountingjournal.NewCopyEntryUseCase(journalRepo, accountRepo, tafsiliRepo, fiscalYearAccRepo, auditRepo),
		journalReverseEntry,
		// Soft Delete
		accountingjournal.NewSoftDeleteUseCase(journalRepo, fiscalYearAccRepo, auditRepo),
		accountingjournal.NewRestoreUseCase(journalRepo, fiscalYearAccRepo, auditRepo),
		accountingjournal.NewListDeletedUseCase(journalRepo),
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
		accountingreports.NewSubsidiaryLedgerUseCase(reportRepo, accountRepo, tafsiliRepo),
		accountingreports.NewJournalLedgerUseCase(reportRepo),
		accountingreports.NewBalanceSheetUseCase(reportRepo, accountRepo, fiscalYearAccRepo),
		accountingreports.NewProfitLossUseCase(reportRepo, accountRepo),
		accountingreports.NewCashFlowUseCase(reportRepo, accountRepo),
		accountingreports.NewAccountBrowseUseCase(reportRepo, accountRepo),
		accountingreports.NewAccountBalanceUseCase(reportRepo),
		accountingreports.NewExcelExporter(),
		// Cost Centers
		accountingcostcenter.NewCRUDUseCase(costCenterRepo),
		accountingreports.NewDimensionalPnLUseCase(dimPnLRepo, tafsiliRepo),
		// Currencies + FX
		accountingcurrency.NewCRUDUseCase(currencyRepo),
		// Budgeting
		accountingbudget.NewCRUDUseCase(budgetRepo, accountRepo, fiscalYearAccRepo),
		// Dashboard
		accountingdashboard.NewSnapshotUseCase(dashboardRepo, fiscalYearAccRepo),
		// Bulk promote (تبدیل گروهی وضعیت اسناد)
		journalBulkPromote,
	)
	// گزارش‌های پیشرفته: تراز تفصیلی شناور + سن مطالبات/بدهی‌ها
	c.AccountingHandler.SetTafsilis(tafsiliRepo)
	c.AccountingHandler.SetAdvancedReports(
		accountingreports.NewFloatingTrialBalanceUseCase(reportRepo, accountRepo, tafsiliRepo),
		accountingreports.NewAgingUseCase(reportRepo, accountRepo, tafsiliRepo),
	)

	// هندلر ایمپورت سپیدار (مستقل)

	// موتور ثبت سند حسابداری: قالب‌های سراسری (مدیر پلتفرم) + override شرکت.
	// یک نمونه برای همه (cache قالب‌ها با پنل پلتفرم باطل می‌شود)؛ پیش از
	// ماژول‌هایی ساخته می‌شود که سند خودکار می‌زنند.
	postingRepo := accountingrepo.NewPostingRepo(db)
	c.PostingEngine = posting.NewEngine(postingRepo)

	// ── Inventory module ─────────────────────────────────────────
	categoryRepo := inventoryrepo.NewCategoryRepo(db)
	// کاتالوگ کالا: کالا، گونه، واحد، ویژگی، بارکد، مالیات، قیمت
	catalogRepo := inventoryrepo.NewCatalogRepo(db)
	variantLookup := inventoryrepo.NewVariantLookup(db)
	catalogService := invcatalog.NewService(catalogRepo).WithOptions(inventoryrepo.NewProductOptionRepo(db))
	warehouseRepo := inventoryrepo.NewWarehouseRepo(db)
	stockRepo := inventoryrepo.NewStockRepo(db)
	movementRepo := inventoryrepo.NewMovementRepo(db)
	invSettingsRepo := inventoryrepo.NewSettingsRepo(db)

	// رسید و حواله: قطعی‌سازی اتمی با موتور ثبت سند حسابداری
	invTransactions := invtransactions.NewService(db, c.PostingEngine).WithStockReservations(storeStockReservations{})

	// Posting engine — wires inventory documents to accounting journal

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

	// فاکتور خرید: Store → Inventory (رسید) و Store → Accounting (موتور سند، مانده)
	purchaseMgr := storepurchase.NewManager(db, invTransactions, c.PostingEngine, detailactivity.NewReader(db))
	c.PurchaseInvoiceHandler = storepurchase.NewHandler(purchaseMgr, fileStorage)
	c.RetailDraftHandler = retaildraft.NewHandler(db)
	// پیش‌فاکتور: فقط خواندن مانده از Accounting برای نمایش؛ هیچ اثر حسابداری/انباری/مالیاتی
	// خزانه‌داری: حساب‌های نقدی با تفصیلی Accounting، قبض‌ها و چک‌ها؛ سند فقط از موتور سند مرکزی
	treasuryVouchers := treasury.NewVouchers(db, c.PostingEngine)
	c.TreasuryV2Handler = treasury.NewHandler(db,
		treasury.NewAccounts(db, posting.NewDetailProvisioning(tafsiliRepo), detailactivity.NewReader(db), c.PostingEngine),
		treasuryVouchers,
		treasury.NewReports(db, detailactivity.NewReader(db)))
	c.TreasuryV2Handler.SetReconciliations(treasury.NewReconciliations(db, detailactivity.NewReader(db)))
	c.SalesReportsHandler = storesales.NewHandler(storesales.NewEngine(db))
	c.InvCostReportsHandler = costreport.NewHandler(costreport.New(db))
	c.PartyReportsHandler = partyreports.NewHandler(partyreports.New(db, detailactivity.NewReader(db)))
	c.StoreReportsHandler = storereports.NewHandler(storereports.New(db))
	proformaMgr := storeproforma.NewManager(db, detailactivity.NewReader(db))
	c.ProformaHandler = storeproforma.NewHandler(proformaMgr, fileStorage)
	// برگشت از خرید/فروش: Store → Inventory (انواع موجود، مرجع بها)، Store → Accounting (یک سند)، فروش → صف مالیاتی
	purchaseRetMgr := storereturns.NewManager(storereturns.Purchase, db, invTransactions, c.PostingEngine, taxmoadian.NewRegistry())
	saleRetMgr := storereturns.NewManager(storereturns.Sale, db, invTransactions, c.PostingEngine, taxmoadian.NewRegistry())
	c.PurchaseReturnHandler = storereturns.NewHandler(purchaseRetMgr, fileStorage)
	c.SaleReturnHandler = storereturns.NewHandler(saleRetMgr, fileStorage)
	// فاکتور فروش: Store → Inventory (حواله، بها)، Store → Accounting (یک سند)، Store → سامانه مالیاتی (قرارداد صف)
	saleMgr := storesale.NewManager(db, invTransactions, c.PostingEngine, detailactivity.NewReader(db), taxmoadian.NewRegistry())
	c.SaleInvoiceHandler = storesale.NewHandler(saleMgr, fileStorage)

	c.SearchHandler = searchpkg.NewHandler(searchpkg.NewRepository(db))

	invReportsUseCase := invreports.NewUseCase(stockRepo, movementRepo)
	invReportsUseCase.SetReorderRepo(inventoryrepo.NewReorderRepo(db)) // پیشنهاد سفارش خرید

	c.InventoryHandler = inventoryhttp.NewHandler(
		invcategories.NewCRUDUseCase(categoryRepo),
		catalogService,
		variantLookup,
		invwarehouses.NewCRUDUseCase(warehouseRepo),

		invstock.NewUseCase(stockRepo, movementRepo),
		invReportsUseCase,
		invsettings.NewUseCase(invSettingsRepo),
		fileStorage,
	)
	c.InventoryHandler.SetProductList(inventoryrepo.NewProductListRepo(db), inventoryrepo.NewProductLocationRepo(db))
	c.InventoryHandler.SetImageRepo(inventoryrepo.NewProductImageRepo(db))
	c.InventoryHandler.SetTransactions(invTransactions)

	// ── Store: طرف حساب (Store → Accounting از راه سرویس موجود DetailProvisioning) ──
	partySvc := party.NewService(db, posting.NewDetailProvisioning(tafsiliRepo), c.PostingEngine)
	c.PartyHandler = party.NewHandler(partySvc)
	c.ServiceHandler = storeservices.NewHandler(storeservices.NewManager(db))
	c.GeoHandler = geo.NewHandler(db)
	messagingService := messaging.NewService(db, smsSender) // smsSender: خط و حساب پیامک ریکار
	// خزانه: عملیات چک، انتقال وجه داخلی و یادآوری سررسید (از همین زیرساخت پیام‌رسانی)
	c.TreasuryV2Handler.SetOperations(treasury.NewChequeOps(db, c.PostingEngine), treasury.NewTransfers(db, c.PostingEngine), treasury.NewReminders(db, messagingService))
	c.MessagingHandler = messaging.NewHandler(messagingService)
	// Store → Accounting (قرارداد فقط‌خواندنی گردش تفصیلی) و ارسال با provider شرکت
	c.PartyActivityNotifier = partynotify.New(db, detailactivity.NewReader(db), messagingService)

	// ── ورود از اکسل: چارچوب مشترک + importer هر ماژول ──
	c.ImportHandler = imports.NewHandler(
		accimporter.NewService(db, accountRepo, tafsiliRepo, journalRepo),
		invimporter.NewService(db, catalogService, invTransactions),
		partySvc,
		journalRepo)
	c.InventoryHandler.SetStockCountUseCase(
		invstockcount.NewService(db, invTransactions),
	)

	// ── Sales module ─────────────────────────────────────────────
	salesCustomerRepo := salesrepo.NewCustomerRepo(db)
	salesDocRepo := salesrepo.NewSalesDocumentRepo(db)
	salesPaymentRepo := salesrepo.NewPaymentRepo(db)
	salesSettingsRepo := salesrepo.NewSettingsRepo(db)

	salesPostingEngine := salesposting.NewPostingEngine(
		salesSettingsRepo, salesCustomerRepo,
		journalCreateDraft, journalPromoteTemp, journalPostFinal, journalReverseEntry,
		accountRepo,
	)

	// Inventory integration adapter for sales — wraps inventory doc use case
	invAdapter := &inventoryAdapter{}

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
	// پیوست سند حسابداری — همان ذخیره‌ساز مشترک
	c.AccountingHandler.SetJournalAttachments(fileStorage, accountingrepo.NewJournalAttachmentRepo(db), journalRepo)
	// تفصیلی مشتری on-demand برای انتخاب‌گر تفصیلی سند دستی

	// Phase 4: Visitor Portal handlers (پس از sales تا UC ها در دسترس باشند)
	visitorProductsAdapter := &visitorProductAdapter{catalog: catalogRepo, lookup: variantLookup}
	visitorVisitsAdapter := &visitorVisitAdapter{visitUC: visitUseCase}
	c.VisitorPortalHandler = visitorportalhttp.NewHandler(
		salesCustomersUseCase, salesDocsUseCase, visitorProductsAdapter, visitorVisitsAdapter,
	)

	_ = invdomain.InvDocReceipt // keep import used

	// ── راه‌اندازی خودکار مستأجر (onboarding) ──
	// همه‌ی repoهای لازم تا اینجا تعریف شده‌اند؛ با setter به TenantHandler تزریق می‌شود.
	onboardingUC := onboarding.NewUseCase(
		tenantRepo, accountRepo, seedDefaultUC, warehouseRepo,
		salesSettingsRepo, invSettingsRepo,
	)
	c.TenantHandler.SetOnboardingUseCase(onboardingUC)

	// ── سامانه مالیاتی ──────────────────────────────────────────
	// هر شرکت می‌تواند بین self-tsp API v1 و API v2 گواهی‌محور انتخاب کند؛
	// پیش‌فرض تنظیمات v1 است و نسخه‌ی هر ارسال برای استعلام‌های بعدی ثبت می‌شود.
	moadianV1Base := os.Getenv("MOADIAN_V1_BASE_URL")
	if moadianV1Base == "" {
		moadianV1Base = taxofficial.DefaultBaseURL
	}
	moadianV2Base := os.Getenv("MOADIAN_V2_BASE_URL")
	if moadianV2Base == "" {
		moadianV2Base = taxofficial.DefaultV2BaseURL
	}
	v1Gateway := taxmoadian.NewOfficialGateway(db, taxofficial.NewClient(moadianV1Base, nil), moadianV1Base, taxofficial.TaxID{})
	v2Gateway := taxmoadian.NewV2Gateway(db, taxofficial.NewV2Client(moadianV2Base, nil), moadianV2Base, taxofficial.TaxID{})
	taxGateway := taxmoadian.NewVersionedGateway(v1Gateway, v2Gateway)
	taxSettings := taxmoadian.NewSettings(db, taxGateway)
	taxQueue := taxmoadian.NewQueue(db, taxGateway, taxSettings)
	c.TaxMoadianHandler = taxmoadian.NewHandler(taxQueue, taxSettings)
	c.TaxMoadianReconciler = taxmoadian.NewReconciler(taxQueue, 5*time.Minute)
	c.TaxBooksHandler = taxbooks.NewHandler(taxbooks.NewService(db)) // گزارش دفاتر تجاری (قالب اداره‌ی مالیات)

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
	billingUC := platformadminuc.NewBillingUseCase(paCatalogRepo) // مشترک: خرید، کاتالوگ، اعطای مدیر
	subPayUC.SetModulePurchase(subuc.NewModulePurchaseUseCase(
		billingUC, subPayRepo))
	c.SubscriptionHandler.SetModulePurchase(subuc.NewModulePurchaseUseCase(
		billingUC, subPayRepo))
	c.SubscriptionHandler.SetModuleCatalog(billingUC)
	c.SubscriptionHandler.SetStatusProvider(subStatusAdapter{paCatalogRepo})
	paUC := platformadminuc.NewAdminUseCase(paAdminRepo, paContactRepo, paStatsRepo, jwtSvc)
	paUC.SetOwnershipManager(paStatsRepo)
	paUC.SetSupportStore(paStatsRepo)
	// مدیریت دستی تاریخ و لغو از همان منبع اشتراک ماژولی
	paUC.SetSubscriptionManager(paCatalogRepo)
	paCatalogUC := platformadminuc.NewCatalogUseCase(subPlanRepo, paCatalogRepo)
	paCatalogUC.SetBilling(billingUC) // قیمت در لندینگ
	c.PlatformAdminHandler = platformadminhttp.NewHandler(paUC, paCatalogUC, jwtSvc)
	// کاتالوگ رسمی شناسه کالا/خدمت سراسری است و فقط مدیر پلتفرم حق جایگزینی آن را دارد.
	c.PlatformAdminHandler.AddProtectedRoutes(c.TaxMoadianHandler.RegisterPlatformRoutes)
	// مدیریت کاربران و شرکت‌ها برای بازاریابی، حذف، و منبع پیامک (زیر احراز هویت ادمین)
	c.PlatformAdminHandler.AddProtectedRoutes(admincrm.NewHandler(admincrm.NewService(db, deleteTenantUC)).Register)
	// درگاه پرداخت خرید اشتراک (زرین‌پال): تنظیم از پنل مدیریت پلتفرم، پشت محافظ ورود مدیر
	c.PlatformAdminHandler.AddProtectedRoutes(c.SubscriptionHandler.RegisterPlatformRoutes)

	postingHandler := accountinghttp.NewPostingHandler(
		posting.NewAdmin(postingRepo, c.PostingEngine),
		posting.NewCompany(postingRepo, c.PostingEngine, auditRepo),
		c.PostingEngine,
	)
	c.PlatformAdminHandler.AddProtectedRoutes(postingHandler.RegisterPlatformRoutes)
	// انواع عملیات انبار و نگاشت حسابداری (کنار قالب‌های سند)
	c.PlatformAdminHandler.AddProtectedRoutes(inventoryhttp.NewTypesAdminHandler(invTransactions).RegisterPlatformRoutes)
	c.AccountingHandler.AddRoutes(postingHandler.RegisterTenantRoutes)
	c.PlatformAdminHandler.SetBilling(billingUC) // قیمت‌گذاری ماژولی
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
		newMTOAdapter(mfgBOMRepo, mfgOrderRepo, mfgOrderUC),
	)

	// مالکیت بها: حواله/برگشت/رسید از مسیر Inventory (بهای واقعی؛ اثر مالی با قالب‌های Inventory) و
	// جذب دستمزد/سربار و ضایعات با موتور مرکزی (قالب «بهای تبدیل تولید»؛ بدون کد حساب در کد)
	mfgCostFlow := mfguc.NewCostFlow(db, invTransactions, c.PostingEngine).WithDemands(manufacturingDemands{}).WithContractors(manufacturingContractor)
	mfgIssueUC := mfguc.NewMaterialIssueUseCase(mfgIssueRepo, mfgOrderRepo, mfgBOMRepo).
		WithCostFlow(mfgCostFlow)
	mfgCostRepo := mfgrepo.NewProductionCostRepo(db).WithSourcePreviewer(c.PostingEngine)
	mfgCostFlow.WithCostWriter(mfgCostRepo)
	mfgSettingsRepo := mfgrepo.NewManufacturingSettingsRepo(db)
	mfgReceiptUC := mfguc.NewProductionReceiptUseCase(mfgReceiptRepo, mfgOrderRepo, mfgIssueRepo).
		WithCosts(mfgCostRepo).
		WithCostFlow(mfgCostFlow)
	mfgOrderUC.WithCostFlow(mfgCostFlow)
	mfgCostingUC := mfguc.NewCostingUseCase(mfgCostRepo, mfgSettingsRepo, mfgOrderRepo, mfgIssueRepo)

	mfgReportsRepo := mfgrepo.NewReportsRepo(db)
	mfgReportsUC := mfguc.NewReportsUseCase(mfgReportsRepo)

	c.ManufacturingHandler = mfghttp.NewHandler(mfgBOMUC, mfgOrderUC, mfgIssueUC, mfgReceiptUC, mfgReportsUC)
	c.ManufacturingHandler.SetCostingUseCase(mfgCostingUC)
	c.ManufacturingHandler.SetCostFlow(mfgCostFlow)
	c.ManufacturingHandler.SetExplodeUseCase(mfguc.NewExplodeUseCase(mfgBOMRepo))
	c.ManufacturingHandler.SetVarianceUseCase(mfguc.NewVarianceUseCase(mfgOrderRepo, mfgBOMRepo, mfgIssueRepo, mfgCostRepo).WithCostFlow(mfgCostFlow))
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

	// ── Fixed Assets — فقط وابسته به حسابداری (تفصیلی موجودیت‌ها + موتور مرکزی ثبت) ──
	c.FixedAssetsHandler = fixedassets.NewHandler(fixedassets.NewService(db, posting.NewDetailProvisioning(tafsiliRepo), c.PostingEngine))
	c.FixedAssetsHandler.SetStorage(fileStorage) // پیوست‌ها: زیرساخت ذخیره‌سازی مشترک
	// قالب‌های چاپ شخصی‌سازی‌شده (قالب‌ساز بلوکی)
	printTemplateSvc := printtemplate.NewService(db)
	c.PrintTemplateHandler = printtemplate.NewHandler(printTemplateSvc)
	// فیلدهای اختصاصی اسناد فروشگاه (مثل شماره بارنامه)
	// صندوق فروشگاهی (ساختار جدید): فاکتور فروش استاندارد + قبض دریافت خزانه‌داری
	c.POSHandler = storepos.NewHandler(storepos.NewService(db, saleMgr,
		func(ctx context.Context, t, u uuid.UUID, in storepos.ReceiptInput) (uuid.UUID, error) {
			req := in.ClientRequestID
			var lines []treasury.LineInput
			if in.Cash.IsPositive() {
				acc := in.CashAccountID
				lines = append(lines, treasury.LineInput{Method: treasury.MCash, CashAccountID: &acc, Amount: in.Cash})
			}
			if in.Card.IsPositive() {
				lines = append(lines, treasury.LineInput{Method: treasury.MPOS, CashAccountID: in.CardAccountID, Amount: in.Card, Reference: in.CardReference})
			}
			v, err := treasuryVouchers.Create(ctx, t, u, treasury.Receipt, &treasury.VoucherInput{ClientRequestID: &req, Date: in.Date, PartyID: in.PartyID, Description: in.Description, Lines: lines})
			if err != nil {
				return uuid.Nil, err
			}
			return v.ID, nil
		},
		func(ctx context.Context, t, u uuid.UUID, name string) (uuid.UUID, error) {
			p, err := partySvc.Create(ctx, t, u, &party.Input{Name: name, Type: party.TypeBuyerSeller, LegalKind: party.LegalIndividual})
			if err != nil {
				return uuid.Nil, err
			}
			return p.ID, nil
		}))
	// برگشت از فروش در صندوق: سند برگشت فروشگاه + استرداد نقدی (قبض پرداخت خزانه‌داری)
	c.POSHandler.SetReturns(saleRetMgr, func(ctx context.Context, t, u uuid.UUID, in storepos.RefundInput) (uuid.UUID, error) {
		req, acc := in.ClientRequestID, in.CashAccountID
		v, err := treasuryVouchers.Create(ctx, t, u, treasury.Payment, &treasury.VoucherInput{ClientRequestID: &req, Date: in.Date, PartyID: in.PartyID,
			Description: in.Description, Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &acc, Amount: in.Amount}}})
		if err != nil {
			return uuid.Nil, err
		}
		return v.ID, nil
	})
	// فروشگاه آنلاین روی ساختار جدید (فاز ۲)
	webhookEncryptionKey := os.Getenv("WEBHOOK_ENCRYPTION_KEY")
	if webhookEncryptionKey == "" {
		webhookEncryptionKey = cfg.JWT.Secret
	}
	shopSvc := shop.NewService(db, webhookEncryptionKey)
	shopSvc.SetStorage(fileStorage)
	shopSvc.SetCustomerMessenger(messagingService)
	c.ShopHandler = shop.NewHandler(shopSvc)
	c.StorefrontWebhookDispatcher = shop.NewWebhookDispatcher(db, webhookEncryptionKey)
	c.StorefrontOrderReconciler = shop.NewReconciler(shopSvc, time.Minute)
	c.PlatformAdminHandler.AddProtectedRoutes(c.ShopHandler.RegisterPlatformRoutes)
	c.ShopHandler.SetOTPSender(smsSender) // کد تأیید موبایل برای سفارش پرداخت در محل
	c.ShopHandler.SetFulfillment(saleMgr,
		func(ctx context.Context, t, u uuid.UUID, in shop.ReceiptInput) (uuid.UUID, error) {
			req, acc := in.ClientRequestID, in.AccountID
			m := treasury.MTransfer
			if in.Method == "cash" {
				m = treasury.MCash
			}
			v, err := treasuryVouchers.Create(ctx, t, u, treasury.Receipt, &treasury.VoucherInput{ClientRequestID: &req, Date: in.Date, PartyID: in.PartyID,
				Description: in.Description, Lines: []treasury.LineInput{{Method: m, CashAccountID: &acc, Amount: in.Amount, Reference: in.Reference}}})
			if err != nil {
				return uuid.Nil, err
			}
			return v.ID, nil
		},
		func(ctx context.Context, t uuid.UUID, name, mobile string) (uuid.UUID, error) {
			var owner uuid.UUID
			_ = db.QueryRow(ctx, `SELECT user_id FROM tenant_users WHERE tenant_id = $1 AND is_owner LIMIT 1`, t).Scan(&owner)
			p, err := partySvc.Create(ctx, t, owner, &party.Input{Name: name, Mobile: mobile, Type: party.TypeBuyerSeller, LegalKind: party.LegalIndividual})
			if err != nil {
				return uuid.Nil, err
			}
			return p.ID, nil
		})
	c.ShopHandler.SetReturns(saleRetMgr, func(ctx context.Context, t, u uuid.UUID, in shop.RefundInput) (uuid.UUID, error) {
		req, acc := in.ClientRequestID, in.AccountID
		method := treasury.MBank
		var kind string
		_ = db.QueryRow(ctx, `SELECT kind FROM cash_accounts WHERE tenant_id=$1 AND id=$2`, t, acc).Scan(&kind)
		if kind == "cash" {
			method = treasury.MCash
		}
		v, err := treasuryVouchers.Create(ctx, t, u, treasury.Payment, &treasury.VoucherInput{ClientRequestID: &req, Date: in.Date, PartyID: in.PartyID,
			Description: in.Description, Lines: []treasury.LineInput{{Method: method, CashAccountID: &acc, Amount: in.Amount, Reference: in.Reference}}})
		if err != nil {
			return uuid.Nil, err
		}
		return v.ID, nil
	})
	customFieldsSvc := customfields.NewService(db)
	c.CustomFieldsHandler = customfields.NewHandler(customFieldsSvc)
	// لینک اشتراک اسناد برای مشتری (صفحه‌ی عمومی با قالب چاپ پیش‌فرض)
	c.DocShareHandler = docshare.NewHandler(docshare.NewService(db, map[string]docshare.DocLoader{
		"sale":            func(ctx context.Context, t, id uuid.UUID) (any, error) { return saleMgr.Get(ctx, t, id) },
		"purchase":        func(ctx context.Context, t, id uuid.UUID) (any, error) { return purchaseMgr.Get(ctx, t, id) },
		"proforma":        func(ctx context.Context, t, id uuid.UUID) (any, error) { return proformaMgr.Get(ctx, t, id) },
		"sale_return":     func(ctx context.Context, t, id uuid.UUID) (any, error) { return saleRetMgr.Get(ctx, t, id) },
		"purchase_return": func(ctx context.Context, t, id uuid.UUID) (any, error) { return purchaseRetMgr.Get(ctx, t, id) },
	}, func(ctx context.Context, t, id uuid.UUID) (any, error) { return partySvc.Get(ctx, t, id) }, printTemplateSvc, customFieldsSvc))
	subActive := newActiveModuleChecker(paCatalogRepo)
	c.SubscriptionMW = submw.EnforceSubscription(subActive)

	// ── Middleware ────────────────────────────────────────────────
	c.AuthMW = middleware.NewAuth(jwtSvc, func(token string) bool {
		return tokenStore.IsBlacklisted(context.Background(), token)
	}, paStatsRepo.CheckSupport)
	// دسترسی‌های مؤثر (پنل مدیریت ← منو و API): کش ۳۰ ثانیه‌ای، پاک‌سازی فوری روی هر تغییر پنل
	entCache := entitlement.NewCache(30*time.Second, paCatalogUC.EffectiveModules)
	paCatalogUC.OnEntitlementsChange(func(id *uuid.UUID) { entCache.Invalidate(id); subActive.Invalidate(id) })
	billingUC.OnGrant(func(id *uuid.UUID) { entCache.Invalidate(id); subActive.Invalidate(id) })
	paCatalogRepo.OnSubscriptionChange(func(id *uuid.UUID) { entCache.Invalidate(id); subActive.Invalidate(id) }) // تمدید، کاهش و لغو فوراً اعمال شوند
	c.TenantMW = middleware.TenantContext(&tenantLoader{repo: memberRepo, ent: entCache})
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
	// خروج از شرکت و انتقال مالکیت (اعلان خروج برای مالک)
	membershipUC := tenantusecase.NewMembershipUseCase(memberRepo)
	membershipUC.SetNotifier(&membershipNotifier{crud: notifCRUD})
	c.TenantHandler.SetMembership(membershipUC)
	// واگذاری کار عضوِ خارج‌شونده: تیکت‌های باز به صف دپارتمان، غیرفعال‌سازی صندوقدار پیوندخورده
	offboarders := []tenantusecase.Offboarder{ticketOffboarder{db: db}, cashierOffboarder{db: db}}
	removeMemberUC.SetOffboarders(offboarders...)
	membershipUC.SetOffboarders(offboarders...)
	ticketSettingsUC := ticketuc.NewSettingsUseCase(ticketDeptRepo, ticketCatRepo, ticketSLARepo)

	c.TicketingHandler = tickethttp.NewHandler(ticketUC, ticketSettingsUC)
	if fileStorage != nil {
		c.TicketingHandler.SetStorage(fileStorage)
	}

	// ── فروشگاه آنلاین: تنظیمات نمایش و روش‌های ارسال (سفارش، کاتالوگ و پرداخت در internal/store/shop) ──
	storefrontSettingsRepo := storefrontrepo.NewStorefrontSettingsRepo(db)
	c.OnlineHandler = storefronthttp.NewOnlineHandler(storefrontSettingsRepo)
	c.OnlineHandler.SetShipping(storefrontrepo.NewShippingMethodRepo(db))

	// ── مراحل کار قابل‌تعریف + پیامک (چاپ/خدمات/تولیدی) ──
	c.StagesHandler = storefronthttp.NewStagesHandler(
		storefrontstages.NewUseCase(
			storefrontrepo.NewStageRepo(db),
			smsSender,
			&shopNameResolver{settings: storefrontSettingsRepo},
		),
	)

	// ── Phase E: Payment Gateway ──────────────────────────────────
	gatewayRepo := paymentrepo.NewGatewayRepo(db)
	txRepo := paymentrepo.NewTransactionRepo(db)
	providers := map[string]paymentdomain.Provider{
		"zarinpal": paymentprovider.NewZarinpal(),
		"zibal":    paymentprovider.NewZibal(),
		"payping":  paymentprovider.NewPayPing(),
		"parsian":  paymentprovider.NewParsian(),
	}
	defaultCallback := os.Getenv("REKAR_PAYMENT_CALLBACK_URL")
	frontendBaseURL := os.Getenv("REKAR_SHOP_BASE_URL")
	// درگاه پرداخت ← سفارش‌های فروشگاه جدید (پرداخت موفق = فاکتور فروش + قبض بانکی)
	paymentSvc := paymentuc.NewPaymentService(
		gatewayRepo, txRepo, shopPayments{svc: shopSvc}, providers, defaultCallback,
	)
	c.PaymentHandler = paymenthttp.NewPaymentHandler(
		paymentSvc, gatewayRepo, shopSvc, frontendBaseURL, os.Getenv("REKAR_CONNECTOR_PAYMENT_CALLBACK_BASE"),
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
	if c.StorefrontWebhookDispatcher != nil {
		c.StorefrontWebhookDispatcher.Wait()
	}
	if c.StorefrontOrderReconciler != nil {
		c.StorefrontOrderReconciler.Wait()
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

// LookupByPhone وضعیت تأیید شماره را هم برمی‌گرداند تا دعوت هوشمند کاربر تأییدنشده را خودکار عضو نکند.
func (u *userLookupAdapter) LookupByPhone(ctx context.Context, phone string) (uuid.UUID, bool, error) {
	user, err := u.users.GetByPhone(ctx, phone)
	if err != nil {
		return uuid.Nil, false, err
	}
	return user.ID, user.IsPhoneVerified(), nil
}

func (u *userLookupAdapter) LookupByEmail(ctx context.Context, email string) (uuid.UUID, bool, error) {
	user, err := u.users.GetByEmail(ctx, email)
	if err != nil {
		return uuid.Nil, false, err
	}
	return user.ID, user.IsPhoneVerified(), nil
}

func (u *userLookupAdapter) GetByEmail(ctx context.Context, email string) (uuid.UUID, error) {
	user, err := u.users.GetByEmail(ctx, email)
	if err != nil {
		return uuid.Nil, err
	}
	return user.ID, nil
}

// tenantLoader — implementer of middleware.TenantLoader
// tenantLoader — زمینه‌ی شرکت برای هر درخواست. ماژول‌های روشن و زیرمجموعه‌های خاموش از همان منطق پنل
// مدیریت (entitlement) می‌آیند تا منو و API یکسان باشند؛ اگر در دسترس نبود، رفتار پیشین (اشتراک‌ها + override).
type tenantLoader struct {
	repo tenantdomain.MemberRepository
	ent  *entitlement.Cache
}

func (l *tenantLoader) LoadTenantContext(ctx context.Context, tenantID, userID uuid.UUID) (*middleware.TenantCtxData, error) {
	data, err := l.repo.LoadContextData(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	out := &middleware.TenantCtxData{
		TenantUserID:  data.MemberID,
		IsOwner:       data.IsOwner,
		IsActive:      data.IsActive,
		ActiveModules: data.ActiveModules,
		FiscalYearID:  data.FiscalYearID,
		Permissions:   data.Permissions,
	}
	if l.ent != nil {
		if mods, disabled, err := l.ent.Get(ctx, tenantID); err == nil {
			out.ActiveModules, out.DisabledFeatures = mods, disabled
		}
	}
	return out, nil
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

// errInventoryLinkPending — فاکتور فروش و خرید هنوز به رسید و حواله‌ی تازه وصل
// نیست (بازنویسی آن ماژول‌ها). خطای صریح، نه موفقیت بی‌صدا: تأیید فاکتوری که
// کالا را از انبار کم نکند موجودی را بی‌صدا غلط می‌کرد.
var errInventoryLinkPending = apperror.New("INVENTORY_LINK_PENDING",
	"اتصال فاکتور به انبار در بازنویسی ماژول فروش و خرید انجام می‌شود؛ فعلاً رسید یا حواله را در انبار ثبت کنید", 501)

type inventoryAdapter struct{}

func (a *inventoryAdapter) CreateAndConfirmIssue(
	ctx context.Context,
	tenantID, fiscalYearID, warehouseID, customerID, userID uuid.UUID,
	documentDate string,
	reference string,
	lines []salesdocuments.IssueLineInput,
) (uuid.UUID, error) {
	return uuid.Nil, errInventoryLinkPending
}

func (a *inventoryAdapter) ReverseIssue(ctx context.Context, tenantID, invDocID, userID uuid.UUID, reason string) error {
	return errInventoryLinkPending
}

// CreateAndConfirmReceipt — برای برگشت از فروش (Phase 2): موجودی را افزایش می‌دهد
func (a *inventoryAdapter) CreateAndConfirmReceipt(
	ctx context.Context,
	tenantID, fiscalYearID, warehouseID, customerID, userID uuid.UUID,
	documentDate string,
	reference string,
	lines []salesdocuments.IssueLineInput,
) (uuid.UUID, error) {
	return uuid.Nil, errInventoryLinkPending
}

// ── Purchases Inventory Adapter ───────────────────────────────────
// adapts inventory.CRUDUseCase to purchases posting.InventoryAdapter
// — purchase invoice creates an inventory RECEIPT (incoming stock)
// — purchase return creates an inventory ISSUE (outgoing stock back to supplier)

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

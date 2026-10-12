package router

import (
	"io"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"
	activityhttp "github.com/saas-accounting/backend/internal/activity/delivery/http"
	agentshttp "github.com/saas-accounting/backend/internal/agents/delivery/http"
	"github.com/saas-accounting/backend/internal/container"
	notifhttp "github.com/saas-accounting/backend/internal/notification/delivery/http"
	pricinghttp "github.com/saas-accounting/backend/internal/pricing/delivery/http"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	visitorauthhttp "github.com/saas-accounting/backend/internal/visitor_auth/delivery/http"
	visitorportalhttp "github.com/saas-accounting/backend/internal/visitor_portal/delivery/http"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/storage"
)

func New(c *container.Container, corsCfg config.CORSConfig) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RealIP)
	r.Use(chimw.Timeout(60 * time.Second))
	r.Use(middleware.Logger)
	r.Use(middleware.Recovery)
	r.Use(buildCORSMiddleware(corsCfg))

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", c.HealthHandler)

		// Auth — public + protected
		c.AuthHandler.RegisterPublicRoutes(r)
		c.AuthHandler.RegisterProtectedRoutes(r, c.AuthMW)
		// Tenant — auth required, VerifiedMW برای ساخت
		r.Group(func(r chi.Router) {
			r.Use(c.AuthMW)
			c.TenantHandler.RegisterRoutes(r, c.VerifiedMW, c.TenantMW)
		})

		// Subscription — قبل از همه (تا حتی expired هم بتونه به این endpoint ها برسه)
		c.SubscriptionHandler.RegisterRoutes(r, c.AuthMW, c.TenantMW)

		// TenantMW با اعمال EnforceSubscription
		// همه ماژول‌های زیر اگر اشتراک منقضی باشه 402 برمی‌گردونن
		// ActivityLogger در انتهای زنجیره: پس از بارگذاری context شرکت/کاربر،
		// عملیات نوشتنی موفق را در لاگ فعالیت ثبت می‌کند.
		activityMW := activityhttp.ActivityLogger(c.ActivityUC)
		enforcedTenantMW := func(next http.Handler) http.Handler {
			return c.TenantMW(c.SubscriptionMW(activityMW(next)))
		}

		// Backup
		c.BackupHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// لاگ فعالیت سطح شرکت (فقط مالک)
		c.ActivityHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Platform Admin + Public contact (روت‌های خودش را با AdminMW داخلی مدیریت می‌کند)
		c.PlatformAdminHandler.RegisterRoutes(r)

		// RBAC — auth + tenant + active subscription
		c.RBACHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Accounting
		c.AccountingHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Inventory
		c.InventoryHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.PartyHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.ServiceHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.PurchaseInvoiceHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.SaleInvoiceHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.PurchaseReturnHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.SaleReturnHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.ProformaHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.StoreReportsHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.PartyReportsHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.InvCostReportsHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.SalesReportsHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.TreasuryV2Handler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.TaxMoadianHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.TaxBooksHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.GeoHandler.RegisterRoutes(r, c.AuthMW)
		c.MessagingHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.ImportHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.SearchHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Sales
		c.SalesHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Manufacturing
		c.ManufacturingHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Payroll
		c.PayrollHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Fixed Assets
		c.FixedAssetsHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.PrintTemplateHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.CustomFieldsHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.DocShareHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)

		// Ticketing / Support — تیکت شرکت و صف پشتیبانی سامانه.
		// صف ادمین پشت AdminMW خودِ پنل پلتفرم می‌رود (بدون X-Tenant-ID).
		c.TicketingHandler.RegisterRoutes(r, c.AuthMW, enforcedTenantMW)
		c.TicketingHandler.RegisterAdminRoutes(r, c.PlatformAdminHandler.AdminMW)

		// Notifications — همه ماژول‌ها از آن استفاده می‌کنند
		r.Group(func(r chi.Router) {
			r.Use(c.AuthMW)
			r.Use(enforcedTenantMW)
			notifhttp.RegisterRoutes(r, c.NotificationHandler)
			pricinghttp.RegisterRoutes(r, c.PricingHandler)
			agentshttp.RegisterRoutes(r, c.AgentsHandler)
			// Phase 4: مدیریت credentials visitor توسط مالک (auth کاربر اصلی)
			visitorauthhttp.RegisterAdminRoutes(r, c.VisitorAuthHandler)
		})

		// ── Phase 4: Visitor Portal routes ─────────────────────────────
		// Login: public (بدون احراز هویت)
		visitorauthhttp.RegisterPublicRoutes(r, c.VisitorAuthHandler)
		// Visitor authed: نیاز به VisitorMW (jwt visitor)
		r.Group(func(r chi.Router) {
			r.Use(c.VisitorMW)
			visitorauthhttp.RegisterVisitorRoutes(r, c.VisitorAuthHandler)
			visitorportalhttp.RegisterRoutes(r, c.VisitorPortalHandler)
		})

		// ── Phase 5: Storefront / POS Terminal ─────────────────────────
		// Public: لیست صندوقدارها (public) + login با PIN
		c.StorefrontHandler.PublicLoginRoutes(r)

		// POS terminal endpoints (CashierToken)
		r.Group(func(r chi.Router) {
			r.Use(c.CashierAuthMW)
			c.StorefrontHandler.PosRoutes(r)
		})

		// Admin (مدیر فروشگاه): CRUD صندوقدار، گزارش session ها
		// مدیریت صندوق فروشگاهی (CRUD صندوقدار، گزارش شیفت)
		r.Group(func(r chi.Router) {
			r.Use(c.AuthMW)
			r.Use(enforcedTenantMW)
			// مسیرهای صندوقدار (PosRoutes) جدا هستند و احراز هویت
			// خودشان را دارند؛ این گروه برای مدیر فروشگاه است.
			r.Use(middleware.RequireModule("STOREFRONT"))
			c.StorefrontHandler.ManageRoutes(r)
		})

		// فروشگاه آنلاین: سفارش، درگاه، ارسال، مراحل کار
		r.Group(func(r chi.Router) {
			r.Use(c.AuthMW)
			r.Use(enforcedTenantMW)
			r.Use(middleware.RequireModule("SHOP"))
			c.OnlineHandler.AdminRoutes(r)
			c.StagesHandler.Routes(r) // مراحل کار + پیامک اطلاع‌رسانی
			r.Route("/storefront/payment-gateways", func(r chi.Router) {
				c.PaymentHandler.AdminRoutes(r)
			})
		})
	})

	// ── Phase D: Public storefront (بدون auth) ──────────────────────
	// مسیرها از /public/shop/{subdomain}/... شروع می‌شوند.
	// اینجا خارج از /api/v1 mount می‌شود چون CORS سیاست متفاوتی نیاز دارد
	// (همه origins مجاز چون رمز ندارد).
	r.Route("/public/shop", func(r chi.Router) {
		c.OnlineHandler.PublicRoutes(r)
		// Phase E: payment initiate + callback (هر دو بدون auth)
		c.PaymentHandler.PublicRoutes(r)
	})

	// Phase 4.2: سرو کردن فایل‌های آپلودشده روی /static/uploads/
	//
	// دو حالت دارد:
	//   - provider=local → مستقیم از دیسک
	//   - provider=s3 با باکت خصوصی → خود اپ بایت‌ها را استریم می‌کند.
	//     باکت اشتراکی این سرور خواندن ناشناس را اجازه نمی‌دهد (۴۰۳)، و
	//     برای اسناد حسابداری هم اصلاً مطلوب نیست که با داشتن URL عمومی
	//     باشند. اگر باکتی واقعاً عمومی بود، STORAGE_S3_PUBLIC_READ=true
	//     می‌شود و URLها مستقیم به باکت می‌خورند و این مسیر بی‌استفاده می‌ماند.
	if rootDir := c.FileStorageRootDir(); rootDir != "" {
		fileServer := http.FileServer(http.Dir(rootDir))
		r.Get("/static/uploads/*", privateUploadsGuard(func(w http.ResponseWriter, req *http.Request) {
			http.StripPrefix("/static/uploads/", fileServer).ServeHTTP(w, req)
		}))
	} else if fs := c.FileStorage(); fs != nil {
		r.Get("/static/uploads/*", privateUploadsGuard(streamStoredFile(fs)))
	}

	return r
}

func buildCORSMiddleware(cfg config.CORSConfig) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(cfg.AllowedOrigins))
	allowAny := false
	for _, o := range cfg.AllowedOrigins {
		if o == "*" {
			allowAny = true
		}
		allowed[o] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin != "" {
				if allowAny {
					w.Header().Set("Access-Control-Allow-Origin", "*")
				} else if allowed[origin] {
					w.Header().Set("Access-Control-Allow-Origin", origin)
					w.Header().Set("Vary", "Origin")
					w.Header().Set("Access-Control-Allow-Credentials", "true")
				}
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Accept,Authorization,Content-Type,X-Tenant-ID")
			w.Header().Set("Access-Control-Max-Age", "86400")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// streamStoredFile فایل را از storage می‌خواند و به کلاینت می‌دهد.
//
// کلید همان چیزی است که Storage.Save برگردانده (شاملِ S3 prefix)، پس
// ownsKey داخل storage جلوی خواندن namespace اپ‌های دیگرِ همان باکت را
// می‌گیرد؛ اینجا فقط path traversal را رد می‌کنیم.
func streamStoredFile(fs storage.Storage) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		key := strings.TrimPrefix(req.URL.Path, "/static/uploads/")
		key = strings.TrimLeft(path.Clean("/"+key), "/")
		if key == "" || key == "." || strings.Contains(key, "..") {
			http.NotFound(w, req)
			return
		}

		body, err := fs.Open(req.Context(), key)
		if err != nil {
			http.NotFound(w, req)
			return
		}
		defer body.Close()

		// Storage نوع محتوا را برنمی‌گرداند؛ کلیدها پسوند فایل اصلی را حفظ
		// می‌کنند، پس از روی پسوند حدس می‌زنیم. بدون این، مرورگر عکس‌ها را
		// دانلود می‌کند به‌جای نمایش.
		if ct := mime.TypeByExtension(path.Ext(key)); ct != "" {
			w.Header().Set("Content-Type", ct)
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
		}
		// نام فایل‌ها تصادفی و تغییرناپذیرند، پس cache طولانی امن است.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")

		if _, err := io.Copy(w, body); err != nil {
			return
		}
	}
}

// privateUploadsGuard — پوشه‌های خصوصی روی مسیر عمومی /static/uploads سرو
// نمی‌شوند. پیوست سند حسابداری فقط از endpoint احرازشده‌ی خودش (با مجوز
// خواندن سند) دانلود می‌شود؛ کلیدش هیچ‌جا به کاربر داده نمی‌شود و حدس‌زدنی
// نیست، ولی این لایه‌ی دفاعی دوم است. مسیر پیش از بررسی پاک‌سازی می‌شود تا
// ترفندهایی مثل ../ از آن عبور نکنند.
func privateUploadsGuard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		clean := path.Clean("/" + req.URL.Path)
		if strings.Contains(clean, "/journal-attachments/") || strings.HasSuffix(clean, "/journal-attachments") {
			http.NotFound(w, req)
			return
		}
		next(w, req)
	}
}

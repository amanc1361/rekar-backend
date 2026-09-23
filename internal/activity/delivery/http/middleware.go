package http

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/saas-accounting/backend/internal/activity/usecase"
)

// statusRecorder — وضعیت HTTP را برای تشخیص موفقیت ذخیره می‌کند
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// routeRule — تطبیق مسیر با نوع موجودیت و برچسب فارسی
type routeRule struct {
	pattern    *regexp.Regexp
	entityType string
	label      string // برچسب فارسی موجودیت
}

// rules — نگاشت مسیرهای کلیدی به موجودیت‌ها (برای پوشش گسترده)
// ترتیب مهم است: مسیرهای خاص‌تر باید قبل از مسیرهای عام‌تر بیایند.
var rules = []routeRule{
	// تیکتینگ — خاص‌تر اول: تنظیمات از خود تیکت جدا شمرده شود
	{regexp.MustCompile(`/support/departments`), "ticket_department", "واحد پشتیبانی"},
	{regexp.MustCompile(`/support/categories`), "ticket_category", "دسته تیکت"},
	{regexp.MustCompile(`/support/sla-policies`), "ticket_sla", "سیاست SLA"},
	{regexp.MustCompile(`/support/tickets`), "ticket", "تیکت"},
	{regexp.MustCompile(`/sales/customers`), "customer", "مشتری"},
	{regexp.MustCompile(`/sales/invoices`), "invoice", "فاکتور فروش"},
	{regexp.MustCompile(`/sales/`), "sales", "سند فروش"},
	{regexp.MustCompile(`/purchases/suppliers`), "supplier", "تأمین‌کننده"},
	{regexp.MustCompile(`/purchases/invoices`), "purchase_invoice", "فاکتور خرید"},
	{regexp.MustCompile(`/purchases/`), "purchase", "سند خرید"},
	{regexp.MustCompile(`/inventory/products`), "product", "کالا"},
	{regexp.MustCompile(`/inventory/documents`), "inventory_document", "سند انبار"},
	{regexp.MustCompile(`/inventory/warehouses`), "warehouse", "انبار"},
	{regexp.MustCompile(`/inventory/`), "inventory", "موجودی"},
	{regexp.MustCompile(`/customers`), "customer", "مشتری"},
	{regexp.MustCompile(`/suppliers`), "supplier", "تأمین‌کننده"},
	{regexp.MustCompile(`/treasury/receipts`), "receipt", "دریافت"},
	{regexp.MustCompile(`/treasury/payments`), "payment", "پرداخت"},
	{regexp.MustCompile(`/treasury/transfers`), "transfer", "انتقال وجه"},
	{regexp.MustCompile(`/treasury/cheques`), "cheque", "چک"},
	{regexp.MustCompile(`/treasury/`), "treasury", "خزانه"},
	{regexp.MustCompile(`/accounting/journal`), "journal", "سند حسابداری"},
	{regexp.MustCompile(`/accounting/`), "accounting", "حسابداری"},
	{regexp.MustCompile(`/payroll/`), "payroll", "حقوق و دستمزد"},
	{regexp.MustCompile(`/fixed-assets`), "fixed_asset", "دارایی ثابت"},
	{regexp.MustCompile(`/pos/`), "pos", "صندوق فروش"},
	{regexp.MustCompile(`/storefront/`), "storefront", "فروشگاه"},
	{regexp.MustCompile(`/users`), "user", "کاربر"},
	{regexp.MustCompile(`/settings`), "settings", "تنظیمات"},
}

// actionFromMethodPath — تشخیص نوع عملیات از متد و مسیر
func actionFromMethodPath(method, path string) (action, verb string) {
	switch {
	case strings.HasSuffix(path, "/confirm"):
		return "confirm", "تأیید"
	case strings.HasSuffix(path, "/void"):
		return "void", "ابطال"
	case strings.HasSuffix(path, "/post"):
		return "post", "قطعی‌سازی"
	case strings.HasSuffix(path, "/cancel"):
		return "cancel", "لغو"
	}
	switch method {
	case http.MethodPost:
		return "create", "ایجاد"
	case http.MethodPut, http.MethodPatch:
		return "update", "ویرایش"
	case http.MethodDelete:
		return "delete", "حذف"
	}
	return "", ""
}

func matchRule(path string) (entityType, label string, ok bool) {
	for _, rule := range rules {
		if rule.pattern.MatchString(path) {
			return rule.entityType, rule.label, true
		}
	}
	return "", "", false
}

// ActivityLogger — middleware که عملیات نوشتنی موفق را در لاگ فعالیت ثبت می‌کند.
// فقط متدهای mutating (POST/PUT/PATCH/DELETE) و پاسخ‌های موفق (2xx) ثبت می‌شوند.
func ActivityLogger(uc *usecase.ActivityUseCase) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// فقط عملیات نوشتنی
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}

			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			// فقط در صورت موفقیت
			if rec.status < 200 || rec.status >= 300 {
				return
			}

			action, verb := actionFromMethodPath(r.Method, r.URL.Path)
			if action == "" {
				return
			}
			entityType, label, ok := matchRule(r.URL.Path)
			if !ok {
				return // مسیر شناخته‌شده نیست — لاگ نمی‌کنیم
			}

			uc.RecordFromContext(
				r.Context(),
				action,
				entityType,
				label,
				verb+" "+label,
				nil,
				nil,
			)
		})
	}
}

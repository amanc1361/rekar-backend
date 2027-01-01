// Package imports — API یکپارچه‌ی ورود از اکسل برای حسابداری و انبار.
//
// فقط لایه‌ی HTTP است: خواندن فایل و نگاشت با چارچوب مشترک excelimport،
// و اجرای هر نوع با importer ماژول خودش (قواعد کسب‌وکار همان‌جاست).
package imports

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	accdomain "github.com/saas-accounting/backend/internal/accounting/domain"
	accimport "github.com/saas-accounting/backend/internal/accounting/usecase/importer"
	invimport "github.com/saas-accounting/backend/internal/inventory/usecase/importer"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/store/party"
)

const maxUpload = 10 << 20 // ۱۰ مگابایت

type runFunc func(r *http.Request, rows []x.Row, dryRun bool) (*x.Result, error)

type kind struct {
	spec   x.Spec
	module string // accounting | inventory
	perm   string
	run    runFunc
}

type Handler struct {
	kinds    map[string]*kind
	order    []string
	journals accdomain.JournalRepository
}

func NewHandler(acc *accimport.Service, inv *invimport.Service, parties *party.Service, journals accdomain.JournalRepository) *Handler {
	ids := func(r *http.Request) (uuid.UUID, uuid.UUID) {
		return contextkey.TenantID(r.Context()), contextkey.UserID(r.Context())
	}
	h := &Handler{kinds: map[string]*kind{}, journals: journals}
	add := func(k *kind) { h.kinds[k.spec.Key] = k; h.order = append(h.order, k.spec.Key) }
	add(&kind{accimport.AccountsSpec, "accounting", "acc:account:create", func(r *http.Request, rows []x.Row, dry bool) (*x.Result, error) {
		t, _ := ids(r)
		return acc.ImportAccounts(r.Context(), t, rows, dry)
	}})
	add(&kind{accimport.TafsilisSpec, "accounting", "acc:account:create", func(r *http.Request, rows []x.Row, dry bool) (*x.Result, error) {
		t, _ := ids(r)
		return acc.ImportTafsilis(r.Context(), t, rows, dry)
	}})
	add(&kind{accimport.VouchersSpec, "accounting", "acc:journal:create", func(r *http.Request, rows []x.Row, dry bool) (*x.Result, error) {
		t, u := ids(r)
		status := accdomain.StatusDraft
		if r.FormValue("status") == "temp" {
			status = accdomain.StatusTemp
		}
		return acc.ImportVouchers(r.Context(), t, u, rows, status, dry)
	}})
	add(&kind{invimport.ProductsSpec, "inventory", "inv:product:create", func(r *http.Request, rows []x.Row, dry bool) (*x.Result, error) {
		t, _ := ids(r)
		options, err := productOptions(r)
		if err != nil {
			return nil, err
		}
		return inv.ImportProducts(r.Context(), t, rows, dry, options)
	}})
	add(&kind{invimport.OpeningStockSpec, "inventory", "inv:document:create", func(r *http.Request, rows []x.Row, dry bool) (*x.Result, error) {
		t, u := ids(r)
		return inv.ImportOpeningStock(r.Context(), t, u, rows, dry)
	}})
	add(&kind{invimport.DocumentsSpec, "inventory", "inv:document:create", func(r *http.Request, rows []x.Row, dry bool) (*x.Result, error) {
		t, u := ids(r)
		return inv.ImportDocuments(r.Context(), t, u, rows, dry)
	}})
	add(&kind{party.CustomersSpec, "store", "store:party:create", func(r *http.Request, rows []x.Row, dry bool) (*x.Result, error) {
		t, u := ids(r)
		return parties.ImportCustomers(r.Context(), t, u, rows, dry)
	}})
	return h
}

// Product category creation and existing-product edits require their own permissions.
func productOptions(r *http.Request) (invimport.ProductOptions, error) {
	options := invimport.ProductOptions{CreateUnits: r.FormValue("create_units") == "true", CreateCategories: r.FormValue("create_categories") == "true", UpdateCategories: r.FormValue("update_categories") == "true"}
	if !contextkey.IsOwner(r.Context()) {
		if options.CreateCategories && !contextkey.HasPermission(r.Context(), "inv:category:create") {
			return options, apperror.New("PERMISSION_DENIED", "برای ساخت گروه جدید، دسترسی ایجاد گروه کالا لازم است", 403)
		}
		if options.UpdateCategories && !contextkey.HasPermission(r.Context(), "inv:product:update") {
			return options, apperror.New("PERMISSION_DENIED", "برای اصلاح گروه‌بندی، دسترسی ویرایش کالا لازم است", 403)
		}
	}
	return options, nil
}

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		r.Get("/imports/kinds", h.listKinds)
		// دسترسی هر نوع از ثبت آن (همان دسترسی‌های ورودهای قبلی)
		r.With(h.perm).Get("/imports/{kind}/template", h.template)
		r.With(h.perm).Post("/imports/{kind}/inspect", h.inspect)
		r.With(h.perm).Post("/imports/{kind}/run", h.run)
		// فاز ۲ فقط‌لاگ: دسته‌های سند ورودی حسابداری‌اند؛ شرکت بدون ACC
		// فقط مشاهده می‌شود و مسیر بسته نمی‌شود.
		r.With(middleware.ObserveModule("ACC"), middleware.RequirePermission("acc:journal:read")).Get("/imports/voucher-batches", h.listBatches)
		r.With(middleware.ObserveModule("ACC"), middleware.RequirePermission("acc:journal:delete")).Delete("/imports/voucher-batches/{id}", h.deleteBatch)
	})
}

func (h *Handler) kindOf(r *http.Request) (*kind, error) {
	k := h.kinds[chi.URLParam(r, "kind")]
	if k == nil {
		return nil, apperror.New("IMPORT_KIND_UNKNOWN", "نوع ورود ناشناخته است", 404)
	}
	return k, nil
}

func (h *Handler) perm(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k, err := h.kindOf(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		// فاز ۲ فقط‌لاگ: ورود اکسل گیت ماژول ندارد؛ ماژول هر نوع از ثبت
		// آن معلوم است و رسیدن شرکت بدون آن فقط مشاهده می‌شود.
		middleware.LogMissingModule(r, importModuleCode(k.module))
		middleware.RequirePermission(k.perm)(next).ServeHTTP(w, r)
	})
}

// importModuleCode — کد ماژول اشتراک هر خانواده‌ی ورود اکسل، برای مشاهده‌ی
// فقط‌لاگ فاز ۲ (accounting→ACC، inventory→INV، store→SAL).
func importModuleCode(module string) string {
	switch module {
	case "accounting":
		return "ACC"
	case "inventory":
		return "INV"
	default:
		return "SAL"
	}
}

type kindDTO struct {
	x.Spec
	Module string `json:"module"`
}

// listKinds GET /imports/kinds?module=accounting|inventory
func (h *Handler) listKinds(w http.ResponseWriter, r *http.Request) {
	// فاز ۲ فقط‌لاگ: فهرست نوع‌ها برای هر سه خانواده است؛ فقط وقتی شرکت
	// هیچ‌یک از ماژول‌های ورود را ندارد مشاهده ثبت می‌شود.
	middleware.LogMissingModule(r, "ACC", "INV", "SAL")
	mod := r.URL.Query().Get("module")
	out := []kindDTO{}
	for _, key := range h.order {
		if k := h.kinds[key]; mod == "" || k.module == mod {
			out = append(out, kindDTO{k.spec, k.module})
		}
	}
	response.OK(w, out)
}

// template GET /imports/{kind}/template — فایل نمونه با برگه‌ی راهنما
func (h *Handler) template(w http.ResponseWriter, r *http.Request) {
	k, _ := h.kindOf(r)
	b, err := x.Template(k.spec)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	name := "نمونه-" + strings.ReplaceAll(k.spec.Title, " ", "-") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q; filename*=UTF-8''%s", k.spec.Key+".xlsx", url.PathEscape(name)))
	_, _ = w.Write(b)
}

func readFile(w http.ResponseWriter, r *http.Request) ([]x.Sheet, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		return nil, apperror.New("FILE_TOO_LARGE", "فایل نامعتبر یا بزرگ‌تر از ۱۰ مگابایت است", 400)
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		return nil, apperror.New("FILE_REQUIRED", "فایل اکسل ارسال نشده است", 400)
	}
	defer f.Close()
	sheets, err := x.Read(f)
	if err != nil {
		return nil, apperror.New("FILE_INVALID", err.Error(), 400)
	}
	return sheets, nil
}

// inspect POST /imports/{kind}/inspect — برگه‌ها، سرستون‌ها، پیش‌نمایش و نگاشت خودکار
func (h *Handler) inspect(w http.ResponseWriter, r *http.Request) {
	k, _ := h.kindOf(r)
	sheets, err := readFile(w, r)
	if err != nil {
		response.Error(w, err)
		return
	}
	sh, err := x.PickSheet(sheets, r.FormValue("sheet"))
	if err != nil {
		response.Error(w, apperror.New("SHEET_NOT_FOUND", err.Error(), 400))
		return
	}
	response.OK(w, map[string]any{"sheets": sheets, "sheet": sh.Name, "mapping": x.AutoMap(k.spec, sh.Headers)})
}

// run POST /imports/{kind}/run — file، sheet، mapping (JSON)، dry_run، و برای اسناد status
func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	k, _ := h.kindOf(r)
	sheets, err := readFile(w, r)
	if err != nil {
		response.Error(w, err)
		return
	}
	sh, err := x.PickSheet(sheets, r.FormValue("sheet"))
	if err != nil {
		response.Error(w, apperror.New("SHEET_NOT_FOUND", err.Error(), 400))
		return
	}
	m := x.Mapping{}
	if raw := r.FormValue("mapping"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			response.Error(w, apperror.New("MAPPING_INVALID", "نگاشت ستون‌ها نامعتبر است", 400))
			return
		}
	} else {
		m = x.AutoMap(k.spec, sh.Headers)
	}
	if err := x.CheckMapping(k.spec, m, sh.Headers); err != nil {
		response.Error(w, apperror.New("MAPPING_INCOMPLETE", err.Error(), 400))
		return
	}
	if len(sh.Rows) == 0 {
		response.Error(w, apperror.New("FILE_EMPTY", "برگه‌ی انتخاب‌شده ردیف داده ندارد", 400))
		return
	}
	res, err := k.run(r, x.Rows(sh, m), r.FormValue("dry_run") == "true")
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) listBatches(w http.ResponseWriter, r *http.Request) {
	list, err := h.journals.ListImportBatches(r.Context(), contextkey.TenantID(r.Context()), nil)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

// deleteBatch — اسناد پیش‌نویس/موقت یک دسته‌ی ورود اسناد (اسناد دائم دست نمی‌خورند)
func (h *Handler) deleteBatch(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	deleted, skipped, err := h.journals.SoftDeleteBatch(r.Context(), contextkey.TenantID(r.Context()), id, contextkey.UserID(r.Context()), "حذف دسته‌ی ورود از اکسل")
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]int{"deleted": deleted, "skipped_final": skipped})
}

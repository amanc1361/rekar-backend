package treasury

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct {
	acc *Accounts
	v   *Vouchers
	chq *Cheques
	rep *Reports
	ops *ChequeOps
	trf *Transfers
	rem *Reminders
	rec *Reconciliations
}

// SetOperations — عملیات چک، انتقال وجه داخلی و یادآوری (پیام‌رسانی پس از ساخت سرویس پیام)
func (h *Handler) SetOperations(ops *ChequeOps, trf *Transfers, rem *Reminders) {
	h.ops, h.trf, h.rem = ops, trf, rem
}

func NewHandler(db *pgxpool.Pool, acc *Accounts, v *Vouchers, rep *Reports) *Handler {
	return &Handler{acc: acc, v: v, chq: &Cheques{db: db}, rep: rep}
}

// دسترسی ثبت هر نوع قبض
var createPerm = map[VoucherKind]string{Receipt: "treasury:receipt:create", Payment: "treasury:payment:create"}

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		// دسترسی شرکت (پنل مدیریت): ماژول خزانه برای همه؛ زیرمجموعه برای عملیات نوشتنی هر بخش. خواندن‌های مشترک
		// (فهرست حساب‌ها، طرف حساب، چک‌ها، مشاهده‌ی قبض) فقط ماژول می‌خواهند تا فرم قبض به منوی دیگری وابسته نباشد.
		r.Use(middleware.RequireModule("TREASURY"))
		feat := middleware.RequireFeature
		read := middleware.RequirePermission("treasury:read")
		manage := chi.Chain(middleware.RequirePermission("treasury:account:manage"), feat("tre.accounts")).Handler
		r.With(read).Get("/treasury/accounts", h.listAccounts)
		r.With(read).Get("/treasury/accounts/{id}", h.getAccount)
		r.With(manage).Post("/treasury/accounts", h.createAccount)
		r.With(manage).Put("/treasury/accounts/{id}", h.updateAccount)
		r.With(manage).Delete("/treasury/accounts/{id}", h.deleteAccount)
		createFeat := map[VoucherKind]string{Receipt: "tre.receipts", Payment: "tre.payments"}
		for kind, path := range map[VoucherKind]string{Receipt: "/treasury/receipts", Payment: "/treasury/payments"} {
			k := kind
			r.With(read).Get(path, h.listVouchers(k))
			r.With(read).Get(path+"/{id}", h.getVoucher(k))
			r.With(middleware.RequirePermission(createPerm[k]), feat(createFeat[k])).Post(path, h.createVoucher(k))
			r.With(middleware.RequirePermission("treasury:voucher:update"), feat(createFeat[k])).Put(path+"/{id}", h.updateVoucher(k))
			r.With(middleware.RequirePermission("treasury:voucher:cancel"), feat("tre.vouchers")).Post(path+"/{id}/cancel", h.cancelVoucher(k))
		}
		r.With(read).Get("/treasury/cheques/{direction:received|issued}", h.listCheques)
		r.With(read).Get("/treasury/cheques/{direction:received|issued}/{id}", h.getCheque)
		h.registerReports(r)
		h.registerReconciliation(r)
		r.With(read).Get("/treasury/party-lookup", h.partyLookup)
		r.With(read).Get("/treasury/party-lookup/{id}", h.partyInfo)
		operate := chi.Chain(middleware.RequirePermission("treasury:cheque:operate"), feat("tre.cheques")).Handler
		r.With(operate).Post("/treasury/cheques/{direction:received|issued}/{id}/{op:deposit|collect|bounce|clear}", h.chequeOp)
		r.With(operate).Post("/treasury/cheques/{direction:received|issued}/{id}/revert", h.chequeRevert)
		r.With(middleware.RequirePermission("treasury:message:send"), feat("tre.cheques")).Post("/treasury/cheques/received/reminders", h.reminders)
		trf := feat("tre.transfers")
		r.With(read, trf).Get("/treasury/internal-transfers", h.listTransfers)
		r.With(read, trf).Get("/treasury/internal-transfers/{id}", h.getTransfer)
		r.With(middleware.RequirePermission("treasury:transfer:create"), trf).Post("/treasury/internal-transfers", h.createTransfer)
		r.With(middleware.RequirePermission("treasury:voucher:cancel"), trf).Post("/treasury/internal-transfers/{id}/cancel", h.cancelTransfer)
	})
}

func (h *Handler) updateVoucher(k VoucherKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tn, user := ids(r)
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		var in VoucherInput
		if err := decode(r, &in); err != nil {
			response.Error(w, err)
			return
		}
		if in.RegisterShiftID != nil {
			response.Error(w, apperror.New("VOUCHER_SHIFT_LINKED", "ویرایش اتصال قبض به شیفت صندوق از این فرم مجاز نیست", 400))
			return
		}
		for _, l := range in.Lines {
			if l.Method == MChequeSpend && !middleware.Allowed(r.Context(), "treasury:cheque:spend") {
				response.Error(w, apperror.New("PERMISSION_DENIED", "شما اجازه‌ی خرج چک دریافتی را ندارید", 403))
				return
			}
		}
		v, err := h.v.Update(r.Context(), tn, user, k, id, &in)
		if err != nil {
			response.Error(w, err)
			return
		}
		response.OK(w, v)
	}
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return nil
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return id, apperror.New("INVALID_ID", "شناسه نامعتبر است", 400)
	}
	return id, nil
}

func ids(r *http.Request) (uuid.UUID, uuid.UUID) {
	return contextkey.TenantID(r.Context()), contextkey.UserID(r.Context())
}

func (h *Handler) listAccounts(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	list, err := h.acc.List(r.Context(), tn, AccountKind(r.URL.Query().Get("kind")), r.URL.Query().Get("active") == "1")
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *Handler) getAccount(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.acc.Get(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, a)
}

func (h *Handler) createAccount(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	var in AccountInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.acc.Create(r.Context(), tn, user, &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, a)
}

func (h *Handler) updateAccount(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in AccountInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	a, err := h.acc.Update(r.Context(), tn, user, id, &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, a)
}

func (h *Handler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.acc.Delete(r.Context(), tn, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *Handler) listVouchers(k VoucherKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tn, _ := ids(r)
		q, err := listquery.Parse(r.URL.Query(), VoucherListSpec)
		if err != nil {
			response.Error(w, err)
			return
		}
		var party *uuid.UUID
		if v, err := uuid.Parse(r.URL.Query().Get("party_id")); err == nil {
			party = &v
		}
		list, total, err := h.v.List(r.Context(), tn, k, q, r.URL.Query().Get("q"), party)
		if err != nil {
			response.Error(w, err)
			return
		}
		response.OKWithMeta(w, list, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
	}
}

func (h *Handler) getVoucher(k VoucherKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tn, _ := ids(r)
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		v, err := h.v.Get(r.Context(), tn, k, id)
		if err != nil {
			response.Error(w, err)
			return
		}
		response.OK(w, v)
	}
}

func (h *Handler) createVoucher(k VoucherKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tn, user := ids(r)
		var in VoucherInput
		if err := decode(r, &in); err != nil {
			response.Error(w, err)
			return
		}
		if in.RegisterShiftID != nil {
			if !contextkey.HasModule(r.Context(), "STOREFRONT") || !middleware.Allowed(r.Context(), "store:pos:sell") {
				response.Error(w, apperror.New("PERMISSION_DENIED", "ارتباط با شیفت به ماژول صندوق فروشگاهی و مجوز فروش نیاز دارد", 403))
				return
			}
			in.ManageShift = middleware.Allowed(r.Context(), "store:pos:manage")
		}
		// خرج چک دسترسی جدا دارد
		for _, l := range in.Lines {
			if l.Method == MChequeSpend && !middleware.Allowed(r.Context(), "treasury:cheque:spend") {
				response.Error(w, apperror.New("PERMISSION_DENIED", "شما اجازه‌ی خرج چک دریافتی را ندارید", 403))
				return
			}
		}
		v, err := h.v.Create(r.Context(), tn, user, k, &in)
		if err != nil {
			response.Error(w, err)
			return
		}
		response.Created(w, v)
	}
}

func (h *Handler) cancelVoucher(k VoucherKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tn, user := ids(r)
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		var in struct {
			Reason string `json:"reason"`
		}
		if err := decode(r, &in); err != nil {
			response.Error(w, err)
			return
		}
		v, err := h.v.Cancel(r.Context(), tn, user, k, id, in.Reason)
		if err != nil {
			response.Error(w, err)
			return
		}
		response.OK(w, v)
	}
}

func (h *Handler) listCheques(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	q, err := listquery.Parse(r.URL.Query(), ChequeListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, total, err := h.chq.List(r.Context(), tn, chi.URLParam(r, "direction"), q, r.URL.Query().Get("q"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
}

func (h *Handler) getCheque(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.chq.Get(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if c.Direction != chi.URLParam(r, "direction") {
		response.Error(w, notFound("چک یافت نشد"))
		return
	}
	response.OK(w, c)
}

func (h *Handler) chequeOp(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in OpInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.ops.Operate(r.Context(), tn, user, chi.URLParam(r, "direction"), id, chi.URLParam(r, "op"), &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, c)
}

func (h *Handler) chequeRevert(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	c, err := h.ops.Revert(r.Context(), tn, user, chi.URLParam(r, "direction"), id, in.Reason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, c)
}

func (h *Handler) reminders(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	var in struct {
		ChequeIDs []uuid.UUID `json:"cheque_ids"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	res, err := h.rem.SendDue(r.Context(), tn, user, in.ChequeIDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

func (h *Handler) listTransfers(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	q, err := listquery.Parse(r.URL.Query(), TransferListSpec)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, total, err := h.trf.List(r.Context(), tn, q, r.URL.Query().Get("q"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OKWithMeta(w, list, &response.Meta{Page: q.Page, PerPage: q.PageSize, Total: total, TotalPages: q.TotalPages(total)})
}

func (h *Handler) getTransfer(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.trf.Get(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, t)
}

func (h *Handler) createTransfer(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	var in TransferInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.trf.Create(r.Context(), tn, user, &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, t)
}

func (h *Handler) cancelTransfer(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	t, err := h.trf.Cancel(r.Context(), tn, user, id, in.Reason)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, t)
}

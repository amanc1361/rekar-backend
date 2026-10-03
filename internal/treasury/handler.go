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
}

func NewHandler(db *pgxpool.Pool, acc *Accounts, v *Vouchers, rep *Reports) *Handler {
	return &Handler{acc: acc, v: v, chq: &Cheques{db: db}, rep: rep}
}

// دسترسی ثبت هر نوع قبض
var createPerm = map[VoucherKind]string{Receipt: "treasury:receipt:create", Payment: "treasury:payment:create"}

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		read := middleware.RequirePermission("treasury:read")
		manage := middleware.RequirePermission("treasury:account:manage")
		r.With(read).Get("/treasury/accounts", h.listAccounts)
		r.With(read).Get("/treasury/accounts/{id}", h.getAccount)
		r.With(manage).Post("/treasury/accounts", h.createAccount)
		r.With(manage).Put("/treasury/accounts/{id}", h.updateAccount)
		r.With(manage).Delete("/treasury/accounts/{id}", h.deleteAccount)
		for kind, path := range map[VoucherKind]string{Receipt: "/treasury/receipts", Payment: "/treasury/payments"} {
			k := kind
			r.With(read).Get(path, h.listVouchers(k))
			r.With(read).Get(path+"/{id}", h.getVoucher(k))
			r.With(middleware.RequirePermission(createPerm[k])).Post(path, h.createVoucher(k))
			r.With(middleware.RequirePermission("treasury:voucher:cancel")).Post(path+"/{id}/cancel", h.cancelVoucher(k))
		}
		r.With(read).Get("/treasury/cheques/{direction:received|issued}", h.listCheques)
		r.With(read).Get("/treasury/cheques/{direction:received|issued}/{id}", h.getCheque)
		h.registerReports(r)
	})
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

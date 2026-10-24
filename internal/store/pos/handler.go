package pos

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

// RegisterRoutes — ماژول «صندوق فروشگاهی»: فروش و شیفت با مجوز فروش؛ تعریف صندوق با مجوز مدیریت
func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant, middleware.RequireAnyModule("STOREFRONT", "RETAIL"))
		sell := middleware.RequirePermission("store:pos:sell")
		manage := middleware.RequirePermission("store:pos:manage")
		ret := middleware.RequirePermission(PermReturn) // برگشت در صندوق: مجوز جدا از فروش
		r.With(sell).Get("/pos/cash-movement-shifts", h.cashMovementShifts)
		r.With(middleware.RequirePermission("store:pos:sell", "store:pos:manage", "store:pos:report")).Get("/pos/registers", h.registers)
		r.With(manage).Post("/pos/registers", h.saveRegister)
		r.With(manage).Put("/pos/registers/{id}", h.saveRegister)
		r.With(middleware.RequirePermission("store:pos:sell", "store:pos:report")).Get("/pos/registers/{id}/shifts", h.shifts)
		r.With(sell).Post("/pos/registers/{id}/shifts", h.openShift)
		r.With(middleware.RequirePermission("store:pos:sell", "store:pos:report")).Get("/pos/shifts/{id}/report", h.report)
		r.With(middleware.RequirePermission("store:pos:sell", "store:pos:report")).Get("/pos/shifts/{id}/sales", h.shiftSales)
		r.With(sell).Post("/pos/shifts/{id}/close", h.closeShift)
		r.With(sell).Post("/pos/checkout", h.checkout)
		r.With(sell).Post("/pos/quote", h.quote)
		r.With(sell).Get("/pos/registers/{id}/items", h.items)
		r.With(sell).Get("/pos/registers/{id}/barcode", h.barcode)
		r.With(ret).Get("/pos/returnable", h.returnable)
		r.With(sell).Get("/pos/scale-settings", h.scale)
		r.With(middleware.RequirePermission("store:pos:report")).Get("/pos/reports/sales", h.salesReport)
		r.With(manage).Put("/pos/scale-settings", h.saveScale)
		r.With(ret).Post("/pos/returns", h.posReturn)
		r.With(sell).Get("/pos/registers/{id}/holds", h.holds)
		r.With(sell).Post("/pos/registers/{id}/holds", h.saveHold)
		r.With(sell).Delete("/pos/holds/{id}", h.deleteHold)
	})
}

func (h *Handler) cashMovementShifts(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := ids(r)
	items, err := h.svc.CashMovementShifts(r.Context(), tenantID, userID, middleware.Allowed(r.Context(), "store:pos:manage"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, items)
}

func ids(r *http.Request) (uuid.UUID, uuid.UUID) {
	return contextkey.TenantID(r.Context()), contextkey.UserID(r.Context())
}

func pathID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 512<<10)).Decode(v); err != nil {
		return apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400)
	}
	return nil
}

func (h *Handler) registers(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	out, err := h.svc.Registers(r.Context(), tn)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) saveRegister(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	var in RegisterInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	var idp *uuid.UUID
	if chi.URLParam(r, "id") != "" {
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		idp = &id
	}
	out, err := h.svc.SaveRegister(r.Context(), tn, user, idp, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) shifts(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := h.svc.Shifts(r.Context(), tn, id, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) openShift(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		OpeningFloat decimal.Decimal `json:"opening_float"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.OpenShift(r.Context(), tn, user, id, in.OpeningFloat)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) report(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Report(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) shiftSales(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.ShiftSales(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) closeShift(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		CountedCash decimal.Decimal `json:"counted_cash"`
		Note        string          `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.CloseShift(r.Context(), tn, id, in.CountedCash, in.Note)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) checkout(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	var in CheckoutInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Checkout(r.Context(), tn, user, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) holds(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Holds(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) saveHold(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		Label   string          `json:"label"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.SaveHold(r.Context(), tn, user, id, in.Label, in.Payload)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) deleteHold(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.svc.DeleteHold(r.Context(), tn, id); err != nil {
		response.Error(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) quote(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	var in QuoteInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	out, err := h.svc.Quote(r.Context(), tn, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

// items — جست‌وجوی کالای صندوق: ?q=بارکد|نام|کد&limit=
func (h *Handler) items(w http.ResponseWriter, r *http.Request) {
	t, _ := ids(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	out, err := h.svc.SearchItems(r.Context(), t, id, r.URL.Query().Get("q"), limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

// barcode — کالای بارکد دقیق: ?code=
func (h *Handler) barcode(w http.ResponseWriter, r *http.Request) {
	t, _ := ids(r)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	out, err := h.svc.FindBarcode(r.Context(), t, id, r.URL.Query().Get("code"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

// returnable — ?number=شماره‌ی فاکتور فروش
func (h *Handler) returnable(w http.ResponseWriter, r *http.Request) {
	t, _ := ids(r)
	n, err := strconv.ParseInt(r.URL.Query().Get("number"), 10, 64)
	if err != nil || n <= 0 {
		response.Error(w, apperror.New("INVALID_NUMBER", "شماره‌ی فاکتور نامعتبر است", 400))
		return
	}
	out, err := h.svc.Returnable(r.Context(), t, n)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) posReturn(w http.ResponseWriter, r *http.Request) {
	t, u := ids(r)
	var in ReturnInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.Return(r.Context(), t, u, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

// SetReturns — اتصال برگشت از فروش صندوق (container)
func (h *Handler) SetReturns(m ReturnManager, refund RefundFunc) { h.svc.SetReturns(m, refund) }

func (h *Handler) scale(w http.ResponseWriter, r *http.Request) {
	t, _ := ids(r)
	out, err := h.svc.Scale(r.Context(), t)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

func (h *Handler) saveScale(w http.ResponseWriter, r *http.Request) {
	t, _ := ids(r)
	var in ScaleSettings
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		response.Error(w, apperror.New("INVALID_JSON", "بدنه‌ی درخواست نامعتبر است", 400))
		return
	}
	out, err := h.svc.SaveScale(r.Context(), t, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

// salesReport — ?from=YYYY-MM-DD&to=YYYY-MM-DD&register_id=
func (h *Handler) salesReport(w http.ResponseWriter, r *http.Request) {
	t, _ := ids(r)
	q := r.URL.Query()
	var reg *uuid.UUID
	if v := q.Get("register_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			response.Error(w, apperror.ErrInvalidID)
			return
		}
		reg = &id
	}
	out, err := h.svc.SalesReport(r.Context(), t, q.Get("from"), q.Get("to"), reg)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, out)
}

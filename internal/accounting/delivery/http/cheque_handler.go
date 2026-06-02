package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// ── List + filters ──────────────────────────────────────────────

func (h *Handler) ListCheques(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	filters := domain.ChequeListFilters{
		Search: q.Get("search"),
	}
	if s := q.Get("direction"); s != "" {
		d := domain.ChequeDirection(s)
		filters.Direction = &d
	}
	if s := q.Get("status"); s != "" {
		st := domain.ChequeStatus(s)
		filters.Status = &st
	}
	if s := q.Get("from"); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err == nil {
			filters.FromDate = &t
		}
	}
	if s := q.Get("to"); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err == nil {
			filters.ToDate = &t
		}
	}
	if s := q.Get("counterparty"); s != "" {
		id, err := uuid.Parse(s)
		if err == nil {
			filters.Counterparty = &id
		}
	}
	if s := q.Get("bank_account"); s != "" {
		id, err := uuid.Parse(s)
		if err == nil {
			filters.BankAccount = &id
		}
	}
	if q.Get("only_active") == "true" {
		filters.OnlyActive = true
	}

	items, err := h.chequeCRUD.List(r.Context(), tenantID, filters)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ChequeResponse, len(items))
	for i, c := range items {
		out[i] = dto.ToChequeResponse(c)
	}
	response.OK(w, out)
}

func (h *Handler) GetCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	c, err := h.chequeCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToChequeResponse(c))
}

func (h *Handler) CreateCheque(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())
	in, err := req.ToDomain(tenantID, userID)
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	c, err := h.chequeCRUD.Create(r.Context(), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToChequeResponse(c))
}

func (h *Handler) UpdateCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.UpdateChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	in, err := req.ToDomain()
	if err != nil {
		response.Error(w, apperror.New("INVALID_INPUT", "داده نامعتبر: "+err.Error(), 400))
		return
	}
	c, err := h.chequeCRUD.Update(r.Context(), tenantID, id, in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToChequeResponse(c))
}

func (h *Handler) DeleteCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	if err := h.chequeCRUD.Delete(r.Context(), tenantID, id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"deleted": true})
}

func (h *Handler) ListChequeEvents(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	events, err := h.chequeCRUD.ListEvents(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ChequeEventResponse, len(events))
	for i, e := range events {
		out[i] = dto.ToChequeEventResponse(e)
	}
	response.OK(w, out)
}

func (h *Handler) GetChequeStats(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	stats, err := h.chequeCRUD.GetStats(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToChequeStatsResponse(stats))
}

func (h *Handler) GetChequeCalendar(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()
	from, err := time.Parse("2006-01-02", q.Get("from"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_FROM", "from نامعتبر", 400))
		return
	}
	to, err := time.Parse("2006-01-02", q.Get("to"))
	if err != nil {
		response.Error(w, apperror.New("INVALID_TO", "to نامعتبر", 400))
		return
	}
	items, err := h.chequeCRUD.GetCalendar(r.Context(), tenantID, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.ChequeResponse, len(items))
	for i, c := range items {
		out[i] = dto.ToChequeResponse(c)
	}
	response.OK(w, out)
}

func (h *Handler) GetChequeSettings(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	s, err := h.chequeCRUD.GetSettings(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToChequeSettingsResponse(s))
}

func (h *Handler) UpdateChequeSettings(w http.ResponseWriter, r *http.Request) {
	var req dto.UpdateChequeSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	s := &domain.ChequeSettings{
		NotesReceivableAccountID:   req.NotesReceivableAccountID,
		NotesPayableAccountID:      req.NotesPayableAccountID,
		NotesInCollectionAccountID: req.NotesInCollectionAccountID,
	}
	if err := h.chequeCRUD.UpdateSettings(r.Context(), tenantID, s); err != nil {
		response.Error(w, err)
		return
	}
	updated, _ := h.chequeCRUD.GetSettings(r.Context(), tenantID)
	response.OK(w, dto.ToChequeSettingsResponse(updated))
}

// ════════════════════════════════════════════════════════════════
// Operations
// ════════════════════════════════════════════════════════════════

func parseEventDate(s string) (time.Time, error) {
	if s == "" {
		return time.Now(), nil
	}
	return time.Parse("2006-01-02", s)
}

func (h *Handler) DepositCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.DepositChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	eventDate, err := parseEventDate(req.EventDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "event_date نامعتبر", 400))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	evt, je, err := h.chequeCRUD.Deposit(r.Context(), domain.DepositChequeInput{
		TenantID: tenantID, ChequeID: id,
		BankAccountID: req.BankAccountID, EventDate: eventDate, UserID: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.OperationResponse{
		Event:          dto.ToChequeEventResponse(evt),
		JournalEntryID: je.ID, DocumentNumber: je.DocumentNumber,
	})
}

func (h *Handler) ClearCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.ClearChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	eventDate, err := parseEventDate(req.EventDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "event_date نامعتبر", 400))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	// به‌دست‌آوردن direction
	cheque, err := h.chequeCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}

	input := domain.ClearChequeInput{
		TenantID: tenantID, ChequeID: id,
		BankAccountID: req.BankAccountID, EventDate: eventDate, UserID: userID,
	}

	var evt *domain.ChequeEvent
	var je *domain.JournalEntry
	if cheque.Direction == domain.ChequeReceived {
		evt, je, err = h.chequeCRUD.ClearReceived(r.Context(), input)
	} else {
		evt, je, err = h.chequeCRUD.ClearIssued(r.Context(), input)
	}
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.OperationResponse{
		Event:          dto.ToChequeEventResponse(evt),
		JournalEntryID: je.ID, DocumentNumber: je.DocumentNumber,
	})
}

func (h *Handler) BounceCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.BounceChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	eventDate, err := parseEventDate(req.EventDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "event_date نامعتبر", 400))
		return
	}
	feeAmount := decimal.Zero
	if req.FeeAmount != "" {
		feeAmount, _ = decimal.NewFromString(req.FeeAmount)
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	cheque, err := h.chequeCRUD.Get(r.Context(), tenantID, id)
	if err != nil {
		response.Error(w, err)
		return
	}

	input := domain.BounceChequeInput{
		TenantID: tenantID, ChequeID: id,
		Reason: req.Reason, FeeAmount: feeAmount,
		EventDate: eventDate, UserID: userID,
	}

	var evt *domain.ChequeEvent
	var je *domain.JournalEntry
	if cheque.Direction == domain.ChequeReceived {
		evt, je, err = h.chequeCRUD.BounceReceived(r.Context(), input)
	} else {
		evt, je, err = h.chequeCRUD.BounceIssued(r.Context(), input)
	}
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.OperationResponse{
		Event:          dto.ToChequeEventResponse(evt),
		JournalEntryID: je.ID, DocumentNumber: je.DocumentNumber,
	})
}

func (h *Handler) EndorseCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.EndorseChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	eventDate, err := parseEventDate(req.EventDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "event_date نامعتبر", 400))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	evt, je, err := h.chequeCRUD.Endorse(r.Context(), domain.EndorseChequeInput{
		TenantID: tenantID, ChequeID: id,
		CounterpartyID: req.CounterpartyID,
		EventDate:      eventDate, UserID: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.OperationResponse{
		Event:          dto.ToChequeEventResponse(evt),
		JournalEntryID: je.ID, DocumentNumber: je.DocumentNumber,
	})
}

func (h *Handler) CancelCheque(w http.ResponseWriter, r *http.Request) {
	id, err := uuidParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var req dto.CancelChequeRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	eventDate, err := parseEventDate(req.EventDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "event_date نامعتبر", 400))
		return
	}
	tenantID := contextkey.TenantID(r.Context())
	userID := contextkey.UserID(r.Context())

	evt, je, err := h.chequeCRUD.CancelIssued(r.Context(), domain.CancelChequeInput{
		TenantID: tenantID, ChequeID: id,
		Reason: req.Reason, EventDate: eventDate, UserID: userID,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.OperationResponse{
		Event:          dto.ToChequeEventResponse(evt),
		JournalEntryID: je.ID, DocumentNumber: je.DocumentNumber,
	})
}

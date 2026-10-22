package retaildraft

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
)

const maxPayloadBytes = 256 << 10

type Draft struct {
	Operation       string          `json:"operation"`
	ClientRequestID uuid.UUID       `json:"client_request_id"`
	Payload         json.RawMessage `json:"payload"`
	Summary         string          `json:"summary"`
	Status          string          `json:"status"`
	SuccessHref     string          `json:"success_href,omitempty"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type Store struct{ db *pgxpool.Pool }

func NewHandler(db *pgxpool.Pool) *Handler { return &Handler{store: &Store{db: db}} }

func scan(row pgx.Row) (*Draft, error) {
	d := &Draft{}
	err := row.Scan(&d.Operation, &d.ClientRequestID, &d.Payload, &d.Summary, &d.Status, &d.SuccessHref, &d.UpdatedAt)
	return d, err
}

func (s *Store) Get(ctx context.Context, tenantID, userID uuid.UUID, operation string) (*Draft, error) {
	d, err := scan(s.db.QueryRow(ctx, `SELECT operation, client_request_id, payload, summary, status, COALESCE(success_href,''), updated_at
		FROM retail_financial_drafts WHERE tenant_id=$1 AND user_id=$2 AND operation=$3`, tenantID, userID, operation))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return d, err
}

func (s *Store) Create(ctx context.Context, tenantID, userID uuid.UUID, operation string, requestID uuid.UUID, payload json.RawMessage, summary string) (*Draft, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO retail_financial_drafts (tenant_id,user_id,operation,client_request_id,payload,summary)
		VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (tenant_id,user_id,operation) DO NOTHING`, tenantID, userID, operation, requestID, payload, summary); err != nil {
		return nil, err
	}
	d, err := scan(tx.QueryRow(ctx, `SELECT operation, client_request_id, payload, summary, status, COALESCE(success_href,''), updated_at
		FROM retail_financial_drafts WHERE tenant_id=$1 AND user_id=$2 AND operation=$3 FOR UPDATE`, tenantID, userID, operation))
	if err != nil {
		return nil, err
	}
	if d.ClientRequestID != requestID {
		return nil, apperror.New("RETAIL_DRAFT_EXISTS", "یک عملیات ثبت قبلی برای این بخش نیاز به پیگیری دارد", http.StatusConflict)
	}
	if !bytes.Equal(canonical(d.Payload), canonical(payload)) {
		return nil, apperror.New("RETAIL_DRAFT_IMMUTABLE", "اطلاعات درخواست ثبت‌شده قابل تغییر نیست", http.StatusConflict)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

func canonical(raw []byte) []byte {
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return raw
	}
	out, err := json.Marshal(value)
	if err != nil {
		return raw
	}
	return out
}

func (s *Store) Complete(ctx context.Context, tenantID, userID uuid.UUID, operation string, requestID uuid.UUID, href string) (*Draft, error) {
	result, err := s.db.Exec(ctx, `UPDATE retail_financial_drafts SET status='completed', success_href=$5, updated_at=NOW()
		WHERE tenant_id=$1 AND user_id=$2 AND operation=$3 AND client_request_id=$4
		  AND (status='pending' OR success_href=$5)`, tenantID, userID, operation, requestID, href)
	if err != nil {
		return nil, err
	}
	if result.RowsAffected() == 0 {
		return nil, apperror.New("RETAIL_DRAFT_NOT_FOUND", "رکورد پیگیری این عملیات یافت نشد", http.StatusConflict)
	}
	return s.Get(ctx, tenantID, userID, operation)
}

func (s *Store) Delete(ctx context.Context, tenantID, userID uuid.UUID, operation string, requestID uuid.UUID) error {
	result, err := s.db.Exec(ctx, `DELETE FROM retail_financial_drafts WHERE tenant_id=$1 AND user_id=$2 AND operation=$3 AND client_request_id=$4`, tenantID, userID, operation, requestID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return apperror.New("RETAIL_DRAFT_NOT_FOUND", "رکورد پیگیری این عملیات یافت نشد", http.StatusConflict)
	}
	return nil
}

type Handler struct{ store *Store }

type access struct{ module, feature, permission string }

var accesses = map[string]access{
	"purchase": {"SAL", "sal.invoices", "store:purchase:create"},
	"receipt":  {"TREASURY", "tre.receipts", "treasury:receipt:create"},
	"payment":  {"TREASURY", "tre.payments", "treasury:payment:create"},
}

func operation(r *http.Request) (string, error) {
	op := chi.URLParam(r, "operation")
	a, ok := accesses[op]
	if !ok {
		return "", apperror.New("RETAIL_DRAFT_OPERATION_INVALID", "نوع عملیات نامعتبر است", http.StatusBadRequest)
	}
	if !contextkey.HasModule(r.Context(), a.module) {
		return "", apperror.ErrModuleNotSubscribed
	}
	if !contextkey.FeatureEnabled(r.Context(), a.feature) {
		return "", apperror.New("FEATURE_DISABLED", "این بخش برای شرکت شما فعال نیست", http.StatusForbidden)
	}
	if !middleware.Allowed(r.Context(), a.permission) {
		return "", apperror.ErrForbidden
	}
	return op, nil
}

func (h *Handler) RegisterRoutes(r chi.Router, auth, tenant func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(auth, tenant)
		r.Get("/retail/financial-drafts/{operation}", h.get)
		r.Put("/retail/financial-drafts/{operation}", h.create)
		r.Post("/retail/financial-drafts/{operation}/complete", h.complete)
		r.Delete("/retail/financial-drafts/{operation}", h.delete)
	})
}

func ids(r *http.Request) (uuid.UUID, uuid.UUID) {
	return contextkey.TenantID(r.Context()), contextkey.UserID(r.Context())
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	op, err := operation(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	tenantID, userID := ids(r)
	d, err := h.store.Get(r.Context(), tenantID, userID, op)
	if err != nil {
		response.Error(w, apperror.ErrInternal.Wrap(err))
		return
	}
	response.OK(w, map[string]any{"draft": d})
}

type saveInput struct {
	ClientRequestID uuid.UUID       `json:"client_request_id"`
	Payload         json.RawMessage `json:"payload"`
	Summary         string          `json:"summary"`
}

func decode(r *http.Request, out any) error {
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxPayloadBytes+8192)).Decode(out); err != nil {
		return apperror.New("INVALID_JSON", "اطلاعات پیگیری نامعتبر است", http.StatusBadRequest)
	}
	return nil
}

func validateSave(in *saveInput) error {
	in.Summary = strings.TrimSpace(in.Summary)
	if in.ClientRequestID == uuid.Nil || len(in.Payload) == 0 || len(in.Payload) > maxPayloadBytes || in.Summary == "" || len([]rune(in.Summary)) > 4000 {
		return apperror.New("RETAIL_DRAFT_INVALID", "اطلاعات پیگیری کامل یا معتبر نیست", http.StatusBadRequest)
	}
	var payload struct {
		ClientRequestID string `json:"clientRequestId"`
	}
	if json.Unmarshal(in.Payload, &payload) != nil || payload.ClientRequestID != in.ClientRequestID.String() {
		return apperror.New("RETAIL_DRAFT_REQUEST_MISMATCH", "شناسه درخواست با محتوای ذخیره‌شده یکسان نیست", http.StatusBadRequest)
	}
	return nil
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	op, err := operation(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in saveInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if err := validateSave(&in); err != nil {
		response.Error(w, err)
		return
	}
	tenantID, userID := ids(r)
	d, err := h.store.Create(r.Context(), tenantID, userID, op, in.ClientRequestID, in.Payload, in.Summary)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, d)
}

type completeInput struct {
	ClientRequestID uuid.UUID `json:"client_request_id"`
	SuccessHref     string    `json:"success_href"`
}

func (h *Handler) complete(w http.ResponseWriter, r *http.Request) {
	op, err := operation(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in completeInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	tenantID, userID := ids(r)
	prefix := "/retail/" + tenantID.String() + "/"
	if in.ClientRequestID == uuid.Nil || !strings.HasPrefix(in.SuccessHref, prefix) || strings.Contains(in.SuccessHref, "//") {
		response.Error(w, apperror.New("RETAIL_DRAFT_RESULT_INVALID", "مسیر نتیجه عملیات نامعتبر است", http.StatusBadRequest))
		return
	}
	d, err := h.store.Complete(r.Context(), tenantID, userID, op, in.ClientRequestID, in.SuccessHref)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, d)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	op, err := operation(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	requestID, err := uuid.Parse(r.URL.Query().Get("client_request_id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	tenantID, userID := ids(r)
	if err := h.store.Delete(r.Context(), tenantID, userID, op, requestID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

func (h *Handler) CustomerStatement(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}

	q := r.URL.Query()
	from := time.Now().AddDate(-1, 0, 0)
	to := time.Now()
	if v := q.Get("from"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			from = t
		}
	}
	if v := q.Get("to"); v != "" {
		if t, err := time.Parse("2006-01-02", v); err == nil {
			to = t
		}
	}

	stmt, err := h.statements.Generate(r.Context(), tenantID, id, from, to)
	if err != nil {
		response.Error(w, err)
		return
	}

	type entryOut struct {
		Date        string `json:"date"`
		EntryType   string `json:"entry_type"`
		DocumentID  string `json:"document_id"`
		DocumentNum int    `json:"document_num"`
		Description string `json:"description"`
		Debit       string `json:"debit"`
		Credit      string `json:"credit"`
		Balance     string `json:"balance"`
	}
	type out struct {
		CustomerID     string     `json:"customer_id"`
		CustomerCode   string     `json:"customer_code"`
		CustomerName   string     `json:"customer_name"`
		FromDate       string     `json:"from_date"`
		ToDate         string     `json:"to_date"`
		OpeningBalance string     `json:"opening_balance"`
		TotalDebit     string     `json:"total_debit"`
		TotalCredit    string     `json:"total_credit"`
		ClosingBalance string     `json:"closing_balance"`
		Entries        []entryOut `json:"entries"`
	}
	entries := make([]entryOut, 0, len(stmt.Entries))
	for _, e := range stmt.Entries {
		entries = append(entries, entryOut{
			Date:        e.Date.Format("2006-01-02"),
			EntryType:   e.EntryType,
			DocumentID:  e.DocumentID.String(),
			DocumentNum: e.DocumentNum,
			Description: e.Description,
			Debit:       e.Debit.String(),
			Credit:      e.Credit.String(),
			Balance:     e.Balance.String(),
		})
	}
	response.OK(w, &out{
		CustomerID:     stmt.CustomerID.String(),
		CustomerCode:   stmt.CustomerCode,
		CustomerName:   stmt.CustomerName,
		FromDate:       stmt.FromDate.Format("2006-01-02"),
		ToDate:         stmt.ToDate.Format("2006-01-02"),
		OpeningBalance: stmt.OpeningBalance.String(),
		TotalDebit:     stmt.TotalDebit.String(),
		TotalCredit:    stmt.TotalCredit.String(),
		ClosingBalance: stmt.ClosingBalance.String(),
		Entries:        entries,
	})
}

package treasury

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// PartyRef — طرف حساب برای فرم‌های خزانه (همان مدل Party؛ مانده از Accounting). جست‌وجوی فقط‌خواندنی خود خزانه تا
// خزانه به دروازه‌ی ماژول فروشگاه وابسته نباشد.
type PartyRef struct {
	ID       uuid.UUID       `json:"id"`
	Code     string          `json:"code"`
	Name     string          `json:"name"`
	Type     string          `json:"party_type"`
	Mobile   string          `json:"mobile"`
	IsActive bool            `json:"is_active"`
	Balance  decimal.Decimal `json:"balance"` // بدهکار مثبت، بستانکار منفی
}

func (s *Reports) parties(ctx context.Context, tenantID uuid.UUID, q string, id *uuid.UUID, limit int) ([]PartyRef, error) {
	rows, err := s.db.Query(ctx, `SELECT id, code, name, party_type, COALESCE(mobile, ''), is_active, accounting_detail_id FROM parties
	   WHERE tenant_id = $1 AND ($2::uuid IS NULL OR id = $2) AND ($3 = '' OR name ILIKE '%' || $3 || '%' OR code ILIKE $3 || '%' OR mobile LIKE $3 || '%')
	   ORDER BY is_active DESC, name LIMIT $4`, tenantID, id, strings.TrimSpace(q), limit)
	if err != nil {
		return nil, wrap(err)
	}
	var out []PartyRef
	var details []uuid.UUID
	for rows.Next() {
		var p PartyRef
		var d uuid.UUID
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.Type, &p.Mobile, &p.IsActive, &d); err != nil {
			rows.Close()
			return nil, wrap(err)
		}
		out = append(out, p)
		details = append(details, d)
	}
	rows.Close()
	bal, err := s.ledger.Balances(ctx, tenantID, details)
	if err != nil {
		return nil, wrap(err)
	}
	for i := range out {
		out[i].Balance = bal[details[i]]
	}
	if out == nil {
		out = []PartyRef{}
	}
	return out, nil
}

func (h *Handler) partyLookup(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	list, err := h.rep.parties(r.Context(), tn, r.URL.Query().Get("q"), nil, limit)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *Handler) partyInfo(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	list, err := h.rep.parties(r.Context(), tn, "", &id, 1)
	if err == nil && len(list) == 0 {
		err = notFound("طرف حساب یافت نشد")
	}
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list[0])
}

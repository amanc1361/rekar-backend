package http

import (
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/delivery/dto"
	"github.com/saas-accounting/backend/internal/accounting/usecase/dashboard"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// GetDashboard — یک snapshot کامل از همه KPIs، charts، و alerts
func (h *Handler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	tenantID := contextkey.TenantID(r.Context())
	q := r.URL.Query()

	fyParam := q.Get("fiscal_year_id")
	if fyParam == "" {
		response.Error(w, apperror.New("MISSING_FY", "fiscal_year_id الزامی است", 400))
		return
	}
	fyID, err := uuid.Parse(fyParam)
	if err != nil {
		response.Error(w, apperror.New("INVALID_FY", "fiscal_year_id نامعتبر", 400))
		return
	}

	asOf := time.Now()
	if s := q.Get("as_of"); s != "" {
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			response.Error(w, apperror.New("INVALID_DATE", "as_of نامعتبر", 400))
			return
		}
		asOf = t
	}

	snap, err := h.dashboardSnapshot.GetSnapshot(r.Context(), dashboard.SnapshotInput{
		TenantID: tenantID, FiscalYearID: fyID, AsOfDate: asOf,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	response.OK(w, dto.ToDashboardSnapshotResponse(snap))
}

package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/shopspring/decimal"
)

type orderReader struct {
	domain.ProductionOrderRepository
	tenant uuid.UUID
	called bool
}

func (r *orderReader) GetByID(ctx context.Context, tenant, id uuid.UUID) (*domain.ProductionOrder, error) {
	r.called = true
	if tenant != r.tenant {
		panic("untrusted tenant reached repository")
	}
	return &domain.ProductionOrder{ID: id, TenantID: tenant, Status: domain.OrderStatusDraft, TotalCost: decimal.NewFromInt(123456), LaborCost: decimal.NewFromInt(45678), UnitCost: decimal.NewFromInt(999)}, nil
}
func testRouter(t *testing.T, perms []string) (http.Handler, *orderReader) {
	repo := &orderReader{tenant: uuid.New()}
	h := NewHandler(nil, usecase.NewProductionOrderUseCase(repo, nil), nil, nil, nil)
	h.SetCostFlow(usecase.NewCostFlow(nil, nil, nil))
	r := chi.NewRouter()
	ctxMW := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contextkey.WithTenantID(r.Context(), repo.tenant)
			ctx = contextkey.WithActiveModules(ctx, []string{"PRD"})
			ctx = contextkey.WithPermissions(ctx, perms)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	pass := func(next http.Handler) http.Handler { return next }
	h.RegisterRoutes(r, ctxMW, pass)
	return r, repo
}
func TestSensitiveEndpointsRequireSpecificPermissions(t *testing.T) {
	cases := []struct{ method, path string }{
		{"POST", "/manufacturing/routings/" + uuid.NewString() + "/publish"},
		{"POST", "/manufacturing/work-centers"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/operations"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/operations/" + uuid.NewString() + "/events"},
		{"GET", "/manufacturing/reports/production-cost?format=xlsx"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/costs"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/variance?format=xlsx"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/cost-trace"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/approve"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/rework"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/rework"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/rework/sources"},
		{"PUT", "/manufacturing/orders/" + uuid.NewString() + "/output-plan"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/demands"},
		{"PUT", "/manufacturing/orders/" + uuid.NewString() + "/demands"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/subcontracts"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/subcontracts"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/wip"},
		{"GET", "/manufacturing/overhead-rules"},
		{"POST", "/manufacturing/overhead-rules"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/overhead-applications"},
		{"GET", "/manufacturing/standard-costs"},
		{"POST", "/manufacturing/standard-costs"},
		{"POST", "/manufacturing/standard-costs/" + uuid.NewString() + "/publish"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/standard-cost"},
		{"PUT", "/manufacturing/orders/" + uuid.NewString() + "/standard-cost"},
		{"GET", "/manufacturing/reports/genealogy"},
		{"GET", "/manufacturing/quality/templates"},
		{"POST", "/manufacturing/quality/templates"},
		{"GET", "/manufacturing/orders/" + uuid.NewString() + "/quality"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/quality"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/quality/" + uuid.NewString() + "/approve"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/release"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/close"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/complete"},
		{"POST", "/manufacturing/orders/" + uuid.NewString() + "/costs"},
		{"GET", "/manufacturing/reports/material-consumption?format=xlsx"},
	}
	for _, c := range cases {
		t.Run(c.method+c.path, func(t *testing.T) {
			router, _ := testRouter(t, []string{"prd:order:read", "prd:order:update", "prd:issue:read"})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(c.method, c.path, nil))
			if w.Code != 403 {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
		})
	}
}
func TestOperationalOrderOmitsCosts(t *testing.T) {
	for _, allowed := range []bool{false, true} {
		perms := []string{"prd:order:read"}
		if allowed {
			perms = append(perms, "prd:cost:read")
		}
		router, repo := testRouter(t, perms)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/manufacturing/orders/"+uuid.NewString()+"?tenant_id="+uuid.NewString(), nil))
		if w.Code != 200 || !repo.called {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		var body struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"total_cost", "labor_cost", "overhead_cost", "total_material_cost", "unit_cost"} {
			_, found := body.Data[key]
			if found != allowed {
				t.Fatalf("permission=%v %s leaked/missing: %s", allowed, key, w.Body.String())
			}
		}
		if _, ok := body.Data["planned_quantity"]; !ok {
			t.Fatal("operational data missing")
		}
	}
}
func TestNestedFinancialRedactionPreservesDecimal(t *testing.T) {
	raw := json.RawMessage(`{"data":[{"unit_cost":"123","total_cost":"456","quantity":9007199254740993.1234,"items":[{"amount":"5","cost_center_id":"ok","unit_rate":"7","allocated_quantity":"2"}]}],"cost_this_month":"8","total":12}`)
	out, err := redactProductionCosts(raw)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "123\"") || strings.Contains(string(out), "amount") || strings.Contains(string(out), "unit_rate") || strings.Contains(string(out), "cost_this_month") {
		t.Fatal(string(out))
	}
	if !strings.Contains(string(out), "9007199254740993.1234") || !strings.Contains(string(out), "cost_center_id") || !strings.Contains(string(out), "allocated_quantity") {
		t.Fatal(string(out))
	}
}

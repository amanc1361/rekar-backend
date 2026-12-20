package usecase_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	mfghttp "github.com/saas-accounting/backend/internal/manufacturing/delivery/http"
	mfgrepo "github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/internal/manufacturing/usecase"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

// API integration: real repositories, Inventory, central posting and database;
// only the authentication boundary is replaced with an authenticated context.
func TestSimpleProductionThroughExistingAPI(t *testing.T) {
	e := setup(t)
	e.stockIn(e.rawV, "10", "10", 1)
	orders := mfgrepo.NewProductionOrderRepo(e.db)
	boms := mfgrepo.NewBOMRepo(e.db)
	issues := mfgrepo.NewMaterialIssueRepo(e.db)
	receipts := mfgrepo.NewProductionReceiptRepo(e.db)
	costs := mfgrepo.NewProductionCostRepo(e.db)
	h := mfghttp.NewHandler(usecase.NewBOMUseCase(boms), usecase.NewProductionOrderUseCase(orders, boms).WithCostFlow(e.flow), e.issues, usecase.NewProductionReceiptUseCase(receipts, orders, issues).WithCosts(costs).WithCostFlow(e.flow), nil)
	h.SetCostFlow(e.flow)
	h.SetCostingUseCase(usecase.NewCostingUseCase(costs, mfgrepo.NewManufacturingSettingsRepo(e.db), orders, issues))
	router := chi.NewRouter()
	auth := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := contextkey.WithTenantID(r.Context(), e.tn)
			ctx = contextkey.WithUserID(ctx, e.user)
			ctx = contextkey.WithActiveModules(ctx, []string{"PRD"})
			ctx = contextkey.WithIsOwner(ctx, true)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	h.RegisterRoutes(router, auth, func(next http.Handler) http.Handler { return next })
	call := func(method, path string, body any, status int) map[string]json.RawMessage {
		t.Helper()
		data, err := json.Marshal(body)
		e.must(err)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, bytes.NewReader(data)))
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		var envelope struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		e.must(json.Unmarshal(w.Body.Bytes(), &envelope))
		return envelope.Data
	}
	id := func(data map[string]json.RawMessage) string {
		t.Helper()
		var id string
		e.must(json.Unmarshal(data["id"], &id))
		if _, err := uuid.Parse(id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	b := call("POST", "/manufacturing/boms", map[string]any{"product_id": e.fgP, "code": "API-BOM", "name": "فرمول ساده", "output_quantity": "1", "output_unit": "عدد", "is_active": true, "items": []map[string]any{{"component_product_id": e.rawP, "quantity": "1", "unit": "عدد"}}}, 201)
	order := call("POST", "/manufacturing/orders", map[string]any{"product_id": e.fgP, "bom_id": id(b), "planned_quantity": "4", "fiscal_year_id": e.fy, "source_warehouse_id": e.wRaw, "destination_warehouse_id": e.wFG}, 201)
	orderID := id(order)
	path := "/manufacturing/orders/" + orderID
	for _, action := range []string{"approve", "release", "start"} {
		call("POST", path+"/"+action, map[string]any{}, 200)
	}
	issue := call("POST", "/manufacturing/issues", map[string]any{"production_order_id": orderID, "issue_date": date(2), "items": []map[string]any{{"product_id": e.rawP, "quantity": "4", "unit": "عدد", "unit_cost": "999999"}}}, 201)
	call("POST", "/manufacturing/issues/"+id(issue)+"/post", map[string]any{}, 200)
	call("POST", "/manufacturing/issues/"+id(issue)+"/post", map[string]any{}, 200)
	cost := map[string]any{"cost_type": "labor", "amount": "20", "description": "دستمزد دستی", "request_key": "API-LABOR"}
	first := call("POST", path+"/costs", cost, 201)
	second := call("POST", path+"/costs", cost, 201)
	if id(first) != id(second) {
		t.Fatal("duplicate manual labor")
	}
	for i := 0; i < 2; i++ {
		receipt := call("POST", "/manufacturing/receipts", map[string]any{"production_order_id": orderID, "receipt_date": date(3 + i), "warehouse_id": e.wFG, "quantity": "2"}, 201)
		call("POST", "/manufacturing/receipts/"+id(receipt)+"/post", map[string]any{}, 200)
		view := call("GET", path, nil, 200)
		var status string
		e.must(json.Unmarshal(view["status"], &status))
		if status != "in_progress" {
			t.Fatal("partial receipt auto-completed order")
		}
	}
	call("POST", path+"/complete", map[string]any{}, 200)
	call("POST", path+"/close", map[string]any{}, 200)
	q, value := e.stock(e.fgV, e.wFG)
	eq(t, "received units", q, "4")
	eq(t, "material and manual labor", value, "60")
	call("GET", path+"/cost-trace", nil, 200)
}

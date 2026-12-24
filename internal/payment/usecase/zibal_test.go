package usecase

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/payment/domain"
	"github.com/saas-accounting/backend/internal/payment/provider"
	"github.com/shopspring/decimal"
)

func TestZibalStorePaymentUsesPublicOrderReference(t *testing.T) {
	tenant := uuid.New()
	orders := &fakeOrders{o: PayableOrder{ID: uuid.New(), Number: "ORDER-42", Amount: decimal.NewFromInt(250000), Payable: true}}
	verifyCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/request" {
			var body struct {
				OrderID string `json:"orderId"`
				Amount  int64  `json:"amount"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body.OrderID != "ORDER-42" || body.Amount != 250000 {
				t.Errorf("wrong order data: %+v", body)
			}
			_, _ = w.Write([]byte(`{"result":100,"trackId":123456789}`))
			return
		}
		verifyCalls++
		_, _ = w.Write([]byte(`{"result":100,"status":1,"amount":250000,"refNumber":987,"orderId":"ORDER-42"}`))
	}))
	defer server.Close()
	t.Setenv("REKAR_ZIBAL_BASE_URL", server.URL)
	gateways := &fakeGateways{gw: &domain.PaymentGateway{ID: uuid.New(), TenantID: tenant, Provider: "zibal", MerchantID: "secret", IsDefault: true, IsEnabled: true, CallbackURL: "https://shop.example/callback"}}
	svc := NewPaymentService(gateways, &fakeTxs{byID: map[uuid.UUID]*domain.PaymentTransaction{}}, orders, map[string]domain.Provider{"zibal": provider.NewZibal()}, "")
	initiated, err := svc.InitiatePayment(context.Background(), &InitiateInput{TenantID: tenant, OrderID: orders.o.ID})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		result, err := svc.VerifyPayment(context.Background(), &VerifyInput{TenantID: tenant, Provider: "zibal", Authority: initiated.Authority, CallbackParams: map[string]string{"trackId": initiated.Authority, "success": "1"}})
		if err != nil || !result.Success || result.OrderNumber != "ORDER-42" {
			t.Fatalf("verification: %+v %v", result, err)
		}
	}
	if orders.markHits != 1 || orders.paidRef != "987" || verifyCalls != 1 {
		t.Fatalf("duplicate fulfillment: orders=%d verifies=%d", orders.markHits, verifyCalls)
	}
}

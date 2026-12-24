package http

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/payment/repository"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

func TestZibalStoreGatewayCredentialsPreserved(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB not set")
	}
	t.Setenv("REKAR_ENCRYPTION_KEY", "store-gateway-test-key")
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var user, tenant uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('Store Zibal',$1,$2) RETURNING id`, "zibal-store-"+uuid.NewString()[:8], user).Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	gateways := repository.NewGatewayRepo(db)
	handler := NewPaymentHandler(nil, gateways, nil, "", "")
	ctx = contextkey.WithUserID(contextkey.WithTenantID(ctx, tenant), user)
	request := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/storefront/payment-gateways", strings.NewReader(body)).WithContext(ctx)
		w := httptest.NewRecorder()
		handler.adminUpsertGateway(w, r)
		return w
	}
	sandbox := request(`{"provider":"zibal","merchant_id":"","is_sandbox":true,"is_enabled":true}`)
	if sandbox.Code != 200 {
		t.Fatalf("sandbox without credential: %d %s", sandbox.Code, sandbox.Body)
	}
	gw, err := gateways.GetByProvider(ctx, tenant, "zibal")
	if err != nil || gw.MerchantID != "zibal" {
		t.Fatalf("sandbox config: %+v %v", gw, err)
	}
	for _, body := range []string{
		`{"provider":"zibal","merchant_id":"live-zibal-merchant","is_sandbox":false,"is_enabled":true}`,
		`{"provider":"zibal","merchant_id":"","is_sandbox":false,"is_enabled":true,"is_default":true}`,
	} {
		w := request(body)
		if w.Code != 200 || strings.Contains(w.Body.String(), "live-zibal-merchant") {
			t.Fatalf("live config error or secret exposure: %d %s", w.Code, w.Body)
		}
	}
	gw, err = gateways.GetByProvider(ctx, tenant, "zibal")
	if err != nil || gw.MerchantID != "live-zibal-merchant" || !gw.IsDefault {
		t.Fatalf("credential lost on edit: %v", err)
	}
}

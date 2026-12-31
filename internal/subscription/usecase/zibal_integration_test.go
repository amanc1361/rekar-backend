package usecase_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	padomain "github.com/saas-accounting/backend/internal/platformadmin/domain"
	paRepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	paUC "github.com/saas-accounting/backend/internal/platformadmin/usecase"
	subHTTP "github.com/saas-accounting/backend/internal/subscription/delivery/http"
	"github.com/saas-accounting/backend/internal/subscription/domain"
	repo "github.com/saas-accounting/backend/internal/subscription/repository"
	uc "github.com/saas-accounting/backend/internal/subscription/usecase"
	"github.com/shopspring/decimal"
)

func zibalDB(t *testing.T) (context.Context, *pgxpool.Pool, uuid.UUID, uuid.UUID) {
	t.Helper()
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB not set")
	}
	t.Setenv("REKAR_ENCRYPTION_KEY", "zibal-integration-test-only-key")
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	var user, tenant uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants(name,subdomain,owner_id) VALUES('Zibal test',$1,$2) RETURNING id`, "zibal-"+uuid.NewString()[:8], user).Scan(&tenant); err != nil {
		t.Fatal(err)
	}
	return ctx, db, user, tenant
}

func TestZibalAdminConfigEncryptedAndPreserved(t *testing.T) {
	ctx, db, _, _ := zibalDB(t)
	cfg := repo.NewConfigRepo(db)
	h := subHTTP.NewHandler(nil, nil, nil, uc.NewConfigUseCase(cfg))
	router := chi.NewRouter()
	h.RegisterPlatformRoutes(router)
	request := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/platform-admin/zarinpal", strings.NewReader(body)))
		return w
	}
	for _, body := range []string{
		`{"provider":"zibal","zibal_merchant":"test-zibal-secret","merchant_id":"00000000-0000-0000-0000-000000000001","is_sandbox":false}`,
		`{"provider":"zibal","is_sandbox":false}`,
	} {
		w := request(body)
		if w.Code != 200 {
			t.Fatalf("save config: %d %s", w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), "test-zibal-secret") || !strings.Contains(w.Body.String(), `"has_zibal_merchant":true`) {
			t.Fatalf("credentials leaked or missing: %s", w.Body)
		}
	}
	saved, err := cfg.Get(ctx)
	if err != nil || saved.ZibalMerchant != "test-zibal-secret" || saved.MerchantID != "00000000-0000-0000-0000-000000000001" {
		t.Fatalf("credentials not preserved: %v", err)
	}
	var encrypted string
	if err := db.QueryRow(ctx, `SELECT zibal_merchant_encrypted FROM zarinpal_config WHERE id=1`).Scan(&encrypted); err != nil || encrypted == "test-zibal-secret" || encrypted == "" {
		t.Fatalf("merchant not encrypted: %v", err)
	}
}

func TestZibalModulePurchaseConcurrentAndBoundToPayment(t *testing.T) {
	ctx, db, user, tenant := zibalDB(t)
	cfg := repo.NewConfigRepo(db)
	if err := cfg.Save(ctx, &domain.ZarinpalConfig{Provider: "zibal", ZibalMerchant: "merchant-test"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE module_prices SET monthly_price=250000,is_purchasable=TRUE WHERE module_code='SAL'`); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var order string
	var amount int64
	var verifies atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Merchant string `json:"merchant"`
			Amount   int64  `json:"amount"`
			OrderID  string `json:"orderId"`
			TrackID  int64  `json:"trackId"`
			Callback string `json:"callbackUrl"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if body.Merchant != "merchant-test" {
			t.Errorf("wrong merchant")
		}
		switch r.URL.Path {
		case "/v1/request":
			mu.Lock()
			order, amount = body.OrderID, body.Amount
			mu.Unlock()
			if !strings.Contains(body.Callback, "/api/v1/public/subscription/zibal/callback/") || !strings.HasSuffix(body.Callback, body.OrderID) {
				t.Errorf("callback is not payment bound: %s", body.Callback)
			}
			_, _ = w.Write([]byte(`{"result":100,"trackId":123456789}`))
		case "/v1/verify", "/v1/inquiry":
			verifies.Add(1)
			if body.TrackID != 123456789 {
				t.Errorf("wrong track ID")
			}
			mu.Lock()
			currentOrder, currentAmount := order, amount
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 100, "status": 1, "amount": currentAmount, "orderId": currentOrder, "refNumber": "98765432101234567890"})
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	t.Setenv("REKAR_ZIBAL_BASE_URL", server.URL)
	payments := repo.NewPaymentRepo(db)
	billing := paUC.NewBillingUseCase(paRepo.NewCatalogRepo(db))
	var invalidations atomic.Int32
	billing.OnGrant(func(*uuid.UUID) { invalidations.Add(1) })
	payUC := uc.NewPaymentUseCase(payments, nil, nil, cfg, nil, "https://rekar.example")
	payUC.SetModulePurchase(uc.NewModulePurchaseUseCase(billing, payments))
	started, err := payUC.InitiateModulePurchase(ctx, tenant, user, []string{"SAL"}, "monthly", "09123456789", "")
	if err != nil {
		t.Fatal(err)
	}
	if started.Payment.Gateway != "zibal" || started.Payment.GatewayAuthority != "123456789" || started.RedirectURL != server.URL+"/start/123456789" {
		t.Fatalf("bad start: %+v", started)
	}
	if err := payUC.VerifyModulePurchase(ctx, tenant, started.Payment.ID, "other-track"); err == nil || verifies.Load() != 0 {
		t.Fatal("unbound callback reached verification")
	}
	if err := payUC.VerifyModulePurchase(ctx, uuid.New(), started.Payment.ID, "123456789"); err == nil || verifies.Load() != 0 {
		t.Fatal("another tenant verified payment")
	}
	// Prices may change while the customer is at the bank. Fulfill the saved cart.
	if _, err := db.Exec(ctx, `UPDATE module_prices SET monthly_price=999999 WHERE module_code='SAL'`); err != nil {
		t.Fatal(err)
	}
	const callbacks = 4
	errors := make(chan error, callbacks)
	var wg sync.WaitGroup
	for range callbacks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errors <- payUC.VerifyModulePurchase(ctx, tenant, started.Payment.ID, "123456789")
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatal(err)
		}
	}
	var paidRows int
	var price string
	if err := db.QueryRow(ctx, `SELECT COUNT(*),COALESCE(MAX(price_paid),0)::text FROM tenant_subscriptions WHERE tenant_id=$1 AND module_code='SAL' AND NOT is_trial`, tenant).Scan(&paidRows, &price); err != nil {
		t.Fatal(err)
	}
	if paidRows != 1 || invalidations.Load() == 0 {
		t.Fatalf("duplicate grant: rows=%d invalidations=%d", paidRows, invalidations.Load())
	}
	payment, err := payments.GetByID(ctx, started.Payment.ID)
	if err != nil || payment.Status != "paid" || payment.GatewayRefID != "98765432101234567890" || price != "250000.00" {
		t.Fatalf("payment not atomically fulfilled from paid quote: %+v price=%s err=%v", payment, price, err)
	}
	before := verifies.Load()
	if err := payUC.VerifyModulePurchase(ctx, tenant, started.Payment.ID, "123456789"); err != nil || verifies.Load() != before {
		t.Fatalf("repeated callback not idempotent: %v", err)
	}
}

func TestModulePurchaseCreditsActivePrerequisiteThroughDependentExpiry(t *testing.T) {
	ctx, db, user, tenant := zibalDB(t)
	if _, err := db.Exec(ctx, `DELETE FROM tenant_subscriptions WHERE tenant_id=$1`, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `UPDATE module_prices SET monthly_price=CASE module_code WHEN 'ACC' THEN 300000 WHEN 'INV' THEN 600000 ELSE monthly_price END WHERE module_code IN ('ACC','INV')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO tenant_subscriptions(tenant_id,module_code,billing_type,billing_period,expires_at,is_active,is_trial)
		VALUES($1,'ACC','monthly','monthly',NOW()+interval '3 days',TRUE,FALSE)`, tenant); err != nil {
		t.Fatal(err)
	}
	payments := repo.NewPaymentRepo(db)
	billing := paUC.NewBillingUseCase(paRepo.NewCatalogRepo(db))
	purchase := uc.NewModulePurchaseUseCase(billing, payments)
	if _, err := db.Exec(ctx, `UPDATE tenant_subscriptions SET expires_at=NOW()+interval '40 days' WHERE tenant_id=$1 AND module_code='ACC'`, tenant); err != nil {
		t.Fatal(err)
	}
	fullyCovered, err := purchase.Quote(ctx, tenant, []string{"INV"}, "monthly")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range fullyCovered.Lines {
		if line.ModuleCode == "ACC" && (!line.Covered || !line.LineTotal.IsZero()) {
			t.Fatalf("fully active prerequisite charged again: %+v", line)
		}
	}
	if _, err := db.Exec(ctx, `UPDATE tenant_subscriptions SET expires_at=NOW()+interval '3 days' WHERE tenant_id=$1 AND module_code='ACC'`, tenant); err != nil {
		t.Fatal(err)
	}
	quote, err := purchase.Quote(ctx, tenant, []string{"INV"}, "monthly")
	if err != nil {
		t.Fatal(err)
	}
	var accountLine, inventoryLine *padomain.QuoteLine
	for i := range quote.Lines {
		switch quote.Lines[i].ModuleCode {
		case "ACC":
			accountLine = &quote.Lines[i]
		case "INV":
			inventoryLine = &quote.Lines[i]
		}
	}
	if accountLine == nil || inventoryLine == nil || !accountLine.LineTotal.IsPositive() || !accountLine.LineTotal.LessThan(accountLine.UnitPrice) || accountLine.GrantUntil == nil || inventoryLine.GrantUntil == nil || !accountLine.GrantUntil.Equal(*inventoryLine.GrantUntil) {
		t.Fatalf("prerequisite not prorated through inventory expiry: %+v", quote.Lines)
	}
	id, amount, savedQuote, err := purchase.InitiatePurchase(ctx, tenant, user, []string{"INV"}, "monthly", "zibal")
	if err != nil || savedQuote == nil || amount != savedQuote.Total.IntPart() {
		t.Fatalf("wrong amount: %d %v", amount, err)
	}
	if err := payments.CompleteModulePayment(ctx, tenant, id, "paid-reference"); err != nil {
		t.Fatal(err)
	}
	var accExpiry, invExpiry time.Time
	var accPrice decimal.Decimal
	if err := db.QueryRow(ctx, `SELECT expires_at,price_paid FROM tenant_subscriptions WHERE tenant_id=$1 AND module_code='ACC' AND is_active=TRUE`, tenant).Scan(&accExpiry, &accPrice); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `SELECT expires_at FROM tenant_subscriptions WHERE tenant_id=$1 AND module_code='INV' AND is_active=TRUE`, tenant).Scan(&invExpiry); err != nil {
		t.Fatal(err)
	}
	if accExpiry.Before(invExpiry) || !accPrice.IsPositive() || !accPrice.LessThan(decimal.NewFromInt(300000)) {
		t.Fatalf("paid prerequisite ends too early or charged full price: acc=%s inv=%s price=%s", accExpiry, invExpiry, accPrice)
	}
	if err := payments.CompleteModulePayment(ctx, tenant, id, "paid-reference"); err != nil {
		t.Fatal(err)
	}
}

func TestZibalModuleFulfillmentRollsBackOnFailure(t *testing.T) {
	ctx, db, user, tenant := zibalDB(t)
	payments := repo.NewPaymentRepo(db)
	id, err := payments.CreateModulePayment(ctx, &uc.ModulePaymentInput{TenantID: tenant, InitiatedBy: user, Gateway: "zibal", AmountIRR: 10000, ModuleCodes: []string{"SAL", "DOES_NOT_EXIST"}, BillingType: "monthly", PeriodMonths: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := payments.CompleteModulePayment(ctx, tenant, id, "987"); err == nil {
		t.Fatal("invalid cart granted")
	}
	var count int
	if err := db.QueryRow(ctx, `SELECT count(*) FROM tenant_subscriptions WHERE tenant_id=$1 AND NOT is_trial`, tenant).Scan(&count); err != nil {
		t.Fatal(err)
	}
	payment, err := payments.GetByID(ctx, id)
	if err != nil || count != 0 || payment.Status != "pending" {
		t.Fatalf("partial fulfillment survived rollback: rows=%d payment=%+v err=%v", count, payment, err)
	}
}

func TestZibalPlanPurchaseVerifyAndCancel(t *testing.T) {
	ctx, db, user, tenant := zibalDB(t)
	cfg := repo.NewConfigRepo(db)
	if err := cfg.Save(ctx, &domain.ZarinpalConfig{Provider: "zibal", ZibalMerchant: "merchant-test"}); err != nil {
		t.Fatal(err)
	}
	var planID uuid.UUID
	if err := db.QueryRow(ctx, `INSERT INTO subscription_plans(code,name,duration_days,price_irr) VALUES($1,'Zibal plan',30,250000) RETURNING id`, "zibal-"+uuid.NewString()[:8]).Scan(&planID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO subscriptions(tenant_id,trial_ends_at) VALUES($1,NOW()) ON CONFLICT DO NOTHING`, tenant); err != nil {
		t.Fatal(err)
	}
	var order string
	var calls atomic.Int32
	var gatewayUnavailable atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OrderID string `json:"orderId"`
			Amount  int64  `json:"amount"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if r.URL.Path == "/v1/request" {
			order = body.OrderID
			_, _ = w.Write([]byte(`{"result":100,"trackId":13579}`))
			return
		}
		calls.Add(1)
		if gatewayUnavailable.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"result": 100, "status": 1, "amount": 250000, "refNumber": 987, "orderId": order, "cardNumber": "6274****44"})
	}))
	defer server.Close()
	t.Setenv("REKAR_ZIBAL_BASE_URL", server.URL)
	payments, plans, subscriptions := repo.NewPaymentRepo(db), repo.NewPlanRepo(db), repo.NewSubscriptionRepo(db)
	payUC := uc.NewPaymentUseCase(payments, plans, subscriptions, cfg, uc.NewSubscriptionUseCase(subscriptions), "https://rekar.example")
	started, err := payUC.Initiate(ctx, tenant, planID, user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	h := subHTTP.NewHandler(nil, nil, payUC, nil)
	router := chi.NewRouter()
	pass := func(next http.Handler) http.Handler { return next }
	h.RegisterRoutes(router, pass, pass)
	bad := httptest.NewRecorder()
	router.ServeHTTP(bad, httptest.NewRequest(http.MethodGet,
		"/public/subscription/zibal/callback/plan/"+started.Payment.ID.String()+"?trackId=99999", nil))
	if bad.Code != http.StatusNotFound || calls.Load() != 0 {
		t.Fatalf("unmatched callback reached gateway: status=%d calls=%d", bad.Code, calls.Load())
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet,
		"/public/subscription/zibal/callback/plan/"+started.Payment.ID.String()+"?trackId="+started.Payment.GatewayAuthority+"&success=1", nil))
	if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "state=verified") {
		t.Fatalf("public callback did not verify: %d %s", w.Code, w.Header().Get("Location"))
	}
	verified, err := payments.GetByID(ctx, started.Payment.ID)
	if err != nil || verified.Status != "verified" || verified.GatewayRefID != "987" || verified.GatewayCardPAN != "6274****44" {
		t.Fatalf("plan not verified: %+v %v", verified, err)
	}
	subscription, err := subscriptions.GetByTenantID(ctx, tenant)
	if err != nil || subscription.Status != "active" || subscription.CurrentPeriodEnd == nil {
		t.Fatalf("plan not activated: %+v %v", subscription, err)
	}
	end := *subscription.CurrentPeriodEnd
	if _, err := payUC.Verify(ctx, started.Payment.ID, started.Payment.GatewayAuthority, "1"); err != nil || calls.Load() != 1 {
		t.Fatalf("duplicate verify: %d %v", calls.Load(), err)
	}
	subscription, err = subscriptions.GetByTenantID(ctx, tenant)
	if err != nil || !subscription.CurrentPeriodEnd.Equal(end) {
		t.Fatal("repeated callback extended subscription twice")
	}
	cancelled, err := payUC.Initiate(ctx, tenant, planID, user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	gatewayUnavailable.Store(true)
	_, err = payUC.Verify(ctx, cancelled.Payment.ID, cancelled.Payment.GatewayAuthority, "0")
	gatewayUnavailable.Store(false)
	result, getErr := payments.GetByID(ctx, cancelled.Payment.ID)
	if err == nil || getErr != nil || result.Status != "redirected" {
		t.Fatalf("unconfirmed callback was finalized: %+v %v", result, err)
	}

	concurrent, err := payUC.Initiate(ctx, tenant, planID, user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	failures := make(chan error, 4)
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := payUC.Verify(ctx, concurrent.Payment.ID, concurrent.Payment.GatewayAuthority, "1")
			failures <- err
		}()
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	subscription, err = subscriptions.GetByTenantID(ctx, tenant)
	if err != nil || !subscription.CurrentPeriodEnd.Equal(end.AddDate(0, 0, 30)) {
		t.Fatalf("concurrent callbacks renewed plan multiple times: %+v %v", subscription, err)
	}

	retryable, err := payUC.Initiate(ctx, tenant, planID, user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	gatewayUnavailable.Store(true)
	pending := httptest.NewRecorder()
	router.ServeHTTP(pending, httptest.NewRequest(http.MethodGet,
		"/public/subscription/zibal/callback/plan/"+retryable.Payment.ID.String()+"?trackId="+retryable.Payment.GatewayAuthority, nil))
	if pending.Code != http.StatusSeeOther || !strings.Contains(pending.Header().Get("Location"), "reason=ZIBAL_INQUIRY_HTTP_502") {
		t.Fatalf("gateway error was not diagnosed: %d %s", pending.Code, pending.Header().Get("Location"))
	}
	stillPending, err := payments.GetByID(ctx, retryable.Payment.ID)
	if err != nil || stillPending.Status != "redirected" {
		t.Fatalf("unconfirmed payment was marked failed: %+v %v", stillPending, err)
	}
	gatewayUnavailable.Store(false)
	verifiedRetry, err := payUC.Verify(ctx, retryable.Payment.ID, retryable.Payment.GatewayAuthority, "1")
	if err != nil || verifiedRetry.Status != "verified" {
		t.Fatalf("payment could not recover after gateway error: %+v %v", verifiedRetry, err)
	}
	// The browser callback flag can be wrong or stale. Gateway verification
	// must decide whether money moved.
	browserFailed, err := payUC.Initiate(ctx, tenant, planID, user, "", "")
	if err != nil {
		t.Fatal(err)
	}
	confirmed, err := payUC.Verify(ctx, browserFailed.Payment.ID, browserFailed.Payment.GatewayAuthority, "0")
	if err != nil || confirmed.Status != "verified" {
		t.Fatalf("paid transaction rejected by browser flag: %+v %v", confirmed, err)
	}
}

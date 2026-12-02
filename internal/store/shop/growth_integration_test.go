package shop

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	pricingrepo "github.com/saas-accounting/backend/internal/pricing/repository"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type growthFixture struct {
	ctx                                                                   context.Context
	db                                                                    *pgxpool.Pool
	s                                                                     *Service
	tenant, user, warehouse, product, variant, otherProduct, otherVariant uuid.UUID
	sub, token, mobile                                                    string
}

func growthSetup(t *testing.T) *growthFixture {
	t.Helper()
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	f := &growthFixture{ctx: ctx, db: db, mobile: "09123456789", sub: "growth" + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]}
	f.s = NewService(db)
	scan := func(sql string, args []any, dest ...any) {
		t.Helper()
		if err := db.QueryRow(ctx, sql, args...).Scan(dest...); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	scan(`INSERT INTO users(phone,full_name,password_hash) VALUES($1,'growth','x') RETURNING id`, []any{"09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]}, &f.user)
	scan(`INSERT INTO tenants(name,subdomain,owner_id) VALUES('growth',$1,$2) RETURNING id`, []any{f.sub, f.user}, &f.tenant)
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, f.tenant)
		_, _ = db.Exec(ctx, `DELETE FROM users WHERE id=$1`, f.user)
	})
	exec(`INSERT INTO tenant_users(tenant_id,user_id,is_owner) VALUES($1,$2,TRUE)`, f.tenant, f.user)
	scan(`INSERT INTO warehouses(tenant_id,code,name,is_default) VALUES($1,'W1','warehouse',TRUE) RETURNING id`, []any{f.tenant}, &f.warehouse)
	var detail, account, unit uuid.UUID
	scan(`INSERT INTO tafsili_accounts(tenant_id,type_id,code,name) VALUES($1,12,'1299001','cash') RETURNING id`, []any{f.tenant}, &detail)
	scan(`INSERT INTO cash_accounts(tenant_id,kind,code,title,accounting_detail_id) VALUES($1,'cash','G1','cash',$2) RETURNING id`, []any{f.tenant, detail}, &account)
	exec(`INSERT INTO storefront_settings(tenant_id,is_enabled,warehouse_id,auto_list_products,cash_on_delivery,cod_cash_account_id) VALUES($1,TRUE,$2,TRUE,TRUE,$3) ON CONFLICT(tenant_id) DO UPDATE SET is_enabled=TRUE,warehouse_id=$2,auto_list_products=TRUE,cash_on_delivery=TRUE,cod_cash_account_id=$3`, f.tenant, f.warehouse, account)
	scan(`SELECT id FROM units WHERE tenant_id=$1 ORDER BY created_at LIMIT 1`, []any{f.tenant}, &unit)
	for i, ids := range [][2]*uuid.UUID{{&f.product, &f.variant}, {&f.otherProduct, &f.otherVariant}} {
		scan(`INSERT INTO products(tenant_id,code,name,product_type,base_unit_id,structure_type,tracking_type,is_active) VALUES($1,$2,$2,'goods',$3,'simple','none',TRUE) RETURNING id`, []any{f.tenant, []string{"CHEAP", "EXPENSIVE"}[i], unit}, ids[0])
		scan(`INSERT INTO product_variants(tenant_id,product_id,is_default,is_active) VALUES($1,$2,TRUE,TRUE) RETURNING id`, []any{f.tenant, *ids[0]}, ids[1])
		exec(`INSERT INTO product_variant_prices(tenant_id,price_list_id,variant_id,price) SELECT $1,id,$2,$3 FROM price_lists WHERE tenant_id=$1 AND is_default`, f.tenant, *ids[1], []int{1000, 2000}[i])
	}
	otp := &captureOTPSender{}
	f.s.SetOTPSender(otp)
	if _, err = f.s.RequestOTP(ctx, f.sub, f.mobile); err != nil {
		t.Fatal(err)
	}
	f.token, _, err = f.s.CreateCustomerSession(ctx, f.sub, f.mobile, otp.code)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func growthCode(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}
func (f *growthFixture) must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		for cause := err; cause != nil; cause = errors.Unwrap(cause) {
			t.Log(cause)
		}
		t.FailNow()
	}
}
func (f *growthFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := f.db.Exec(f.ctx, sql, args...)
	f.must(t, err)
}

func TestGrowthCatalogFiltersAndPublicRoutes(t *testing.T) {
	f := growthSetup(t)
	brand := "Brand A"
	f.must(t, f.s.SaveListing(f.ctx, f.tenant, f.product, ListingInput{IsListed: true, Brand: &brand}))
	filters, err := f.s.CatalogFilters(f.ctx, f.sub)
	f.must(t, err)
	if len(filters.Brands) != 1 || filters.Brands[0] != brand {
		t.Fatalf("brands: %+v", filters)
	}
	min := decimal.NewFromInt(1500)
	cards, total, err := f.s.Catalog(f.ctx, f.sub, CatalogQuery{MinPrice: &min})
	f.must(t, err)
	if total != 1 || cards[0].ID != f.otherProduct {
		t.Fatalf("minimum price filter failed: %+v", cards)
	}
	cards, total, err = f.s.Catalog(f.ctx, f.sub, CatalogQuery{Brand: brand})
	f.must(t, err)
	if total != 1 || cards[0].ID != f.product {
		t.Fatal("brand filter failed")
	}
	cards, _, err = f.s.Catalog(f.ctx, f.sub, CatalogQuery{Sort: "price_desc"})
	f.must(t, err)
	if cards[0].ID != f.otherProduct {
		t.Fatal("sort failed")
	}
	_, total, err = f.s.Catalog(f.ctx, f.sub, CatalogQuery{InStock: true})
	f.must(t, err)
	if total != 0 {
		t.Fatal("unavailable goods leaked through stock filter")
	}
	router := chi.NewRouter()
	router.Route("/public/shop/{subdomain}", func(r chi.Router) { NewHandler(f.s).registerGrowthPublic(r, false) })
	res := httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest("GET", "/public/shop/"+f.sub+"/growth/filters", nil))
	if res.Code != 200 || !strings.Contains(res.Body.String(), brand) {
		t.Fatalf("public filter bridge: %d %s", res.Code, res.Body.String())
	}
	res = httptest.NewRecorder()
	router.ServeHTTP(res, httptest.NewRequest("GET", "/public/shop/"+f.sub+"/growth/state", nil))
	if res.Code != 401 {
		t.Fatalf("missing customer session accepted: %d %s", res.Code, res.Body.String())
	}
	var attribute, value uuid.UUID
	f.must(t, f.db.QueryRow(f.ctx, `INSERT INTO product_attributes(tenant_id,code,name) VALUES($1,'color','رنگ') RETURNING id`, f.tenant).Scan(&attribute))
	f.must(t, f.db.QueryRow(f.ctx, `INSERT INTO product_attribute_values(attribute_id,code,value) VALUES($1,'black','مشکی') RETURNING id`, attribute).Scan(&value))
	f.exec(t, `INSERT INTO product_attribute_assignments(product_id,attribute_id) VALUES($1,$2)`, f.product, attribute)
	f.exec(t, `INSERT INTO product_variant_attribute_values(variant_id,attribute_id,value_id,product_id) VALUES($1,$2,$3,$4)`, f.variant, attribute, value, f.product)
	cards, total, err = f.s.Catalog(f.ctx, f.sub, CatalogQuery{AttributeValues: []uuid.UUID{value}})
	f.must(t, err)
	if total != 1 || cards[0].ID != f.product {
		t.Fatal("variant attribute filter failed")
	}
	var white, whiteVariant uuid.UUID
	f.must(t, f.db.QueryRow(f.ctx, `INSERT INTO product_attribute_values(attribute_id,code,value) VALUES($1,'white','سفید') RETURNING id`, attribute).Scan(&white))
	f.must(t, f.db.QueryRow(f.ctx, `INSERT INTO product_variants(tenant_id,product_id,is_default,is_active,combination_key) VALUES($1,$2,FALSE,TRUE,'white') RETURNING id`, f.tenant, f.product).Scan(&whiteVariant))
	f.exec(t, `INSERT INTO product_variant_attribute_values(variant_id,product_id,attribute_id,value_id) VALUES($1,$2,$3,$4)`, whiteVariant, f.product, attribute, white)
	f.exec(t, `INSERT INTO stock_items(tenant_id,variant_id,warehouse_id,quantity) VALUES($1,$2,$3,10)`, f.tenant, whiteVariant, f.warehouse)
	f.exec(t, `INSERT INTO product_variant_prices(tenant_id,price_list_id,variant_id,price) SELECT $1,id,$2,3000 FROM price_lists WHERE tenant_id=$1 AND is_default`, f.tenant, whiteVariant)
	_, total, err = f.s.Catalog(f.ctx, f.sub, CatalogQuery{AttributeValues: []uuid.UUID{value}, InStock: true})
	f.must(t, err)
	if total != 0 {
		t.Fatal("a different variant's stock satisfied the selected attribute filter")
	}
	cards, total, err = f.s.Catalog(f.ctx, f.sub, CatalogQuery{AttributeValues: []uuid.UUID{white}, InStock: true})
	f.must(t, err)
	if total != 1 || cards[0].MinPrice == nil || cards[0].MinPrice.String() != "3000" {
		t.Fatal("selected variant price was not used")
	}
	cards, total, err = f.s.Catalog(f.ctx, f.sub, CatalogQuery{AttributeValues: []uuid.UUID{white, value}, InStock: true})
	f.must(t, err)
	if total != 1 {
		t.Fatal("values in the same attribute must be alternatives")
	}

}

func TestGrowthCloudConsentAndTenantIsolation(t *testing.T) {
	f := growthSetup(t)
	state, err := f.s.CustomerState(f.ctx, f.sub, f.token)
	f.must(t, err)
	lines := []SavedCartLine{{VariantID: f.variant, Quantity: decimal.NewFromInt(2)}}
	favorites := []uuid.UUID{f.product}
	yes := true
	saved, err := f.s.SaveCustomerState(f.ctx, f.sub, f.token, CustomerStateInput{Cart: &lines, Favorites: &favorites, ReminderConsent: &yes, Revision: &state.Revision})
	f.must(t, err)
	if len(saved.Cart) != 1 || saved.Cart[0].Title != "CHEAP" || !saved.Cart[0].Price.Equal(decimal.NewFromInt(1000)) || !saved.ReminderConsent {
		t.Fatalf("cloud did not hydrate authoritative values: %+v", saved)
	}
	_, err = f.s.SaveCustomerState(f.ctx, f.sub, f.token, CustomerStateInput{Cart: &lines, Revision: &state.Revision})
	if growthCode(err) != "CUSTOMER_STATE_CONFLICT" {
		t.Fatalf("stale revision accepted: %v", err)
	}
	invalid := []uuid.UUID{uuid.New()}
	_, err = f.s.SaveCustomerState(f.ctx, f.sub, f.token, CustomerStateInput{Favorites: &invalid})
	if growthCode(err) != "CUSTOMER_FAVORITES" {
		t.Fatalf("foreign product accepted: %v", err)
	}
	_, err = f.s.SaveCustomerState(f.ctx, f.sub, "invalid", CustomerStateInput{Cart: &lines})
	if err == nil {
		t.Fatal("unauthenticated mutation accepted")
	}
	empty := []SavedCartLine{}
	_, err = f.s.SaveCustomerState(f.ctx, f.sub, f.token, CustomerStateInput{Cart: &empty, Revision: &saved.Revision})
	f.must(t, err)
	reloaded, err := f.s.CustomerState(f.ctx, f.sub, f.token)
	f.must(t, err)
	if len(reloaded.Cart) != 0 || len(reloaded.Favorites) != 1 {
		t.Fatal("clear cart overwrote favorites")
	}
}

type growthMessenger struct {
	sent []string
	fail bool
}

func (m *growthMessenger) SendSMS(_ context.Context, _, _ uuid.UUID, _, message, _ string) error {
	if m.fail {
		return errors.New("test provider failure")
	}
	m.sent = append(m.sent, message)
	return nil
}
func TestGrowthNotificationsReconcileConsentAndRetry(t *testing.T) {
	f := growthSetup(t)
	_, err := f.s.SaveGrowthSettings(f.ctx, f.tenant, GrowthSettings{OrderNotifications: true, StockNotifications: true, CartReminders: true, AnalyticsEnabled: true, ReminderHours: 1})
	f.must(t, err)
	lines := []SavedCartLine{{VariantID: f.variant, Quantity: decimal.NewFromInt(1)}}
	yes := true
	_, err = f.s.SaveCustomerState(f.ctx, f.sub, f.token, CustomerStateInput{Cart: &lines, ReminderConsent: &yes})
	f.must(t, err)
	f.exec(t, `UPDATE storefront_customer_state SET updated_at=NOW()-INTERVAL '2 hours' WHERE tenant_id=$1`, f.tenant)
	f.must(t, f.s.SubscribeStock(f.ctx, f.sub, f.token, f.product, true))
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	// Revoke consent before dispatch: queued jobs must be cancelled.
	no := false
	_, err = f.s.SaveCustomerState(f.ctx, f.sub, f.token, CustomerStateInput{ReminderConsent: &no})
	f.must(t, err)
	sender := &growthMessenger{}
	f.s.SetCustomerMessenger(sender)
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	if len(sender.sent) != 0 {
		t.Fatal("reminder sent after consent revocation")
	}
	var id uuid.UUID
	f.must(t, f.db.QueryRow(f.ctx, `INSERT INTO shop_orders(tenant_id,order_number,status,customer_name,mobile,payment_method,subtotal,total) VALUES($1,1,'processing','مشتری',$2,'cod',1000,1000) RETURNING id`, f.tenant, f.mobile).Scan(&id))
	sender.fail = true
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	var attempts int
	var status string
	f.must(t, f.db.QueryRow(f.ctx, `SELECT attempts,status FROM storefront_message_jobs WHERE tenant_id=$1 AND kind='order'`, f.tenant).Scan(&attempts, &status))
	if attempts != 1 || status != "pending" {
		t.Fatalf("retry state: %d %s", attempts, status)
	}
	sender.fail = false
	f.exec(t, `UPDATE storefront_message_jobs SET next_attempt_at=NOW() WHERE tenant_id=$1`, f.tenant)
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	if len(sender.sent) != 1 {
		t.Fatalf("duplicate replay SMS: %d", len(sender.sent))
	}
	tracked, err := f.s.SaveShipment(f.ctx, f.tenant, id, ShipmentInput{Carrier: "post", TrackingCode: "123456789"})
	f.must(t, err)
	if !strings.HasPrefix(tracked.ShippingTrackingURL, "https://tracking.post.ir/") {
		t.Fatal("tracking URL missing")
	}
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	if len(sender.sent) != 2 {
		t.Fatal("shipment event not dispatched")
	}
	// Repair a missed order enqueue; event keys remain stable.
	f.exec(t, `DELETE FROM storefront_message_jobs WHERE tenant_id=$1 AND kind='order'`, f.tenant)
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	if len(sender.sent) != 3 {
		t.Fatal("backfill failed")
	}
	// A previously unavailable product receives a price/stock update.
	f.exec(t, `INSERT INTO stock_items(tenant_id,variant_id,warehouse_id,quantity) VALUES($1,$2,$3,5)`, f.tenant, f.variant, f.warehouse)
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	f.must(t, f.s.RunGrowth(f.ctx, 100))
	if len(sender.sent) != 4 {
		t.Fatalf("stock notification missing or repeated: %d", len(sender.sent))
	}
	for _, kind := range []string{"view", "add_cart", "checkout"} {
		f.must(t, f.s.TrackAnalytics(f.ctx, f.sub, AnalyticsInput{ID: uuid.New(), VisitorID: id, EventType: kind, ProductID: &f.product, Consent: true}))
	}
	f.must(t, f.s.TrackAnalytics(f.ctx, f.sub, AnalyticsInput{ID: uuid.New(), VisitorID: uuid.New(), EventType: "view", Consent: false}))
	stats, err := f.s.GrowthStats(f.ctx, f.tenant, 30)
	f.must(t, err)
	raw, _ := json.Marshal(stats)
	if stats["visitors"] != 1 || stats["add_to_cart"] != 1 {
		t.Fatalf("stats: %s", raw)
	}
}

func TestGrowthFeedbackRequiresBuyerAndModeration(t *testing.T) {
	f := growthSetup(t)
	rating := 5
	_, err := f.s.CreateFeedback(f.ctx, f.sub, f.token, FeedbackInput{ProductID: f.product, Kind: "review", Rating: &rating, Body: "کیفیت کالا بسیار خوب بود"})
	if growthCode(err) != "REVIEW_BUYER" {
		t.Fatalf("nonbuyer review accepted: %v", err)
	}
	question, err := f.s.CreateFeedback(f.ctx, f.sub, f.token, FeedbackInput{ProductID: f.product, Kind: "question", Body: "آیا این کالا ضمانت دارد؟"})
	f.must(t, err)
	public, err := f.s.Feedback(f.ctx, f.sub, f.product)
	f.must(t, err)
	if len(public) != 0 {
		t.Fatal("unmoderated content published")
	}
	_, err = f.s.ModerateFeedback(f.ctx, f.tenant, f.user, question.ID, "approved", "بله، ضمانت دارد.")
	f.must(t, err)
	public, err = f.s.Feedback(f.ctx, f.sub, f.product)
	f.must(t, err)
	if len(public) != 1 || public[0].Reply == "" {
		t.Fatal("approved answer missing")
	}
	_, err = f.s.ModerateFeedback(f.ctx, uuid.New(), f.user, question.ID, "approved", "wrong tenant")
	if err == nil {
		t.Fatal("cross-tenant moderation accepted")
	}
	// All timestamps are server assigned; tests do not need a provider or the network.
	if question.CreatedAt.After(time.Now().Add(time.Minute)) {
		t.Fatal("invalid timestamp")
	}
}

func TestGrowthCouponSharesPricingRegistryAndReleasesCancelledReservation(t *testing.T) {
	f := growthSetup(t)
	f.exec(t, `INSERT INTO stock_items(tenant_id,variant_id,warehouse_id,quantity) VALUES($1,$2,$3,10)`, f.tenant, f.variant, f.warehouse)
	limit := 1
	c, err := f.s.SaveCoupon(f.ctx, f.tenant, Coupon{Code: "SHARED10", Title: "تخفیف مشترک", Kind: "percent", Value: decimal.NewFromInt(10), UsageLimit: &limit, PerCustomerLimit: 1, IsActive: true})
	f.must(t, err)
	master, err := pricingrepo.New(f.db).GetCouponByCode(f.ctx, f.tenant, "SHARED10")
	f.must(t, err)
	if master.ID != c.ID || master.DiscountValue.String() != "10" {
		t.Fatal("storefront forked the coupon registry")
	}
	in := OrderInput{ClientRequestID: uuid.New(), CustomerName: "مشتری", Mobile: f.mobile, VerifiedMobile: f.mobile, City: "تهران", Address: "نشانی آزمون", PaymentMethod: "cod", CouponCode: c.Code, Lines: []OrderLineInput{{VariantID: f.variant, Quantity: decimal.NewFromInt(1)}}}
	order, err := f.s.PlaceOrder(f.ctx, f.sub, in)
	f.must(t, err)
	if !order.Total.Equal(decimal.NewFromInt(900)) {
		t.Fatal("shared coupon calculation failed")
	}
	master, err = pricingrepo.New(f.db).GetCouponByCode(f.ctx, f.tenant, c.Code)
	f.must(t, err)
	if master.CurrentUsageCount != 1 {
		t.Fatal("pricing usage counter did not see reserved online use")
	}
	_, err = f.s.QuoteOrder(f.ctx, f.sub, f.token, in)
	if growthCode(err) != "COUPON_LIMIT" {
		t.Fatalf("reserved quota ignored: %v", err)
	}
	_, err = f.s.SetStatus(f.ctx, f.tenant, f.user, order.ID, "cancelled")
	f.must(t, err)
	master, err = pricingrepo.New(f.db).GetCouponByCode(f.ctx, f.tenant, c.Code)
	f.must(t, err)
	if master.CurrentUsageCount != 0 {
		t.Fatal("cancelled checkout retained shared quota")
	}
	quote, err := f.s.QuoteOrder(f.ctx, f.sub, f.token, in)
	f.must(t, err)
	if quote.Total.String() != "900" {
		t.Fatal("released quota could not be reused")
	}
}

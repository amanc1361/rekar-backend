package usecase

// قرارداد ماژول پرداخت با سفارش‌های فروشگاه (OrderSource) — با درگاه و مخزن جعلی

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/payment/domain"
)

type fakeGateways struct{ gw *domain.PaymentGateway }

func (f *fakeGateways) List(context.Context, uuid.UUID) ([]*domain.PaymentGateway, error) {
	return []*domain.PaymentGateway{f.gw}, nil
}
func (f *fakeGateways) GetByID(context.Context, uuid.UUID, uuid.UUID) (*domain.PaymentGateway, error) {
	return f.gw, nil
}
func (f *fakeGateways) GetByProvider(context.Context, uuid.UUID, string) (*domain.PaymentGateway, error) {
	return f.gw, nil
}
func (f *fakeGateways) GetDefault(context.Context, uuid.UUID) (*domain.PaymentGateway, error) {
	return f.gw, nil
}
func (f *fakeGateways) Upsert(context.Context, *domain.PaymentGateway) error   { return nil }
func (f *fakeGateways) Delete(context.Context, uuid.UUID, uuid.UUID) error     { return nil }
func (f *fakeGateways) SetDefault(context.Context, uuid.UUID, uuid.UUID) error { return nil }

type fakeTxs struct {
	byID map[uuid.UUID]*domain.PaymentTransaction
}

func (f *fakeTxs) Create(_ context.Context, tx *domain.PaymentTransaction) error {
	tx.ID = uuid.New()
	f.byID[tx.ID] = tx
	return nil
}
func (f *fakeTxs) GetByID(_ context.Context, id uuid.UUID) (*domain.PaymentTransaction, error) {
	return f.byID[id], nil
}
func (f *fakeTxs) GetByAuthority(_ context.Context, _ string, a string) (*domain.PaymentTransaction, error) {
	for _, t := range f.byID {
		if t.ProviderAuthority == a {
			return t, nil
		}
	}
	return nil, errors.New("not found")
}
func (f *fakeTxs) ListByOrder(context.Context, uuid.UUID) ([]*domain.PaymentTransaction, error) {
	return nil, nil
}
func (f *fakeTxs) UpdateStatus(_ context.Context, id uuid.UUID, _ int, u *domain.TransactionUpdate) error {
	t := f.byID[id]
	t.Status, t.ProviderRefID, t.FailureCode, t.FailureReason = u.Status, u.ProviderRefID, u.FailureCode, u.FailureReason
	return nil
}
func (f *fakeTxs) UpdateAfterInitiate(_ context.Context, id uuid.UUID, _ int, a string, _ []byte) error {
	f.byID[id].ProviderAuthority = a
	return nil
}

type fakeProvider struct {
	last *domain.InitiateInput
	ok   bool
}

func (p *fakeProvider) Name() string { return "fake" }
func (p *fakeProvider) Initiate(_ context.Context, _ *domain.PaymentGateway, in *domain.InitiateInput) (*domain.InitiateResult, error) {
	p.last = in
	return &domain.InitiateResult{Authority: "AUTH-1", RedirectURL: "https://pay.example/AUTH-1"}, nil
}
func (p *fakeProvider) Verify(context.Context, *domain.PaymentGateway, *domain.VerifyInput) (*domain.VerifyResult, error) {
	if !p.ok {
		return &domain.VerifyResult{Success: false, FailureCode: "NOK"}, nil
	}
	return &domain.VerifyResult{Success: true, RefID: "REF-777"}, nil
}

type fakeOrders struct {
	o        PayableOrder
	paidRef  string
	markErr  error
	markHits int
}

func (f *fakeOrders) PayableOrder(context.Context, uuid.UUID, uuid.UUID) (*PayableOrder, error) {
	c := f.o
	return &c, nil
}
func (f *fakeOrders) MarkPaid(_ context.Context, _, _ uuid.UUID, ref string) error {
	f.markHits++
	f.paidRef = ref
	if f.markErr == nil {
		f.o.Payable, f.o.Paid = false, true
	}
	return f.markErr
}

func setup(ok bool, markErr error) (*PaymentService, *fakeOrders, *fakeProvider, uuid.UUID) {
	tenant := uuid.New()
	gw := &domain.PaymentGateway{ID: uuid.New(), TenantID: tenant, Provider: "fake", IsEnabled: true, IsDefault: true, CallbackURL: "https://shop.example/cb"}
	orders := &fakeOrders{o: PayableOrder{ID: uuid.New(), Number: "42", Amount: decimal.NewFromInt(290000), Mobile: "09120000000", Payable: true}, markErr: markErr}
	prov := &fakeProvider{ok: ok}
	svc := NewPaymentService(&fakeGateways{gw: gw}, &fakeTxs{byID: map[uuid.UUID]*domain.PaymentTransaction{}}, orders, map[string]domain.Provider{"fake": prov}, "")
	return svc, orders, prov, tenant
}

func TestPaymentUsesOrderAndMarksPaid(t *testing.T) {
	ctx := context.Background()
	svc, orders, prov, tenant := setup(true, nil)
	out, err := svc.InitiatePayment(ctx, &InitiateInput{TenantID: tenant, OrderID: orders.o.ID})
	if err != nil || out.Authority != "AUTH-1" {
		t.Fatalf("آغاز پرداخت: %v %v", out, err)
	}
	if !prov.last.Amount.Equal(decimal.NewFromInt(290000)) || prov.last.OrderID != "42" || prov.last.Mobile != "09120000000" {
		t.Fatalf("مبلغ/شماره/موبایل از سفارش: %+v", prov.last)
	}
	v, err := svc.VerifyPayment(ctx, &VerifyInput{TenantID: tenant, Provider: "fake", Authority: "AUTH-1"})
	if err != nil || !v.Success || v.OrderNumber != "42" || orders.markHits != 1 || orders.paidRef != "REF-777" {
		t.Fatalf("تأیید پرداخت ← MarkPaid با شماره‌ی پیگیری: %+v %v hits=%d ref=%s", v, err, orders.markHits, orders.paidRef)
	}
	// تکرار callback ← همان نتیجه، بدون MarkPaid دوباره
	v2, err := svc.VerifyPayment(ctx, &VerifyInput{TenantID: tenant, Provider: "fake", Authority: "AUTH-1"})
	if err != nil || !v2.Success || orders.markHits != 1 {
		t.Fatalf("تکرار callback: %+v %v hits=%d", v2, err, orders.markHits)
	}
	// سفارش پرداخت‌شده دوباره پرداخت نمی‌شود
	if _, err := svc.InitiatePayment(ctx, &InitiateInput{TenantID: tenant, OrderID: orders.o.ID}); err == nil {
		t.Fatal("پرداخت دوباره‌ی سفارش پرداخت‌شده باید رد شود")
	}
}

func TestPaymentSucceedsEvenIfInvoiceFails(t *testing.T) {
	ctx := context.Background()
	svc, orders, _, tenant := setup(true, errors.New("دوره‌ی مالی باز نیست"))
	if _, err := svc.InitiatePayment(ctx, &InitiateInput{TenantID: tenant, OrderID: orders.o.ID}); err != nil {
		t.Fatal(err)
	}
	v, err := svc.VerifyPayment(ctx, &VerifyInput{TenantID: tenant, Provider: "fake", Authority: "AUTH-1"})
	if err != nil || !v.Success || orders.markHits != 1 {
		t.Fatalf("پرداخت موفق می‌ماند حتی اگر ساخت فاکتور شکست بخورد: %+v %v", v, err)
	}
}

func TestPaymentFailedDoesNotMarkPaid(t *testing.T) {
	ctx := context.Background()
	svc, orders, _, tenant := setup(false, nil)
	if _, err := svc.InitiatePayment(ctx, &InitiateInput{TenantID: tenant, OrderID: orders.o.ID}); err != nil {
		t.Fatal(err)
	}
	v, err := svc.VerifyPayment(ctx, &VerifyInput{TenantID: tenant, Provider: "fake", Authority: "AUTH-1"})
	if err != nil || v.Success || orders.markHits != 0 {
		t.Fatalf("پرداخت ناموفق نباید سفارش را پرداخت‌شده کند: %+v %v hits=%d", v, err, orders.markHits)
	}
}

func TestConnectorPaymentOverridesCallbackAndPersistsReturnURL(t *testing.T) {
	ctx := context.Background()
	svc, orders, provider, tenant := setup(true, nil)
	txs := svc.txRepo.(*fakeTxs)
	out, err := svc.InitiatePayment(ctx, &InitiateInput{
		TenantID: tenant, OrderID: orders.o.ID,
		CallbackURL:    "https://api.example.test/api/v1/storefront-connector/v1/payment/tenant/callback",
		ReturnURL:      "https://shop.example.test/payment/result",
		CustomerMobile: "+989120000000",
	})
	if err != nil {
		t.Fatal(err)
	}
	if provider.last.CallbackURL != "https://api.example.test/api/v1/storefront-connector/v1/payment/tenant/callback" {
		t.Fatalf("callback override not forwarded: %s", provider.last.CallbackURL)
	}
	if txs.byID[out.TransactionID].ReturnURL != "https://shop.example.test/payment/result" {
		t.Fatalf("return URL not persisted: %+v", txs.byID[out.TransactionID])
	}
	verified, err := svc.VerifyPayment(ctx, &VerifyInput{TenantID: tenant, Provider: "fake", Authority: "AUTH-1"})
	if err != nil || verified.ReturnURL != "https://shop.example.test/payment/result" {
		t.Fatalf("return URL lost during verify: %+v %v", verified, err)
	}
}

func TestConnectorPaymentRejectsAnotherCustomersOrder(t *testing.T) {
	ctx := context.Background()
	svc, orders, _, tenant := setup(true, nil)
	_, err := svc.InitiatePayment(ctx, &InitiateInput{TenantID: tenant, OrderID: orders.o.ID, CustomerMobile: "09121111111"})
	if err == nil {
		t.Fatal("payment initiation with another mobile must fail")
	}
}

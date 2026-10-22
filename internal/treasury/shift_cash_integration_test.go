package treasury_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/store/pos"
	"github.com/saas-accounting/backend/internal/treasury"
	"github.com/shopspring/decimal"
)

func shiftFixture(t *testing.T, e *env) (*pos.Service, *pos.Register, *pos.Shift) {
	t.Helper()
	tz, _ := time.LoadLocation("Asia/Tehran")
	year := time.Now().In(tz).Year()
	if _, err := e.db.Exec(e.ctx, `UPDATE fiscal_years SET start_date=$2, end_date=$3 WHERE tenant_id=$1`, e.tn,
		time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	var wh uuid.UUID
	if err := e.db.QueryRow(e.ctx, `INSERT INTO warehouses (tenant_id,code,name) VALUES ($1,'shift-test','انبار آزمون') RETURNING id`, e.tn).Scan(&wh); err != nil {
		t.Fatal(err)
	}
	svc := pos.NewService(e.db, nil, nil, nil)
	reg, err := svc.SaveRegister(e.ctx, e.tn, e.user, nil, pos.RegisterInput{Name: "صندوق آزمون", WarehouseID: wh, CashAccountID: e.cashA.ID, CardAccountID: &e.bank.ID, WalkInPartyID: &e.p1})
	if err != nil {
		t.Fatal(err)
	}
	shift, err := svc.OpenShift(e.ctx, e.tn, e.user, reg.ID, d(100))
	if err != nil {
		t.Fatal(err)
	}
	return svc, reg, shift
}
func shiftVoucher(e *env, shiftID uuid.UUID, amount int64) *treasury.VoucherInput {
	tz, _ := time.LoadLocation("Asia/Tehran")
	req := uuid.New()
	return &treasury.VoucherInput{ClientRequestID: &req, Date: time.Now().In(tz).Format("2006-01-02"), PartyID: e.p1, RegisterShiftID: &shiftID,
		Lines: []treasury.LineInput{{Method: treasury.MCash, CashAccountID: &e.cashA.ID, Amount: d(amount)}}}
}
func assertCash(t *testing.T, svc *pos.Service, e *env, shiftID uuid.UUID, in, out, expected int64) {
	t.Helper()
	report, err := svc.Report(e.ctx, e.tn, shiftID)
	if err != nil {
		t.Fatal(err)
	}
	if !report.CashMovementsIn.Equal(d(in)) || !report.CashMovementsOut.Equal(d(out)) || !report.ExpectedCash.Equal(d(expected)) {
		t.Fatalf("cash in=%s out=%s expected=%s", report.CashMovementsIn, report.CashMovementsOut, report.ExpectedCash)
	}
}

func TestShiftCashMixedVoucherAndClose(t *testing.T) {
	e := setup(t)
	svc, _, shift := shiftFixture(t, e)
	in := shiftVoucher(e, shift.ID, 30)
	in.Lines = append(in.Lines, treasury.LineInput{Method: treasury.MPOS, CashAccountID: &e.bank.ID, Amount: d(20)})
	receipt, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, in)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.RegisterShiftID == nil || *receipt.RegisterShiftID != shift.ID || receipt.ShiftCashAmount == nil || !receipt.ShiftCashAmount.Equal(d(30)) {
		t.Fatalf("missing shift metadata: %+v", receipt)
	}
	assertCash(t, svc, e, shift.ID, 30, 0, 130)
	payment, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Payment, shiftVoucher(e, shift.ID, 10))
	if err != nil {
		t.Fatal(err)
	}
	// An ordinary receipt using the same account stays independent and is not double counted.
	independent := shiftVoucher(e, shift.ID, 5)
	independent.RegisterShiftID = nil
	if _, err = e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, independent); err != nil {
		t.Fatal(err)
	}
	assertCash(t, svc, e, shift.ID, 30, 10, 120)
	closed, err := svc.CloseShift(e.ctx, e.tn, shift.ID, d(120), "checked")
	if err != nil {
		t.Fatal(err)
	}
	if closed.Difference == nil || !closed.Difference.IsZero() || closed.Shift.Status != "closed" {
		t.Fatalf("bad close: %+v", closed)
	}
	// A lost response replay still returns the original voucher even after closing.
	replay, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, in)
	if err != nil || replay.ID != receipt.ID {
		t.Fatalf("replay: %v", err)
	}
	if _, err = e.v.Cancel(e.ctx, e.tn, e.user, treasury.Payment, payment.ID, "cancel"); code(err) != "TREASURY_SHIFT_CLOSED" {
		t.Fatalf("closed cancel: %v", err)
	}
	if _, err = e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, shiftVoucher(e, shift.ID, 1)); code(err) != "TREASURY_SHIFT_CLOSED" {
		t.Fatalf("closed create: %v", err)
	}
	assertCash(t, svc, e, shift.ID, 30, 10, 120)
	var links, journals int
	if err = e.db.QueryRow(e.ctx, `SELECT count(*) FROM treasury_shift_cash WHERE tenant_id=$1`, e.tn).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if err = e.db.QueryRow(e.ctx, `SELECT count(*) FROM journal_entries WHERE tenant_id=$1 AND source_module='TREASURY' AND source_document_id=$2 AND deleted_at IS NULL`, e.tn, receipt.ID.String()).Scan(&journals); err != nil {
		t.Fatal(err)
	}
	if links != 2 || journals != 1 {
		t.Fatalf("duplicate effects: links=%d journals=%d", links, journals)
	}
	var debit, credit decimal.Decimal
	if err := e.db.QueryRow(e.ctx, `SELECT COALESCE(SUM(debit),0),COALESCE(SUM(credit),0) FROM journal_lines WHERE entry_id=$1`, *receipt.JournalVoucherID).Scan(&debit, &credit); err != nil {
		t.Fatal(err)
	}
	if !debit.Equal(d(50)) || !credit.Equal(d(50)) {
		t.Fatalf("incorrect real journal: debit=%s credit=%s", debit, credit)
	}
}
func TestShiftCashCancellationRestoresOpenShift(t *testing.T) {
	e := setup(t)
	svc, _, shift := shiftFixture(t, e)
	voucher, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, shiftVoucher(e, shift.ID, 25))
	if err != nil {
		t.Fatal(err)
	}
	assertCash(t, svc, e, shift.ID, 25, 0, 125)
	if _, err = e.v.Cancel(e.ctx, e.tn, e.user, treasury.Receipt, voucher.ID, "اصلاح قبل از بستن شیفت"); err != nil {
		t.Fatal(err)
	}
	assertCash(t, svc, e, shift.ID, 0, 0, 100)
}
func TestShiftCashRejectsInvalidAssociations(t *testing.T) {
	e := setup(t)
	_, _, shift := shiftFixture(t, e)
	cases := []struct {
		name, want string
		edit       func(*treasury.VoucherInput)
	}{
		{"wrong company shift", "TREASURY_SHIFT_INVALID", func(in *treasury.VoucherInput) { id := uuid.New(); in.RegisterShiftID = &id }},
		{"wrong cash account", "TREASURY_SHIFT_ACCOUNT", func(in *treasury.VoucherInput) { in.Lines[0].CashAccountID = &e.cashB.ID }},
		{"bank only", "TREASURY_SHIFT_CASH_REQUIRED", func(in *treasury.VoucherInput) {
			in.Lines[0].Method = treasury.MPOS
			in.Lines[0].CashAccountID = &e.bank.ID
		}},
		{"backdated", "TREASURY_SHIFT_DATE", func(in *treasury.VoucherInput) {
			tz, _ := time.LoadLocation("Asia/Tehran")
			in.Date = time.Now().In(tz).AddDate(0, 0, -1).Format("2006-01-02")
		}},
		{"precision", "TREASURY_SHIFT_PRECISION", func(in *treasury.VoucherInput) { in.Lines[0].Amount = decimal.RequireFromString("1.001") }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			in := shiftVoucher(e, shift.ID, 10)
			test.edit(in)
			if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, in); code(err) != test.want {
				t.Fatalf("want %s got %v", test.want, err)
			}
		})
	}
	var count int
	if err := e.db.QueryRow(e.ctx, `SELECT count(*) FROM treasury_vouchers WHERE tenant_id=$1`, e.tn).Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid vouchers persisted: %d %v", count, err)
	}
}
func TestShiftCashOwnershipAndRegisterAccount(t *testing.T) {
	e := setup(t)
	svc, reg, shift := shiftFixture(t, e)
	if _, err := e.db.Exec(e.ctx, `UPDATE register_shifts SET user_id=$2 WHERE id=$1`, shift.ID, uuid.New()); err != nil {
		t.Fatal(err)
	}
	visible, err := svc.CashMovementShifts(e.ctx, e.tn, e.user, false)
	if err != nil || len(visible) != 0 {
		t.Fatalf("another cashier shift is visible: %v", err)
	}
	visible, err = svc.CashMovementShifts(e.ctx, e.tn, e.user, true)
	if err != nil || len(visible) != 1 {
		t.Fatalf("manager cannot see shift: %v", err)
	}
	in := shiftVoucher(e, shift.ID, 10)
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, in); code(err) != "TREASURY_SHIFT_CASHIER" {
		t.Fatalf("ownership: %v", err)
	}
	in.ManageShift = true
	if _, err := e.v.Create(e.ctx, e.tn, e.user, treasury.Receipt, in); err != nil {
		t.Fatal(err)
	}
	update := pos.RegisterInput{Name: reg.Name, WarehouseID: reg.WarehouseID, CashAccountID: e.cashB.ID, WalkInPartyID: &e.p1}
	if _, err := svc.SaveRegister(e.ctx, e.tn, e.user, &reg.ID, update); code(err) != "REGISTER_OPEN_SHIFT_ACCOUNT" {
		t.Fatalf("account change: %v", err)
	}
	if _, err := svc.CloseShift(e.ctx, e.tn, shift.ID, d(110), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveRegister(e.ctx, e.tn, e.user, &reg.ID, update); err != nil {
		t.Fatal(err)
	}
}

type failShiftPoster struct{}

func (failShiftPoster) Post(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, *pc.Request) (*pc.Result, error) {
	return nil, errors.New("test accounting failure")
}
func (failShiftPoster) Reverse(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, string, string, string, time.Time, string) (string, *uuid.UUID, error) {
	return "", nil, errors.New("unused")
}
func TestShiftCashAccountingFailureRollsBackLinkAndVoucher(t *testing.T) {
	e := setup(t)
	svc, _, shift := shiftFixture(t, e)
	v := treasury.NewVouchers(e.db, failShiftPoster{})
	if _, err := v.Create(e.ctx, e.tn, e.user, treasury.Receipt, shiftVoucher(e, shift.ID, 20)); err == nil {
		t.Fatal("expected accounting failure")
	}
	var vouchers, links int
	if err := e.db.QueryRow(e.ctx, `SELECT (SELECT count(*) FROM treasury_vouchers WHERE tenant_id=$1),(SELECT count(*) FROM treasury_shift_cash WHERE tenant_id=$1)`, e.tn).Scan(&vouchers, &links); err != nil || vouchers != 0 || links != 0 {
		t.Fatalf("partial commit: vouchers=%d links=%d err=%v", vouchers, links, err)
	}
	assertCash(t, svc, e, shift.ID, 0, 0, 100)
}

type blockingShiftPoster struct {
	treasury.Poster
	entered chan struct{}
	release chan struct{}
}

func (p blockingShiftPoster) Post(ctx context.Context, tx pgx.Tx, tn, user uuid.UUID, in *pc.Request) (*pc.Result, error) {
	close(p.entered)
	select {
	case <-p.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return p.Poster.Post(ctx, tx, tn, user, in)
}
func TestShiftCashCloseWaitsForPostingTransaction(t *testing.T) {
	e := setup(t)
	svc, _, shift := shiftFixture(t, e)
	ctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	p := blockingShiftPoster{Poster: posting.NewEngine(accrepo.NewPostingRepo(e.db)), entered: make(chan struct{}), release: make(chan struct{})}
	v := treasury.NewVouchers(e.db, p)
	created := make(chan error, 1)
	closed := make(chan error, 1)
	go func() {
		_, err := v.Create(ctx, e.tn, e.user, treasury.Receipt, shiftVoucher(e, shift.ID, 50))
		created <- err
	}()
	select {
	case <-p.entered:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() { _, err := svc.CloseShift(ctx, e.tn, shift.ID, d(150), ""); closed <- err }()
	select {
	case err := <-closed:
		close(p.release)
		t.Fatalf("close did not wait for voucher commit: %v", err)
	case <-time.After(150 * time.Millisecond):
	}
	close(p.release)
	if err := <-created; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	assertCash(t, svc, e, shift.ID, 50, 0, 150)
}

func TestShiftCashAuthorizedHTTPFlow(t *testing.T) {
	e := setup(t)
	svc, _, shift := shiftFixture(t, e)
	router := chi.NewRouter()
	pass := func(next http.Handler) http.Handler { return next }
	treasury.NewHandler(e.db, e.acc, e.v, nil).RegisterRoutes(router, pass, pass)
	pos.NewHandler(svc).RegisterRoutes(router, pass, pass)
	ctx := contextkey.WithUserID(e.ctx, e.user)
	ctx = contextkey.WithTenantID(ctx, e.tn)
	ctx = contextkey.WithActiveModules(ctx, []string{"TREASURY", "STOREFRONT"})
	ctx = contextkey.WithPermissions(ctx, []string{"treasury:receipt:create", "treasury:read", "store:pos:sell"})
	request := func(method, path string, body []byte) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	list := request(http.MethodGet, "/pos/cash-movement-shifts", nil)
	if list.Code != 200 || !bytes.Contains(list.Body.Bytes(), []byte(shift.ID.String())) {
		t.Fatalf("shift list: %d %s", list.Code, list.Body.String())
	}
	body, err := json.Marshal(shiftVoucher(e, shift.ID, 25))
	if err != nil {
		t.Fatal(err)
	}
	created := request(http.MethodPost, "/treasury/receipts", body)
	if created.Code != 201 || !bytes.Contains(created.Body.Bytes(), []byte(`"register_shift_id":"`+shift.ID.String()+`"`)) {
		t.Fatalf("HTTP receipt: %d %s", created.Code, created.Body.String())
	}
	assertCash(t, svc, e, shift.ID, 25, 0, 125)
}

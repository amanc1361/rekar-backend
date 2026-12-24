package returns_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	accrepo "github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/store/shop"
	"github.com/saas-accounting/backend/internal/treasury"
)

type journeyOTP struct{ code string }

func (o *journeyOTP) SendOTP(_ context.Context, _, code string) error {
	o.code = code
	return nil
}

// Reuse the real sales/returns fixture and treasury services: this checks the
// links between checkout, reservations, fulfillment, return review and refund.
// The payment provider and SMS delivery remain outside this local DB test.
func TestShopCheckoutThroughReturnAndRefund(t *testing.T) {
	for _, scenario := range []struct {
		payment string
		partial bool
		unpaid  bool
	}{{"cod", false, false}, {"online", false, false}, {"cod", true, false}, {"online", true, false}, {"cod", true, true}} {
		payment := scenario.payment
		name := payment
		if scenario.partial {
			name += "_coupon_partial"
		}
		if scenario.unpaid {
			name += "_before_receipt"
		}
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					for cause := err; cause != nil; cause = errors.Unwrap(cause) {
						t.Log(cause)
					}
					t.FailNow()
				}
			}
			exec := func(sql string, args ...any) {
				t.Helper()
				_, err := e.db.Exec(e.ctx, sql, args...)
				must(err)
			}
			exec(`UPDATE fiscal_years SET start_date=CURRENT_DATE-INTERVAL '1 year',end_date=CURRENT_DATE+INTERVAL '1 year' WHERE id=$1`, e.fy)
			exec(`INSERT INTO tenant_users(tenant_id,user_id,is_owner) VALUES($1,$2,TRUE)`, e.tn, e.user)
			e.buy(goods(e.g1, e.w1, "10", "800"))
			const mobile = "09123456789"
			exec(`UPDATE parties SET mobile=$2 WHERE id=$1`, e.party, mobile)
			var subdomain string
			must(e.db.QueryRow(e.ctx, `SELECT subdomain FROM tenants WHERE id=$1`, e.tn).Scan(&subdomain))
			engine := posting.NewEngine(accrepo.NewPostingRepo(e.db))
			accounts := treasury.NewAccounts(e.db, posting.NewDetailProvisioning(accrepo.NewTafsiliRepo(e.db)), detailactivity.NewReader(e.db), engine)
			kind, method := treasury.KindCash, treasury.MCash
			if payment == "online" {
				kind, method = treasury.KindBank, treasury.MTransfer
			}
			account, err := accounts.Create(e.ctx, e.tn, e.user, &treasury.AccountInput{Kind: kind, Title: "حساب آزمون خرید"})
			must(err)
			exec(`INSERT INTO storefront_settings(tenant_id,is_enabled,warehouse_id,auto_list_products,cash_on_delivery,online_payment,cod_cash_account_id,bank_account_id)
				VALUES($1,TRUE,$2,TRUE,TRUE,TRUE,$3,$3) ON CONFLICT(tenant_id) DO UPDATE SET
				is_enabled=TRUE,warehouse_id=$2,auto_list_products=TRUE,cash_on_delivery=TRUE,online_payment=TRUE,cod_cash_account_id=$3,bank_account_id=$3`, e.tn, e.w1, account.ID)
			exec(`INSERT INTO product_variant_prices(tenant_id,price_list_id,variant_id,price)
				SELECT $1,id,$2,1200 FROM price_lists WHERE tenant_id=$1 AND is_default`, e.tn, e.g1)
			vouchers := treasury.NewVouchers(e.db, engine)
			svc := shop.NewService(e.db)
			svc.SetFulfillment(e.s, func(ctx context.Context, tenant, user uuid.UUID, in shop.ReceiptInput) (uuid.UUID, error) {
				v, err := vouchers.Create(ctx, tenant, user, treasury.Receipt, &treasury.VoucherInput{
					ClientRequestID: &in.ClientRequestID, Date: in.Date, PartyID: in.PartyID,
					Lines: []treasury.LineInput{{Method: method, CashAccountID: &in.AccountID, Amount: in.Amount, Reference: in.Reference}},
				})
				if err != nil {
					return uuid.Nil, err
				}
				return v.ID, nil
			}, nil) // The existing fixture party is resolved by its verified mobile.
			svc.SetReturns(e.sr, func(ctx context.Context, tenant, user uuid.UUID, in shop.RefundInput) (uuid.UUID, error) {
				refundMethod := treasury.MCash
				if payment == "online" {
					refundMethod = treasury.MBank
				}
				v, err := vouchers.Create(ctx, tenant, user, treasury.Payment, &treasury.VoucherInput{
					ClientRequestID: &in.ClientRequestID, Date: in.Date, PartyID: in.PartyID,
					Lines: []treasury.LineInput{{Method: refundMethod, CashAccountID: &in.AccountID, Amount: in.Amount, Reference: in.Reference}},
				})
				if err != nil {
					return uuid.Nil, err
				}
				return v.ID, nil
			})
			otp := &journeyOTP{}
			svc.SetOTPSender(otp)
			_, err = svc.RequestOTP(e.ctx, subdomain, mobile)
			must(err)
			token, _, err := svc.CreateCustomerSession(e.ctx, subdomain, mobile, otp.code)
			must(err)
			profile, err := svc.CustomerProfile(e.ctx, subdomain, token)
			must(err)
			input := shop.OrderInput{ClientRequestID: uuid.New(), CustomerName: "مشتری آزمون", Mobile: mobile, VerifiedMobile: profile.Mobile,
				City: "تهران", Address: "نشانی آزمون", PaymentMethod: payment, Lines: []shop.OrderLineInput{{VariantID: e.g1, Quantity: dec("2")}}}
			expectedTotal := dec("2400")
			if scenario.partial {
				_, err := svc.SaveCoupon(e.ctx, e.tn, shop.Coupon{Code: "PARTIAL101", Title: "تخفیف آزمون", Kind: "fixed", Value: dec("101"), MinimumSubtotal: dec("1000"), PerCustomerLimit: 1, IsActive: true})
				must(err)
				input.CouponCode = "PARTIAL101"
				expectedTotal = dec("2299")
				quote, err := svc.QuoteOrder(e.ctx, subdomain, token, input)
				must(err)
				if !quote.Total.Equal(expectedTotal) {
					t.Fatalf("quote amount %s", quote.Total)
				}
			}
			order, err := svc.PlaceOrder(e.ctx, subdomain, input)
			must(err)
			if !order.Total.Equal(expectedTotal) {
				t.Fatalf("server price mismatch: %s", order.Total)
			}
			repeated, err := svc.PlaceOrder(e.ctx, subdomain, input)
			must(err)
			if repeated.ID != order.ID {
				t.Fatal("checkout retry created a second order")
			}
			cards, _, err := svc.Catalog(e.ctx, subdomain, shop.CatalogQuery{})
			must(err)
			if len(cards) != 2 || !e.stock(e.g1, e.w1).Equal(dec("10")) {
				t.Fatal("checkout changed physical stock")
			}
			var available string
			for _, card := range cards {
				if card.Code == "G1" {
					available = card.Available.String()
				}
			}
			if available != "8" {
				t.Fatalf("reservation mismatch: %s", available)
			}
			tooMany := input
			tooMany.ClientRequestID = uuid.New()
			tooMany.Lines = []shop.OrderLineInput{{VariantID: e.g1, Quantity: dec("9")}}
			if _, err := svc.PlaceOrder(e.ctx, subdomain, tooMany); code(err) != "ORDER_STOCK" {
				t.Fatalf("overselling was not rejected: %v", err)
			}
			if payment == "online" {
				exec(`INSERT INTO payment_transactions(tenant_id,order_id,provider,status,amount) VALUES($1,$2,'local-test','succeeded',$3)`, e.tn, order.ID, expectedTotal)
				_, err = svc.MarkPaid(e.ctx, e.tn, order.ID, "local-provider-verification")
				must(err)
				_, err = svc.MarkPaid(e.ctx, e.tn, order.ID, "local-provider-verification")
				must(err)
			}
			_, err = svc.SetStatus(e.ctx, e.tn, e.user, order.ID, "shipped")
			must(err)
			fulfilled, err := svc.Track(e.ctx, subdomain, order.OrderNumber, mobile)
			must(err)
			if !scenario.unpaid {
				fulfilled, err = svc.SetStatus(e.ctx, e.tn, e.user, order.ID, "delivered")
				must(err)
			}
			if fulfilled.InvoiceID == nil || (!scenario.unpaid && fulfilled.ReceiptID == nil) || !e.stock(e.g1, e.w1).Equal(dec("8")) {
				t.Fatal("fulfillment links or stock are incorrect")
			}
			if scenario.partial {
				invalid := input
				invalid.ClientRequestID = uuid.New()
				_, err = svc.PlaceOrder(e.ctx, subdomain, invalid)
				if code(err) != "COUPON_LIMIT" {
					t.Fatalf("coupon customer quota not enforced: %v", err)
				}
				var invoiceAmount string
				must(e.db.QueryRow(e.ctx, `SELECT final_amount::text FROM sale_invoices WHERE id=$1`, *fulfilled.InvoiceID).Scan(&invoiceAmount))
				if !dec(invoiceAmount).Equal(expectedTotal) {
					t.Fatalf("invoice differs from order: %s", invoiceAmount)
				}
				totalRefund := dec("0")
				for attempt := 0; attempt < 2; attempt++ {
					request, err := svc.CreateCustomerReturnRequest(e.ctx, subdomain, token, order.ID, "بخشی از کالای سفارش نیاز به مرجوعی دارد", []shop.CustomerReturnLine{{VariantID: e.g1, Quantity: dec("1")}})
					must(err)
					approved, err := svc.ReviewReturnRequest(e.ctx, e.tn, e.user, request.ID, true, "تأیید مرجوعی جزئی")
					must(err)
					if approved.ReturnID == nil || approved.Status != "approved" {
						t.Fatal("partial return not linked")
					}
					totalRefund = totalRefund.Add(approved.RefundAmount)
					if scenario.unpaid && attempt == 0 {
						if !approved.RefundAmount.IsZero() {
							t.Fatal("uncollected COD order created refundable cash")
						}
						if _, err := svc.ConfirmRequestRefund(e.ctx, e.tn, e.user, request.ID, ""); code(err) != "RETURN_REFUND_STATE" {
							t.Fatalf("cash refund allowed before collection: %v", err)
						}
						collected, err := svc.SetStatus(e.ctx, e.tn, e.user, order.ID, "delivered")
						must(err)
						var receiptAmount string
						must(e.db.QueryRow(e.ctx, `SELECT total_amount::text FROM treasury_vouchers WHERE id=$1`, *collected.ReceiptID).Scan(&receiptAmount))
						if receiptAmount != "1150.00" && !dec(receiptAmount).Equal(dec("1150")) {
							t.Fatalf("COD collection includes already returned goods: %s", receiptAmount)
						}
					} else {
						refund, err := svc.ConfirmRequestRefund(e.ctx, e.tn, e.user, request.ID, "partial-refund-reference")
						must(err)
						repeated, err := svc.ConfirmRequestRefund(e.ctx, e.tn, e.user, request.ID, "partial-refund-reference")
						must(err)
						if refund.RefundID == nil || repeated.RefundID == nil || *refund.RefundID != *repeated.RefundID {
							t.Fatal("partial refund replay created duplicate")
						}
					}

					if attempt == 0 && payment == "online" {
						var paymentStatus string
						must(e.db.QueryRow(e.ctx, `SELECT status FROM payment_transactions WHERE order_id=$1`, order.ID).Scan(&paymentStatus))
						if paymentStatus != "succeeded" {
							t.Fatal("partial return marked the whole gateway transaction refunded")
						}
					}
					if attempt == 0 {
						tracked, err := svc.Track(e.ctx, subdomain, order.OrderNumber, mobile)
						must(err)
						if tracked.Status != "delivered" || !e.stock(e.g1, e.w1).Equal(dec("9")) {
							t.Fatal("partial return changed the whole order status or wrong stock")
						}
						// Simulate process loss after durable side effects; recovery must
						// attach existing documents rather than duplicate stock/refunds.
						exec(`UPDATE storefront_return_requests SET status='processing',refund_id=NULL WHERE id=$1`, request.ID)
						must(shop.NewReconciler(svc, 0).RunOnce(e.ctx, 100))
					}
				}
				tracked, err := svc.Track(e.ctx, subdomain, order.OrderNumber, mobile)
				must(err)
				if payment == "online" {
					var paymentStatus string
					must(e.db.QueryRow(e.ctx, `SELECT status FROM payment_transactions WHERE order_id=$1`, order.ID).Scan(&paymentStatus))
					if paymentStatus != "refunded" {
						t.Fatal("fully settled return not linked to payment audit status")
					}
				}
				if tracked.Status != "refunded" || !tracked.RefundAmount.Equal(totalRefund) || (!scenario.unpaid && !totalRefund.Equal(expectedTotal)) || !e.stock(e.g1, e.w1).Equal(dec("10")) {
					t.Fatalf("partial totals mismatch: status=%s total=%s refunded=%s stock=%s", tracked.Status, expectedTotal, totalRefund, e.stock(e.g1, e.w1))
				}
				if e.count(`SELECT COUNT(*) FROM sale_returns WHERE tenant_id=$1`, e.tn) != 2 || e.count(`SELECT COUNT(*) FROM treasury_vouchers WHERE tenant_id=$1`, e.tn) != map[bool]int{false: 3, true: 2}[scenario.unpaid] {
					t.Fatal("partial return/refund documents duplicated")
				}
				if e.count(`SELECT COUNT(*) FROM (SELECT j.id FROM journal_entries j JOIN journal_lines l ON l.entry_id=j.id WHERE j.tenant_id=$1 GROUP BY j.id HAVING SUM(l.debit)<>SUM(l.credit)) unbalanced`, e.tn) != 0 {
					t.Fatal("partial accounting not balanced")
				}
				return
			}

			request, err := svc.CreateCustomerReturnRequest(e.ctx, subdomain, token, order.ID, "کالای تحویل‌شده با سفارش مطابقت ندارد")
			must(err)
			if !e.stock(e.g1, e.w1).Equal(dec("8")) {
				t.Fatal("request alone changed stock")
			}
			approved, err := svc.ReviewReturnRequest(e.ctx, e.tn, e.user, request.ID, true, "تأیید آزمون")
			must(err)
			if approved.Status != "approved" || !e.stock(e.g1, e.w1).Equal(dec("10")) {
				t.Fatal("approved return did not restore stock")
			}
			refunded, err := svc.ConfirmRefund(e.ctx, e.tn, e.user, order.ID, "local-refund-reference")
			must(err)
			again, err := svc.ConfirmRefund(e.ctx, e.tn, e.user, order.ID, "local-refund-reference")
			must(err)
			if refunded.Status != "refunded" || refunded.RefundID == nil || again.RefundID == nil || *refunded.RefundID != *again.RefundID {
				t.Fatal("refund retry was not idempotent")
			}
			if e.count(`SELECT COUNT(*) FROM sale_invoices WHERE tenant_id=$1`, e.tn) != 1 || e.count(`SELECT COUNT(*) FROM sale_returns WHERE tenant_id=$1`, e.tn) != 1 || e.count(`SELECT COUNT(*) FROM treasury_vouchers WHERE tenant_id=$1`, e.tn) != 2 {
				t.Fatal("duplicate financial documents")
			}
			if e.count(`SELECT COUNT(*) FROM (SELECT j.id FROM journal_entries j JOIN journal_lines l ON l.entry_id=j.id WHERE j.tenant_id=$1 GROUP BY j.id HAVING SUM(l.debit)<>SUM(l.credit)) unbalanced`, e.tn) != 0 {
				t.Fatal("unbalanced accounting entry")
			}
		})
	}
}

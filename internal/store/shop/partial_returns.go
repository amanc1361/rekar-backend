package shop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	storereturns "github.com/saas-accounting/backend/internal/store/returns"
	"github.com/shopspring/decimal"
)

type CustomerReturnLine struct {
	VariantID uuid.UUID       `json:"variant_id"`
	Quantity  decimal.Decimal `json:"quantity"`
}

func (s *Service) CustomerReturnable(ctx context.Context, sub, secret string, orderID uuid.UUID) ([]storereturns.ReturnableLine, error) {
	mobile, err := s.customerSession(ctx, sub, secret)
	if err != nil {
		return nil, err
	}
	tenant, _, err := s.shopTenant(ctx, sub)
	if err != nil {
		return nil, err
	}
	o, err := s.order(ctx, tenant, orderID)
	if err != nil {
		return nil, err
	}
	if o.Mobile != mobile {
		return nil, apperror.New("NOT_FOUND", "سفارش یافت نشد", 404)
	}
	if o.InvoiceID == nil || s.returns == nil {
		return nil, rule("RETURN_NOT_ELIGIBLE", "این سفارش قابل مرجوعی نیست")
	}
	out, err := s.returns.Returnable(ctx, tenant, *o.InvoiceID, nil)
	if err != nil {
		return nil, err
	}
	return out.Lines, nil
}
func (s *Service) executeSelectedReturn(ctx context.Context, tenant, user uuid.UUID, request *CustomerReturnRequest) error {
	conn, err := s.db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	key := "shop-return:" + request.OrderID.String()
	if _, err = conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1,0))`, key); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1,0))`, key)
	o, err := s.order(ctx, tenant, request.OrderID)
	if err != nil {
		return err
	}
	if o.InvoiceID == nil || s.returns == nil {
		return rule("RETURN_NOT_ELIGIBLE", "سفارش قابل مرجوعی نیست")
	}
	var returnID uuid.UUID
	var amount decimal.Decimal
	err = conn.QueryRow(ctx, `SELECT id,final_amount FROM sale_returns WHERE tenant_id=$1 AND client_request_id=$2 AND original_invoice_id=$3`, tenant, request.ID, *o.InvoiceID).Scan(&returnID, &amount)
	if errors.Is(err, pgx.ErrNoRows) {
		available, err := s.returns.Returnable(ctx, tenant, *o.InvoiceID, nil)
		if err != nil {
			return err
		}
		selected := map[uuid.UUID]decimal.Decimal{}
		for _, line := range request.Lines {
			selected[line.VariantID] = line.Quantity
		}
		lines := []storereturns.LineInput{}
		for _, line := range available.Lines {
			qty, ok := selected[line.VariantID]
			if !ok {
				continue
			}
			if !qty.IsPositive() || qty.GreaterThan(line.RemainingReturnable) {
				return rule("RETURN_QUANTITY", "مقدار مرجوعی بیشتر از مقدار قابل برگشت است")
			}
			var originalDiscount, usedDiscount decimal.Decimal
			err = conn.QueryRow(ctx, `SELECT l.discount_amount,COALESCE((SELECT SUM(rl.discount_amount) FROM sale_return_lines rl JOIN sale_returns r ON r.id=rl.return_id WHERE rl.original_line_id=l.id AND r.tenant_id=$2),0) FROM sale_invoice_lines l WHERE l.id=$1`, line.OriginalLineID, tenant).Scan(&originalDiscount, &usedDiscount)
			if err != nil {
				return err
			}
			discount := originalDiscount.Mul(qty).Div(line.OriginalQuantity).Round(0)
			if qty.Equal(line.RemainingReturnable) {
				discount = decimal.Max(decimal.Zero, originalDiscount.Sub(usedDiscount))
			}
			lines = append(lines, storereturns.LineInput{OriginalLineID: line.OriginalLineID, Quantity: qty, UnitPrice: line.OriginalUnitPrice, DiscountMode: invoicing.DiscountByAmount, DiscountAmount: discount})
			delete(selected, line.VariantID)
		}
		if len(lines) == 0 || len(selected) > 0 {
			return rule("RETURN_LINES", "اقلام مرجوعی معتبر نیستند")
		}
		var fiscal uuid.UUID
		if err = conn.QueryRow(ctx, `SELECT fiscal_year_id FROM sale_invoices WHERE id=$1 AND tenant_id=$2`, *o.InvoiceID, tenant).Scan(&fiscal); err != nil {
			return err
		}
		ret, err := s.returns.Create(ctx, tenant, user, &storereturns.Input{ClientRequestID: &request.ID, FiscalYearID: fiscal, ReturnDate: time.Now().In(tehran).Format("2006-01-02"), OriginalInvoiceID: *o.InvoiceID, VATEnabled: available.VATEnabled, SendToTaxpayerSystem: available.SendToTaxpayer, Description: request.Reason, Lines: lines})
		if err != nil {
			return err
		}
		returnID, amount = ret.ID, ret.FinalAmount
	} else if err != nil {
		return err
	}
	if request.ReturnID != nil {
		// Preserve the cash eligibility captured when this return was first linked.
		// A later COD collection must not turn a previously unpaid return into cash.
		amount = request.RefundAmount
	} else if o.PaymentMethod == "cod" {
		unpaid := o.ReceiptID == nil
		if !unpaid {
			if err = conn.QueryRow(ctx, `SELECT r.created_at<v.created_at FROM sale_returns r JOIN treasury_vouchers v ON v.id=$2 WHERE r.id=$1`, returnID, *o.ReceiptID).Scan(&unpaid); err != nil {
				return err
			}
		}
		if unpaid {
			amount = decimal.Zero
		}
	}
	_, err = conn.Exec(ctx, `UPDATE storefront_return_requests SET return_id=$3,refund_amount=$4 WHERE tenant_id=$1 AND id=$2`, tenant, request.ID, returnID, amount)
	if err != nil {
		return err
	}
	return s.refreshReturnTotals(ctx, tenant, o.ID)
}
func (s *Service) refreshReturnTotals(ctx context.Context, tenant, order uuid.UUID) error {
	// A partial return leaves fulfillment status intact. Only all returned goods
	// and all settled refunds can change the whole order to returned/refunded.
	_, err := s.db.Exec(ctx, `WITH totals AS (
 SELECT COALESCE(SUM(refund_amount),0) amount,COALESCE(SUM(refund_amount) FILTER(WHERE refund_id IS NOT NULL),0) settled,COUNT(*) n,
 (array_agg(return_id))[1] return_id,(array_agg(refund_id))[1] refund_id
 FROM storefront_return_requests WHERE tenant_id=$1 AND order_id=$2 AND return_id IS NOT NULL), complete AS (
 SELECT NOT EXISTS(SELECT 1 FROM sale_invoice_lines l WHERE l.invoice_id=(SELECT invoice_id FROM shop_orders WHERE tenant_id=$1 AND id=$2) AND l.line_type='goods'
 AND l.quantity>COALESCE((SELECT SUM(rl.quantity) FROM sale_return_lines rl JOIN sale_returns r ON r.id=rl.return_id WHERE rl.original_line_id=l.id AND r.tenant_id=$1),0)) all_goods)
 UPDATE shop_orders o SET refund_amount=t.amount,refund_status=CASE WHEN t.amount>t.settled THEN 'pending' WHEN t.amount>0 THEN 'completed' ELSE 'none' END,
 return_id=CASE WHEN c.all_goods AND t.n=1 THEN t.return_id ELSE o.return_id END,
 refund_id=CASE WHEN c.all_goods AND t.n=1 THEN t.refund_id ELSE o.refund_id END,
 status=CASE WHEN c.all_goods THEN CASE WHEN t.amount>0 AND t.amount=t.settled THEN 'refunded' ELSE 'returned' END ELSE o.status END,updated_at=NOW()
 FROM totals t,complete c WHERE o.tenant_id=$1 AND o.id=$2 AND t.n>0`, tenant, order)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `UPDATE payment_transactions p SET status='refunded',version=version+1 FROM shop_orders o WHERE o.id=$2 AND o.tenant_id=$1 AND o.status='refunded' AND p.order_id=o.id AND p.tenant_id=o.tenant_id AND p.status='succeeded'`, tenant, order)
	return err
}
func (s *Service) ConfirmRequestRefund(ctx context.Context, tenant, user, id uuid.UUID, reference string) (*CustomerReturnRequest, error) {
	conn, err := s.db.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Release()
	key := "shop-request-refund:" + id.String()
	if _, err = conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1,0))`, key); err != nil {
		return nil, err
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1,0))`, key)
	req, err := scanCustomerReturn(conn.QueryRow(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.tenant_id=$1 AND r.id=$2`, tenant, id))
	if err != nil {
		return nil, err
	}
	if req.RefundID != nil {
		return req, nil
	}
	if req.Status != "approved" || req.ReturnID == nil || !req.RefundAmount.IsPositive() || s.refund == nil {
		return nil, rule("RETURN_REFUND_STATE", "مرجوعی آماده ثبت بازپرداخت نیست")
	}
	o, err := s.order(ctx, tenant, req.OrderID)
	if err != nil {
		return nil, err
	}
	if o.PartyID == nil {
		return nil, rule("ORDER_REFUND_PARTY", "طرف حساب سفارش مشخص نیست")
	}
	reference = strings.TrimSpace(reference)
	if len([]rune(reference)) > 150 || (o.PaymentMethod == "online" && reference == "") {
		return nil, rule("ORDER_REFUND_REFERENCE", "شماره پیگیری بانکی معتبر را وارد کنید")
	}
	st, err := s.Settings(ctx, tenant)
	if err != nil {
		return nil, err
	}
	account := st.BankAccountID
	if o.PaymentMethod == "cod" {
		account = st.CODCashAccountID
	}
	if account == nil {
		return nil, rule("ORDER_REFUND_ACCOUNT", "حساب بازپرداخت تنظیم نشده است")
	}
	requestID := uuid.NewSHA1(id, []byte("shop-request-refund"))
	if o.ReturnID != nil && *o.ReturnID == *req.ReturnID {
		requestID = uuid.NewSHA1(o.ID, []byte("shop-refund"))
	}
	refundID, err := s.refund(ctx, tenant, user, RefundInput{ClientRequestID: requestID, Date: time.Now().In(tehran).Format("2006-01-02"), PartyID: *o.PartyID, AccountID: *account, Amount: req.RefundAmount, Reference: reference, Description: "بازپرداخت مرجوعی سفارش"})
	if err != nil {
		return nil, err
	}
	_, err = conn.Exec(ctx, `UPDATE storefront_return_requests SET refund_id=$3,refund_reference=$4 WHERE tenant_id=$1 AND id=$2 AND refund_id IS NULL`, tenant, id, refundID, reference)
	if err != nil {
		return nil, err
	}
	if err = s.refreshReturnTotals(ctx, tenant, o.ID); err != nil {
		return nil, err
	}
	return scanCustomerReturn(conn.QueryRow(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.id=$1`, id))
}
func (s *Service) reconcileSelectedReturns(ctx context.Context, limit int) error {
	rows, err := s.db.Query(ctx, `SELECT r.id,r.tenant_id,r.reviewed_by FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id
 WHERE jsonb_array_length(r.lines)>0 AND ((r.status='processing' AND r.reviewed_by IS NOT NULL) OR (r.status='approved' AND r.return_id IS NOT NULL)) ORDER BY r.updated_at LIMIT $1`, limit)
	if err != nil {
		return err
	}
	type item struct{ id, tenant, user uuid.UUID }
	var items []item
	for rows.Next() {
		var x item
		if err := rows.Scan(&x.id, &x.tenant, &x.user); err != nil {
			rows.Close()
			return err
		}
		items = append(items, x)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, x := range items {
		req, err := scanCustomerReturn(s.db.QueryRow(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.id=$1`, x.id))
		if err != nil {
			return err
		}
		if req.Status == "processing" {
			if err = s.executeSelectedReturn(ctx, x.tenant, x.user, req); err != nil {
				return err
			}
			if _, err = s.db.Exec(ctx, `UPDATE storefront_return_requests SET status='approved',reviewed_at=NOW() WHERE id=$1 AND status='processing'`, x.id); err != nil {
				return err
			}
		}
		// Repair a treasury commit followed by a lost request/order update.
		requestID := uuid.NewSHA1(x.id, []byte("shop-request-refund"))
		_, err = s.db.Exec(ctx, `UPDATE storefront_return_requests r SET refund_id=v.id FROM treasury_vouchers v WHERE r.id=$1 AND r.refund_id IS NULL AND v.tenant_id=r.tenant_id AND (v.client_request_id=$2 OR (v.client_request_id=$3 AND EXISTS(SELECT 1 FROM shop_orders o WHERE o.id=r.order_id AND o.return_id=r.return_id))) AND v.kind='payment' AND v.status='posted'`, x.id, requestID, uuid.NewSHA1(req.OrderID, []byte("shop-refund")))
		if err != nil {
			return err
		}
		if err = s.refreshReturnTotals(ctx, x.tenant, req.OrderID); err != nil {
			return err
		}
		if _, err = s.db.Exec(ctx, `UPDATE storefront_return_requests SET updated_at=NOW() WHERE id=$1`, x.id); err != nil {
			return err
		}
	}
	return nil
}
func decodeReturnLines(raw []byte) ([]CustomerReturnLine, error) {
	var lines []CustomerReturnLine
	err := json.Unmarshal(raw, &lines)
	if lines == nil {
		lines = []CustomerReturnLine{}
	}
	return lines, err
}

package container

// اتصال سفارش‌های فروشگاه آنلاین (store/shop) به ماژول پرداخت (رابط OrderSource)

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	paymentuc "github.com/saas-accounting/backend/internal/payment/usecase"
	"github.com/saas-accounting/backend/internal/store/shop"
)

type shopPayments struct{ svc *shop.Service }

func (a shopPayments) PayableOrder(ctx context.Context, tenantID, orderID uuid.UUID) (*paymentuc.PayableOrder, error) {
	o, err := a.svc.Order(ctx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	return &paymentuc.PayableOrder{ID: o.ID, Number: fmt.Sprint(o.OrderNumber), Amount: o.Total, Mobile: o.Mobile, Email: o.Email, Status: o.Status,
		Payable: o.PaymentMethod == "online" && o.Status == "pending_payment", Paid: o.PaidAt != nil}, nil
}

func (a shopPayments) MarkPaid(ctx context.Context, tenantID, orderID uuid.UUID, reference string) error {
	_, err := a.svc.MarkPaid(ctx, tenantID, orderID, reference)
	return err
}

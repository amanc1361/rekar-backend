package pos

// برگشت از فروش در صندوق: سند برگشت از فروش استاندارد فروشگاه (کالا به انبار، ثبت سند با موتور ثبت) + قبض پرداخت
// نقدی خزانه‌داری از حساب نقد صندوق (استرداد وجه)؛ بدون استرداد، مبلغ بستانکار حساب مشتری می‌ماند.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	storereturns "github.com/saas-accounting/backend/internal/store/returns"
)

// ReturnManager — برگشت از فروش فروشگاه (storereturns.Manager نوع فروش)
type ReturnManager interface {
	Returnable(ctx context.Context, tenantID, invoiceID uuid.UUID, exclude *uuid.UUID) (*storereturns.Returnable, error)
	Create(ctx context.Context, tenantID, userID uuid.UUID, in *storereturns.Input) (*storereturns.Return, error)
}

// RefundInput — قبض پرداخت نقدی خزانه‌داری (استرداد وجه به مشتری)
type RefundInput struct {
	ClientRequestID uuid.UUID
	Date            string
	PartyID         uuid.UUID
	CashAccountID   uuid.UUID
	Amount          decimal.Decimal
	Description     string
}

type RefundFunc func(ctx context.Context, tenantID, userID uuid.UUID, in RefundInput) (uuid.UUID, error)

// SetReturns — اتصال برگشت از فروش و استرداد وجه (container)
func (s *Service) SetReturns(m ReturnManager, refund RefundFunc) { s.returns, s.refund = m, refund }

// Returnable — فاکتور فروش با شماره (تازه‌ترین) و ردیف‌های قابل برگشت
func (s *Service) Returnable(ctx context.Context, tenantID uuid.UUID, number int64) (*storereturns.Returnable, error) {
	if s.returns == nil {
		return nil, rule("POS_RETURNS", "برگشت از فروش در صندوق فعال نیست")
	}
	var id uuid.UUID
	// فقط فاکتورهای فروخته‌شده در صندوق (برگشت فاکتورهای عادی از بخش برگشت فروشگاه با مجوزهای خودش)
	err := s.db.QueryRow(ctx, `SELECT si.id FROM sale_invoices si
	      WHERE si.tenant_id = $1 AND si.invoice_number = $2
	        AND EXISTS (SELECT 1 FROM register_sales rs WHERE rs.tenant_id = si.tenant_id AND rs.invoice_id = si.id AND rs.status = 'completed')
	      ORDER BY si.invoice_date DESC, si.created_at DESC LIMIT 1`, tenantID, number).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "فاکتور فروش صندوق با این شماره یافت نشد (برگشت فاکتورهای عادی از بخش برگشت از فروش)", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.returns.Returnable(ctx, tenantID, id, nil)
}

type ReturnLine struct {
	OriginalLineID uuid.UUID       `json:"original_line_id"`
	Quantity       decimal.Decimal `json:"quantity"`
}

type ReturnInput struct {
	ShiftID         uuid.UUID    `json:"shift_id"`
	ClientRequestID uuid.UUID    `json:"client_request_id"`
	InvoiceID       uuid.UUID    `json:"invoice_id"`
	Lines           []ReturnLine `json:"lines"`
	RefundCash      bool         `json:"refund_cash"` // استرداد نقدی از صندوق (وگرنه بستانکار حساب مشتری)
	Note            string       `json:"note"`
}

type ReturnResult struct {
	ID           uuid.UUID       `json:"id"`
	ReturnID     uuid.UUID       `json:"return_id"`
	ReturnNumber int64           `json:"return_number"`
	PaymentID    *uuid.UUID      `json:"payment_id"`
	Total        decimal.Decimal `json:"total"`
	RefundCash   decimal.Decimal `json:"refund_cash"`
}

// Return — گام‌های تکرارپذیر: ثبت ← سند برگشت (ClientRequestID) ← قبض استرداد (شناسه‌ی مشتق) ← تکمیل
func (s *Service) Return(ctx context.Context, tenantID, userID uuid.UUID, in ReturnInput) (*ReturnResult, error) {
	if s.returns == nil || s.refund == nil {
		return nil, rule("POS_RETURNS", "برگشت از فروش در صندوق فعال نیست")
	}
	if in.ClientRequestID == uuid.Nil || len(in.Lines) == 0 {
		return nil, rule("POS_RETURN_INPUT", "ردیف‌های برگشتی را انتخاب کنید")
	}
	if len([]rune(strings.TrimSpace(in.Note))) < 3 {
		return nil, rule("POS_RETURN_REASON", "دلیل برگشت را بنویسید")
	}
	var fromRegister bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM register_sales WHERE tenant_id = $1 AND invoice_id = $2 AND status = 'completed')`,
		tenantID, in.InvoiceID).Scan(&fromRegister); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if !fromRegister {
		return nil, rule("POS_RETURN_NOT_REGISTER", "فقط فاکتورهای فروخته‌شده در صندوق از صندوق برگشت می‌خورند")
	}
	x, err := s.shift(ctx, tenantID, in.ShiftID)
	if err != nil {
		return nil, err
	}
	if x.Status != "open" {
		return nil, rule("SHIFT_CLOSED", "شیفت بسته است")
	}
	reg, err := s.register(ctx, tenantID, x.RegisterID)
	if err != nil {
		return nil, err
	}
	// تکرار: برگشت کامل‌شده ← همان نتیجه
	var status string
	var retID, payID *uuid.UUID
	var total, refund decimal.Decimal
	err = s.db.QueryRow(ctx, `SELECT status, return_id, payment_id, total, refund_cash FROM register_returns WHERE tenant_id = $1 AND id = $2`, tenantID, in.ClientRequestID).
		Scan(&status, &retID, &payID, &total, &refund)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := s.db.Exec(ctx, `INSERT INTO register_returns (id, tenant_id, shift_id, invoice_id, created_by) VALUES ($1, $2, $3, $4, $5) ON CONFLICT (id) DO NOTHING`,
			in.ClientRequestID, tenantID, in.ShiftID, in.InvoiceID, userID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	today := time.Now().In(s.tz).Format("2006-01-02")
	// گام ۱: سند برگشت از فروش با قیمت و درصد تخفیف ردیف اصلی
	var ret *storereturns.Return
	if retID == nil {
		rb, err := s.returns.Returnable(ctx, tenantID, in.InvoiceID, nil)
		if err != nil {
			return nil, err
		}
		lines := make([]storereturns.LineInput, 0, len(in.Lines))
		for _, l := range in.Lines {
			if !l.Quantity.IsPositive() {
				continue
			}
			var src *storereturns.ReturnableLine
			for i := range rb.Lines {
				if rb.Lines[i].OriginalLineID == l.OriginalLineID {
					src = &rb.Lines[i]
				}
			}
			if src == nil {
				return nil, rule("POS_RETURN_LINE", "ردیف برگشتی متعلق به این فاکتور نیست")
			}
			if l.Quantity.GreaterThan(src.RemainingReturnable) {
				return nil, rule("POS_RETURN_QTY", "مقدار برگشتی «"+src.ItemName+"» از مقدار قابل برگشت بیشتر است")
			}
			lines = append(lines, storereturns.LineInput{OriginalLineID: l.OriginalLineID, Quantity: l.Quantity, UnitPrice: src.OriginalUnitPrice,
				DiscountMode: invoicing.DiscountByPercent, DiscountPercent: src.OriginalDiscountRate})
		}
		if len(lines) == 0 {
			return nil, rule("POS_RETURN_INPUT", "ردیف‌های برگشتی را انتخاب کنید")
		}
		if in.RefundCash {
			est := decimal.Zero
			for _, l := range lines {
				est = est.Add(l.Quantity.Mul(l.UnitPrice).Mul(hundred.Sub(l.DiscountPercent)).Div(hundred))
			}
			var final, net decimal.Decimal
			if s.db.QueryRow(ctx, `SELECT final_amount, lines_net_total FROM sale_invoices WHERE id = $1`, in.InvoiceID).Scan(&final, &net) == nil && net.IsPositive() {
				est = est.Mul(final).Div(net)
			}
			if err := s.refundFits(ctx, tenantID, in.ShiftID, est.Round(0)); err != nil {
				return nil, err
			}
		}
		var fy uuid.UUID
		if err := s.db.QueryRow(ctx, `SELECT id FROM fiscal_years WHERE tenant_id = $1 AND status = 'open' AND $2::date BETWEEN start_date AND end_date
		      ORDER BY start_date DESC LIMIT 1`, tenantID, today).Scan(&fy); err != nil {
			return nil, rule("POS_FISCAL_YEAR", "دوره‌ی مالی باز برای امروز وجود ندارد")
		}
		req := in.ClientRequestID
		ret, err = s.returns.Create(ctx, tenantID, userID, &storereturns.Input{ClientRequestID: &req, FiscalYearID: fy, ReturnDate: today,
			OriginalInvoiceID: in.InvoiceID, VATEnabled: rb.VATEnabled, SendToTaxpayerSystem: rb.SendToTaxpayer,
			Description: "برگشت در صندوق " + reg.Name + " " + in.Note, Lines: lines})
		if err != nil {
			return nil, err
		}
		total = ret.FinalAmount
		if in.RefundCash {
			refund = total
		}
		if _, err := s.db.Exec(ctx, `UPDATE register_returns SET return_id = $2, total = $3, refund_cash = $4 WHERE id = $1`, in.ClientRequestID, ret.ID, total, refund); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		retID = &ret.ID
	}
	// گام ۲: استرداد نقدی از صندوق
	if refund.IsPositive() && payID == nil {
		if err := s.refundFits(ctx, tenantID, in.ShiftID, refund); err != nil {
			return nil, err
		}
		var party uuid.UUID
		if err := s.db.QueryRow(ctx, `SELECT party_id FROM sale_invoices WHERE id = $1`, in.InvoiceID).Scan(&party); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		pid, err := s.refund(ctx, tenantID, userID, RefundInput{ClientRequestID: uuid.NewSHA1(in.ClientRequestID, []byte("pos-refund")), Date: today,
			PartyID: party, CashAccountID: reg.CashAccountID, Amount: refund, Description: "استرداد وجه برگشت از فروش — صندوق " + reg.Name})
		if err != nil {
			return nil, err
		}
		payID = &pid
	}
	if _, err := s.db.Exec(ctx, `UPDATE register_returns SET payment_id = $2, status = 'completed' WHERE id = $1`, in.ClientRequestID, payID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	out := &ReturnResult{ID: in.ClientRequestID, ReturnID: *retID, PaymentID: payID, Total: total, RefundCash: refund}
	_ = s.db.QueryRow(ctx, `SELECT return_number FROM sale_returns WHERE id = $1`, *retID).Scan(&out.ReturnNumber)
	return out, nil
}

// refundFits — استرداد نقدی حداکثر به اندازه‌ی نقد موجود شیفت (موجودی اول + نقد خالص فروش − استردادهای قبلی)
func (s *Service) refundFits(ctx context.Context, tenantID, shiftID uuid.UUID, amount decimal.Decimal) error {
	rep, err := s.Report(ctx, tenantID, shiftID)
	if err != nil {
		return err
	}
	if amount.GreaterThan(rep.ExpectedCash) {
		return rule("POS_REFUND_CASH", fmt.Sprintf("نقد صندوق (%s) برای استرداد %s کافی نیست؛ بدون استرداد نقدی ثبت کنید (بستانکار مشتری)",
			rep.ExpectedCash.StringFixed(0), amount.StringFixed(0)))
	}
	return nil
}

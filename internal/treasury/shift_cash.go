package treasury

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// The shift row serializes cash creation/cancellation with closing. The ledger
// posting, voucher and shift link share this caller-owned transaction.
func prepareShiftCash(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *VoucherInput) (decimal.Decimal, uuid.UUID, error) {
	amount := decimal.Zero
	if in.RegisterShiftID == nil {
		return amount, uuid.Nil, nil
	}
	var account, cashier uuid.UUID
	var status string
	err := tx.QueryRow(ctx, `SELECT r.cash_account_id, s.user_id, s.status
		FROM register_shifts s JOIN cash_registers r ON r.id=s.register_id AND r.tenant_id=s.tenant_id
		WHERE s.id=$1 AND s.tenant_id=$2 FOR UPDATE OF s`, *in.RegisterShiftID, tenantID).Scan(&account, &cashier, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return amount, account, ruleErr("TREASURY_SHIFT_INVALID", "شیفت صندوق در این شرکت یافت نشد")
	}
	if err != nil {
		return amount, account, err
	}
	if status != "open" {
		return amount, account, conflict("TREASURY_SHIFT_CLOSED", "شیفت بسته شده است؛ قبض جدید را به این شیفت متصل نکنید")
	}
	if cashier != userID && !in.ManageShift {
		return amount, account, ruleErr("TREASURY_SHIFT_CASHIER", "اتصال قبض به شیفت کاربر دیگر به مجوز مدیریت صندوق نیاز دارد")
	}
	tz, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		tz = time.FixedZone("IRST", 3*3600+1800)
	}
	if in.Date != time.Now().In(tz).Format("2006-01-02") {
		return amount, account, ruleErr("TREASURY_SHIFT_DATE", "قبض مرتبط با شیفت باز باید به تاریخ امروز ثبت شود")
	}
	for _, line := range in.Lines {
		if line.Method != MCash {
			continue
		}
		if line.CashAccountID == nil || *line.CashAccountID != account {
			return amount, account, ruleErr("TREASURY_SHIFT_ACCOUNT", "حساب همه ردیف‌های نقدی باید همان حساب نقدی صندوق این شیفت باشد")
		}
		if !line.Amount.Equal(line.Amount.Round(2)) {
			return amount, account, ruleErr("TREASURY_SHIFT_PRECISION", "مبلغ نقدی حداکثر دو رقم اعشار دارد")
		}
		amount = amount.Add(line.Amount)
	}
	if !amount.IsPositive() {
		return amount, account, ruleErr("TREASURY_SHIFT_CASH_REQUIRED", "برای ارتباط با کشوی شیفت، حداقل یک ردیف نقدی لازم است")
	}
	return amount, account, nil
}

func lockLinkedShiftForCancel(ctx context.Context, tx pgx.Tx, tenantID, voucherID uuid.UUID) error {
	var status string
	err := tx.QueryRow(ctx, `SELECT s.status FROM treasury_shift_cash c
		JOIN register_shifts s ON s.id=c.shift_id AND s.tenant_id=c.tenant_id
		WHERE c.voucher_id=$1 AND c.tenant_id=$2 FOR UPDATE OF s`, voucherID, tenantID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != "open" {
		return conflict("TREASURY_SHIFT_CLOSED", "شیفت این قبض بسته شده است؛ برای حفظ گزارش پایان شیفت، ابطال این قبض ممکن نیست")
	}
	return nil
}

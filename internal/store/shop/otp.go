package shop

// تأیید موبایل با کد پیامکی پیش از سفارش «پرداخت در محل»؛ سقف سفارش باز برای هر موبایل.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// OTPSender — ارسال کد یکبارمصرف (pkg/sms.Sender)
type OTPSender interface {
	SendOTP(ctx context.Context, mobile, code string) error
}

const (
	otpTTL         = 10 * time.Minute
	otpMaxAttempts = 5
	otpPerWindow   = 3 // حداکثر کد برای هر موبایل در هر ۱۰ دقیقه
	maxOpenOrders  = 3 // سقف سفارش باز (فاکتورنشده) هر موبایل
)

func (s *Service) SetOTPSender(o OTPSender) { s.otp = o }

func hashCode(tenantID uuid.UUID, mobile, code string) string {
	h := sha256.Sum256([]byte(tenantID.String() + "|" + mobile + "|" + code))
	return hex.EncodeToString(h[:])
}

// RequestOTP — ارسال کد ۵ رقمی به موبایل (حداکثر ۳ بار در ۱۰ دقیقه برای هر موبایل)
func (s *Service) RequestOTP(ctx context.Context, subdomain, mobile string) (int, error) {
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return 0, err
	}
	mobile = normMobile(mobile)
	if !mobileRe.MatchString(mobile) {
		return 0, rule("ORDER_MOBILE", "شماره‌ی موبایل معتبر نیست (مثل ۰۹۱۲۳۴۵۶۷۸۹)")
	}
	if s.otp == nil {
		return 0, rule("SHOP_OTP", "ارسال پیامک برای این فروشگاه فعال نیست")
	}
	var recent int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM shop_otps WHERE tenant_id = $1 AND mobile = $2 AND created_at > NOW() - $3::interval`,
		tenantID, mobile, fmt.Sprintf("%d seconds", int(otpTTL.Seconds()))).Scan(&recent); err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	if recent >= otpPerWindow {
		return 0, apperror.New("TOO_MANY_REQUESTS", "تعداد درخواست کد برای این موبایل زیاد است؛ چند دقیقه بعد تلاش کنید", 429)
	}
	n, err := rand.Int(rand.Reader, big.NewInt(90000))
	if err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	code := fmt.Sprintf("%05d", 10000+n.Int64())
	if _, err := s.db.Exec(ctx, `INSERT INTO shop_otps (tenant_id, mobile, code_hash, expires_at) VALUES ($1, $2, $3, $4)`,
		tenantID, mobile, hashCode(tenantID, mobile, code), time.Now().Add(otpTTL)); err != nil {
		return 0, apperror.ErrInternal.Wrap(err)
	}
	if err := s.otp.SendOTP(ctx, mobile, code); err != nil {
		return 0, apperror.New("SMS_FAILED", "ارسال پیامک ممکن نشد؛ دوباره تلاش کنید", 502)
	}
	return int(otpTTL.Seconds()), nil
}

// consumeOTP — آخرین کد معتبر موبایل؛ اشتباه ← شمارش تلاش (بیرون از تراکنش، بدون قفل ردیف)، درست ← مصرف یک‌باره در تراکنش ثبت سفارش
func (s *Service) consumeOTP(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, mobile, code string) error {
	var id uuid.UUID
	var hash string
	var attempts int
	err := tx.QueryRow(ctx, `SELECT id, code_hash, attempts FROM shop_otps WHERE tenant_id = $1 AND mobile = $2 AND used_at IS NULL AND expires_at > NOW()
	      ORDER BY created_at DESC LIMIT 1`, tenantID, mobile).Scan(&id, &hash, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return rule("ORDER_OTP", "کد تأیید منقضی شده یا ارسال نشده است؛ کد جدید بگیرید")
	}
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if attempts >= otpMaxAttempts {
		return rule("ORDER_OTP", "تعداد تلاش‌ها زیاد بود؛ کد جدید بگیرید")
	}
	if hashCode(tenantID, mobile, normMobile(code)) != hash {
		// شمارش تلاش بیرون از تراکنش سفارش (تراکنش با خطا برمی‌گردد)
		_, _ = s.db.Exec(ctx, `UPDATE shop_otps SET attempts = attempts + 1 WHERE id = $1`, id)
		return rule("ORDER_OTP", "کد تأیید درست نیست")
	}
	// مصرف یک‌باره: اگر هم‌زمان مصرف شده باشد، ردیفی به‌روز نمی‌شود
	tag, err := tx.Exec(ctx, `UPDATE shop_otps SET used_at = NOW() WHERE id = $1 AND used_at IS NULL`, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if tag.RowsAffected() != 1 {
		return rule("ORDER_OTP", "این کد قبلاً استفاده شده است؛ کد جدید بگیرید")
	}
	return nil
}

// checkOpenOrders — سقف سفارش باز (فاکتورنشده و منقضی‌نشده) برای هر موبایل
func (s *Service) checkOpenOrders(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, mobile string) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM shop_orders WHERE tenant_id = $1 AND mobile = $2 AND invoice_id IS NULL
	      AND status IN ('pending_payment', 'paid', 'processing') AND (status <> 'pending_payment' OR expires_at IS NULL OR expires_at > NOW())`,
		tenantID, mobile).Scan(&n); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if n >= maxOpenOrders {
		return rule("ORDER_OPEN_LIMIT", "برای این شماره چند سفارش باز ثبت شده است؛ پس از پردازش آن‌ها دوباره سفارش دهید")
	}
	return nil
}

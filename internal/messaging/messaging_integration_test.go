package messaging_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/messaging"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return "OTHER:" + err.Error()
	}
	return ""
}

func TestTenantMessaging(t *testing.T) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	t.Setenv("REKAR_ENCRYPTION_KEY", "test-key-"+uuid.NewString())
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	defer db.Close()
	var user, tn uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user)
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('پیام', $1, $2) RETURNING id`, "ms"+uuid.NewString()[:8], user).Scan(&tn); err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec(ctx, `UPDATE tenants SET sms_source = 'own' WHERE id = $1`, tn) // provider خود شرکت
	svc := messaging.NewService(db, nil)

	if s, err := svc.Get(ctx, tn); err != nil || s.SMSEnabled || s.EmailEnabled {
		t.Fatalf("پیش‌فرض: خاموش %v %+v", err, s)
	}
	in := &messaging.Input{Settings: messaging.Settings{SMSEnabled: true, SMSProvider: "kavenegar", SMSSender: "10004346"}}
	if _, err := svc.Save(ctx, tn, user, in); code(err) != "SMS_INCOMPLETE" {
		t.Errorf("فعال‌سازی بی‌کلید: %v", err)
	}
	in.SMSSecret = "SECRET-API-KEY-123"
	s, err := svc.Save(ctx, tn, user, in)
	if err != nil || !s.SMSEnabled || !s.SMSSecretSet {
		t.Fatalf("ذخیره: %v %+v", err, s)
	}
	// رمز در دیتابیس رمزنگاری‌شده و در پاسخ API نیست
	var stored string
	_ = db.QueryRow(ctx, `SELECT sms_secret_enc FROM tenant_messaging_settings WHERE tenant_id = $1`, tn).Scan(&stored)
	j, _ := json.Marshal(s)
	if stored == "" || strings.Contains(stored, "SECRET-API-KEY") || strings.Contains(string(j), "SECRET-API-KEY") {
		t.Errorf("رمز باید رمزنگاری‌شده و فقط‌نوشتنی باشد: %q / %s", stored, j)
	}
	// ذخیره‌ی دوباره بدون رمز ← رمز قبلی می‌ماند
	in.SMSSecret, in.SMSSender = "", "20004346"
	if s, err := svc.Save(ctx, tn, user, in); err != nil || !s.SMSSecretSet || s.SMSSender != "20004346" {
		t.Errorf("رمز خالی ← رمز قبلی بماند: %v %+v", err, s)
	}
	var stored2 string
	_ = db.QueryRow(ctx, `SELECT sms_secret_enc FROM tenant_messaging_settings WHERE tenant_id = $1`, tn).Scan(&stored2)
	if stored2 != stored {
		t.Error("رمز نباید با ذخیره‌ی بی‌رمز عوض شود")
	}
	if err := svc.TestSMS(ctx, tn, user, "12345"); code(err) != "MOBILE_INVALID" {
		t.Errorf("موبایل نامعتبر: %v", err)
	}
	// ارسال واقعی به provider در این محیط ممکن نیست؛ تلاش ناموفق هم گزارش می‌شود
	_ = svc.TestSMS(ctx, tn, user, "09121234567")
	var status, provider string
	_ = db.QueryRow(ctx, `SELECT status, provider FROM message_deliveries WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT 1`, tn).Scan(&status, &provider)
	if provider != "kavenegar" || (status != "sent" && status != "failed") {
		t.Errorf("گزارش ارسال: %q %q", status, provider)
	}
	// ایمیل: پورت غیرمجاز، رمز بی‌رمزنگاری، و ارسالِ خاموش
	for _, c := range []messaging.Input{
		{Settings: messaging.Settings{EmailEnabled: true, SMTPHost: "smtp.example.com", SMTPPort: 6379, SMTPSecurity: "starttls", EmailFrom: "a@example.com"}},
		{Settings: messaging.Settings{EmailEnabled: true, SMTPHost: "smtp.example.com", SMTPPort: 25, SMTPSecurity: "none", SMTPUsername: "u", EmailFrom: "a@example.com"}, SMTPPassword: "p"},
	} {
		c := c
		if _, err := svc.Save(ctx, tn, user, &c); code(err) != "EMAIL_SETTINGS_INVALID" {
			t.Errorf("تنظیمات ایمیل نامعتبر: %v", err)
		}
	}
	if err := svc.SendEmail(ctx, tn, user, "b@example.com", "x", "y", "account_activity"); code(err) != "EMAIL_NOT_CONFIGURED" {
		t.Errorf("ایمیل تنظیم‌نشده: %v", err)
	}
	// کلید رمزنگاری سرور تنظیم نشده ← پیام روشن
	t.Setenv("REKAR_ENCRYPTION_KEY", "")
	in.SMSSecret = "another"
	if _, err := svc.Save(ctx, tn, user, in); code(err) != "ENCRYPTION_KEY_MISSING" {
		t.Errorf("نبود کلید رمزنگاری: %v", err)
	}
}

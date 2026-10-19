// Package messaging — پیامک و ایمیل با provider خود هر شرکت.
//
// تنظیمات در بخش شرکت؛ کلیدها و رمزها رمزنگاری‌شده ذخیره و فقط‌نوشتنی‌اند (API
// فقط «تنظیم شده/نشده» را برمی‌گرداند). SendSMS و SendEmail نقطه‌ی اتصال
// ارسال‌های آینده (مثلاً گردش حساب طرف حساب) هستند؛ هر ارسال گزارش می‌شود.
package messaging

import (
	"context"
	"errors"
	"net/mail"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	mailer "github.com/saas-accounting/backend/pkg/mail"
	"github.com/saas-accounting/backend/pkg/sms"
	"github.com/saas-accounting/backend/pkg/utils"
)

// Settings — نمای تنظیمات (بدون رمزها)
type Settings struct {
	// SMSSource — فقط ادمین پلتفرم تعیین می‌کند: platform (خط و حساب ریکار) یا own (provider خود شرکت)
	SMSSource     string `json:"sms_source"`
	SMSEnabled    bool   `json:"sms_enabled"`
	SMSProvider   string `json:"sms_provider"`
	SMSSender     string `json:"sms_sender"`
	SMSUsername   string `json:"sms_username"`
	SMSSecretSet  bool   `json:"sms_secret_set"`
	EmailEnabled  bool   `json:"email_enabled"`
	SMTPHost      string `json:"smtp_host"`
	SMTPPort      int    `json:"smtp_port"`
	SMTPSecurity  string `json:"smtp_security"`
	SMTPUsername  string `json:"smtp_username"`
	SMTPPassSet   bool   `json:"smtp_password_set"`
	EmailFrom     string `json:"email_from"`
	EmailFromName string `json:"email_from_name"`
	// ارسال گردش حساب به طرف حساب‌ها: off | per_transaction | daily | weekly | monthly
	ActivityMode    string `json:"activity_mode"`
	ActivityHour    int    `json:"activity_hour"`    // ساعت ارسال خلاصه (وقت تهران)
	ActivityWeekday int    `json:"activity_weekday"` // روز خلاصه‌ی هفتگی (۰ = شنبه)
}

// Input — ذخیره. رمز خالی = رمز قبلی بماند؛ ClearSecret = حذف رمز.
type Input struct {
	Settings
	SMSSecret        string `json:"sms_secret"`
	SMTPPassword     string `json:"smtp_password"`
	ClearSMSSecret   bool   `json:"clear_sms_secret"`
	ClearSMTPPasswrd bool   `json:"clear_smtp_password"`
}

type Service struct {
	db       *pgxpool.Pool
	platform sms.Sender // خط و حساب پیامک خود ریکار (برای شرکت‌های با منبع platform)
}

func NewService(db *pgxpool.Pool, platform sms.Sender) *Service {
	return &Service{db: db, platform: platform}
}

const (
	SourcePlatform = "platform"
	SourceOwn      = "own"
)

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

var mobileRe = regexp.MustCompile(`^(\+98|0098|98|0)?9\d{9}$`)

type row struct {
	Settings
	smsSecret, smtpPass string // رمزنگاری‌شده
}

func (s *Service) load(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, tenantID uuid.UUID, lock bool) (*row, error) {
	r := &row{}
	sql := `SELECT sms_enabled, COALESCE(sms_provider, ''), COALESCE(sms_sender, ''), COALESCE(sms_username, ''), COALESCE(sms_secret_enc, ''),
	               email_enabled, COALESCE(smtp_host, ''), COALESCE(smtp_port, 0), COALESCE(smtp_security, ''), COALESCE(smtp_username, ''),
	               COALESCE(smtp_password_enc, ''), COALESCE(email_from, ''), COALESCE(email_from_name, ''),
	               activity_mode, activity_hour, activity_weekday
	          FROM tenant_messaging_settings WHERE tenant_id = $1`
	if lock {
		sql += ` FOR UPDATE`
	}
	err := q.QueryRow(ctx, sql, tenantID).Scan(&r.SMSEnabled, &r.SMSProvider, &r.SMSSender, &r.SMSUsername, &r.smsSecret,
		&r.EmailEnabled, &r.SMTPHost, &r.SMTPPort, &r.SMTPSecurity, &r.SMTPUsername, &r.smtpPass, &r.EmailFrom, &r.EmailFromName,
		&r.ActivityMode, &r.ActivityHour, &r.ActivityWeekday)
	if errors.Is(err, pgx.ErrNoRows) {
		r.ActivityMode, r.ActivityHour, r.ActivityWeekday = "off", 20, 5
		err = nil
	}
	if err != nil {
		return nil, err
	}
	r.SMSSecretSet, r.SMTPPassSet = r.smsSecret != "", r.smtpPass != ""
	if err := q.QueryRow(ctx, `SELECT sms_source FROM tenants WHERE id = $1`, tenantID).Scan(&r.SMSSource); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Service) Get(ctx context.Context, tenantID uuid.UUID) (*Settings, error) {
	r, err := s.load(ctx, s.db, tenantID, false)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return &r.Settings, nil
}

func encrypt(plain string) (string, error) {
	enc, err := utils.Encrypt(plain)
	if errors.Is(err, utils.ErrNoEncryptionKey) {
		return "", apperror.New("ENCRYPTION_KEY_MISSING", "کلید رمزنگاری سرور (REKAR_ENCRYPTION_KEY) تنظیم نشده است؛ مدیر سامانه باید آن را تنظیم کند", 500)
	}
	return enc, err
}

func decrypt(enc string) (string, error) {
	plain, err := utils.Decrypt(enc)
	if errors.Is(err, utils.ErrNoEncryptionKey) {
		return "", apperror.New("ENCRYPTION_KEY_MISSING", "کلید رمزنگاری سرور (REKAR_ENCRYPTION_KEY) تنظیم نشده است", 500)
	}
	if err != nil {
		return "", apperror.New("SECRET_UNREADABLE", "رمز ذخیره‌شده قابل خواندن نیست؛ آن را دوباره وارد کنید", 409)
	}
	return plain, nil
}

func nz(s string) *string {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return &s
}

// Save — اعتبارسنجی همان قواعد ارسال؛ فعال‌سازی فقط با تنظیمات کامل
func (s *Service) Save(ctx context.Context, tenantID, userID uuid.UUID, in *Input) (*Settings, error) {
	in.SMSProvider, in.SMSSender = strings.TrimSpace(in.SMSProvider), strings.TrimSpace(in.SMSSender)
	in.SMTPHost, in.EmailFrom = strings.TrimSpace(in.SMTPHost), strings.TrimSpace(strings.ToLower(in.EmailFrom))
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		cur, err := s.load(ctx, tx, tenantID, true)
		if err != nil {
			return err
		}
		smsSecret, smtpPass := cur.smsSecret, cur.smtpPass
		if in.ClearSMSSecret {
			smsSecret = ""
		}
		if in.ClearSMTPPasswrd {
			smtpPass = ""
		}
		if in.SMSSecret != "" {
			if smsSecret, err = encrypt(strings.TrimSpace(in.SMSSecret)); err != nil {
				return err
			}
		}
		if in.SMTPPassword != "" {
			if smtpPass, err = encrypt(in.SMTPPassword); err != nil {
				return err
			}
		}
		if cur.SMSSource != SourceOwn {
			// منبع platform: شرکت فقط روشن/خاموش می‌کند؛ تنظیمات provider دست نمی‌خورد
			in.SMSProvider, in.SMSSender, in.SMSUsername, smsSecret = cur.SMSProvider, cur.SMSSender, cur.SMSUsername, cur.smsSecret
		}
		if cur.SMSSource == SourceOwn && in.SMSProvider != "" {
			switch sms.Provider(in.SMSProvider) {
			case sms.ProviderSMSIR, sms.ProviderKavenegar, sms.ProviderMelipayamak:
			default:
				return bad("SMS_PROVIDER_INVALID", "سرویس پیامک نامعتبر است")
			}
		}
		if in.SMSEnabled && cur.SMSSource == SourceOwn {
			if in.SMSProvider == "" || in.SMSSender == "" || smsSecret == "" ||
				sms.Provider(in.SMSProvider) == sms.ProviderMelipayamak && strings.TrimSpace(in.SMSUsername) == "" {
				return bad("SMS_INCOMPLETE", "برای فعال‌سازی پیامک، سرویس، شماره‌ی خط و کلید/رمز را کامل کنید")
			}
		}
		if in.EmailEnabled || in.SMTPHost != "" {
			c := mailer.Config{Host: in.SMTPHost, Port: in.SMTPPort, Security: mailer.Security(in.SMTPSecurity), Username: in.SMTPUsername,
				Password: map[bool]string{true: "x"}[smtpPass != ""], FromEmail: in.EmailFrom, FromName: in.EmailFromName}
			if err := c.Validate(); err != nil {
				return bad("EMAIL_SETTINGS_INVALID", err.Error())
			}
		}
		switch in.ActivityMode {
		case "":
			in.ActivityMode = "off"
		case "off", "per_transaction", "daily", "weekly", "monthly":
		default:
			return bad("ACTIVITY_MODE_INVALID", "زمان ارسال گردش حساب نامعتبر است")
		}
		if in.ActivityHour < 0 || in.ActivityHour > 23 || in.ActivityWeekday < 0 || in.ActivityWeekday > 6 {
			return bad("ACTIVITY_TIME_INVALID", "ساعت یا روز ارسال خلاصه نامعتبر است")
		}
		var port *int
		if in.SMTPPort > 0 {
			port = &in.SMTPPort
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO tenant_messaging_settings (tenant_id, sms_enabled, sms_provider, sms_sender, sms_username, sms_secret_enc,
			       email_enabled, smtp_host, smtp_port, smtp_security, smtp_username, smtp_password_enc, email_from, email_from_name, updated_by, updated_at,
			       activity_mode, activity_hour, activity_weekday)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, NOW(), $16, $17, $18)
			ON CONFLICT (tenant_id) DO UPDATE SET sms_enabled = $2, sms_provider = $3, sms_sender = $4, sms_username = $5, sms_secret_enc = $6,
			       email_enabled = $7, smtp_host = $8, smtp_port = $9, smtp_security = $10, smtp_username = $11, smtp_password_enc = $12,
			       email_from = $13, email_from_name = $14, updated_by = $15, updated_at = NOW(),
			       activity_mode = $16, activity_hour = $17, activity_weekday = $18`,
			tenantID, in.SMSEnabled, nz(in.SMSProvider), nz(in.SMSSender), nz(in.SMSUsername), nz(smsSecret),
			in.EmailEnabled, nz(in.SMTPHost), port, nz(in.SMTPSecurity), nz(in.SMTPUsername), nz(smtpPass), nz(in.EmailFrom), nz(in.EmailFromName), userID,
			in.ActivityMode, in.ActivityHour, in.ActivityWeekday)
		return err
	})
	if err != nil {
		var ae *apperror.AppError
		if errors.As(err, &ae) {
			return nil, ae
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s.Get(ctx, tenantID)
}

// ── ارسال (با تنظیمات و حساب خود شرکت) ──────────────────────────────────

func (s *Service) log(ctx context.Context, tenantID, userID uuid.UUID, channel, provider, recipient, purpose string, sendErr error) {
	status, msg := "sent", ""
	if sendErr != nil {
		status, msg = "failed", sendErr.Error()
	}
	var by *uuid.UUID
	if userID != uuid.Nil {
		by = &userID
	}
	_, _ = s.db.Exec(ctx, `INSERT INTO message_deliveries (tenant_id, channel, provider, recipient, purpose, status, error, created_by)
	                      VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8)`, tenantID, channel, provider, recipient, purpose, status, msg, by)
}

// SendSMS — پیامک با provider همان شرکت؛ purpose برای گزارش (مثلاً account_activity)
func (s *Service) SendSMS(ctx context.Context, tenantID, userID uuid.UUID, mobile, text, purpose string) error {
	return s.sendSMS(ctx, tenantID, userID, mobile, text, purpose, true)
}

// TestSMS — آزمون تنظیمات ذخیره‌شده، حتی پیش از فعال‌سازی
func (s *Service) TestSMS(ctx context.Context, tenantID, userID uuid.UUID, mobile string) error {
	return s.sendSMS(ctx, tenantID, userID, mobile, "پیامک آزمایشی ریکار: تنظیمات پیامک شرکت شما درست است.", "test", false)
}

func (s *Service) sendSMS(ctx context.Context, tenantID, userID uuid.UUID, mobile, text, purpose string, requireEnabled bool) error {
	if !mobileRe.MatchString(strings.TrimSpace(mobile)) {
		return bad("MOBILE_INVALID", "شماره موبایل نامعتبر است")
	}
	r, err := s.load(ctx, s.db, tenantID, false)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if r.SMSSource == SourcePlatform {
		if requireEnabled && !r.SMSEnabled {
			return bad("SMS_DISABLED", "ارسال پیامک برای این شرکت فعال نیست؛ آن را در تنظیمات شرکت روشن کنید")
		}
		if s.platform == nil {
			return apperror.New("SMS_PLATFORM_UNAVAILABLE", "سرویس پیامک ریکار در دسترس نیست", 503)
		}
		err := s.platform.SendText(ctx, mobile, text)
		s.log(ctx, tenantID, userID, "sms", "platform", mobile, purpose, err)
		if err != nil {
			return apperror.New("SMS_SEND_FAILED", "ارسال پیامک ناموفق بود: "+err.Error(), 502)
		}
		return nil
	}
	if r.smsSecret == "" || r.SMSProvider == "" {
		return bad("SMS_NOT_CONFIGURED", "تنظیمات پیامک کامل نیست؛ سرویس، شماره‌ی خط و کلید را ذخیره کنید")
	}
	if requireEnabled && !r.SMSEnabled {
		return bad("SMS_DISABLED", "ارسال پیامک برای این شرکت فعال نیست؛ آن را در تنظیمات شرکت تنظیم کنید")
	}
	secret, err := decrypt(r.smsSecret)
	if err != nil {
		return err
	}
	cfg := sms.TenantConfig{Provider: sms.Provider(r.SMSProvider), Sender: r.SMSSender, Username: r.SMSUsername}
	if cfg.Provider == sms.ProviderMelipayamak {
		cfg.Password = secret
	} else {
		cfg.APIKey = secret
	}
	sender, err := sms.NewTenantSender(cfg)
	if err == nil {
		err = sender.SendText(ctx, mobile, text)
	}
	s.log(ctx, tenantID, userID, "sms", r.SMSProvider, mobile, purpose, err)
	if err != nil {
		return apperror.New("SMS_SEND_FAILED", "ارسال پیامک ناموفق بود: "+err.Error(), 502)
	}
	return nil
}

// SendEmail — ایمیل با سرور SMTP همان شرکت
func (s *Service) SendEmail(ctx context.Context, tenantID, userID uuid.UUID, to, subject, body, purpose string) error {
	return s.sendEmail(ctx, tenantID, userID, to, subject, body, purpose, true)
}

// TestEmail — آزمون تنظیمات ذخیره‌شده، حتی پیش از فعال‌سازی
func (s *Service) TestEmail(ctx context.Context, tenantID, userID uuid.UUID, to string) error {
	return s.sendEmail(ctx, tenantID, userID, to, "ایمیل آزمایشی ریکار", "تنظیمات ایمیل شرکت شما درست است.", "test", false)
}

func (s *Service) sendEmail(ctx context.Context, tenantID, userID uuid.UUID, to, subject, body, purpose string, requireEnabled bool) error {
	if _, err := mail.ParseAddress(strings.TrimSpace(to)); err != nil {
		return bad("EMAIL_INVALID", "نشانی ایمیل نامعتبر است")
	}
	r, err := s.load(ctx, s.db, tenantID, false)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if r.SMTPHost == "" {
		return bad("EMAIL_NOT_CONFIGURED", "تنظیمات ایمیل کامل نیست؛ سرور SMTP و فرستنده را ذخیره کنید")
	}
	if requireEnabled && !r.EmailEnabled {
		return bad("EMAIL_DISABLED", "ارسال ایمیل برای این شرکت فعال نیست؛ آن را در تنظیمات شرکت تنظیم کنید")
	}
	pass, err := decrypt(r.smtpPass)
	if err != nil {
		return err
	}
	err = mailer.Send(ctx, mailer.Config{Host: r.SMTPHost, Port: r.SMTPPort, Security: mailer.Security(r.SMTPSecurity), Username: r.SMTPUsername,
		Password: pass, FromEmail: r.EmailFrom, FromName: r.EmailFromName}, strings.TrimSpace(to), subject, body)
	s.log(ctx, tenantID, userID, "email", "smtp:"+r.SMTPHost, to, purpose, err)
	if err != nil {
		return apperror.New("EMAIL_SEND_FAILED", "ارسال ایمیل ناموفق بود: "+err.Error(), 502)
	}
	return nil
}

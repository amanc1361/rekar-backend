package sms

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ═══════════════════════════════════════════════════════════════════════
// providerهای پیامک برای ارسال با حساب خود هر شرکت (تنظیمات شرکت).
// همه همان واسط Sender را پیاده می‌کنند؛ SMS.ir پیاده‌سازی موجود smsir.go است.
// BaseURL فقط برای آزمون قابل تغییر است.
// ═══════════════════════════════════════════════════════════════════════

// Provider — شناسه‌ی provider در تنظیمات شرکت
type Provider string

const (
	ProviderSMSIR       Provider = "smsir"
	ProviderKavenegar   Provider = "kavenegar"
	ProviderMelipayamak Provider = "melipayamak"
)

// TenantConfig — تنظیمات پیامک یک شرکت (رمزها پیش از این مرحله رمزگشایی شده‌اند)
type TenantConfig struct {
	Provider Provider
	APIKey   string // SMS.ir و کاوه‌نگار
	Username string // ملی‌پیامک
	Password string // ملی‌پیامک
	Sender   string // شماره‌ی خط ارسال
	BaseURL  string // فقط آزمون
}

// NewTenantSender — فرستنده‌ی پیامک با حساب خود شرکت
func NewTenantSender(c TenantConfig) (Sender, error) {
	if strings.TrimSpace(c.Sender) == "" {
		return nil, fmt.Errorf("شماره‌ی خط ارسال تنظیم نشده است")
	}
	client := &http.Client{Timeout: 15 * time.Second}
	switch c.Provider {
	case ProviderSMSIR:
		if c.APIKey == "" {
			return nil, fmt.Errorf("کلید API تنظیم نشده است")
		}
		s := NewSMSIRSender(SMSIRConfig{APIKey: c.APIKey, LineNumber: c.Sender})
		return s, nil
	case ProviderKavenegar:
		if c.APIKey == "" {
			return nil, fmt.Errorf("کلید API تنظیم نشده است")
		}
		return &kavenegar{apiKey: c.APIKey, sender: c.Sender, base: orDefault(c.BaseURL, "https://api.kavenegar.com"), http: client}, nil
	case ProviderMelipayamak:
		if c.Username == "" || c.Password == "" {
			return nil, fmt.Errorf("نام کاربری و رمز پنل تنظیم نشده است")
		}
		return &melipayamak{user: c.Username, pass: c.Password, sender: c.Sender, base: orDefault(c.BaseURL, "https://rest.payamak-panel.com"), http: client}, nil
	}
	return nil, fmt.Errorf("provider پیامک ناشناخته: %s", c.Provider)
}

func orDefault(s, d string) string {
	if s != "" {
		return strings.TrimRight(s, "/")
	}
	return d
}

func readBody(resp *http.Response) []byte {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return b
}

// ── کاوه‌نگار: POST {base}/v1/{api-key}/sms/send.json (receptor, sender, message) ──

type kavenegar struct {
	apiKey, sender, base string
	http                 *http.Client
}

func (k *kavenegar) SendText(ctx context.Context, mobile, text string) error {
	form := url.Values{"receptor": {normalizeIranMobile(mobile)}, "sender": {k.sender}, "message": {text}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, k.base+"/v1/"+url.PathEscape(k.apiKey)+"/sms/send.json", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := k.http.Do(req)
	if err != nil {
		return fmt.Errorf("اتصال به کاوه‌نگار: %w", err)
	}
	defer resp.Body.Close()
	body := readBody(resp)
	var r struct {
		Return struct {
			Status  int    `json:"status"`
			Message string `json:"message"`
		} `json:"return"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return fmt.Errorf("پاسخ نامعتبر کاوه‌نگار (HTTP %d)", resp.StatusCode)
	}
	if r.Return.Status != 200 {
		return fmt.Errorf("کاوه‌نگار (%d): %s", r.Return.Status, r.Return.Message)
	}
	return nil
}

func (k *kavenegar) SendOTP(ctx context.Context, mobile, code string) error {
	return k.SendText(ctx, mobile, "کد تأیید: "+code)
}

// ── ملی‌پیامک: POST {base}/api/SendSMS/SendSMS (username, password, to, from, text) ──

type melipayamak struct {
	user, pass, sender, base string
	http                     *http.Client
}

func (m *melipayamak) SendText(ctx context.Context, mobile, text string) error {
	form := url.Values{"username": {m.user}, "password": {m.pass}, "to": {normalizeIranMobile(mobile)}, "from": {m.sender}, "text": {text}, "isflash": {"false"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.base+"/api/SendSMS/SendSMS", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := m.http.Do(req)
	if err != nil {
		return fmt.Errorf("اتصال به ملی‌پیامک: %w", err)
	}
	defer resp.Body.Close()
	body := readBody(resp)
	var r struct {
		Value        string `json:"Value"`
		RetStatus    int    `json:"RetStatus"`
		StrRetStatus string `json:"StrRetStatus"`
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return fmt.Errorf("پاسخ نامعتبر ملی‌پیامک (HTTP %d)", resp.StatusCode)
	}
	if r.RetStatus != 1 {
		return fmt.Errorf("ملی‌پیامک (%d): %s", r.RetStatus, r.StrRetStatus)
	}
	return nil
}

func (m *melipayamak) SendOTP(ctx context.Context, mobile, code string) error {
	return m.SendText(ctx, mobile, "کد تأیید: "+code)
}

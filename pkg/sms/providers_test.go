package sms

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// قالب درخواست هر provider طبق مستندات عمومی‌اش؛ سرور جعلی فقط آن را بررسی می‌کند
func TestKavenegarRequest(t *testing.T) {
	var path string
	var form url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		form, _ = url.ParseQuery(string(b))
		_, _ = w.Write([]byte(`{"return":{"status":200,"message":"تایید شد"},"entries":[{"messageid":1}]}`))
	}))
	defer srv.Close()
	s, err := NewTenantSender(TenantConfig{Provider: ProviderKavenegar, APIKey: "K-1", Sender: "10004346", BaseURL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SendText(context.Background(), "+989121234567", "سلام"); err != nil {
		t.Fatal(err)
	}
	if path != "/v1/K-1/sms/send.json" || form.Get("receptor") != "09121234567" || form.Get("sender") != "10004346" || form.Get("message") != "سلام" {
		t.Errorf("درخواست کاوه‌نگار: %s %v", path, form)
	}
}

func TestKavenegarError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"return":{"status":418,"message":"اعتبار کافی نیست"}}`))
	}))
	defer srv.Close()
	s, _ := NewTenantSender(TenantConfig{Provider: ProviderKavenegar, APIKey: "K", Sender: "1", BaseURL: srv.URL})
	if err := s.SendText(context.Background(), "09121234567", "x"); err == nil || !strings.Contains(err.Error(), "اعتبار کافی نیست") {
		t.Errorf("خطای provider باید با پیامش برگردد: %v", err)
	}
}

func TestMelipayamakRequest(t *testing.T) {
	var form url.Values
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		form, _ = url.ParseQuery(string(b))
		_, _ = w.Write([]byte(`{"Value":"123","RetStatus":1,"StrRetStatus":"Ok"}`))
	}))
	defer srv.Close()
	s, _ := NewTenantSender(TenantConfig{Provider: ProviderMelipayamak, Username: "u", Password: "p", Sender: "5000", BaseURL: srv.URL})
	if err := s.SendText(context.Background(), "9121234567", "متن"); err != nil {
		t.Fatal(err)
	}
	if path != "/api/SendSMS/SendSMS" || form.Get("username") != "u" || form.Get("to") != "09121234567" || form.Get("from") != "5000" {
		t.Errorf("درخواست ملی‌پیامک: %s %v", path, form)
	}
}

func TestTenantSenderValidation(t *testing.T) {
	for _, c := range []TenantConfig{
		{Provider: ProviderKavenegar, APIKey: "k"},                  // بی خط ارسال
		{Provider: ProviderSMSIR, Sender: "1"},                      // بی کلید
		{Provider: ProviderMelipayamak, Username: "u", Sender: "1"}, // بی رمز
		{Provider: "unknown", Sender: "1", APIKey: "k"},
	} {
		if _, err := NewTenantSender(c); err == nil {
			t.Errorf("پیکربندی ناقص باید رد شود: %+v", c)
		}
	}
}

// Package mail — ارسال ایمیل با سرور SMTP خود هر شرکت (هر provider ایمیل).
//
// میزبان را کاربر تعیین می‌کند، پس محافظت در برابر SSRF لازم است: فقط پورت‌های
// استاندارد ایمیل، و نشانی‌های خصوصی/محلی رد می‌شوند (اتصال به همان IP بررسی‌شده).
package mail

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

type Security string

const (
	SecurityStartTLS Security = "starttls" // معمولاً پورت ۵۸۷
	SecurityTLS      Security = "tls"      // معمولاً پورت ۴۶۵
	SecurityNone     Security = "none"     // فقط بدون احراز هویت
)

type Config struct {
	Host      string
	Port      int
	Security  Security
	Username  string
	Password  string
	FromEmail string
	FromName  string
	// AllowPrivate — فقط آزمون (سرور SMTP جعلی روی localhost)
	AllowPrivate bool
}

var allowedPorts = map[int]bool{25: true, 465: true, 587: true, 2525: true}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Host) == "" {
		return errors.New("میزبان SMTP تنظیم نشده است")
	}
	if !allowedPorts[c.Port] {
		return errors.New("پورت SMTP باید یکی از ۲۵، ۴۶۵، ۵۸۷ یا ۲۵۲۵ باشد")
	}
	switch c.Security {
	case SecurityStartTLS, SecurityTLS:
	case SecurityNone:
		if c.Username != "" || c.Password != "" {
			return errors.New("ارسال نام کاربری و رمز بدون رمزنگاری مجاز نیست؛ STARTTLS یا TLS را انتخاب کنید")
		}
	default:
		return errors.New("نوع امنیت اتصال نامعتبر است")
	}
	if _, err := mail.ParseAddress(c.FromEmail); err != nil {
		return errors.New("نشانی فرستنده نامعتبر است")
	}
	if strings.ContainsAny(c.FromName, "\r\n") {
		return errors.New("نام فرستنده نامعتبر است")
	}
	return nil
}

// resolve — نخستین IP عمومی میزبان؛ نشانی خصوصی/محلی ← خطا
func resolve(ctx context.Context, host string, allowPrivate bool) (string, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return "", fmt.Errorf("میزبان SMTP پیدا نشد: %s", host)
	}
	for _, a := range ips {
		ip := a.IP
		if !allowPrivate && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
			ip.IsUnspecified() || ip.IsMulticast() || ip.IsInterfaceLocalMulticast()) {
			return "", errors.New("میزبان SMTP به نشانی داخلی اشاره می‌کند و مجاز نیست")
		}
	}
	return ips[0].IP.String(), nil
}

// Send — یک ایمیل متنی (UTF-8)
func Send(ctx context.Context, c Config, to, subject, body string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil || strings.ContainsAny(to, "\r\n") {
		return errors.New("نشانی گیرنده نامعتبر است")
	}
	if strings.ContainsAny(subject, "\r\n") {
		return errors.New("موضوع نامعتبر است")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ip, err := resolve(ctx, c.Host, c.AllowPrivate)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(ip, strconv.Itoa(c.Port))
	dialer := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	tlsCfg := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12}
	if c.Security == SecurityTLS {
		conn, err = (&tls.Dialer{NetDialer: dialer, Config: tlsCfg}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("اتصال به سرور SMTP ناموفق بود: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("سرور SMTP پاسخ معتبر نداد: %w", err)
	}
	defer cl.Close()
	if c.Security == SecurityStartTLS {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("سرور SMTP از STARTTLS پشتیبانی نمی‌کند")
		}
		if err := cl.StartTLS(tlsCfg); err != nil {
			return fmt.Errorf("STARTTLS ناموفق بود: %w", err)
		}
	}
	if c.Username != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.Username, c.Password, c.Host)); err != nil {
			return fmt.Errorf("احراز هویت SMTP ناموفق بود (نام کاربری یا رمز): %w", err)
		}
	}
	if err := cl.Mail(c.FromEmail); err != nil {
		return fmt.Errorf("فرستنده پذیرفته نشد: %w", err)
	}
	if err := cl.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("گیرنده پذیرفته نشد: %w", err)
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(build(c, rcpt.Address, subject, body)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("ارسال ایمیل ناموفق بود: %w", err)
	}
	return cl.Quit()
}

func build(c Config, to, subject, body string) []byte {
	from := (&mail.Address{Name: c.FromName, Address: c.FromEmail}).String()
	enc := base64.StdEncoding.EncodeToString([]byte(body))
	var b strings.Builder
	for _, h := range [][2]string{
		{"From", from}, {"To", to}, {"Subject", mime.BEncoding.Encode("UTF-8", subject)},
		{"Date", time.Now().Format(time.RFC1123Z)}, {"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=UTF-8"}, {"Content-Transfer-Encoding", "base64"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return []byte(b.String())
}

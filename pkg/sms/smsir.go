package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// SMSIRSender پیاده‌سازی Sender با sms.ir
// API docs: https://sms.ir/rest-api/
type SMSIRSender struct {
	apiKey     string
	templateID int
	paramName  string // نام پارامتر در template (پیش‌فرض: Code)
	lineNumber string // خط ارسال برای پیام متنی (send/bulk) — اختیاری
	httpClient *http.Client
}

// SMSIRConfig تنظیمات لازم برای sms.ir
type SMSIRConfig struct {
	APIKey     string // x-api-key از پنل sms.ir
	TemplateID int    // شناسه قالب پیامک
	ParamName  string // نام پارامتر (اگر خالی باشد "Code" استفاده می‌شود)
	LineNumber string // شماره‌ی خط ارسال (برای پیام متنی آزاد) — اختیاری
}

func NewSMSIRSender(cfg SMSIRConfig) *SMSIRSender {
	paramName := cfg.ParamName
	if paramName == "" {
		paramName = "Code"
	}
	return &SMSIRSender{
		apiKey:     cfg.APIKey,
		templateID: cfg.TemplateID,
		paramName:  paramName,
		lineNumber: cfg.LineNumber,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

// SendText — پیام متنی آزاد از خط اختصاصی/خدماتی
// Endpoint: POST https://api.sms.ir/v1/send/bulk
func (s *SMSIRSender) SendText(ctx context.Context, mobile, text string) error {
	if strings.TrimSpace(s.lineNumber) == "" {
		return fmt.Errorf("sms line number not configured (SMSIR_LINE_NUMBER)")
	}
	mobile = normalizeIranMobile(mobile)
	body := struct {
		LineNumber  string   `json:"lineNumber"`
		MessageText string   `json:"messageText"`
		Mobiles     []string `json:"mobiles"`
	}{LineNumber: s.lineNumber, MessageText: text, Mobiles: []string{mobile}}
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", "https://api.sms.ir/v1/send/bulk", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", s.apiKey)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call sms.ir: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	var result struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return fmt.Errorf("parse sms.ir response (status=%d): %s", resp.StatusCode, string(respBody))
	}
	if result.Status != 1 {
		return fmt.Errorf("sms.ir error (status=%d): %s", result.Status, result.Message)
	}
	return nil
}

// SendOTP ارسال OTP از طریق sms.ir
// Endpoint: POST https://api.sms.ir/v1/send/verify
func (s *SMSIRSender) SendOTP(ctx context.Context, mobile, code string) error {
	// نرمال‌سازی شماره: حذف +98 یا 0098 و تبدیل به 09xxxxxxxxx
	mobile = normalizeIranMobile(mobile)

	type smsParam struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	body := struct {
		Mobile     string     `json:"mobile"`
		TemplateID int        `json:"templateId"`
		Parameters []smsParam `json:"parameters"`
	}{
		Mobile:     mobile,
		TemplateID: s.templateID,
		Parameters: []smsParam{{Name: s.paramName, Value: code}},
	}

	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST",
		"https://api.sms.ir/v1/send/verify", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", s.apiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call sms.ir: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	// پاسخ موفق sms.ir
	var result struct {
		Status  int    `json:"status"`
		Message string `json:"message"`
		Data    struct {
			MessageID int64   `json:"messageId"`
			Cost      float64 `json:"cost"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return fmt.Errorf("parse sms.ir response (status=%d): %s", resp.StatusCode, string(respBody))
	}

	if result.Status != 1 {
		return fmt.Errorf("sms.ir error (status=%d): %s", result.Status, result.Message)
	}

	return nil
}

// normalizeIranMobile تبدیل فرمت‌های مختلف به 09xxxxxxxxx
// sms.ir شماره را در فرمت 09xxxxxxxxx یا 9xxxxxxxxx می‌خواهد
// ما 09xxxxxxxxx را استاندارد در نظر می‌گیریم
func normalizeIranMobile(m string) string {
	m = strings.TrimSpace(m)
	switch {
	case strings.HasPrefix(m, "+98"):
		return "0" + m[3:]
	case strings.HasPrefix(m, "0098"):
		return "0" + m[4:]
	case strings.HasPrefix(m, "98") && len(m) == 12:
		return "0" + m[2:]
	case strings.HasPrefix(m, "9") && len(m) == 10:
		return "0" + m
	default:
		return m
	}
}

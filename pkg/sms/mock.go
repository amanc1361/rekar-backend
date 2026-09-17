package sms

import (
	"log"
	"context"

	"github.com/saas-accounting/backend/pkg/logger"
	"go.uber.org/zap"
)

// MockSender برای dev/test — کد را در لاگ چاپ می‌کند
// در production هرگز استفاده نشود
type MockSender struct{}

func NewMockSender() *MockSender {
	return &MockSender{}
}

func (m *MockSender) SendOTP(_ context.Context, mobile, code string) error {
	logger.Info("📱 [MOCK SMS] OTP sent",
		zap.String("mobile", mobile),
		zap.String("code", code),
	)
	return nil
}


// SendText — در حالت mock فقط لاگ می‌کند
func (m *MockSender) SendText(_ context.Context, mobile, text string) error {
	log.Printf("[SMS MOCK] to=%s text=%q", mobile, text)
	return nil
}

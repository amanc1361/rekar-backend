package sms

import "context"

// Sender واسط ارسال SMS — همه provider ها این interface را پیاده‌سازی می‌کنند
// با این طراحی به‌راحتی می‌توان provider را عوض کرد بدون تغییر در use case
type Sender interface {
	// SendOTP کد یکبارمصرف را به موبایل می‌فرستد
	// implementation تصمیم می‌گیرد چطور (template, raw text, ...)
	SendOTP(ctx context.Context, mobile, code string) error
}

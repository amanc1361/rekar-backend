package moadian

import (
	"context"
	"errors"
	"time"

	"github.com/shopspring/decimal"
)

// Gateway — اتصال مستقیم به API رسمی سامانه مودیان: ساخت payload رسمی از نسخه‌ی عمومی سند،
// امضا/احراز هویت و ارسال، و استعلام. پیاده‌سازی باید دقیقاً مطابق مستند رسمی روز سامانه باشد؛
// پروتکل حدسی ممنوع. آدرس API از پیکربندی برنامه است، نه ورودی کاربر (جلوگیری از SSRF).
type Gateway interface {
	// Status — وضعیت قابل نمایش اتصال رسمی (برای صفحه‌ی تنظیمات)
	Status() string
	// Check — بررسی رسمی احراز هویت/امضا بدون ساخت صورتحساب (در صورت پشتیبانی API)
	Check(ctx context.Context, c *Credentials) (string, error)
	// Send — ارسال یک صورتحساب؛ شناسه‌های رسمی فقط از پاسخ سامانه
	Send(ctx context.Context, c *Credentials, s *Submission) (*SendResult, error)
	// Inquire — استعلام وضعیت با شناسه‌ی پیگیری رسمی
	Inquire(ctx context.Context, c *Credentials, reference string) (*InquiryResult, error)
}

type SendResult struct {
	UID            string // همان requestTraceId که سامانه در پاسخ echo می‌کند
	Reference      string // شناسه‌ی پیگیری رسمی
	TaxID          string // شماره‌ی منحصربه‌فرد مالیاتی صورتحساب (از پاسخ/الگوریتم رسمی)
	OfficialStatus string // وضعیت خام رسمی
	ResponseCode   string
	Message        string
}

type InquiryResult struct {
	Reference      string
	Status         string // وضعیت داخلی نگاشت‌شده: submitted | accepted | rejected
	OfficialStatus string // وضعیت خام رسمی
	ResponseCode   string
	Message        string
	UID            string
	Errors         []OfficialMessage
	Warnings       []OfficialMessage
}

type UIDInquiryGateway interface {
	InquireUID(ctx context.Context, c *Credentials, uid string) (*InquiryResult, error)
}

type OfficialMessage struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Type    string `json:"type"`
}

// ExtendedGateway contains API v2 services which do not exist in the legacy
// self-tsp API. Keeping them separate prevents a legacy implementation from
// pretending that taxpayer/work-folder status or payments were performed.
type ExtendedGateway interface {
	Taxpayer(ctx context.Context, c *Credentials, economicCode string) (*TaxpayerResult, error)
	InvoiceStatuses(ctx context.Context, c *Credentials, taxIDs []string) ([]InvoiceStatusResult, error)
	Pay(ctx context.Context, c *Credentials, p *PaymentInput) (*PaymentResult, error)
	SearchInquiries(ctx context.Context, c *Credentials, f InquiryFilter) ([]OfficialInquiry, error)
}

type TaxpayerResult struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	NationalID string `json:"national_id"`
}
type InvoiceStatusResult struct {
	TaxID          string `json:"tax_id"`
	Status         string `json:"invoice_status"`
	Article6Status string `json:"article6_status"`
	Error          string `json:"error"`
}
type PaymentInput struct {
	TaxID           string          `json:"tax_id"`
	Method          string          `json:"method"`
	TerminalNumber  string          `json:"terminal_number"`
	ReferenceNumber string          `json:"reference_number"`
	Amount          decimal.Decimal `json:"amount"`
	Date            time.Time       `json:"payment_date"`
}
type PaymentResult struct {
	Status  string `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
type InquiryFilter struct {
	UIDs       []string
	Start, End time.Time
	Page, Size int
	Status     string
}
type OfficialInquiry struct {
	Reference string            `json:"reference_number"`
	UID       string            `json:"uid"`
	Status    string            `json:"status"`
	FiscalID  string            `json:"fiscal_id"`
	Errors    []OfficialMessage `json:"errors"`
	Warnings  []OfficialMessage `json:"warnings"`
}

// ErrOfficialNotImplemented — اتصال رسمی هنوز بر اساس مستند رسمی فعلی پیاده‌سازی نشده است
var ErrOfficialNotImplemented = errors.New("اتصال مستقیم به API رسمی سامانه مودیان هنوز بر اساس مستند فنی رسمی فعلی پیاده‌سازی و تأیید نشده است؛ صورتحساب ارسال نشد")

// PendingGateway — تا پیاده‌سازی رسمی: هیچ ارسال یا پاسخ جعلی؛ خطای صریح
type PendingGateway struct{}

func (PendingGateway) Status() string {
	return "پیاده‌سازی نشده — نیازمند مستند فنی رسمی فعلی سامانه مودیان"
}
func (PendingGateway) Check(context.Context, *Credentials) (string, error) {
	return "", ErrOfficialNotImplemented
}
func (PendingGateway) Send(context.Context, *Credentials, *Submission) (*SendResult, error) {
	return nil, ErrOfficialNotImplemented
}
func (PendingGateway) Inquire(context.Context, *Credentials, string) (*InquiryResult, error) {
	return nil, ErrOfficialNotImplemented
}

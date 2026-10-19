package treasury

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/shopspring/decimal"
)

// Messenger — زیرساخت پیام‌رسانی موجود (messaging.Service): کانال، سرویس‌دهنده و ثبت ارسال با خودش
type Messenger interface {
	SendSMS(ctx context.Context, tenantID, userID uuid.UUID, mobile, text, purpose string) error
}

// ReminderResult — نتیجه‌ی هر چک
type ReminderResult struct {
	ChequeID  uuid.UUID `json:"cheque_id"`
	Number    string    `json:"cheque_number"`
	Recipient string    `json:"recipient"`
	Status    string    `json:"status"` // sent | failed | skipped
	Message   string    `json:"message"`
}

type Reminders struct {
	db   *pgxpool.Pool
	send Messenger
}

func NewReminders(db *pgxpool.Pool, send Messenger) *Reminders { return &Reminders{db: db, send: send} }

var mobileRe = regexp.MustCompile(`^09[0-9]{9}$`)

var faDigit = strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹")

func groupDigits(d decimal.Decimal) string {
	s := d.Round(0).String()
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune(',')
		}
		b.WriteRune(r)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

// SendDue — پیامک یادآوری سررسید برای چک‌های دریافتیِ انتخاب‌شده (به صادرکننده/طرف حساب).
// قاعده‌ی پیام طرف حساب همان تنظیم «ارسال پیامک فعالیت» طرف حساب است. هر چک جداگانه؛ شکست ارسال اثری
// بر عملیات مالی ندارد و نتیجه در ثبت ارسال پیام‌رسانی و تاریخچه‌ی چک می‌ماند.
func (r *Reminders) SendDue(ctx context.Context, tenantID, userID uuid.UUID, ids []uuid.UUID) ([]ReminderResult, error) {
	if len(ids) == 0 || len(ids) > 200 {
		return nil, ruleErr("REMINDER_SELECTION_INVALID", "یک تا ۲۰۰ چک انتخاب کنید")
	}
	var company string
	_ = r.db.QueryRow(ctx, `SELECT COALESCE(NULLIF(legal_name, ''), name) FROM tenants WHERE id = $1`, tenantID).Scan(&company)
	today := tehranToday()
	out := make([]ReminderResult, 0, len(ids))
	for _, id := range ids {
		res := ReminderResult{ChequeID: id, Status: "skipped"}
		var c struct {
			dir, status, number, phone, drawer, party, mobile string
			amount                                            decimal.Decimal
			due                                               time.Time
			allow                                             bool
			partyID                                           uuid.UUID
		}
		err := r.db.QueryRow(ctx, `SELECT c.direction, c.status, c.cheque_number, COALESCE(c.phone, ''), COALESCE(c.drawer_name, ''), p.name,
		       COALESCE(p.mobile, ''), c.amount, c.due_date, p.send_activity_sms, p.id
		  FROM treasury_cheques c JOIN parties p ON p.id = c.party_id WHERE c.id = $1 AND c.tenant_id = $2`, id, tenantID).
			Scan(&c.dir, &c.status, &c.number, &c.phone, &c.drawer, &c.party, &c.mobile, &c.amount, &c.due, &c.allow, &c.partyID)
		switch {
		case err == pgx.ErrNoRows:
			res.Message = "چک یافت نشد"
		case err != nil:
			return nil, wrap(err)
		case c.dir != "received" || (c.status != ChqOnHand && c.status != ChqDeposited):
			res.Number, res.Message = c.number, "فقط برای چک دریافتیِ در جریان"
		case !c.allow:
			res.Number, res.Message = c.number, "ارسال پیامک برای این طرف حساب غیرفعال است"
		default:
			res.Number = c.number
			to := strings.TrimSpace(c.phone)
			if !mobileRe.MatchString(to) {
				to = strings.TrimSpace(c.mobile)
			}
			if !mobileRe.MatchString(to) {
				res.Message = "شماره‌ی موبایل معتبر ثبت نشده است"
				break
			}
			res.Recipient = to
			name := c.drawer
			if name == "" {
				name = c.party
			}
			when := "سررسید می‌شود"
			if c.due.Before(today) {
				when = "سررسید شده است"
			} else if c.due.Equal(today) {
				when = "امروز سررسید است"
			}
			text := faDigit.Replace(name + " گرامی، چک شماره‌ی " + c.number + " به مبلغ " + groupDigits(c.amount) + " ریال در تاریخ " +
				jalali.Format(c.due) + " " + when + ". " + company)
			if err := r.send.SendSMS(ctx, tenantID, userID, to, text, "cheque_due"); err != nil {
				res.Status, res.Message = "failed", err.Error()
			} else {
				res.Status, res.Message = "sent", "ارسال شد"
			}
			// تاریخچه‌ی چک: چه کسی، چه زمانی، به چه شماره‌ای، با چه نتیجه‌ای (بدون تغییر وضعیت)
			_ = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
				return logEvent(ctx, tx, tenantID, &event{Cheque: id, Event: "reminder", Date: time.Now(), From: c.status, To: c.status, Party: &c.partyID,
					Reason: res.Status, Description: "پیامک یادآوری سررسید به " + to + " — " + res.Message, User: userID})
			})
		}
		out = append(out, res)
	}
	return out, nil
}

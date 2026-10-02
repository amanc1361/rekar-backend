// Package partynotify — ارسال گردش حساب به طرف حساب‌های خریدار/فروشنده.
//
// زمان‌بندی از تنظیمات شرکت (با هر گردش، یا خلاصه‌ی روزانه/هفتگی/ماهانه‌ی
// جلالی)، کانال از ترجیح هر طرف حساب، ارسال با provider خود شرکت. گردش و مانده
// از قرارداد فقط‌خواندنی Accounting (detailactivity)؛ Store مانده نگه نمی‌دارد.
package partynotify

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/detailactivity"
	"github.com/shopspring/decimal"
)

const (
	// lag — اسنادی که چند ثانیه پیش‌تر شروع و دیرتر commit شده‌اند جا نمانند
	lag     = 2 * time.Minute
	lockKey = 7_200_118 // قفل مشورتی: فقط یک نمونه‌ی سرور هم‌زمان اجرا کند
	purpose = "account_activity"
)

var tehran = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Tehran"); err == nil {
		return l
	}
	return time.FixedZone("IRST", 3*3600+1800)
}()

type Activity interface {
	ChangedSince(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID, since, until time.Time) ([]detailactivity.Movement, error)
	InPeriod(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID, from, to time.Time) ([]detailactivity.Movement, error)
	Balances(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID) (map[uuid.UUID]decimal.Decimal, error)
}

type Sender interface {
	SendSMS(ctx context.Context, tenantID, userID uuid.UUID, mobile, text, purpose string) error
	SendEmail(ctx context.Context, tenantID, userID uuid.UUID, to, subject, body, purpose string) error
}

type Notifier struct {
	db   *pgxpool.Pool
	acc  Activity
	send Sender
	Now  func() time.Time // قابل تنظیم برای آزمون
}

func New(db *pgxpool.Pool, acc Activity, send Sender) *Notifier {
	return &Notifier{db: db, acc: acc, send: send, Now: time.Now}
}

type tenantCfg struct {
	id             uuid.UUID
	name           string
	mode           string
	hour, weekday  int
	smsOn, emailOn bool
}

type party struct {
	id, detail   uuid.UUID
	name         string
	mobile, mail string
	sms, email   bool
}

// RunOnce — یک دور برای همه‌ی شرکت‌ها؛ خطای یک شرکت بقیه را متوقف نمی‌کند
func (n *Notifier) RunOnce(ctx context.Context) error {
	conn, err := n.db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var got bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&got); err != nil || !got {
		return err
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, lockKey) }()
	rows, err := n.db.Query(ctx, `
		SELECT m.tenant_id, t.name, m.activity_mode, m.activity_hour, m.activity_weekday, m.sms_enabled, m.email_enabled
		  FROM tenant_messaging_settings m JOIN tenants t ON t.id = m.tenant_id
		 WHERE m.activity_mode <> 'off' AND (m.sms_enabled OR m.email_enabled)`)
	if err != nil {
		return err
	}
	var tenants []tenantCfg
	for rows.Next() {
		var c tenantCfg
		if err := rows.Scan(&c.id, &c.name, &c.mode, &c.hour, &c.weekday, &c.smsOn, &c.emailOn); err != nil {
			rows.Close()
			return err
		}
		tenants = append(tenants, c)
	}
	rows.Close()
	for _, c := range tenants {
		if err := n.runTenant(ctx, c); err != nil {
			slog.Error("party activity notify", "tenant", c.id, "err", err)
		}
	}
	return nil
}

func (n *Notifier) runTenant(ctx context.Context, c tenantCfg) error {
	now := n.Now()
	var cursor time.Time
	var lastPeriod *string
	err := n.db.QueryRow(ctx, `SELECT cursor_at, last_period FROM party_activity_state WHERE tenant_id = $1`, c.id).Scan(&cursor, &lastPeriod)
	if err != nil {
		// نخستین اجرا: از همین لحظه؛ گردش‌های گذشته فرستاده نمی‌شوند
		_, err = n.db.Exec(ctx, `INSERT INTO party_activity_state (tenant_id, cursor_at) VALUES ($1, $2) ON CONFLICT (tenant_id) DO NOTHING`, c.id, now.Add(-lag))
		return err
	}
	parties, err := n.parties(ctx, c)
	if err != nil || len(parties) == 0 {
		_, _ = n.db.Exec(ctx, `UPDATE party_activity_state SET cursor_at = GREATEST(cursor_at, $2), updated_at = NOW() WHERE tenant_id = $1`, c.id, now.Add(-lag))
		return err
	}
	byDetail := map[uuid.UUID]*party{}
	ids := make([]uuid.UUID, 0, len(parties))
	for i := range parties {
		byDetail[parties[i].detail] = &parties[i]
		ids = append(ids, parties[i].detail)
	}
	if c.mode == "per_transaction" {
		until := now.Add(-lag)
		if !until.After(cursor) {
			return nil
		}
		moves, err := n.acc.ChangedSince(ctx, c.id, ids, cursor, until)
		if err != nil {
			return err
		}
		if err := n.perEntry(ctx, c, byDetail, moves); err != nil {
			return err
		}
		_, err = n.db.Exec(ctx, `UPDATE party_activity_state SET cursor_at = $2, updated_at = NOW() WHERE tenant_id = $1`, c.id, until)
		return err
	}
	period, label, from, to, due := Period(c.mode, now.In(tehran), c.hour, c.weekday)
	// نشانگر «با هر گردش» هم جلو می‌رود تا تغییر حالت، سیل پیام گذشته نسازد
	_, _ = n.db.Exec(ctx, `UPDATE party_activity_state SET cursor_at = GREATEST(cursor_at, $2), updated_at = NOW() WHERE tenant_id = $1`, c.id, now.Add(-lag))
	if !due || lastPeriod != nil && *lastPeriod == period {
		return nil
	}
	moves, err := n.acc.InPeriod(ctx, c.id, ids, from, to)
	if err != nil {
		return err
	}
	if err := n.summary(ctx, c, byDetail, moves, period, label); err != nil {
		return err
	}
	_, err = n.db.Exec(ctx, `UPDATE party_activity_state SET last_period = $2, updated_at = NOW() WHERE tenant_id = $1`, c.id, period)
	return err
}

func (n *Notifier) parties(ctx context.Context, c tenantCfg) ([]party, error) {
	rows, err := n.db.Query(ctx, `
		SELECT id, accounting_detail_id, name, COALESCE(mobile, ''), COALESCE(email, ''), send_activity_sms, send_activity_email
		  FROM parties WHERE tenant_id = $1 AND is_active AND party_type = 'buyer_seller' AND (send_activity_sms OR send_activity_email)`, c.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []party
	for rows.Next() {
		var p party
		if err := rows.Scan(&p.id, &p.detail, &p.name, &p.mobile, &p.mail, &p.sms, &p.email); err != nil {
			return nil, err
		}
		p.sms, p.email = p.sms && c.smsOn && p.mobile != "", p.email && c.emailOn && p.mail != ""
		if p.sms || p.email {
			out = append(out, p)
		}
	}
	return out, rows.Err()
}

// Period — دوره‌ی خلاصه‌ای که در این لحظه (وقت تهران) باید فرستاده شود
//
//	daily:   هر روز از ساعت تنظیم‌شده، گردش همان روز
//	weekly:  روز هفته‌ی تنظیم‌شده (۰ = شنبه)، گردش هفت روز تا امروز
//	monthly: یکم هر ماه جلالی، گردش ماه جلالی قبل
func Period(mode string, local time.Time, hour, weekday int) (key, label string, from, to time.Time, due bool) {
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	if local.Hour() < hour {
		return "", "", today, today, false
	}
	switch mode {
	case "daily":
		return "D" + today.Format("2006-01-02"), "روز " + jdate(today), today, today.AddDate(0, 0, 1), true
	case "weekly":
		if (int(local.Weekday())+1)%7 != weekday {
			return "", "", today, today, false
		}
		from = today.AddDate(0, 0, -6)
		return "W" + today.Format("2006-01-02"), "هفته‌ی " + jdate(from) + " تا " + jdate(today), from, today.AddDate(0, 0, 1), true
	case "monthly":
		jy, jm, jd := toJalali(today)
		if jd != 1 {
			return "", "", today, today, false
		}
		py, pm := jy, jm-1
		if pm == 0 {
			py, pm = jy-1, 12
		}
		return fmt.Sprintf("M%04d-%02d", py, pm), jMonths[pm] + " " + faDigits.Replace(fmt.Sprint(py)), fromJalali(py, pm, 1), today, true
	}
	return "", "", today, today, false
}

// ── متن پیام ────────────────────────────────────────────────────────────

func money(d decimal.Decimal) string {
	s := d.Abs().Round(0).StringFixed(0)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteRune('٬')
		}
		b.WriteRune(r)
	}
	return faDigits.Replace(b.String())
}

func balanceText(b decimal.Decimal) string {
	switch {
	case b.IsPositive():
		return money(b) + " ریال بدهکار"
	case b.IsNegative():
		return money(b) + " ریال بستانکار"
	}
	return "تسویه"
}

// deliver — یک بار برای هر (کلید × طرف حساب × کانال)
func (n *Notifier) deliver(ctx context.Context, c tenantCfg, p *party, key, sms, subject, body string) {
	try := func(channel string, send func() error) {
		var claimed bool
		if err := n.db.QueryRow(ctx, `INSERT INTO party_activity_sent (tenant_id, party_id, notice_key, channel) VALUES ($1, $2, $3, $4)
		                             ON CONFLICT DO NOTHING RETURNING TRUE`, c.id, p.id, key, channel).Scan(&claimed); err != nil || !claimed {
			return // قبلاً ارسال شده
		}
		if err := send(); err != nil {
			slog.Warn("party activity send failed", "tenant", c.id, "party", p.id, "channel", channel, "err", err) // در گزارش ارسال هم ثبت است
		}
	}
	if p.sms {
		try("sms", func() error { return n.send.SendSMS(ctx, c.id, uuid.Nil, p.mobile, sms, purpose) })
	}
	if p.email {
		try("email", func() error { return n.send.SendEmail(ctx, c.id, uuid.Nil, p.mail, subject, body, purpose) })
	}
}

func (n *Notifier) perEntry(ctx context.Context, c tenantCfg, byDetail map[uuid.UUID]*party, moves []detailactivity.Movement) error {
	type key struct{ entry, detail uuid.UUID }
	sum := map[key]decimal.Decimal{}
	first := map[key]detailactivity.Movement{}
	var order []key
	for _, m := range moves {
		k := key{m.EntryID, m.DetailID}
		if _, ok := sum[k]; !ok {
			order = append(order, k)
			first[k] = m
		}
		sum[k] = sum[k].Add(m.Debit).Sub(m.Credit)
	}
	if len(order) == 0 {
		return nil
	}
	details := make([]uuid.UUID, 0, len(order))
	for _, k := range order {
		details = append(details, k.detail)
	}
	bal, err := n.acc.Balances(ctx, c.id, details)
	if err != nil {
		return err
	}
	for _, k := range order {
		p, m, net := byDetail[k.detail], first[k], sum[k]
		if net.IsZero() {
			continue
		}
		side := "بدهکار"
		if net.IsNegative() {
			side = "بستانکار"
		}
		head := fmt.Sprintf("%s\n%s گرامی\nسند %s مورخ %s: %s %s ریال", c.name, p.name, faDigits.Replace(fmt.Sprint(m.DocumentNumber)), jdate(m.EntryDate), side, money(net))
		text := head + "\nمانده حساب: " + balanceText(bal[k.detail])
		body := text
		if m.Description != "" {
			body = head + "\nشرح: " + m.Description + "\nمانده حساب: " + balanceText(bal[k.detail])
		}
		n.deliver(ctx, c, p, "entry:"+k.entry.String(), text, "گردش حساب — "+c.name, body)
	}
	return nil
}

func (n *Notifier) summary(ctx context.Context, c tenantCfg, byDetail map[uuid.UUID]*party, moves []detailactivity.Movement, period, label string) error {
	per := map[uuid.UUID][]detailactivity.Movement{}
	for _, m := range moves {
		per[m.DetailID] = append(per[m.DetailID], m)
	}
	if len(per) == 0 {
		return nil
	}
	details := make([]uuid.UUID, 0, len(per))
	for d := range per {
		details = append(details, d)
	}
	sort.Slice(details, func(i, j int) bool { return details[i].String() < details[j].String() })
	bal, err := n.acc.Balances(ctx, c.id, details)
	if err != nil {
		return err
	}
	for _, d := range details {
		p, ms := byDetail[d], per[d]
		var deb, cred decimal.Decimal
		var lines []string
		for _, m := range ms {
			deb, cred = deb.Add(m.Debit), cred.Add(m.Credit)
			amt, side := m.Debit, "بدهکار"
			if m.Credit.IsPositive() {
				amt, side = m.Credit, "بستانکار"
			}
			lines = append(lines, fmt.Sprintf("%s — سند %s — %s %s ریال%s", jdate(m.EntryDate), faDigits.Replace(fmt.Sprint(m.DocumentNumber)),
				side, money(amt), map[bool]string{true: " — " + m.Description}[m.Description != ""]))
		}
		head := fmt.Sprintf("%s\n%s گرامی\nگردش حساب %s:\nبدهکار %s ریال، بستانکار %s ریال", c.name, p.name, label, money(deb), money(cred))
		text := head + "\nمانده حساب: " + balanceText(bal[d])
		body := head + "\n\n" + strings.Join(lines, "\n") + "\n\nمانده حساب: " + balanceText(bal[d])
		n.deliver(ctx, c, p, "period:"+period, text, "گردش حساب "+label+" — "+c.name, body)
	}
	return nil
}

// ── زمان‌بند ────────────────────────────────────────────────────────────

// Start — هر دقیقه یک دور (اجرای سبک؛ بیشتر دورها کاری ندارند)
func (n *Notifier) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				rctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
				if err := n.RunOnce(rctx); err != nil {
					slog.Error("party activity run", "err", err)
				}
				cancel()
			}
		}
	}()
}

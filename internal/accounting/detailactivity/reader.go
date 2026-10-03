// Package detailactivity — قرارداد فقط‌خواندنی Accounting برای گردش و مانده‌ی
// تفصیلی‌ها. Accounting موجودیت ماژول‌های دیگر را نمی‌شناسد؛ مصرف‌کننده (مثلاً
// ارسال گردش حساب در Store) شناسه‌ی تفصیلی‌ها را می‌دهد.
//
// فقط اسناد موقت و دائم (نه پیش‌نویس، باطل یا حذف‌شده).
package detailactivity

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type Movement struct {
	EntryID        uuid.UUID
	DocumentNumber int
	EntryDate      time.Time
	Description    string
	DetailID       uuid.UUID
	Debit          decimal.Decimal
	Credit         decimal.Decimal
}

type Reader struct{ db *pgxpool.Pool }

func NewReader(db *pgxpool.Pool) *Reader { return &Reader{db: db} }

const live = `j.status IN ('temp', 'final') AND j.deleted_at IS NULL`

// LiveEntries — شرط سندهای زنده‌ی دفتر (موقت و قطعی، بدون باطل و حذف‌شده) با نام مستعار j برای journal_entries؛
// همان قاعده‌ی مانده‌ی فرم‌ها، گزارش‌ها و تطبیق بانکی
const LiveEntries = live

func (r *Reader) query(ctx context.Context, where string, args ...any) ([]Movement, error) {
	rows, err := r.db.Query(ctx, `
		SELECT j.id, j.document_number, j.entry_date, COALESCE(NULLIF(l.description, ''), j.description, ''), t.tafsili_id, l.debit, l.credit
		  FROM journal_line_tafsilis t
		  JOIN journal_lines l ON l.id = t.line_id
		  JOIN journal_entries j ON j.id = l.entry_id
		 WHERE j.tenant_id = $1 AND t.tafsili_id = ANY($2) AND `+live+` AND `+where+`
		 ORDER BY j.entry_date, j.document_number, l.line_no`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Movement
	for rows.Next() {
		var m Movement
		if err := rows.Scan(&m.EntryID, &m.DocumentNumber, &m.EntryDate, &m.Description, &m.DetailID, &m.Debit, &m.Credit); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ChangedSince — ردیف‌های اسنادی که در بازه‌ی (since, until] موقت/دائم شده یا تغییر کرده‌اند
func (r *Reader) ChangedSince(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID, since, until time.Time) ([]Movement, error) {
	if len(detailIDs) == 0 {
		return nil, nil
	}
	return r.query(ctx, `j.updated_at > $3 AND j.updated_at <= $4`, tenantID, detailIDs, since, until)
}

// InPeriod — ردیف‌های اسناد با تاریخ سند در [from, to)
func (r *Reader) InPeriod(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID, from, to time.Time) ([]Movement, error) {
	if len(detailIDs) == 0 {
		return nil, nil
	}
	return r.query(ctx, `j.entry_date >= $3 AND j.entry_date < $4`, tenantID, detailIDs, from, to)
}

// Balances — مانده‌ی هر تفصیلی (بدهکار − بستانکار) در همه‌ی اسناد موقت و دائم
func (r *Reader) Balances(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID) (map[uuid.UUID]decimal.Decimal, error) {
	return r.BalancesAsOf(ctx, tenantID, detailIDs, nil)
}

// BalancesAsOf — مانده‌ی تفصیلی‌ها تا پایان یک روز (nil = همه‌ی ثبت‌ها)؛ همان قاعده‌ی مانده‌ی فرم‌ها
func (r *Reader) BalancesAsOf(ctx context.Context, tenantID uuid.UUID, detailIDs []uuid.UUID, asOf *time.Time) (map[uuid.UUID]decimal.Decimal, error) {
	out := map[uuid.UUID]decimal.Decimal{}
	if len(detailIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `
		SELECT t.tafsili_id, COALESCE(SUM(l.debit - l.credit), 0)
		  FROM journal_line_tafsilis t JOIN journal_lines l ON l.id = t.line_id JOIN journal_entries j ON j.id = l.entry_id
		 WHERE j.tenant_id = $1 AND t.tafsili_id = ANY($2) AND `+live+` AND ($3::date IS NULL OR j.entry_date <= $3)
		 GROUP BY t.tafsili_id`, tenantID, detailIDs, asOf)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var b decimal.Decimal
		if err := rows.Scan(&id, &b); err != nil {
			return nil, err
		}
		out[id] = b
	}
	return out, rows.Err()
}

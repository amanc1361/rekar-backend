package pos

// گزارش فروش صندوق: خلاصه، روند روزانه، ساعت روز، صندوقدار، صندوق و پرفروش‌ها — روز و ساعت به وقت تهران؛ فقط فروش کامل‌شده

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type SalesSummary struct {
	Count        int             `json:"count"`
	Total        decimal.Decimal `json:"total"`
	Cash         decimal.Decimal `json:"cash"`
	Card         decimal.Decimal `json:"card"`
	Credit       decimal.Decimal `json:"credit"`
	ReturnsCount int             `json:"returns_count"`
	ReturnsTotal decimal.Decimal `json:"returns_total"`
	Refunds      decimal.Decimal `json:"refunds"`
	Net          decimal.Decimal `json:"net"` // فروش − برگشت
	AvgTicket    decimal.Decimal `json:"avg_ticket"`
}

type Bucket struct {
	Key   string          `json:"key"`
	Label string          `json:"label"`
	Count int             `json:"count"`
	Total decimal.Decimal `json:"total"`
}

type TopItem struct {
	VariantID uuid.UUID       `json:"variant_id"`
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Unit      string          `json:"unit"`
	Quantity  decimal.Decimal `json:"quantity"`
	Amount    decimal.Decimal `json:"amount"`
}

type SalesReport struct {
	From       string       `json:"from"`
	To         string       `json:"to"`
	Summary    SalesSummary `json:"summary"`
	ByDay      []Bucket     `json:"by_day"`
	ByHour     []Bucket     `json:"by_hour"`
	ByCashier  []Bucket     `json:"by_cashier"`
	ByRegister []Bucket     `json:"by_register"`
	TopItems   []TopItem    `json:"top_items"`
}

// SalesReport — from/to تاریخ میلادی YYYY-MM-DD (روز تهران)؛ registerID خالی = همه‌ی صندوق‌ها
func (s *Service) SalesReport(ctx context.Context, tenantID uuid.UUID, from, to string, registerID *uuid.UUID) (*SalesReport, error) {
	f, err1 := time.ParseInLocation("2006-01-02", from, s.tz)
	t, err2 := time.ParseInLocation("2006-01-02", to, s.tz)
	if err1 != nil || err2 != nil || t.Before(f) {
		return nil, rule("REPORT_DATES", "بازه‌ی تاریخ گزارش نامعتبر است")
	}
	if t.Sub(f) > 366*24*time.Hour {
		return nil, rule("REPORT_RANGE", "بازه‌ی گزارش حداکثر یک سال است")
	}
	end := t.AddDate(0, 0, 1)
	out := &SalesReport{From: from, To: to, ByDay: []Bucket{}, ByHour: []Bucket{}, ByCashier: []Bucket{}, ByRegister: []Bucket{}, TopItems: []TopItem{}}
	// فیلتر مشترک: شرکت، بازه، صندوق، فروش کامل‌شده
	const where = ` rs.tenant_id = $1 AND rs.created_at >= $2 AND rs.created_at < $3 AND ($4::uuid IS NULL OR rs.register_id = $4) AND rs.status = 'completed'`
	args := []any{tenantID, f, end, registerID}
	sm := &out.Summary
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(total), 0), COALESCE(SUM(cash), 0), COALESCE(SUM(card), 0), COALESCE(SUM(credit), 0)
	      FROM register_sales rs WHERE`+where, args...).Scan(&sm.Count, &sm.Total, &sm.Cash, &sm.Card, &sm.Credit); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(rr.total), 0), COALESCE(SUM(rr.refund_cash), 0)
	      FROM register_returns rr JOIN register_shifts sh ON sh.id = rr.shift_id
	     WHERE rr.tenant_id = $1 AND rr.created_at >= $2 AND rr.created_at < $3 AND ($4::uuid IS NULL OR sh.register_id = $4) AND rr.status = 'completed'`, args...).
		Scan(&sm.ReturnsCount, &sm.ReturnsTotal, &sm.Refunds); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	sm.Net = sm.Total.Sub(sm.ReturnsTotal)
	if sm.Count > 0 {
		sm.AvgTicket = sm.Total.Div(decimal.NewFromInt(int64(sm.Count))).Round(0)
	}
	buckets := func(sql string, dst *[]Bucket) error {
		rows, err := s.db.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b Bucket
			if err := rows.Scan(&b.Key, &b.Label, &b.Count, &b.Total); err != nil {
				return err
			}
			*dst = append(*dst, b)
		}
		return rows.Err()
	}
	local := `(rs.created_at AT TIME ZONE 'Asia/Tehran')`
	if err := buckets(`SELECT to_char(`+local+`::date, 'YYYY-MM-DD'), to_char(`+local+`::date, 'YYYY-MM-DD'), COUNT(*), SUM(rs.total)
	      FROM register_sales rs WHERE`+where+` GROUP BY 1 ORDER BY 1`, &out.ByDay); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := buckets(`SELECT EXTRACT(HOUR FROM `+local+`)::int::text, EXTRACT(HOUR FROM `+local+`)::int::text, COUNT(*), SUM(rs.total)
	      FROM register_sales rs WHERE`+where+` GROUP BY 1 ORDER BY 1::int`, &out.ByHour); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := buckets(`SELECT sh.user_id::text, COALESCE(u.full_name, '—'), COUNT(*), SUM(rs.total)
	      FROM register_sales rs JOIN register_shifts sh ON sh.id = rs.shift_id LEFT JOIN users u ON u.id = sh.user_id
	     WHERE`+where+` GROUP BY 1, 2 ORDER BY 4 DESC`, &out.ByCashier); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if err := buckets(`SELECT cr.id::text, cr.name, COUNT(*), SUM(rs.total)
	      FROM register_sales rs JOIN cash_registers cr ON cr.id = rs.register_id WHERE`+where+` GROUP BY 1, 2 ORDER BY 4 DESC`, &out.ByRegister); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	rows, err := s.db.Query(ctx, `SELECT l.variant_id, MAX(l.item_code), MAX(l.item_name), MAX(l.unit_name), SUM(l.quantity), SUM(l.net_amount)
	      FROM register_sales rs JOIN sale_invoice_lines l ON l.invoice_id = rs.invoice_id
	     WHERE`+where+` AND l.variant_id IS NOT NULL GROUP BY l.variant_id ORDER BY 6 DESC LIMIT 15`, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var it TopItem
		if err := rows.Scan(&it.VariantID, &it.Code, &it.Name, &it.Unit, &it.Quantity, &it.Amount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out.TopItems = append(out.TopItems, it)
	}
	return out, rows.Err()
}

// Package reports — پیشخوان و گزارش‌های فروشگاه (فقط‌خواندنی) روی فاکتورها و برگشت‌های فروشگاه.
// همه‌ی مبالغ خالص پس از کسر برگشت‌ها؛ «خالص» = مبلغ قبل از مالیات (پس از تخفیف و اضافات/کسورات).
package reports

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type Service struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Service { return &Service{db: db} }

// Kind — sale | purchase
type Kind string

const (
	Sale     Kind = "sale"
	Purchase Kind = "purchase"
)

func (k Kind) valid() bool { return k == Sale || k == Purchase }

// lineDocs — ردیف‌های فاکتور (+) و برگشت (−) در بازه‌ی [$2، $3]
func lineDocs(k Kind) string {
	return fmt.Sprintf(`
		SELECT l.line_type, COALESCE(l.variant_id, l.service_id) AS item_id, l.item_code, l.item_name, l.unit_name,
		       l.quantity AS qty, l.net_amount + l.allocated_charges AS net, l.vat_amount AS vat, i.party_id, i.invoice_date AS doc_date
		  FROM %[1]s_invoice_lines l JOIN %[1]s_invoices i ON i.id = l.invoice_id
		 WHERE i.tenant_id = $1 AND i.invoice_date BETWEEN $2 AND $3
		UNION ALL
		SELECT 'goods', l.variant_id, l.item_code, l.item_name, l.unit_name,
		       -l.quantity, -(l.net_amount + l.allocated_charges), -l.vat_amount, r.party_id, r.return_date
		  FROM %[1]s_return_lines l JOIN %[1]s_returns r ON r.id = l.return_id
		 WHERE r.tenant_id = $1 AND r.return_date BETWEEN $2 AND $3`, k)
}

// headDocs — سرفاکتورها (+) و برگشت‌ها (−): طرف حساب، تاریخ، خالص قبل از مالیات، مالیات، جمع
func headDocs(k Kind) string {
	return fmt.Sprintf(`
		SELECT i.party_id, i.invoice_date AS doc_date, i.final_amount - i.vat_total AS net, i.vat_total AS vat, i.final_amount AS total, 1 AS cnt, 0 AS rcnt
		  FROM %[1]s_invoices i WHERE i.tenant_id = $1 AND i.invoice_date BETWEEN $2 AND $3
		UNION ALL
		SELECT r.party_id, r.return_date, -(r.final_amount - r.vat_total), -r.vat_total, -r.final_amount, 0, 1
		  FROM %[1]s_returns r WHERE r.tenant_id = $1 AND r.return_date BETWEEN $2 AND $3`, k)
}

// Row — ردیف گزارش
type Row struct {
	Key         string          `json:"key"`
	Code        string          `json:"code"`
	Name        string          `json:"name"`
	Unit        string          `json:"unit,omitempty"`
	LineType    string          `json:"line_type,omitempty"`
	Quantity    decimal.Decimal `json:"quantity"`
	Count       int             `json:"count"`
	ReturnCount int             `json:"return_count"`
	Net         decimal.Decimal `json:"net"`
	VAT         decimal.Decimal `json:"vat"`
	Total       decimal.Decimal `json:"total"`
}

func parseRange(from, to string) (time.Time, time.Time, error) {
	f, err := time.Parse("2006-01-02", from)
	if err != nil {
		return f, f, apperror.New("REPORT_RANGE_INVALID", "تاریخ شروع نامعتبر است", 400)
	}
	t, err := time.Parse("2006-01-02", to)
	if err != nil || t.Before(f) {
		return f, t, apperror.New("REPORT_RANGE_INVALID", "تاریخ پایان نامعتبر است", 400)
	}
	return f, t, nil
}

// Report — by-item | by-party | by-day
func (s *Service) Report(ctx context.Context, tenantID uuid.UUID, k Kind, report, from, to string) ([]Row, error) {
	if !k.valid() {
		return nil, apperror.New("REPORT_KIND_INVALID", "نوع گزارش باید فروش یا خرید باشد", 400)
	}
	f, t, err := parseRange(from, to)
	if err != nil {
		return nil, err
	}
	var q string
	switch report {
	case "by-item":
		q = `WITH d AS (` + lineDocs(k) + `)
			SELECT d.item_id::text, d.item_code, d.item_name, d.unit_name, d.line_type, SUM(d.qty), 0, 0,
			       SUM(d.net), SUM(d.vat), SUM(d.net + d.vat)
			  FROM d GROUP BY d.item_id, d.item_code, d.item_name, d.unit_name, d.line_type ORDER BY SUM(d.net + d.vat) DESC`
	case "by-party":
		q = `WITH d AS (` + headDocs(k) + `)
			SELECT p.id::text, p.code, p.name, '', '', 0, SUM(d.cnt), SUM(d.rcnt), SUM(d.net), SUM(d.vat), SUM(d.total)
			  FROM d JOIN parties p ON p.id = d.party_id GROUP BY p.id, p.code, p.name ORDER BY SUM(d.total) DESC`
	case "by-day":
		q = `WITH d AS (` + headDocs(k) + `)
			SELECT d.doc_date::text, d.doc_date::text, '', '', '', 0, SUM(d.cnt), SUM(d.rcnt), SUM(d.net), SUM(d.vat), SUM(d.total)
			  FROM d GROUP BY d.doc_date ORDER BY d.doc_date`
	default:
		return nil, apperror.New("REPORT_UNKNOWN", "گزارش نامعتبر است", 400)
	}
	rows, err := s.db.Query(ctx, q, tenantID, f, t)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Key, &r.Code, &r.Name, &r.Unit, &r.LineType, &r.Quantity, &r.Count, &r.ReturnCount, &r.Net, &r.VAT, &r.Total); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Period — جمع یک نوع در یک بازه
type Period struct {
	Count       int             `json:"count"`
	Total       decimal.Decimal `json:"total"`
	ReturnCount int             `json:"return_count"`
	Returns     decimal.Decimal `json:"returns"`
}

type Recent struct {
	Kind      Kind            `json:"kind"`
	ID        uuid.UUID       `json:"id"`
	Number    int64           `json:"number"`
	Date      time.Time       `json:"date"`
	PartyName string          `json:"party_name"`
	Final     decimal.Decimal `json:"final_amount"`
}

type Dashboard struct {
	Today         map[Kind]Period `json:"today"`
	Month         map[Kind]Period `json:"month"`
	OpenProformas int             `json:"open_proformas"`
	TopItems      []Row           `json:"top_items"`
	TopParties    []Row           `json:"top_parties"`
	Recent        []Recent        `json:"recent"`
}

func (s *Service) period(ctx context.Context, tenantID uuid.UUID, k Kind, f, t time.Time) (Period, error) {
	var p Period
	err := s.db.QueryRow(ctx, `WITH d AS (`+headDocs(k)+`)
		SELECT COALESCE(SUM(cnt), 0), COALESCE(SUM(total) FILTER (WHERE cnt = 1), 0), COALESCE(SUM(rcnt), 0), COALESCE(-SUM(total) FILTER (WHERE rcnt = 1), 0) FROM d`,
		tenantID, f, t).Scan(&p.Count, &p.Total, &p.ReturnCount, &p.Returns)
	return p, err
}

// Dashboard — monthStart: آغاز ماه جاری (شمسی) از سمت کاربر
func (s *Service) Dashboard(ctx context.Context, tenantID uuid.UUID, today, monthStart string, kinds []Kind) (*Dashboard, error) {
	d0, d1, err := parseRange(today, today)
	if err != nil {
		return nil, err
	}
	m0, _, err := parseRange(monthStart, today)
	if err != nil {
		return nil, err
	}
	out := &Dashboard{Today: map[Kind]Period{}, Month: map[Kind]Period{}, TopItems: []Row{}, TopParties: []Row{}, Recent: []Recent{}}
	for _, k := range kinds {
		if out.Today[k], err = s.period(ctx, tenantID, k, d0, d1); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if out.Month[k], err = s.period(ctx, tenantID, k, m0, d1); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	hasSale := false
	for _, k := range kinds {
		hasSale = hasSale || k == Sale
	}
	if hasSale {
		_ = s.db.QueryRow(ctx, `SELECT count(*) FROM proforma_invoices f WHERE f.tenant_id = $1 AND f.valid_until >= CURRENT_DATE
		                         AND NOT EXISTS (SELECT 1 FROM sale_invoices s WHERE s.source_proforma_id = f.id)`, tenantID).Scan(&out.OpenProformas)
		items, err := s.Report(ctx, tenantID, Sale, "by-item", monthStart, today)
		if err != nil {
			return nil, err
		}
		parties, err := s.Report(ctx, tenantID, Sale, "by-party", monthStart, today)
		if err != nil {
			return nil, err
		}
		out.TopItems, out.TopParties = top(items, 5), top(parties, 5)
	}
	for _, k := range kinds {
		rows, err := s.db.Query(ctx, fmt.Sprintf(`SELECT i.id, i.invoice_number, i.invoice_date, p.name, i.final_amount FROM %s_invoices i JOIN parties p ON p.id = i.party_id
		                         WHERE i.tenant_id = $1 ORDER BY i.created_at DESC LIMIT 6`, k), tenantID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		for rows.Next() {
			r := Recent{Kind: k}
			if err := rows.Scan(&r.ID, &r.Number, &r.Date, &r.PartyName, &r.Final); err != nil {
				rows.Close()
				return nil, apperror.ErrInternal.Wrap(err)
			}
			out.Recent = append(out.Recent, r)
		}
		rows.Close()
	}
	return out, nil
}

func top(r []Row, n int) []Row {
	if len(r) > n {
		return r[:n]
	}
	return r
}

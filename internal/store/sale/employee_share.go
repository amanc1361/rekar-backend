package sale

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/shopspring/decimal"
)

const (
	SharePercentage = "percentage"
	ShareFixed      = "fixed_amount"
)

var hundred = decimal.NewFromInt(100)

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

// ShareAmount — سهم کارکن از مبلغ خالص ردیف خدمت (پس از تخفیف ردیف؛ بدون مالیات و اضافات/کسورات فاکتور)
func ShareAmount(shareType string, net, percent, fixed decimal.Decimal) (decimal.Decimal, error) {
	switch shareType {
	case SharePercentage:
		if percent.IsNegative() || percent.GreaterThan(hundred) {
			return decimal.Zero, bad("EMPLOYEE_SHARE_PERCENT_INVALID", "درصد سهم کارکن باید بین ۰ و ۱۰۰ باشد")
		}
		return net.Mul(percent).Div(hundred).Round(0), nil
	case ShareFixed:
		if fixed.IsNegative() {
			return decimal.Zero, bad("EMPLOYEE_SHARE_AMOUNT_INVALID", "مبلغ سهم کارکن نمی‌تواند منفی باشد")
		}
		if fixed.GreaterThan(net) {
			return decimal.Zero, bad("EMPLOYEE_SHARE_AMOUNT_INVALID", "مبلغ سهم کارکن از مبلغ خالص خدمت بیشتر است")
		}
		return fixed.Round(0), nil
	}
	return decimal.Zero, bad("EMPLOYEE_SHARE_TYPE_INVALID", "نوع سهم کارکن نامعتبر است (درصد یا مبلغ)")
}

// saveEmployeeShares — کارکن انجام‌دهنده و Snapshot سهم هر ردیف خدمت (پس از درج ردیف‌ها، در همان تراکنش).
// فقط اطلاعات تجاری/تحلیلی است: سند حسابداری، خزانه یا حقوقی ساخته نمی‌شود.
func saveEmployeeShares(ctx context.Context, tx pgx.Tx, tenantID, invoiceID uuid.UUID, r *invoicing.Resolved) error {
	var performers []uuid.UUID
	for _, l := range r.Lines {
		if l.In.PerformedByPartyID != nil {
			performers = append(performers, *l.In.PerformedByPartyID)
		}
	}
	employees := map[uuid.UUID]bool{}
	if len(performers) > 0 {
		rows, err := tx.Query(ctx, `SELECT id FROM parties WHERE tenant_id = $1 AND id = ANY($2) AND party_type = 'employee'`, tenantID, performers)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			employees[id] = true
		}
		rows.Close()
	}
	b := &pgx.Batch{}
	for i, l := range r.Lines {
		in := l.In
		hasShare := in.EmployeeShareType != "" || !in.EmployeeSharePercent.IsZero() || !in.EmployeeShareAmount.IsZero()
		if in.LineType != invoicing.LineService {
			if in.PerformedByPartyID != nil || hasShare {
				return bad("EMPLOYEE_SHARE_SERVICE_ONLY", fmt.Sprintf("ردیف %d: کارکن انجام‌دهنده و سهم فقط برای ردیف خدمت است", i+1))
			}
			continue
		}
		if in.PerformedByPartyID == nil {
			if hasShare {
				return bad("EMPLOYEE_REQUIRED", fmt.Sprintf("ردیف %d: برای سهم، کارکن انجام‌دهنده را انتخاب کنید", i+1))
			}
			continue
		}
		if !employees[*in.PerformedByPartyID] {
			return bad("EMPLOYEE_INVALID", fmt.Sprintf("ردیف %d: انجام‌دهنده باید طرف حساب از نوع «کارکن» همین شرکت باشد", i+1))
		}
		var typ *string
		var pct *decimal.Decimal
		amount := decimal.Zero
		if in.EmployeeShareType != "" {
			a, err := ShareAmount(in.EmployeeShareType, r.Totals.Lines[i].Net, in.EmployeeSharePercent, in.EmployeeShareAmount)
			if ae, ok := err.(*apperror.AppError); ok {
				return bad(ae.Code, fmt.Sprintf("ردیف %d: %s", i+1, ae.Message))
			}
			t := in.EmployeeShareType
			typ, amount = &t, a
			if t == SharePercentage {
				p := in.EmployeeSharePercent
				pct = &p
			}
		}
		b.Queue(`UPDATE sale_invoice_lines SET performed_by_party_id = $3, employee_share_type = $4, employee_share_percent = $5, employee_share_amount = $6
		          WHERE invoice_id = $1 AND line_no = $2`, invoiceID, i+1, *in.PerformedByPartyID, typ, pct, amount)
	}
	if b.Len() == 0 {
		return nil
	}
	return tx.SendBatch(ctx, b).Close()
}

// loadEmployeeShares — سهم کارکن ردیف‌های خدمت (یک Query) برای نمایش و ویرایش فاکتور
func loadEmployeeShares(ctx context.Context, db *pgxpool.Pool, invoiceID uuid.UUID, lines []invoicing.Line) error {
	rows, err := db.Query(ctx, `SELECT l.line_no, l.performed_by_party_id, p.code, p.name, COALESCE(l.employee_share_type, ''), l.employee_share_percent, l.employee_share_amount
		FROM sale_invoice_lines l JOIN parties p ON p.id = l.performed_by_party_id WHERE l.invoice_id = $1`, invoiceID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var no int
		s := &invoicing.EmployeeShare{}
		if err := rows.Scan(&no, &s.PartyID, &s.PartyCode, &s.PartyName, &s.Type, &s.Percent, &s.Amount); err != nil {
			return err
		}
		for i := range lines {
			if lines[i].LineNo == no {
				lines[i].EmployeeShare = s
			}
		}
	}
	return rows.Err()
}

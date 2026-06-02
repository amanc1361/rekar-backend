// Package statements — صورتحساب تامین‌کننده
package statements

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type UseCase struct {
	db *pgxpool.Pool
}

func NewUseCase(db *pgxpool.Pool) *UseCase {
	return &UseCase{db: db}
}

// StatementEntry — یک سطر در صورتحساب
type StatementEntry struct {
	Date        time.Time
	EntryType   string // "invoice" | "payment" | "return"
	DocumentID  uuid.UUID
	DocumentNum int
	Description string
	Debit       decimal.Decimal // افزایش بدهی تامین‌کننده
	Credit      decimal.Decimal // کاهش بدهی تامین‌کننده
	Balance     decimal.Decimal // مانده‌ی جاری
}

// SupplierStatement — صورتحساب کامل
type SupplierStatement struct {
	SupplierID     uuid.UUID
	SupplierName   string
	SupplierCode   string
	FromDate       time.Time
	ToDate         time.Time
	OpeningBalance decimal.Decimal // مانده ابتدای دوره
	TotalDebit     decimal.Decimal // مجموع بدهکاری
	TotalCredit    decimal.Decimal // مجموع بستانکاری
	ClosingBalance decimal.Decimal // مانده پایان دوره
	Entries        []*StatementEntry
}

// Generate — تولید صورتحساب تامین‌کننده برای یک بازه زمانی
func (uc *UseCase) Generate(
	ctx context.Context,
	tenantID, customerID uuid.UUID,
	from, to time.Time,
) (*SupplierStatement, error) {
	// خواندن اطلاعات تامین‌کننده
	var stmt SupplierStatement
	stmt.SupplierID = customerID
	stmt.FromDate = from
	stmt.ToDate = to

	err := uc.db.QueryRow(ctx,
		`SELECT code, name FROM suppliers WHERE id = $1 AND tenant_id = $2`,
		customerID, tenantID).Scan(&stmt.SupplierCode, &stmt.SupplierName)
	if err != nil {
		return nil, apperror.New("CUSTOMER_NOT_FOUND", "customer not found", 404)
	}

	// محاسبه‌ی مانده ابتدای دوره: همه‌ی فاکتورها و پرداخت‌های قبل از from
	openingQ := `
		SELECT
			COALESCE(SUM(CASE WHEN document_type = 'invoice' THEN total_amount ELSE 0 END), 0) -
			COALESCE(SUM(CASE WHEN document_type = 'return' THEN total_amount ELSE 0 END), 0)
		FROM purchase_documents
		WHERE tenant_id = $1 AND supplier_id = $2 AND status != 'voided' AND document_date < $3`
	var invSum decimal.Decimal
	if err := uc.db.QueryRow(ctx, openingQ, tenantID, customerID, from).Scan(&invSum); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	var paymentSum decimal.Decimal
	if err := uc.db.QueryRow(ctx,
		`SELECT COALESCE(SUM(amount), 0) FROM purchase_payments
		 WHERE tenant_id = $1 AND supplier_id = $2 AND status != 'voided' AND payment_date < $3`,
		tenantID, customerID, from).Scan(&paymentSum); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	stmt.OpeningBalance = invSum.Sub(paymentSum)

	// خواندن همه‌ی اسناد در بازه
	entries := []*StatementEntry{}

	// 1. فاکتورها (debit) و برگشت‌ها (credit)
	rows, err := uc.db.Query(ctx, `
		SELECT id, document_type, document_number, document_date, COALESCE(description, ''), total_amount
		FROM purchase_documents
		WHERE tenant_id = $1 AND supplier_id = $2 AND status != 'voided'
		  AND document_date BETWEEN $3 AND $4
		  AND document_type IN ('invoice', 'return')
		ORDER BY document_date, document_number`,
		tenantID, customerID, from, to)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var dtype, desc string
		var num int
		var date time.Time
		var amount decimal.Decimal
		if err := rows.Scan(&id, &dtype, &num, &date, &desc, &amount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		e := &StatementEntry{
			Date:        date,
			EntryType:   dtype,
			DocumentID:  id,
			DocumentNum: num,
			Description: desc,
		}
		if dtype == "invoice" {
			e.Debit = amount
		} else {
			e.Credit = amount
		}
		entries = append(entries, e)
	}

	// 2. پرداخت‌ها (credit)
	payRows, err := uc.db.Query(ctx, `
		SELECT id, payment_number, payment_date, COALESCE(description, ''), amount
		FROM purchase_payments
		WHERE tenant_id = $1 AND supplier_id = $2 AND status != 'voided'
		  AND payment_date BETWEEN $3 AND $4
		ORDER BY payment_date, payment_number`,
		tenantID, customerID, from, to)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer payRows.Close()

	for payRows.Next() {
		var id uuid.UUID
		var num int
		var date time.Time
		var desc string
		var amount decimal.Decimal
		if err := payRows.Scan(&id, &num, &date, &desc, &amount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		entries = append(entries, &StatementEntry{
			Date:        date,
			EntryType:   "payment",
			DocumentID:  id,
			DocumentNum: num,
			Description: desc,
			Credit:      amount,
		})
	}

	// 3. مرتب‌سازی همه entries بر اساس تاریخ
	sort.SliceStable(entries, func(i, j int) bool {
		if !entries[i].Date.Equal(entries[j].Date) {
			return entries[i].Date.Before(entries[j].Date)
		}
		// در یک تاریخ، invoice قبل از payment باشه (منطقی‌تره)
		return entries[i].EntryType < entries[j].EntryType
	})

	// 4. محاسبه‌ی مانده تجمعی
	balance := stmt.OpeningBalance
	for _, e := range entries {
		balance = balance.Add(e.Debit).Sub(e.Credit)
		e.Balance = balance
		stmt.TotalDebit = stmt.TotalDebit.Add(e.Debit)
		stmt.TotalCredit = stmt.TotalCredit.Add(e.Credit)
	}
	stmt.ClosingBalance = balance
	stmt.Entries = entries

	return &stmt, nil
}

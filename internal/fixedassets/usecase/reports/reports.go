// Package reports — گزارش‌های مدیریتی دارایی‌های ثابت
package reports

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Repo struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Repo { return &Repo{db: db} }

// ── ۱) Asset Register — لیست کامل وضعیت دارایی‌ها ───────────────

type AssetRegisterRow struct {
	AssetID                 string          `json:"asset_id"`
	AssetNo                 string          `json:"asset_no"`
	Name                    string          `json:"name"`
	CategoryName            string          `json:"category_name"`
	PurchaseDate            string          `json:"purchase_date"`
	InServiceDate           string          `json:"in_service_date"`
	AcquisitionCost         decimal.Decimal `json:"acquisition_cost"`
	AccumulatedDepreciation decimal.Decimal `json:"accumulated_depreciation"`
	BookValue               decimal.Decimal `json:"book_value"`
	Status                  string          `json:"status"`
	Location                string          `json:"location"`
	DepreciationMethod      string          `json:"depreciation_method"`
}

func (r *Repo) AssetRegister(ctx context.Context, tenantID uuid.UUID, categoryID *uuid.UUID, statusFilter string) ([]*AssetRegisterRow, error) {
	args := []any{tenantID}
	conds := []string{"a.tenant_id=$1"}
	if categoryID != nil {
		args = append(args, *categoryID)
		conds = append(conds, "a.category_id=$2")
	}
	if statusFilter != "" {
		args = append(args, statusFilter)
		conds = append(conds, "a.status=$"+itoa(len(args)))
	}
	q := `
		SELECT
			a.id::text, a.asset_no, a.name,
			COALESCE(c.name,''),
			TO_CHAR(a.purchase_date, 'YYYY-MM-DD'),
			TO_CHAR(a.in_service_date, 'YYYY-MM-DD'),
			a.acquisition_cost,
			a.accumulated_depreciation,
			(a.acquisition_cost - a.accumulated_depreciation),
			a.status::text,
			COALESCE(a.location, ''),
			a.depreciation_method::text
		FROM fa_assets a
		LEFT JOIN fa_categories c ON c.id = a.category_id
		WHERE ` + joinAND(conds) + `
		ORDER BY a.asset_no`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*AssetRegisterRow, 0)
	for rows.Next() {
		row := &AssetRegisterRow{}
		if err := rows.Scan(
			&row.AssetID, &row.AssetNo, &row.Name, &row.CategoryName,
			&row.PurchaseDate, &row.InServiceDate,
			&row.AcquisitionCost, &row.AccumulatedDepreciation, &row.BookValue,
			&row.Status, &row.Location, &row.DepreciationMethod,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── ۲) Asset Aging — گروه‌بندی دارایی‌ها بر اساس سن ────────────

type AssetAgingBucket struct {
	BucketLabel       string          `json:"bucket_label"`
	AssetCount        int             `json:"asset_count"`
	TotalCost         decimal.Decimal `json:"total_cost"`
	TotalAccDep       decimal.Decimal `json:"total_acc_dep"`
	TotalBookValue    decimal.Decimal `json:"total_book_value"`
}

func (r *Repo) AssetAging(ctx context.Context, tenantID uuid.UUID) ([]*AssetAgingBucket, error) {
	// سطل‌بندی بر اساس سن (به سال) از زمان بهره‌برداری
	q := `
		WITH buckets AS (
			SELECT
				CASE
					WHEN EXTRACT(YEAR FROM AGE(NOW(), in_service_date)) < 1 THEN '0-1'
					WHEN EXTRACT(YEAR FROM AGE(NOW(), in_service_date)) < 3 THEN '1-3'
					WHEN EXTRACT(YEAR FROM AGE(NOW(), in_service_date)) < 5 THEN '3-5'
					WHEN EXTRACT(YEAR FROM AGE(NOW(), in_service_date)) < 10 THEN '5-10'
					ELSE '10+'
				END AS bucket,
				acquisition_cost, accumulated_depreciation,
				(acquisition_cost - accumulated_depreciation) AS book_value
			FROM fa_assets
			WHERE tenant_id=$1 AND status NOT IN ('disposed','written_off')
		)
		SELECT
			bucket,
			COUNT(*),
			COALESCE(SUM(acquisition_cost), 0),
			COALESCE(SUM(accumulated_depreciation), 0),
			COALESCE(SUM(book_value), 0)
		FROM buckets
		GROUP BY bucket
		ORDER BY
			CASE bucket
				WHEN '0-1' THEN 1
				WHEN '1-3' THEN 2
				WHEN '3-5' THEN 3
				WHEN '5-10' THEN 4
				WHEN '10+' THEN 5
			END`

	rows, err := r.db.Query(ctx, q, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*AssetAgingBucket, 0)
	for rows.Next() {
		b := &AssetAgingBucket{}
		if err := rows.Scan(&b.BucketLabel, &b.AssetCount, &b.TotalCost, &b.TotalAccDep, &b.TotalBookValue); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, b)
	}
	return out, nil
}

// ── ۳) Disposal Summary ─────────────────────────────────────────

type DisposalSummaryRow struct {
	DisposalID          string          `json:"disposal_id"`
	DisposalNo          string          `json:"disposal_no"`
	DisposalDate        string          `json:"disposal_date"`
	DisposalType        string          `json:"disposal_type"`
	AssetNo             string          `json:"asset_no"`
	AssetName           string          `json:"asset_name"`
	CategoryName        string          `json:"category_name"`
	BookValueSnapshot   decimal.Decimal `json:"book_value_snapshot"`
	SaleAmount          decimal.Decimal `json:"sale_amount"`
	GainLoss            decimal.Decimal `json:"gain_loss"`
	BuyerName           string          `json:"buyer_name"`
}

type DisposalSummaryResult struct {
	Rows           []*DisposalSummaryRow `json:"rows"`
	TotalBookValue decimal.Decimal       `json:"total_book_value"`
	TotalSale      decimal.Decimal       `json:"total_sale"`
	TotalGain      decimal.Decimal       `json:"total_gain"`
	TotalLoss      decimal.Decimal       `json:"total_loss"`
	NetGainLoss    decimal.Decimal       `json:"net_gain_loss"`
}

func (r *Repo) DisposalSummary(ctx context.Context, tenantID uuid.UUID, startDate, endDate string) (*DisposalSummaryResult, error) {
	args := []any{tenantID}
	conds := []string{"d.tenant_id=$1"}
	if startDate != "" {
		args = append(args, startDate)
		conds = append(conds, "d.disposal_date >= $"+itoa(len(args))+"::date")
	}
	if endDate != "" {
		args = append(args, endDate)
		conds = append(conds, "d.disposal_date <= $"+itoa(len(args))+"::date")
	}

	q := `
		SELECT
			d.id::text, d.disposal_no,
			TO_CHAR(d.disposal_date, 'YYYY-MM-DD'),
			d.disposal_type::text,
			COALESCE(a.asset_no, ''), COALESCE(a.name, ''),
			COALESCE(c.name, ''),
			d.book_value_snapshot, d.sale_amount, d.gain_loss,
			COALESCE(d.buyer_name, '')
		FROM fa_disposals d
		LEFT JOIN fa_assets a ON a.id = d.asset_id
		LEFT JOIN fa_categories c ON c.id = a.category_id
		WHERE ` + joinAND(conds) + `
		ORDER BY d.disposal_date DESC`

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	result := &DisposalSummaryResult{
		Rows:           make([]*DisposalSummaryRow, 0),
		TotalBookValue: decimal.Zero,
		TotalSale:      decimal.Zero,
		TotalGain:      decimal.Zero,
		TotalLoss:      decimal.Zero,
	}
	for rows.Next() {
		row := &DisposalSummaryRow{}
		if err := rows.Scan(
			&row.DisposalID, &row.DisposalNo, &row.DisposalDate, &row.DisposalType,
			&row.AssetNo, &row.AssetName, &row.CategoryName,
			&row.BookValueSnapshot, &row.SaleAmount, &row.GainLoss,
			&row.BuyerName,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		result.Rows = append(result.Rows, row)
		result.TotalBookValue = result.TotalBookValue.Add(row.BookValueSnapshot)
		result.TotalSale = result.TotalSale.Add(row.SaleAmount)
		if row.GainLoss.IsPositive() {
			result.TotalGain = result.TotalGain.Add(row.GainLoss)
		} else if row.GainLoss.IsNegative() {
			result.TotalLoss = result.TotalLoss.Add(row.GainLoss.Abs())
		}
	}
	result.NetGainLoss = result.TotalGain.Sub(result.TotalLoss)
	return result, nil
}

// helpers
func joinAND(conds []string) string {
	if len(conds) == 0 {
		return "1=1"
	}
	out := conds[0]
	for i := 1; i < len(conds); i++ {
		out += " AND " + conds[i]
	}
	return out
}

func itoa(n int) string {
	// تبدیل ساده
	switch n {
	case 1: return "1"
	case 2: return "2"
	case 3: return "3"
	case 4: return "4"
	case 5: return "5"
	case 6: return "6"
	case 7: return "7"
	case 8: return "8"
	case 9: return "9"
	case 10: return "10"
	}
	// fallback (نباید برسد چون فیلتر کم است)
	s := ""
	if n < 0 {
		s = "-"
		n = -n
	}
	if n == 0 {
		return "0"
	}
	digits := []byte{}
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return s + string(digits)
}

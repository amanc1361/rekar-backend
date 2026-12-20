package repository

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ReportsRepo — کوئری‌های تجمیعی برای گزارش‌های تولید
type ReportsRepo struct{ db *pgxpool.Pool }

func NewReportsRepo(db *pgxpool.Pool) *ReportsRepo { return &ReportsRepo{db: db} }

// ── ۱) بهای تمام‌شده‌ی محصولات (Production Cost Report) ─────────────
//
// میانگین بهای واحد هر محصول از روی همه‌ی سفارش‌های تکمیل‌شده در بازه

type ProductionCostRow struct {
	ProductID     string `json:"product_id"`
	ProductCode   string `json:"product_code"`
	ProductName   string `json:"product_name"`
	OrderCount    int    `json:"order_count"`
	TotalProduced string `json:"total_produced"`
	TotalWasted   string `json:"total_wasted"`
	TotalCost     string `json:"total_cost"`
	AvgUnitCost   string `json:"avg_unit_cost"`
}

func (r *ReportsRepo) ProductionCost(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]*ProductionCostRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			p.id::text, p.code, p.name,
			COUNT(o.id)::int                                 AS order_count,
			COALESCE(SUM(o.produced_quantity), 0)::text      AS total_produced,
			COALESCE(SUM(o.wasted_quantity), 0)::text        AS total_wasted,
			COALESCE(SUM(o.total_cost), 0)::text    AS total_cost,
			CASE
				WHEN COALESCE(SUM(o.produced_quantity), 0) > 0
				THEN (SUM(o.total_cost) / SUM(o.produced_quantity))::text
				ELSE '0'
			END                                              AS avg_unit_cost
		FROM production_orders o
		JOIN products p ON p.id = o.product_id
		WHERE o.tenant_id = $1
		  AND o.status IN ('completed','closed')
		  AND (o.actual_end_date IS NULL OR o.actual_end_date BETWEEN $2 AND $3)
		GROUP BY p.id, p.code, p.name
		ORDER BY SUM(o.total_cost) DESC NULLS LAST`,
		tenantID, from, to)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*ProductionCostRow, 0)
	for rows.Next() {
		row := &ProductionCostRow{}
		if err := rows.Scan(&row.ProductID, &row.ProductCode, &row.ProductName,
			&row.OrderCount, &row.TotalProduced, &row.TotalWasted, &row.TotalCost, &row.AvgUnitCost); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── ۲) تحلیل ضایعات (Wastage Analysis) ────────────────────────────

type WastageRow struct {
	ProductID     string `json:"product_id"`
	ProductCode   string `json:"product_code"`
	ProductName   string `json:"product_name"`
	TotalPlanned  string `json:"total_planned"`
	TotalProduced string `json:"total_produced"`
	TotalWasted   string `json:"total_wasted"`
	WastagePct    string `json:"wastage_pct"`
}

func (r *ReportsRepo) WastageAnalysis(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]*WastageRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			p.id::text, p.code, p.name,
			COALESCE(SUM(o.planned_quantity), 0)::text   AS total_planned,
			COALESCE(SUM(o.produced_quantity), 0)::text  AS total_produced,
			COALESCE(SUM(o.wasted_quantity), 0)::text    AS total_wasted,
			CASE
				WHEN COALESCE(SUM(o.produced_quantity), 0) + COALESCE(SUM(o.wasted_quantity), 0) > 0
				THEN ROUND(
					(SUM(o.wasted_quantity) * 100.0 /
					 (SUM(o.produced_quantity) + SUM(o.wasted_quantity))), 2
				)::text
				ELSE '0'
			END                                          AS wastage_pct
		FROM production_orders o
		JOIN products p ON p.id = o.product_id
		WHERE o.tenant_id = $1
		  AND o.status IN ('completed', 'in_progress')
		  AND (o.actual_end_date IS NULL OR o.actual_end_date BETWEEN $2 AND $3)
		GROUP BY p.id, p.code, p.name
		HAVING COALESCE(SUM(o.wasted_quantity), 0) > 0
		ORDER BY SUM(o.wasted_quantity) DESC NULLS LAST`,
		tenantID, from, to)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*WastageRow, 0)
	for rows.Next() {
		row := &WastageRow{}
		if err := rows.Scan(&row.ProductID, &row.ProductCode, &row.ProductName,
			&row.TotalPlanned, &row.TotalProduced, &row.TotalWasted, &row.WastagePct); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── ۳) مصرف مواد در دوره (Material Consumption) ───────────────────

type MaterialConsumptionRow struct {
	ProductID   string `json:"product_id"`
	ProductCode string `json:"product_code"`
	ProductName string `json:"product_name"`
	TotalQty    string `json:"total_qty"`
	Unit        string `json:"unit"`
	TotalCost   string `json:"total_cost"`
	IssueCount  int    `json:"issue_count"`
}

func (r *ReportsRepo) MaterialConsumption(ctx context.Context, tenantID uuid.UUID, from, to time.Time) ([]*MaterialConsumptionRow, error) {
	// مصرف خالص = حواله‌ی ثبت‌شده منهای برگشت ثبت‌شده؛ مقدارها به واحد اصلی کالا (هر ردیف با ضریب واحد خودش)
	rows, err := r.db.Query(ctx, `
		WITH mv AS (
			SELECT mi.product_id AS pid, mi.issue_id AS issue_id,
			       COALESCE(il.base_quantity,mi.quantity * COALESCE(pu.conversion_factor, 1)) AS qty, mi.total_cost AS cost
			  FROM material_issue_items mi
			  JOIN material_issues m ON m.id = mi.issue_id
 LEFT JOIN inventory_transaction_lines il ON il.id=mi.inventory_line_id
			  LEFT JOIN product_units pu ON pu.product_id = mi.product_id AND pu.unit_id = mi.unit_id
			 WHERE m.tenant_id = $1 AND m.status = 'posted' AND m.issue_date BETWEEN $2 AND $3
			UNION ALL
			SELECT ii.product_id, NULL, -COALESCE(il.base_quantity,ri.quantity * COALESCE(pu.conversion_factor, 1)), -ri.total_cost
			  FROM material_return_items ri
			  JOIN material_returns rt ON rt.id = ri.return_id
 LEFT JOIN inventory_transaction_lines il ON il.id=ri.inventory_line_id
			  JOIN material_issue_items ii ON ii.id = ri.issue_item_id
			  LEFT JOIN product_units pu ON pu.product_id = ii.product_id AND pu.unit_id = ii.unit_id
			 WHERE rt.tenant_id = $1 AND rt.status = 'posted' AND rt.return_date BETWEEN $2 AND $3)
		SELECT
			p.id::text, p.code, p.name,
			COALESCE(SUM(mv.qty), 0)::text                 AS total_qty,
			COALESCE(MAX(bu.name), '')                     AS unit,
			COALESCE(SUM(mv.cost), 0)::text                AS total_cost,
			COUNT(DISTINCT mv.issue_id)::int               AS issue_count
		FROM mv
		JOIN products p ON p.id = mv.pid
		LEFT JOIN units bu ON bu.id = p.base_unit_id
		GROUP BY p.id, p.code, p.name
		ORDER BY SUM(mv.cost) DESC NULLS LAST`,
		tenantID, from, to)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*MaterialConsumptionRow, 0)
	for rows.Next() {
		row := &MaterialConsumptionRow{}
		if err := rows.Scan(&row.ProductID, &row.ProductCode, &row.ProductName,
			&row.TotalQty, &row.Unit, &row.TotalCost, &row.IssueCount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── ۴) پیشرفت سفارش‌های در جریان (In-Progress Orders) ─────────────

type InProgressRow struct {
	OrderID        string  `json:"order_id"`
	OrderNo        string  `json:"order_no"`
	ProductCode    string  `json:"product_code"`
	ProductName    string  `json:"product_name"`
	PlannedQty     string  `json:"planned_qty"`
	ProducedQty    string  `json:"produced_qty"`
	WastedQty      string  `json:"wasted_qty"`
	ProgressPct    string  `json:"progress_pct"`
	PlannedStart   *string `json:"planned_start"`
	PlannedEnd     *string `json:"planned_end"`
	DaysInProgress int     `json:"days_in_progress"`
}

func (r *ReportsRepo) InProgressOrders(ctx context.Context, tenantID uuid.UUID) ([]*InProgressRow, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			o.id::text, o.order_no, p.code, p.name,
			o.planned_quantity::text, o.produced_quantity::text, o.wasted_quantity::text,
			CASE WHEN o.planned_quantity > 0
				THEN ROUND((o.produced_quantity * 100.0 / o.planned_quantity), 2)::text
				ELSE '0' END AS progress_pct,
			o.planned_start_date::text,
			o.planned_end_date::text,
			CASE WHEN o.actual_start_date IS NOT NULL
				THEN (CURRENT_DATE - o.actual_start_date)::int
				ELSE 0 END AS days_in_progress
		FROM production_orders o
		JOIN products p ON p.id = o.product_id
		WHERE o.tenant_id = $1 AND o.status IN ('released','in_progress','on_hold')
		ORDER BY o.actual_start_date DESC NULLS LAST, o.created_at DESC`,
		tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*InProgressRow, 0)
	for rows.Next() {
		row := &InProgressRow{}
		if err := rows.Scan(&row.OrderID, &row.OrderNo, &row.ProductCode, &row.ProductName,
			&row.PlannedQty, &row.ProducedQty, &row.WastedQty, &row.ProgressPct,
			&row.PlannedStart, &row.PlannedEnd, &row.DaysInProgress); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, row)
	}
	return out, nil
}

// ── داشبورد تولید ──────────────────────────────────────────────────

func (r *ReportsRepo) Dashboard(ctx context.Context, tenantID uuid.UUID) (*domain.ProductionDashboard, error) {
	d := &domain.ProductionDashboard{}

	// شمارش سفارش به تفکیک وضعیت
	rows, err := r.db.Query(ctx, `
		SELECT status, COUNT(*)::bigint
		FROM production_orders
		WHERE tenant_id = $1
		GROUP BY status`, tenantID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var status string
			var cnt int64
			if err := rows.Scan(&status, &cnt); err != nil {
				continue
			}
			switch status {
			case "draft":
				d.DraftOrders = cnt
			case "approved":
				d.ApprovedOrders = cnt
			case "released":
				d.ReleasedOrders = cnt
			case "on_hold":
				d.OnHoldOrders = cnt
			case "closed":
				d.ClosedOrders = cnt
			case "in_progress":
				d.InProgressOrders = cnt
			case "completed":
				d.CompletedOrders = cnt
			case "cancelled":
				d.CancelledOrders = cnt
			}
			d.TotalOrders += cnt
		}
	}

	// آمار این ماه (سفارش‌های تکمیل‌شده)
	_ = r.db.QueryRow(ctx, `
		SELECT
			COUNT(*)::bigint,
			COALESCE(SUM(produced_quantity), 0),
			COALESCE(SUM(wasted_quantity), 0),
			COALESCE(SUM(total_cost), 0)
		FROM production_orders
		WHERE tenant_id = $1 AND status IN ('completed','closed')
		  AND actual_end_date >= date_trunc('month', NOW())`,
		tenantID).Scan(&d.CompletedThisMonth, &d.ProducedThisMonth, &d.WastedThisMonth, &d.CostThisMonth)

	// آمار کلی
	_ = r.db.QueryRow(ctx, `SELECT COUNT(*)::bigint FROM bills_of_materials WHERE tenant_id = $1`, tenantID).Scan(&d.TotalBOMs)
	_ = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(produced_quantity), 0), COALESCE(SUM(total_cost), 0)
		FROM production_orders
		WHERE tenant_id = $1 AND status IN ('completed','closed')`,
		tenantID).Scan(&d.TotalProduced, &d.TotalCost)

	// سفارش‌های در حال انجام (حداکثر ۱۰ تا)
	activeRows, err := r.db.Query(ctx, `
		SELECT o.id, o.order_no, COALESCE(p.name, ''),
		       o.planned_quantity, o.produced_quantity, o.status, o.planned_end_date
		FROM production_orders o
		LEFT JOIN products p ON p.id = o.product_id
		WHERE o.tenant_id = $1 AND o.status IN ('released','in_progress','on_hold')
		ORDER BY o.planned_end_date ASC NULLS LAST
		LIMIT 10`, tenantID)
	if err == nil {
		defer activeRows.Close()
		for activeRows.Next() {
			row := &domain.DashboardOrderRow{}
			if err := activeRows.Scan(&row.ID, &row.OrderNo, &row.ProductName,
				&row.PlannedQuantity, &row.ProducedQuantity, &row.Status, &row.PlannedEndDate); err != nil {
				continue
			}
			d.ActiveOrders = append(d.ActiveOrders, row)
		}
	}

	return d, nil
}

package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
	"time"
)

type WIPReport struct {
	HistoryCompleteFrom time.Time         `json:"history_complete_from"`
	PriorHistoryWarning bool              `json:"prior_history_warning"`
	AsOf                string            `json:"as_of"`
	Material            decimal.Decimal   `json:"material_cost"`
	Labor               decimal.Decimal   `json:"labor_cost"`
	Overhead            decimal.Decimal   `json:"overhead_cost"`
	Allocated           decimal.Decimal   `json:"allocated_cost"`
	Balance             decimal.Decimal   `json:"wip_cost"`
	Reconstructed       bool              `json:"reconstructed_history"`
	Total               int64             `json:"total"`
	Rows                []json.RawMessage `json:"rows"`
}

func (f *CostFlow) WIPAt(ctx context.Context, tenant, order uuid.UUID, asof string, page int) (*WIPReport, error) {
	if _, err := time.Parse("2006-01-02", asof); err != nil {
		return nil, bad("INVALID_DATE", "تاریخ گزارش معتبر نیست")
	}
	if page < 1 {
		page = 1
	}
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenant, order).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
	}
	out := &WIPReport{AsOf: asof, Rows: []json.RawMessage{}}
	if err := f.db.QueryRow(ctx, `SELECT installed_at FROM production_cost_history_metadata WHERE singleton`).Scan(&out.HistoryCompleteFrom); err != nil {
		return nil, err
	}
	out.PriorHistoryWarning = asof < out.HistoryCompleteFrom.Format("2006-01-02")
	if err := f.db.QueryRow(ctx, `SELECT COALESCE(SUM(material_amount),0),COALESCE(SUM(labor_amount),0),COALESCE(SUM(overhead_amount),0),COALESCE(SUM(allocated_amount),0),COALESCE(bool_or(reconstructed),false),count(*)FROM production_cost_events WHERE tenant_id=$1 AND production_order_id=$2 AND event_date<=$3`, tenant, order, asof).Scan(&out.Material, &out.Labor, &out.Overhead, &out.Allocated, &out.Reconstructed, &out.Total); err != nil {
		return nil, err
	}
	out.Balance = out.Material.Add(out.Labor).Add(out.Overhead).Sub(out.Allocated)
	rows, err := f.db.Query(ctx, `SELECT jsonb_build_object('id',id,'source_type',source_type,'source_id',source_id,'event_date',event_date,'material_cost',material_amount,'labor_cost',labor_amount,'overhead_cost',overhead_amount,'allocated_cost',allocated_amount,'recorded_at',recorded_at,'reconstructed',reconstructed)FROM production_cost_events WHERE tenant_id=$1 AND production_order_id=$2 AND event_date<=$3 ORDER BY event_date,recorded_at,id LIMIT 50 OFFSET $4`, tenant, order, asof, (page-1)*50)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw json.RawMessage
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out.Rows = append(out.Rows, raw)
	}
	return out, rows.Err()
}

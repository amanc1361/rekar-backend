package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type varianceRepo struct{ db *pgxpool.Pool }

func NewVarianceRepo(db *pgxpool.Pool) *varianceRepo { return &varianceRepo{db: db} }

// OrderVariance — انحراف یک سفارش تولید: برنامه در برابر واقعی.
//
// دو انحراف محاسبه می‌شود:
//   مقدار تولید: تولیدشده − برنامه‌ریزی‌شده
//   مواد: برای هر ماده، مقدار استاندارد (BOM × تولید واقعی) در برابر مصرف واقعی
//
// نکته: مبنای استاندارد «تولید واقعی» است نه «برنامه» — چون اگر نصف برنامه
// تولید شده، انتظار مصرف هم نصف است. این تفکیک انحراف مقدار از انحراف مصرف
// همان کاری است که حسابداری صنعتی می‌کند.
func (r *varianceRepo) OrderVariance(
	ctx context.Context, tenantID, orderID uuid.UUID,
) (*domain.ProductionVariance, error) {
	v := &domain.ProductionVariance{}
	err := r.db.QueryRow(ctx, `
		SELECT o.id, o.order_no, COALESCE(p.name,''), o.status,
		       o.planned_quantity, COALESCE(o.produced_quantity,0), COALESCE(o.wasted_quantity,0)
		FROM production_orders o
		LEFT JOIN products p ON p.id = o.product_id
		WHERE o.tenant_id = $1 AND o.id = $2`, tenantID, orderID,
	).Scan(&v.OrderID, &v.OrderNo, &v.ProductName, &v.Status,
		&v.PlannedQuantity, &v.ProducedQuantity, &v.WastedQuantity)
	if err != nil {
		return nil, apperror.ErrNotFound
	}
	v.QuantityVariance = v.ProducedQuantity.Sub(v.PlannedQuantity)

	// مواد: استاندارد از BOM (به ازای تولید واقعی) در برابر مصرف واقعی
	rows, err := r.db.Query(ctx, `
WITH produced AS (
  SELECT GREATEST(COALESCE(o.produced_quantity, 0), 0) AS qty, o.bom_id
  FROM production_orders o WHERE o.tenant_id = $1 AND o.id = $2
),
std AS (
  SELECT bi.component_product_id AS product_id,
         bi.unit,
         (bi.quantity * (SELECT qty FROM produced))::numeric AS std_qty
  FROM bom_items bi
  WHERE bi.bom_id = (SELECT bom_id FROM produced)
),
act AS (
  SELECT mii.product_id,
         SUM(mii.quantity)::numeric  AS act_qty,
         SUM(COALESCE(mii.total_cost, 0))::numeric AS act_cost
  FROM material_issue_items mii
  JOIN material_issues mi ON mi.id = mii.issue_id
  WHERE mi.tenant_id = $1 AND mi.production_order_id = $2
  GROUP BY mii.product_id
)
SELECT COALESCE(std.product_id, act.product_id) AS pid,
       COALESCE(p.code, ''), COALESCE(p.name, ''),
       COALESCE(std.unit, p.base_unit, ''),
       COALESCE(std.std_qty, 0),
       COALESCE(act.act_qty, 0),
       COALESCE(act.act_cost, 0)
FROM std
FULL OUTER JOIN act ON act.product_id = std.product_id
LEFT JOIN products p ON p.id = COALESCE(std.product_id, act.product_id)
ORDER BY 3`, tenantID, orderID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	for rows.Next() {
		m := &domain.MaterialVarianceRow{}
		if err := rows.Scan(&m.ProductID, &m.ProductCode, &m.ProductName, &m.Unit,
			&m.StandardQty, &m.ActualQty, &m.ActualCost); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		m.QtyVariance = m.ActualQty.Sub(m.StandardQty)
		// بهای استاندارد = مقدار استاندارد × نرخ واقعی مصرف
		if m.ActualQty.IsPositive() {
			rate := m.ActualCost.Div(m.ActualQty)
			m.StandardCost = m.StandardQty.Mul(rate).Round(2)
		}
		m.CostVariance = m.ActualCost.Sub(m.StandardCost)
		v.Materials = append(v.Materials, m)
		v.StandardMaterialCost = v.StandardMaterialCost.Add(m.StandardCost)
		v.ActualMaterialCost = v.ActualMaterialCost.Add(m.ActualCost)
	}
	v.MaterialCostVariance = v.ActualMaterialCost.Sub(v.StandardMaterialCost)

	// سربار و دستمزد از هزینه‌های ثبت‌شده‌ی سفارش
	_ = r.db.QueryRow(ctx, `
		SELECT COALESCE(SUM(amount), 0)::numeric
		FROM production_order_costs
		WHERE tenant_id = $1 AND production_order_id = $2`, tenantID, orderID).Scan(&v.OverheadCost)
	v.TotalActualCost = v.ActualMaterialCost.Add(v.OverheadCost).Add(v.LaborCost)
	return v, nil
}

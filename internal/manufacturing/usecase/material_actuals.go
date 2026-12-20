package usecase

import (
	"context"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type MaterialActual struct {
	ProductID        uuid.UUID
	Code, Name, Unit string
	Quantity, Cost   decimal.Decimal
}

// NetMaterialActuals reads the original base quantities fixed by Inventory,
// including returns at their original issue value. It never reprices materials.
func (f *CostFlow) NetMaterialActuals(ctx context.Context, tenantID, orderID uuid.UUID) ([]MaterialActual, error) {
	rows, err := f.db.Query(ctx, `WITH movements AS(
 SELECT ii.product_id,COALESCE(il.base_quantity,ii.quantity*COALESCE(pu.conversion_factor,1)) AS qty,ii.total_cost AS cost
 FROM material_issue_items ii JOIN material_issues m ON m.id=ii.issue_id
 LEFT JOIN inventory_transaction_lines il ON il.id=ii.inventory_line_id
 LEFT JOIN product_units pu ON pu.product_id=ii.product_id AND pu.unit_id=ii.unit_id
 WHERE m.tenant_id=$1 AND m.production_order_id=$2 AND m.status='posted'
 UNION ALL
 SELECT ii.product_id,-COALESCE(il.base_quantity,ri.quantity*COALESCE(pu.conversion_factor,1)),-ri.total_cost
 FROM material_return_items ri JOIN material_returns r ON r.id=ri.return_id JOIN material_issue_items ii ON ii.id=ri.issue_item_id
 LEFT JOIN inventory_transaction_lines il ON il.id=ri.inventory_line_id
 LEFT JOIN product_units pu ON pu.product_id=ii.product_id AND pu.unit_id=ii.unit_id
 WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND r.status='posted')
 SELECT p.id,p.code,p.name,COALESCE(u.name,''),SUM(m.qty),SUM(m.cost)
 FROM movements m JOIN products p ON p.id=m.product_id AND p.tenant_id=$1 LEFT JOIN units u ON u.id=p.base_unit_id
 GROUP BY p.id,p.code,p.name,u.name ORDER BY p.code`, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MaterialActual{}
	for rows.Next() {
		var a MaterialActual
		if err := rows.Scan(&a.ProductID, &a.Code, &a.Name, &a.Unit, &a.Quantity, &a.Cost); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

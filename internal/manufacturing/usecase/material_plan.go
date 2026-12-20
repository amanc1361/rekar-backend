package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/shopspring/decimal"
)

type plannedMaterial struct {
	ProductID, VariantID       uuid.UUID
	Code, Name, Unit, BaseUnit string
	UnitID                     *uuid.UUID
	Factor, Quantity           decimal.Decimal
}

func materialPlanInTx(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID) ([]plannedMaterial, *uuid.UUID, decimal.Decimal, error) {
	var raw []byte
	var bomID uuid.UUID
	var wh *uuid.UUID
	var planned decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT bom_id,bom_snapshot,source_warehouse_id,planned_quantity FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenantID, orderID).Scan(&bomID, &raw, &wh, &planned); err != nil {
		return nil, nil, planned, err
	}
	if len(raw) == 0 {
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(b)||jsonb_build_object('items',COALESCE((SELECT jsonb_agg(to_jsonb(i)||jsonb_build_object('factor',COALESCE(pu.conversion_factor,1),'component_code',p.code,'component_name',p.name,'base_unit',COALESCE(u.name,''))ORDER BY i.sort_order,i.id)
  FROM bom_items i JOIN products p ON p.id=i.component_product_id AND p.tenant_id=i.tenant_id LEFT JOIN product_units pu ON pu.product_id=i.component_product_id AND pu.unit_id=i.unit_id LEFT JOIN units u ON u.id=p.base_unit_id WHERE i.tenant_id=$1 AND i.bom_id=b.id),'[]'::jsonb))FROM bills_of_materials b WHERE b.tenant_id=$1 AND b.id=$2`, tenantID, bomID).Scan(&raw); err != nil {
			return nil, nil, planned, err
		}
	}
	var bom domain.BillOfMaterials
	if err := json.Unmarshal(raw, &bom); err != nil {
		return nil, nil, planned, err
	}
	if !bom.OutputQuantity.IsPositive() {
		return nil, nil, planned, bad("INVALID_BOM_OUTPUT", "مقدار مبنای فرمول نامعتبر است")
	}
	out := []plannedMaterial{}
	idx := map[string]int{}
	for _, item := range bom.Items {
		variant := item.ComponentVariantID
		if variant == nil {
			id, err := defaultVariant(ctx, tx, item.ComponentProductID)
			if err != nil {
				return nil, nil, planned, err
			}
			variant = &id
		}
		factor := item.Factor
		if !factor.IsPositive() {
			factor = decimal.NewFromInt(1)
		}
		q := item.Quantity.Mul(planned).Div(bom.OutputQuantity).Mul(decimal.NewFromInt(1).Add(item.WastagePercent.Div(decimal.NewFromInt(100))))
		key := variant.String() + "/" + item.Unit + "/" + factor.String()
		if i, ok := idx[key]; ok {
			out[i].Quantity = out[i].Quantity.Add(q)
			continue
		}
		idx[key] = len(out)
		out = append(out, plannedMaterial{ProductID: item.ComponentProductID, VariantID: *variant, Code: item.ComponentCode, Name: item.ComponentName, Unit: item.Unit, BaseUnit: item.BaseUnit, UnitID: item.UnitID, Factor: factor, Quantity: q})
	}
	var rework plannedMaterial
	err := tx.QueryRow(ctx, `SELECT p.id,v.id,p.code,p.name,COALESCE(u.name,''),p.base_unit_id,l.quantity FROM production_rework_links l JOIN production_receipts r ON r.id=l.source_receipt_id JOIN product_variants v ON v.id=r.variant_id AND v.tenant_id=l.tenant_id JOIN products p ON p.id=v.product_id AND p.tenant_id=l.tenant_id LEFT JOIN units u ON u.id=p.base_unit_id WHERE l.tenant_id=$1 AND l.rework_order_id=$2`, tenantID, orderID).Scan(&rework.ProductID, &rework.VariantID, &rework.Code, &rework.Name, &rework.Unit, &rework.UnitID, &rework.Quantity)
	if err != nil && err != pgx.ErrNoRows {
		return nil, nil, planned, err
	}
	if err == nil {
		rework.Factor = decimal.NewFromInt(1)
		rework.BaseUnit = rework.Unit
		out = append(out, rework)
	}
	return out, wh, planned, nil
}
func issuedByVariant(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID, drafts bool) (map[uuid.UUID]decimal.Decimal, error) {
	rows, err := tx.Query(ctx, `WITH movements AS(
 SELECT COALESCE(ii.variant_id,(SELECT id FROM product_variants WHERE product_id=ii.product_id ORDER BY is_default DESC,created_at LIMIT 1)) AS variant,COALESCE(il.base_quantity,ii.quantity*COALESCE(pu.conversion_factor,1)) AS qty
 FROM material_issue_items ii JOIN material_issues m ON m.id=ii.issue_id LEFT JOIN inventory_transaction_lines il ON il.id=ii.inventory_line_id LEFT JOIN product_units pu ON pu.product_id=ii.product_id AND pu.unit_id=ii.unit_id WHERE m.tenant_id=$1 AND m.production_order_id=$2 AND (m.status='posted' OR ($3 AND m.status='draft'))
 UNION ALL SELECT ri.variant_id,-COALESCE(il.base_quantity,ri.quantity*COALESCE(pu.conversion_factor,1))FROM material_return_items ri JOIN material_returns r ON r.id=ri.return_id JOIN material_issue_items ii ON ii.id=ri.issue_item_id LEFT JOIN inventory_transaction_lines il ON il.id=ri.inventory_line_id LEFT JOIN product_units pu ON pu.product_id=ii.product_id AND pu.unit_id=ii.unit_id WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND (r.status='posted' OR($3 AND r.status='draft')))
 SELECT variant,SUM(qty)FROM movements GROUP BY variant`, tenantID, orderID, drafts)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]decimal.Decimal{}
	for rows.Next() {
		var id uuid.UUID
		var q decimal.Decimal
		if err := rows.Scan(&id, &q); err != nil {
			return nil, err
		}
		out[id] = q
	}
	return out, rows.Err()
}

type OrderMaterialAvailability struct {
	AllSufficient bool                           `json:"all_sufficient"`
	Rows          []OrderMaterialAvailabilityRow `json:"rows"`
}
type OrderMaterialAvailabilityRow struct {
	ProductID uuid.UUID       `json:"product_id"`
	VariantID uuid.UUID       `json:"variant_id"`
	Code      string          `json:"product_code"`
	Name      string          `json:"product_name"`
	Unit      string          `json:"unit"`
	Gross     decimal.Decimal `json:"gross_required"`
	Issued    decimal.Decimal `json:"issued"`
	Required  decimal.Decimal `json:"required"`
	OnHand    decimal.Decimal `json:"on_hand"`
	Reserved  decimal.Decimal `json:"reserved"`
	Available decimal.Decimal `json:"available"`
	Shortage  decimal.Decimal `json:"shortage"`
}

func (f *CostFlow) materialAvailabilityInTx(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID) (*OrderMaterialAvailability, error) {
	plan, wh, _, err := materialPlanInTx(ctx, tx, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	out := &OrderMaterialAvailability{AllSufficient: true, Rows: []OrderMaterialAvailabilityRow{}}
	if wh == nil && len(plan) > 0 {
		return nil, bad("NO_WAREHOUSE", "انبار مبدأ مواد را تعیین کنید")
	}
	actual, err := issuedByVariant(ctx, tx, tenantID, orderID, false)
	if err != nil {
		return nil, err
	}
	idx := map[uuid.UUID]int{}
	for _, p := range plan {
		if i, ok := idx[p.VariantID]; ok {
			out.Rows[i].Gross = out.Rows[i].Gross.Add(p.Quantity.Mul(p.Factor))
			continue
		}
		idx[p.VariantID] = len(out.Rows)
		out.Rows = append(out.Rows, OrderMaterialAvailabilityRow{ProductID: p.ProductID, VariantID: p.VariantID, Code: p.Code, Name: p.Name, Unit: p.BaseUnit, Gross: p.Quantity.Mul(p.Factor)})
	}
	for i := range out.Rows {
		r := &out.Rows[i]
		r.Issued = actual[r.VariantID]
		r.Required = decimal.Max(r.Gross.Sub(r.Issued), decimal.Zero)
		b, err := f.inv.StockBalanceInTx(ctx, tx, tenantID, *wh, r.VariantID)
		if err != nil {
			return nil, err
		}
		r.OnHand = b.OnHand
		r.Reserved = b.Reserved
		r.Available = b.Available
		r.Shortage = decimal.Max(r.Required.Sub(r.Available), decimal.Zero)
		if r.Shortage.IsPositive() {
			out.AllSufficient = false
		}
	}
	return out, nil
}
func (f *CostFlow) OrderAvailability(ctx context.Context, tenantID, orderID uuid.UUID) (*OrderMaterialAvailability, error) {
	var out *OrderMaterialAvailability
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := lockOrder(ctx, tx, tenantID, orderID); err != nil {
			return err
		}
		var err error
		out, err = f.materialAvailabilityInTx(ctx, tx, tenantID, orderID)
		return err
	})
	return out, err
}

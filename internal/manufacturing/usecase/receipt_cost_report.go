package usecase

import (
	"context"
	"errors"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type ReceiptCostBreakdown struct {
	DefectiveQuantity       decimal.Decimal           `json:"defective_quantity"`
	DefectiveInventoryValue decimal.Decimal           `json:"defective_inventory_value"`
	EstimatedMinutes        decimal.Decimal           `json:"estimated_minutes"`
	ActualMinutes           *decimal.Decimal          `json:"actual_minutes"`
	Materials               []ReceiptMaterialVariance `json:"materials"`
	ReceiptID               uuid.UUID                 `json:"receipt_id"`
	Material                decimal.Decimal           `json:"material_cost"`
	Labor                   decimal.Decimal           `json:"labor_cost"`
	Overhead                decimal.Decimal           `json:"overhead_cost"`
	Total                   decimal.Decimal           `json:"total_cost"`
	InventoryValue          decimal.Decimal           `json:"inventory_value"`
	WasteCost               decimal.Decimal           `json:"waste_cost"`
	RecoveryValue           decimal.Decimal           `json:"scrap_recovery_value"`
	DefectLoss              decimal.Decimal           `json:"defect_loss"`
	HealthyQuantity         decimal.Decimal           `json:"healthy_quantity"`
	UnitCost                *decimal.Decimal          `json:"unit_cost"`
}

type ReceiptMaterialVariance struct {
	VariantID   uuid.UUID       `json:"variant_id"`
	Name        string          `json:"name"`
	Unit        string          `json:"unit"`
	Suggested   decimal.Decimal `json:"suggested_quantity"`
	Actual      decimal.Decimal `json:"actual_quantity"`
	Variance    decimal.Decimal `json:"variance_quantity"`
	ActualValue decimal.Decimal `json:"actual_value"`
}

func (f *CostFlow) ReceiptCost(ctx context.Context, tenantID, receiptID uuid.UUID) (*ReceiptCostBreakdown, error) {
	out := &ReceiptCostBreakdown{ReceiptID: receiptID}
	var status, mode, kind string
	err := f.db.QueryRow(ctx, `SELECT status,pricing_mode,output_kind,quantity,total_cost,waste_cost,scrap_recovery_value,defect_loss,defective_quantity,defective_inventory_value,actual_minutes,COALESCE((SELECT (o.bom_snapshot->>'minutes_per_unit')::numeric FROM production_orders o WHERE o.id=r.production_order_id AND o.tenant_id=r.tenant_id),0)*(r.quantity+r.defective_quantity+r.wasted_quantity) FROM production_receipts r WHERE r.tenant_id=$1 AND r.id=$2`, tenantID, receiptID).
		Scan(&status, &mode, &kind, &out.HealthyQuantity, &out.InventoryValue, &out.WasteCost, &out.RecoveryValue, &out.DefectLoss, &out.DefectiveQuantity, &out.DefectiveInventoryValue, &out.ActualMinutes, &out.EstimatedMinutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "رسید یافت نشد", 404)
	}
	if err != nil {
		return nil, err
	}
	if status != "posted" || mode != "receipt" {
		return nil, bad("RECEIPT_COST_NOT_AVAILABLE", "جزئیات بهای مستقل فقط برای رسید قطعیِ دارای هزینه رسیدی در دسترس است")
	}
	if kind == "defective" {
		out.HealthyQuantity = decimal.Zero
	}
	if err := f.db.QueryRow(ctx, `SELECT COALESCE(SUM(total_cost),0) FROM material_issues WHERE tenant_id=$1 AND receipt_id=$2 AND status='posted'`, tenantID, receiptID).Scan(&out.Material); err != nil {
		return nil, err
	}
	if err := f.db.QueryRow(ctx, `SELECT COALESCE(SUM(amount) FILTER(WHERE cost_type='labor'),0),COALESCE(SUM(amount) FILTER(WHERE cost_type='overhead'),0) FROM production_order_costs WHERE tenant_id=$1 AND receipt_id=$2`, tenantID, receiptID).Scan(&out.Labor, &out.Overhead); err != nil {
		return nil, err
	}
	out.Total = out.Material.Add(out.Labor).Add(out.Overhead)
	if err := f.receiptMaterialVariance(ctx, tenantID, receiptID, out); err != nil {
		return nil, err
	}
	if out.HealthyQuantity.IsPositive() {
		unit := out.InventoryValue.Div(out.HealthyQuantity).Round(4)
		out.UnitCost = &unit
	}
	return out, nil
}

func (f *CostFlow) receiptMaterialVariance(ctx context.Context, tenantID, receiptID uuid.UUID, out *ReceiptCostBreakdown) error {
	tx, err := f.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var orderID uuid.UUID
	var units decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT production_order_id,quantity+defective_quantity+wasted_quantity FROM production_receipts WHERE tenant_id=$1 AND id=$2`, tenantID, receiptID).Scan(&orderID, &units); err != nil {
		return err
	}
	plan, _, planned, err := materialPlanInTx(ctx, tx, tenantID, orderID)
	if err != nil {
		return err
	}
	rows := map[uuid.UUID]*ReceiptMaterialVariance{}
	if planned.IsPositive() {
		for _, item := range plan {
			r := rows[item.VariantID]
			if r == nil {
				r = &ReceiptMaterialVariance{VariantID: item.VariantID, Name: item.Name, Unit: item.BaseUnit}
				rows[item.VariantID] = r
			}
			r.Suggested = r.Suggested.Add(item.Quantity.Mul(item.Factor).Mul(units).Div(planned).Round(4))
		}
	}
	actual, err := tx.Query(ctx, `SELECT COALESCE(ii.variant_id,il.variant_id),COALESCE(c.display_name,''),COALESCE(c.base_unit,''),SUM(COALESCE(il.base_quantity,ii.quantity)),SUM(COALESCE(il.total_cost,ii.total_cost)) FROM material_issues m JOIN material_issue_items ii ON ii.issue_id=m.id AND ii.tenant_id=m.tenant_id LEFT JOIN inventory_transaction_lines il ON il.id=ii.inventory_line_id LEFT JOIN variant_catalog c ON c.tenant_id=m.tenant_id AND c.variant_id=COALESCE(ii.variant_id,il.variant_id) WHERE m.tenant_id=$1 AND m.receipt_id=$2 AND m.status='posted' GROUP BY COALESCE(ii.variant_id,il.variant_id),c.display_name,c.base_unit`, tenantID, receiptID)
	if err != nil {
		return err
	}
	for actual.Next() {
		var id uuid.UUID
		var name, unit string
		var qty, value decimal.Decimal
		if err := actual.Scan(&id, &name, &unit, &qty, &value); err != nil {
			actual.Close()
			return err
		}
		r := rows[id]
		if r == nil {
			r = &ReceiptMaterialVariance{VariantID: id, Name: name, Unit: unit}
			rows[id] = r
		}
		r.Actual = r.Actual.Add(qty)
		r.ActualValue = r.ActualValue.Add(value)
	}
	err = actual.Err()
	actual.Close()
	if err != nil {
		return err
	}
	out.Materials = make([]ReceiptMaterialVariance, 0, len(rows))
	for _, r := range rows {
		r.Variance = r.Actual.Sub(r.Suggested)
		out.Materials = append(out.Materials, *r)
	}
	sort.Slice(out.Materials, func(i, j int) bool { return out.Materials[i].Name < out.Materials[j].Name })
	return nil
}

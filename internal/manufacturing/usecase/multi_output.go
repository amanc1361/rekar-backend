package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type OrderOutput struct {
	ID            uuid.UUID       `json:"id"`
	VariantID     uuid.UUID       `json:"variant_id"`
	ProductID     uuid.UUID       `json:"product_id"`
	Name          string          `json:"name"`
	Code          string          `json:"code"`
	Unit          string          `json:"unit"`
	Role          string          `json:"role"`
	Planned       decimal.Decimal `json:"planned_quantity"`
	Weight        decimal.Decimal `json:"weight"`
	SalesValue    decimal.Decimal `json:"sales_value"`
	FinishingCost decimal.Decimal `json:"finishing_cost"`
	DirectAmount  decimal.Decimal `json:"direct_amount"`
	Credit        decimal.Decimal `json:"credit_per_unit"`
	Received      decimal.Decimal `json:"received_quantity"`
	Allocated     decimal.Decimal `json:"allocated_cost"`
}
type OutputPlan struct {
	Method string        `json:"method"`
	Rows   []OrderOutput `json:"rows"`
}

func OutputWeight(o OrderOutput, method string) decimal.Decimal {
	switch method {
	case "quantity":
		return o.Planned
	case "sales_value":
		return o.Planned.Mul(o.SalesValue)
	case "nrv":
		return o.Planned.Mul(decimal.Max(o.SalesValue.Sub(o.FinishingCost), decimal.Zero))
	case "direct":
		return o.DirectAmount
	default:
		return o.Planned.Mul(o.Weight)
	}
}
func AllocateOutput(pool decimal.Decimal, method string, rows []OrderOutput, id uuid.UUID, qty decimal.Decimal) (decimal.Decimal, error) {
	var target *OrderOutput
	fixedFuture, totalWeight := decimal.Zero, decimal.Zero
	for i := range rows {
		o := &rows[i]
		if o.ID == id {
			target = o
		}
		left := decimal.Max(o.Planned.Sub(o.Received), decimal.Zero)
		if o.Role == "byproduct" && o.Credit.IsPositive() {
			fixedFuture = fixedFuture.Add(decimal.Max(o.Planned.Mul(o.Credit).Round(2).Sub(o.Allocated), decimal.Zero))
		} else if method == "direct" {
			fixedFuture = fixedFuture.Add(decimal.Max(o.DirectAmount.Sub(o.Allocated), decimal.Zero))
		} else {
			totalWeight = totalWeight.Add(OutputWeight(*o, method).Mul(left).Div(o.Planned))
		}
	}
	if target == nil {
		return decimal.Zero, bad("OUTPUT_NOT_FOUND", "خروجی متعلق به این دستور نیست")
	}
	left := decimal.Max(target.Planned.Sub(target.Received), decimal.Zero)
	if qty.GreaterThan(left) {
		return decimal.Zero, bad("OUTPUT_EXCEEDS_PLAN", "مقدار این خروجی از برنامه باقی‌مانده بیشتر است؛ برنامه خروجی‌ها را پیش از آزادسازی تعیین کنید")
	}
	if pool.LessThan(fixedFuture.Round(2)) {
		return decimal.Zero, bad("OUTPUT_CREDIT_EXCEEDS_COST", "بهای واقعی برای اعتبار محصول فرعی یا سهم مستقیم کافی نیست")
	}
	if target.Role == "byproduct" && target.Credit.IsPositive() {
		if qty.Equal(left) {
			return target.Planned.Mul(target.Credit).Round(2).Sub(target.Allocated), nil
		}
		return qty.Mul(target.Credit).Round(2), nil
	}
	if method == "direct" {
		if !pool.Equal(fixedFuture.Round(2)) {
			return decimal.Zero, bad("DIRECT_ALLOCATION_UNBALANCED", "جمع سهم‌های مستقیم باقی‌مانده باید با بهای واقعی تخصیص‌نیافته برابر باشد؛ هزینه‌ها را پیش از رسید نهایی کنید")
		}
		if qty.Equal(left) {
			return target.DirectAmount.Sub(target.Allocated), nil
		}
		return target.DirectAmount.Mul(qty).Div(target.Planned).Round(2), nil
	}
	if !totalWeight.IsPositive() {
		return decimal.Zero, bad("OUTPUT_BASIS_ZERO", "مبنای تخصیص خروجی‌ها صفر است")
	}
	value := pool.Sub(fixedFuture).Mul(OutputWeight(*target, method)).Mul(qty).Div(target.Planned).Div(totalWeight).Round(2)
	if qty.Equal(left) && OutputWeight(*target, method).Mul(left).Div(target.Planned).Equal(totalWeight) {
		value = pool.Sub(fixedFuture)
	}
	return value, nil
}
func loadOutputs(ctx context.Context, tx pgx.Tx, tenant, order uuid.UUID) (*OutputPlan, error) {
	out := &OutputPlan{Rows: []OrderOutput{}}
	if err := tx.QueryRow(ctx, `SELECT output_allocation_method FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenant, order).Scan(&out.Method); err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
		}
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT x.id,x.variant_id,v.product_id,c.display_name,c.code,c.base_unit,x.role,x.planned_quantity,x.weight,x.sales_value,x.finishing_cost,x.direct_amount,x.credit_per_unit,COALESCE((SELECT SUM(quantity+defective_quantity+wasted_quantity)FROM production_receipts r WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND r.order_output_id=x.id AND r.status='posted'),0),COALESCE((SELECT SUM(total_cost+defective_inventory_value+waste_cost+scrap_recovery_value+defect_loss)FROM production_receipts r WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND r.order_output_id=x.id AND r.status='posted'),0)FROM production_order_outputs x JOIN product_variants v ON v.id=x.variant_id AND v.tenant_id=x.tenant_id JOIN variant_catalog c ON c.variant_id=x.variant_id AND c.tenant_id=x.tenant_id WHERE x.tenant_id=$1 AND x.production_order_id=$2 ORDER BY x.role,x.id`, tenant, order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o OrderOutput
		if err := rows.Scan(&o.ID, &o.VariantID, &o.ProductID, &o.Name, &o.Code, &o.Unit, &o.Role, &o.Planned, &o.Weight, &o.SalesValue, &o.FinishingCost, &o.DirectAmount, &o.Credit, &o.Received, &o.Allocated); err != nil {
			return nil, err
		}
		out.Rows = append(out.Rows, o)
	}
	return out, rows.Err()
}
func (f *CostFlow) OutputPlan(ctx context.Context, tenant, order uuid.UUID) (*OutputPlan, error) {
	var out *OutputPlan
	err := f.inTx(ctx, func(tx pgx.Tx) error { var err error; out, err = loadOutputs(ctx, tx, tenant, order); return err })
	return out, err
}
func (f *CostFlow) SaveOutputPlan(ctx context.Context, tenant, user, order uuid.UUID, in OutputPlan) error {
	if in.Method != "quantity" && in.Method != "sales_value" && in.Method != "nrv" && in.Method != "weighted" && in.Method != "direct" {
		return bad("INVALID_ALLOCATION_METHOD", "روش تخصیص معتبر نیست")
	}
	if (len(in.Rows) > 0 && len(in.Rows) < 2) || len(in.Rows) > 100 {
		return bad("INVALID_OUTPUTS", "برنامه چندمحصولی باید دو تا ۱۰۰ خروجی داشته باشد")
	}
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		if o.Status != "draft" {
			return bad("ORDER_NOT_EDITABLE", "خروجی‌ها فقط در پیش‌نویس قابل تغییرند")
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2)OR EXISTS(SELECT 1 FROM production_rework_links WHERE tenant_id=$1 AND rework_order_id=$2)`, tenant, order).Scan(&used); err != nil {
			return err
		}
		if used {
			return bad("OUTPUT_PLAN_IN_USE", "ابتدا پیش‌نویس رسیدها را حذف کنید؛ دوباره‌کاری تک‌محصولی است")
		}
		main := 0
		seen := map[uuid.UUID]bool{}
		for i := range in.Rows {
			x := &in.Rows[i]
			if seen[x.VariantID] {
				return bad("DUPLICATE_OUTPUT", "گونه خروجی تکراری است")
			}
			seen[x.VariantID] = true
			if !x.Planned.IsPositive() || !x.Planned.Equal(x.Planned.Round(4)) || x.Credit.IsNegative() || x.SalesValue.IsNegative() || x.FinishingCost.IsNegative() || x.DirectAmount.IsNegative() {
				return bad("INVALID_OUTPUT_AMOUNT", "مقدار و مبالغ خروجی معتبر نیستند")
			}
			if !x.Credit.Equal(x.Credit.Round(4)) || !x.SalesValue.Equal(x.SalesValue.Round(4)) || !x.FinishingCost.Equal(x.FinishingCost.Round(4)) || !x.DirectAmount.Equal(x.DirectAmount.Round(2)) || !x.Weight.Equal(x.Weight.Round(6)) {
				return bad("INVALID_OUTPUT_PRECISION", "دقت مبنا و مبالغ خروجی بیش از محدوده سامانه است")
			}
			if !x.Weight.IsPositive() {
				x.Weight = decimal.NewFromInt(1)
			}
			if err := tx.QueryRow(ctx, `SELECT v.product_id FROM product_variants v JOIN products p ON p.id=v.product_id AND p.tenant_id=v.tenant_id WHERE v.tenant_id=$1 AND v.id=$2 AND v.is_active AND p.is_active`, tenant, x.VariantID).Scan(&x.ProductID); err != nil {
				if err == pgx.ErrNoRows {
					return bad("INVALID_OUTPUT_VARIANT", "گونه خروجی فعال و متعلق به شرکت انتخاب کنید")
				}
				return err
			}
			if x.Role == "main" {
				main++
				if x.ProductID != o.ProductID || !x.Planned.Equal(o.Planned) {
					return bad("MAIN_OUTPUT_MISMATCH", "خروجی اصلی باید محصول و مقدار برنامه دستور باشد")
				}
			} else if x.Role != "joint" && x.Role != "byproduct" {
				return bad("INVALID_OUTPUT_ROLE", "نقش خروجی معتبر نیست")
			}
			if x.Role != "byproduct" && !x.Credit.IsZero() {
				return bad("INVALID_BYPRODUCT_CREDIT", "اعتبار فقط برای محصول فرعی مجاز است")
			}
			if !(x.Role == "byproduct" && x.Credit.IsPositive()) && !OutputWeight(*x, in.Method).IsPositive() {
				return bad("OUTPUT_BASIS_ZERO", "مبنای تخصیص هر خروجی باید مثبت باشد")
			}
		}
		if len(in.Rows) > 0 && main != 1 {
			return bad("MAIN_OUTPUT_REQUIRED", "دقیقاً یک خروجی اصلی لازم است")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM production_order_outputs WHERE tenant_id=$1 AND production_order_id=$2`, tenant, order); err != nil {
			return err
		}
		for _, x := range in.Rows {
			if _, err := tx.Exec(ctx, `INSERT INTO production_order_outputs(tenant_id,production_order_id,variant_id,role,planned_quantity,weight,sales_value,finishing_cost,direct_amount,credit_per_unit)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, tenant, order, x.VariantID, x.Role, x.Planned, x.Weight, x.SalesValue, x.FinishingCost, x.DirectAmount, x.Credit); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE production_orders SET output_allocation_method=$3,updated_at=now()WHERE tenant_id=$1 AND id=$2`, tenant, order, in.Method); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, order, "production_order", "output_plan_saved", nil, in)
	})
}
func validateOutputsComplete(ctx context.Context, tx pgx.Tx, tenant, order uuid.UUID) error {
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_order_outputs x WHERE tenant_id=$1 AND production_order_id=$2 AND planned_quantity>COALESCE((SELECT SUM(quantity+defective_quantity+wasted_quantity)FROM production_receipts r WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND r.order_output_id=x.id AND r.status='posted'),0))`, tenant, order).Scan(&pending); err != nil {
		return err
	}
	if pending {
		return bad("OUTPUTS_PENDING", "همه خروجی‌های برنامه چندمحصولی را تعیین تکلیف کنید")
	}
	return nil
}
func outputSnapshot(plan *OutputPlan, target OrderOutput, pool, amount decimal.Decimal) []byte {
	raw, _ := json.Marshal(map[string]any{"method": plan.Method, "outputs": plan.Rows, "target_id": target.ID, "pool_before": pool, "allocated_amount": amount})
	return raw
}

func validateMainOutput(ctx context.Context, tx pgx.Tx, tenant, order uuid.UUID) error {
	var invalid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_order_outputs x JOIN production_orders o ON o.id=x.production_order_id AND o.tenant_id=x.tenant_id WHERE x.tenant_id=$1 AND x.production_order_id=$2 AND x.role='main'AND(x.planned_quantity<>o.planned_quantity OR(x.variant_id IS DISTINCT FROM NULLIF(o.bom_snapshot->>'output_variant_id','')::uuid)))`, tenant, order).Scan(&invalid); err != nil {
		return err
	}
	if invalid {
		return bad("MAIN_OUTPUT_MISMATCH", "گونه و مقدار خروجی اصلی باید با نسخه فرمول و برنامه دستور برابر باشد")
	}
	return nil
}

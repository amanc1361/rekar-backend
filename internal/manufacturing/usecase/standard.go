package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
	"strings"
	"time"
)

func ValidateStandardCost(in domain.StandardCost) error {
	if strings.TrimSpace(in.Code) == "" || len(in.Code) > 50 || strings.TrimSpace(in.Name) == "" || len(in.Name) > 200 || strings.TrimSpace(in.Version) == "" || len(in.Version) > 20 {
		return bad("INVALID_STANDARD", "کد، نام و نسخه بهای استاندارد الزامی است")
	}
	if _, err := time.Parse("2006-01-02", in.ValidFrom); err != nil {
		return bad("INVALID_STANDARD_DATE", "تاریخ شروع اعتبار را وارد کنید")
	}
	if in.ValidTo != nil {
		if _, err := time.Parse("2006-01-02", *in.ValidTo); err != nil || *in.ValidTo < in.ValidFrom {
			return bad("INVALID_STANDARD_DATE", "بازه اعتبار نامعتبر است")
		}
	}
	for _, q := range []decimal.Decimal{in.MaterialPerUnit, in.LaborPerUnit, in.OverheadPerUnit} {
		if q.IsNegative() || !q.Equal(q.Round(4)) || q.GreaterThanOrEqual(decimal.New(1, 16)) {
			return bad("INVALID_STANDARD_AMOUNT", "اجزای بهای استاندارد باید غیرمنفی، با حداکثر چهار رقم اعشار و در محدوده مالی سامانه باشند")
		}
	}
	return nil
}
func (f *CostFlow) CreateStandard(ctx context.Context, tenant, user uuid.UUID, in domain.StandardCost) (*domain.StandardCost, error) {
	in.PublishedAt = nil
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Version = strings.TrimSpace(in.Version)
	if err := ValidateStandardCost(in); err != nil {
		return nil, err
	}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT p.name,b.name FROM bills_of_materials b JOIN products p ON p.id=b.product_id AND p.tenant_id=b.tenant_id WHERE b.tenant_id=$1 AND b.id=$2 AND b.product_id=$3 AND b.is_active AND p.is_active FOR SHARE OF b,p`, tenant, in.BOMID, in.ProductID).Scan(&in.ProductName, &in.BOMName); err != nil {
			if err == pgx.ErrNoRows {
				return bad("INVALID_STANDARD_BOM", "فرمول باید فعال و متعلق به محصول همین شرکت باشد")
			}
			return err
		}
		err := tx.QueryRow(ctx, `INSERT INTO production_standard_costs(tenant_id,product_id,bom_id,code,name,version,material_per_unit,labor_per_unit,overhead_per_unit,valid_from,valid_to,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)ON CONFLICT(tenant_id,code,version)DO NOTHING RETURNING id`, tenant, in.ProductID, in.BOMID, in.Code, in.Name, in.Version, in.MaterialPerUnit, in.LaborPerUnit, in.OverheadPerUnit, in.ValidFrom, in.ValidTo, user).Scan(&in.ID)
		if err == pgx.ErrNoRows {
			return apperror.New("STANDARD_VERSION_EXISTS", "این نسخه قبلاً ثبت شده؛ نسخه جدید انتخاب کنید", 409)
		}
		if err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, in.ID, "production_standard_cost", "created", nil, in)
	})
	return &in, err
}
func (f *CostFlow) PublishStandard(ctx context.Context, tenant, user, id uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(s) FROM production_standard_costs s WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenant, id).Scan(&raw); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("NOT_FOUND", "نسخه استاندارد یافت نشد", 404)
			}
			return err
		}
		var s domain.StandardCost
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		if s.PublishedAt != nil {
			return nil
		}
		if err := ValidateStandardCost(s); err != nil {
			return err
		}
		var valid bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM bills_of_materials WHERE tenant_id=$1 AND id=$2 AND product_id=$3 AND published_at IS NOT NULL AND is_active)`, tenant, s.BOMID, s.ProductID).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return bad("STANDARD_BOM_UNPUBLISHED", "ابتدا فرمول مبنای استاندارد را منتشر کنید")
		}
		if _, err := tx.Exec(ctx, `UPDATE production_standard_costs SET published_at=now(),published_by=$3 WHERE tenant_id=$1 AND id=$2`, tenant, id, user); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_standard_cost", "published", nil, s)
	})
}
func (f *CostFlow) ListStandards(ctx context.Context, tenant uuid.UUID, product *uuid.UUID, page int) ([]domain.StandardCost, int64, error) {
	if page < 1 {
		page = 1
	}
	var total int64
	if err := f.db.QueryRow(ctx, `SELECT count(*)FROM production_standard_costs WHERE tenant_id=$1 AND($2::uuid IS NULL OR product_id=$2)`, tenant, product).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(s)||jsonb_build_object('product_name',p.name,'bom_name',b.name)FROM production_standard_costs s JOIN products p ON p.id=s.product_id AND p.tenant_id=s.tenant_id JOIN bills_of_materials b ON b.id=s.bom_id AND b.tenant_id=s.tenant_id WHERE s.tenant_id=$1 AND($2::uuid IS NULL OR s.product_id=$2)ORDER BY s.created_at DESC,s.id LIMIT 50 OFFSET $3`, tenant, product, (page-1)*50)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []domain.StandardCost{}
	for rows.Next() {
		var raw []byte
		var v domain.StandardCost
		if err := rows.Scan(&raw); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, 0, err
		}
		out = append(out, v)
	}
	return out, total, rows.Err()
}
func (f *CostFlow) AssignStandard(ctx context.Context, tenant, user, order uuid.UUID, id *uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		if o.Status != "draft" {
			return bad("ORDER_NOT_EDITABLE", "نسخه استاندارد فقط در پیش‌نویس قابل انتخاب است")
		}
		if id != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_standard_costs s JOIN production_orders o ON o.tenant_id=s.tenant_id AND o.product_id=s.product_id AND o.bom_id=s.bom_id WHERE s.tenant_id=$1 AND s.id=$2 AND o.id=$3 AND s.published_at IS NOT NULL)`, tenant, id, order).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return bad("INVALID_STANDARD", "نسخه استاندارد باید منتشرشده و متعلق به همین محصول و فرمول باشد")
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE production_orders SET standard_cost_id=$3,updated_at=now()WHERE tenant_id=$1 AND id=$2`, tenant, order, id); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, order, "production_order", "standard_assigned", nil, map[string]any{"standard_cost_id": id})
	})
}
func freezeOrderStandard(ctx context.Context, tx pgx.Tx, tenant, order uuid.UUID) error {
	var id *uuid.UUID
	var frozen bool
	if err := tx.QueryRow(ctx, `SELECT standard_cost_id,standard_cost_snapshot IS NOT NULL FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenant, order).Scan(&id, &frozen); err != nil {
		return err
	}
	if id == nil || frozen {
		return nil
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT to_jsonb(s)FROM production_standard_costs s JOIN production_orders o ON o.tenant_id=s.tenant_id AND o.product_id=s.product_id AND o.bom_id=s.bom_id WHERE s.tenant_id=$1 AND s.id=$2 AND o.id=$3 AND s.published_at IS NOT NULL AND s.valid_from<=CURRENT_DATE AND(s.valid_to IS NULL OR s.valid_to>=CURRENT_DATE)FOR SHARE OF s`, tenant, id, order).Scan(&raw); err != nil {
		if err == pgx.ErrNoRows {
			return bad("STANDARD_EXPIRED", "نسخه استاندارد انتخابی در تاریخ تثبیت معتبر نیست")
		}
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE production_orders SET standard_cost_snapshot=$3,standard_cost_snapshot_at=now()WHERE tenant_id=$1 AND id=$2`, tenant, order, raw)
	return err
}

type StandardComparison struct {
	Standard          *domain.StandardCost `json:"standard"`
	Frozen            bool                 `json:"frozen"`
	PlannedQuantity   decimal.Decimal      `json:"planned_quantity"`
	CompletedQuantity decimal.Decimal      `json:"completed_quantity"`
	Budget            decimal.Decimal      `json:"standard_budget"`
	ActualMaterial    decimal.Decimal      `json:"actual_material_cost"`
	ActualLabor       decimal.Decimal      `json:"actual_labor_cost"`
	ActualOverhead    decimal.Decimal      `json:"actual_overhead_cost"`
	ActualTotal       decimal.Decimal      `json:"actual_total_cost"`
	Allocated         decimal.Decimal      `json:"allocated_cost"`
	StandardCompleted decimal.Decimal      `json:"standard_completed_cost"`
	CompletedVariance decimal.Decimal      `json:"completed_variance"`
	InProcess         decimal.Decimal      `json:"in_process_cost"`
}

func (f *CostFlow) CompareStandard(ctx context.Context, tenant, order uuid.UUID) (*StandardComparison, error) {
	out := &StandardComparison{}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT COALESCE(o.standard_cost_snapshot,(SELECT to_jsonb(s)FROM production_standard_costs s WHERE s.tenant_id=$1 AND s.id=o.standard_cost_id)),o.standard_cost_snapshot IS NOT NULL FROM production_orders o WHERE o.tenant_id=$1 AND o.id=$2`, tenant, order).Scan(&raw, &out.Frozen); err != nil {
			return err
		}
		if len(raw) > 0 {
			var s domain.StandardCost
			if err := json.Unmarshal(raw, &s); err != nil {
				return err
			}
			out.Standard = &s
		}
		c, err := loadOrderCost(ctx, tx, order)
		if err != nil {
			return err
		}
		out.PlannedQuantity = o.Planned
		out.CompletedQuantity = c.Received.Add(c.Wasted)
		out.ActualMaterial = c.Material
		out.ActualLabor = c.Labor
		out.ActualOverhead = c.Overhead
		out.ActualTotal = c.Total()
		out.Allocated = c.Allocated
		out.InProcess = c.Total().Sub(c.Allocated)
		if out.Standard != nil {
			out.Budget = out.Standard.UnitTotal().Mul(o.Planned).Round(2)
			out.StandardCompleted = out.Standard.UnitTotal().Mul(out.CompletedQuantity).Round(2)
			plan, err := loadOutputs(ctx, tx, tenant, order)
			if err != nil {
				return err
			}
			if len(plan.Rows) > 0 {
				fixed, earnedFixed, weight, earnedWeight := decimal.Zero, decimal.Zero, decimal.Zero, decimal.Zero
				for _, x := range plan.Rows {
					if x.Role == "byproduct" && x.Credit.IsPositive() {
						fixed = fixed.Add(x.Planned.Mul(x.Credit))
						earnedFixed = earnedFixed.Add(x.Received.Mul(x.Credit))
					} else {
						w := OutputWeight(x, plan.Method)
						weight = weight.Add(w)
						earnedWeight = earnedWeight.Add(w.Mul(x.Received).Div(x.Planned))
					}
				}
				if weight.IsPositive() {
					out.StandardCompleted = earnedFixed.Add(decimal.Max(out.Budget.Sub(fixed), decimal.Zero).Mul(earnedWeight).Div(weight)).Round(2)
				}
			}
			out.CompletedVariance = c.Allocated.Sub(out.StandardCompleted)
		}
		return nil
	})
	return out, err
}

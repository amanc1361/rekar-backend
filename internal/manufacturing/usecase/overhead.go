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

type ProductionCostWriter interface {
	AddInTx(context.Context, pgx.Tx, uuid.UUID, *domain.AddProductionCostInput) (*domain.ProductionOrderCost, error)
}

func (f *CostFlow) WithCostWriter(w ProductionCostWriter) *CostFlow { f.costWriter = w; return f }

type OverheadRule struct {
	ID           uuid.UUID       `json:"id"`
	Group        string          `json:"group_code"`
	Name         string          `json:"name"`
	Version      string          `json:"version"`
	WorkCenterID *uuid.UUID      `json:"work_center_id"`
	Base         string          `json:"base"`
	Rate         decimal.Decimal `json:"rate"`
	ValidFrom    string          `json:"valid_from"`
	ValidTo      *string         `json:"valid_to"`
	PublishedAt  *time.Time      `json:"published_at"`
}

func (f *CostFlow) CreateOverheadRule(ctx context.Context, tenant, user uuid.UUID, in OverheadRule) (*OverheadRule, error) {
	in.Group = strings.TrimSpace(in.Group)
	in.Name = strings.TrimSpace(in.Name)
	in.Version = strings.TrimSpace(in.Version)
	in.PublishedAt = nil
	if in.Group == "" || len(in.Group) > 50 || in.Name == "" || len(in.Name) > 200 || in.Version == "" || len(in.Version) > 20 || in.Rate.IsNegative() || !in.Rate.Equal(in.Rate.Round(6)) {
		return nil, bad("INVALID_OVERHEAD_RULE", "گروه، نام، نسخه و نرخ معتبر لازم است")
	}
	switch in.Base {
	case "labor_hours", "machine_hours", "output_quantity", "material_quantity", "material_value", "labor_value", "weighted", "direct":
	default:
		return nil, bad("INVALID_OVERHEAD_BASE", "مبنای سربار معتبر نیست")
	}
	if _, err := time.Parse("2006-01-02", in.ValidFrom); err != nil {
		return nil, bad("INVALID_DATE", "تاریخ اعتبار معتبر نیست")
	}
	if in.ValidTo != nil {
		if _, err := time.Parse("2006-01-02", *in.ValidTo); err != nil || *in.ValidTo < in.ValidFrom {
			return nil, bad("INVALID_DATE", "بازه اعتبار معتبر نیست")
		}
	}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		if in.WorkCenterID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_work_centers WHERE tenant_id=$1 AND id=$2 AND is_active)`, tenant, in.WorkCenterID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return bad("INVALID_WORK_CENTER", "مرکز کاری متعلق به شرکت فعال نیست")
			}
		}
		if err := tx.QueryRow(ctx, `INSERT INTO production_overhead_rules(tenant_id,group_code,name,version,work_center_id,base,rate,valid_from,valid_to,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)ON CONFLICT DO NOTHING RETURNING id`, tenant, in.Group, in.Name, in.Version, in.WorkCenterID, in.Base, in.Rate, in.ValidFrom, in.ValidTo, user).Scan(&in.ID); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("OVERHEAD_VERSION_EXISTS", "این نسخه قبلاً ثبت شده است", 409)
			}
			return err
		}
		return auditProduction(ctx, tx, tenant, user, in.ID, "production_overhead_rule", "created", nil, in)
	})
	return &in, err
}
func (f *CostFlow) PublishOverhead(ctx context.Context, tenant, user, id uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `UPDATE production_overhead_rules SET published_at=COALESCE(published_at,now()),published_by=COALESCE(published_by,$3)WHERE tenant_id=$1 AND id=$2 RETURNING to_jsonb(production_overhead_rules)`, tenant, id, user).Scan(&raw); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("NOT_FOUND", "قاعده یافت نشد", 404)
			}
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_overhead_rule", "published", nil, json.RawMessage(raw))
	})
}
func (f *CostFlow) ListOverheadRules(ctx context.Context, tenant uuid.UUID, page int) ([]OverheadRule, int64, error) {
	if page < 1 {
		page = 1
	}
	var total int64
	if err := f.db.QueryRow(ctx, `SELECT count(*)FROM production_overhead_rules WHERE tenant_id=$1`, tenant).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(r)FROM production_overhead_rules r WHERE tenant_id=$1 ORDER BY group_code,created_at DESC,id LIMIT 50 OFFSET $2`, tenant, (page-1)*50)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []OverheadRule{}
	for rows.Next() {
		var raw []byte
		var v OverheadRule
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

type ApplyOverheadInput struct {
	Group               string          `json:"group_code"`
	WorkCenterID        *uuid.UUID      `json:"work_center_id"`
	WeightedQuantity    decimal.Decimal `json:"weighted_quantity"`
	SourceJournalLineID *uuid.UUID      `json:"source_journal_line_id"`
	RequestKey          string          `json:"request_key"`
}

func (f *CostFlow) ApplyOverhead(ctx context.Context, tenant, user, order uuid.UUID, in ApplyOverheadInput) (uuid.UUID, error) {
	var id uuid.UUID
	if f.costWriter == nil {
		return id, apperror.New("COST_WRITER_UNAVAILABLE", "اتصال هزینه تولید در دسترس نیست", 503)
	}
	if in.RequestKey == "" || len(in.RequestKey) > 200 || strings.TrimSpace(in.Group) == "" || in.WeightedQuantity.IsNegative() {
		return id, bad("INVALID_OVERHEAD_INPUT", "گروه هزینه و کلید یکتا لازم است")
	}
	payload, _ := json.Marshal(in)
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		var equal bool
		err = tx.QueryRow(ctx, `SELECT id,payload=$4::jsonb FROM production_overhead_applications WHERE tenant_id=$1 AND production_order_id=$2 AND request_key=$3`, tenant, order, in.RequestKey, payload).Scan(&id, &equal)
		if err == nil {
			if !equal {
				return apperror.New("IDEMPOTENCY_CONFLICT", "کلید تخصیص با داده دیگری ثبت شده است", 409)
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if o.Status == "closed" || o.Status == "cancelled" || o.CostStatus == "final" {
			return bad("ORDER_CLOSED", "دستور بسته تخصیص جدید نمی‌پذیرد")
		}
		if in.WorkCenterID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_work_centers WHERE tenant_id=$1 AND id=$2 AND is_active)`, tenant, in.WorkCenterID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return bad("INVALID_WORK_CENTER", "مرکز کاری متعلق به شرکت فعال نیست")
			}
		}
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT to_jsonb(r)FROM production_overhead_rules r WHERE tenant_id=$1 AND group_code=$2 AND(work_center_id=$3 OR work_center_id IS NULL)AND published_at IS NOT NULL AND valid_from<=CURRENT_DATE AND(valid_to IS NULL OR valid_to>=CURRENT_DATE)ORDER BY (work_center_id IS NOT NULL)DESC,valid_from DESC,created_at DESC,id DESC LIMIT 1`, tenant, in.Group, in.WorkCenterID).Scan(&raw); err != nil {
			if err == pgx.ErrNoRows {
				return bad("OVERHEAD_RULE_NOT_FOUND", "قاعده معتبر و منتشرشده این گروه یافت نشد")
			}
			return err
		}
		var rule OverheadRule
		if err := json.Unmarshal(raw, &rule); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_overhead_applications WHERE tenant_id=$1 AND production_order_id=$2 AND group_code=$3 AND status='applied'AND(work_center_id IS NULL OR $4::uuid IS NULL OR work_center_id=$4))OR($3='default'AND EXISTS(SELECT 1 FROM production_order_costs WHERE tenant_id=$1 AND production_order_id=$2 AND request_key='default-overhead'))`, tenant, order, in.Group, in.WorkCenterID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return bad("OVERHEAD_ALREADY_APPLIED", "این گروه قبلاً تخصیص یافته؛ برای محاسبه مجدد ابتدا تخصیص جذب‌نشده را با علت برگشت دهید")
		}
		base := decimal.Zero
		switch rule.Base {
		case "labor_hours", "machine_hours":
			if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(CASE WHEN $3='labor_hours'THEN labor_minutes ELSE machine_minutes END),0)/60 FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND($4::uuid IS NULL OR NULLIF(specification->>'work_center_id','')::uuid=$4)`, tenant, order, rule.Base, in.WorkCenterID).Scan(&base); err != nil {
				return err
			}
		case "output_quantity":
			c, err := loadOrderCost(ctx, tx, order)
			if err != nil {
				return err
			}
			base = c.Received
		case "material_quantity":
			actual, err := issuedByVariant(ctx, tx, tenant, order, false)
			if err != nil {
				return err
			}
			for _, q := range actual {
				base = base.Add(q)
			}
		case "material_value", "labor_value":
			c, err := loadOrderCost(ctx, tx, order)
			if err != nil {
				return err
			}
			if rule.Base == "material_value" {
				base = c.Material
			} else {
				base = c.Labor
			}
		case "weighted":
			base = in.WeightedQuantity
		case "direct":
			base = decimal.NewFromInt(1)
		}
		base = base.Round(8)
		amount := base.Mul(rule.Rate).Round(2)
		if !amount.IsPositive() {
			return bad("OVERHEAD_ZERO", "مبنای واقعی یا حاصل تخصیص صفر است")
		}
		cost, err := f.costWriter.AddInTx(ctx, tx, tenant, &domain.AddProductionCostInput{ProductionOrderID: order, CostType: domain.CostTypeOverhead, Amount: amount, Description: "سربار " + rule.Name + " — نسخه " + rule.Version, SourceJournalLineID: in.SourceJournalLineID, RequestKey: "overhead:" + in.RequestKey})
		if err != nil {
			return err
		}
		snapshot, _ := json.Marshal(map[string]any{"rule": rule, "base_quantity": base, "rate": rule.Rate, "amount": amount, "work_center_id": in.WorkCenterID})
		if err := tx.QueryRow(ctx, `INSERT INTO production_overhead_applications(tenant_id,production_order_id,rule_id,group_code,production_cost_id,base_quantity,amount,calculation_snapshot,request_key,payload,created_by,work_center_id)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)RETURNING id`, tenant, order, rule.ID, rule.Group, cost.ID, base, amount, snapshot, in.RequestKey, payload, user, in.WorkCenterID).Scan(&id); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_overhead_application", "applied", nil, json.RawMessage(snapshot))
	})
	return id, err
}
func (f *CostFlow) OverheadApplications(ctx context.Context, tenant, order uuid.UUID) ([]json.RawMessage, error) {
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenant, order).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
	}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(a)-'payload'FROM production_overhead_applications a WHERE tenant_id=$1 AND production_order_id=$2 ORDER BY created_at,id`, tenant, order)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var raw json.RawMessage
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, raw)
	}
	return out, rows.Err()
}
func (f *CostFlow) ReverseOverhead(ctx context.Context, tenant, user, order, id uuid.UUID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return bad("REASON_REQUIRED", "علت اصلاح لازم است")
	}
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		var cost uuid.UUID
		var status string
		if err := tx.QueryRow(ctx, `SELECT production_cost_id,status FROM production_overhead_applications WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenant, order, id).Scan(&cost, &status); err != nil {
			return err
		}
		if status == "reversed" {
			return nil
		}
		tag, err := tx.Exec(ctx, `DELETE FROM production_order_costs WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 AND absorbed_at IS NULL`, tenant, order, cost)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return bad("COST_ABSORBED", "سربار جذب‌شده فقط از گردش اصلاح مالی قابل برگشت است")
		}
		if _, err := tx.Exec(ctx, `UPDATE production_overhead_applications SET status='reversed',reversed_by=$4,reversed_at=now(),reverse_reason=$5 WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3`, tenant, order, id, user, reason); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_overhead_application", "reversed", nil, map[string]string{"reason": reason})
	})
}

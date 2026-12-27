package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/shopspring/decimal"
	"strings"
)

func (f *CostFlow) ListOperations(ctx context.Context, tenantID, orderID uuid.UUID) ([]domain.ProductionOperation, error) {
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenantID, orderID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور تولید یافت نشد", 404)
	}
	rows, err := f.db.Query(ctx, `SELECT id,production_order_id,sequence,specification,status,good_quantity,defective_quantity,scrap_quantity,labor_minutes,machine_minutes,started_at,ended_at FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 ORDER BY sequence,id`, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ProductionOperation{}
	for rows.Next() {
		var o domain.ProductionOperation
		var raw []byte
		if err := rows.Scan(&o.ID, &o.OrderID, &o.Sequence, &raw, &o.Status, &o.GoodQuantity, &o.DefectiveQuantity, &o.ScrapQuantity, &o.LaborMinutes, &o.MachineMinutes, &o.StartedAt, &o.EndedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &o.Step); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
func (f *CostFlow) RecordOperation(ctx context.Context, tenantID, userID, orderID, operationID uuid.UUID, in domain.OperationInput) (uuid.UUID, error) {
	var eventID uuid.UUID
	in.RequestKey = strings.TrimSpace(in.RequestKey)
	in.Reason = strings.TrimSpace(in.Reason)
	if in.RequestKey == "" || len(in.RequestKey) > 200 {
		return eventID, bad("REQUEST_KEY_REQUIRED", "کلید یکتای درخواست عملیات الزامی است")
	}
	for _, q := range []decimal.Decimal{in.GoodQuantity, in.DefectiveQuantity, in.ScrapQuantity, in.LaborMinutes, in.MachineMinutes} {
		if q.IsNegative() || !q.Equal(q.Round(4)) {
			return eventID, bad("INVALID_OPERATION_AMOUNT", "مقدار و زمان باید غیرمنفی و حداکثر چهار رقم اعشار باشند")
		}
	}
	payload, err := json.Marshal(in)
	if err != nil {
		return eventID, err
	}
	err = f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		// Check before status restrictions so a lost response remains retryable.
		var old []byte
		err = tx.QueryRow(ctx, `SELECT id,payload FROM production_operation_events WHERE tenant_id=$1 AND operation_id=$2 AND production_order_id=$3 AND request_key=$4`, tenantID, operationID, orderID, in.RequestKey).Scan(&eventID, &old)
		if err == nil {
			var same bool
			if err := tx.QueryRow(ctx, `SELECT $1::jsonb=$2::jsonb`, old, payload).Scan(&same); err != nil {
				return err
			}
			if !same {
				return apperror.New("IDEMPOTENCY_CONFLICT", "این کلید عملیات با داده دیگری ثبت شده است", 409)
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if o.Status != "released" && o.Status != "in_progress" {
			return bad("ORDER_NOT_RUNNING", "ابتدا دستور را آزادسازی کنید؛ دستور متوقف یا تکمیل‌شده عملیات جدید نمی‌پذیرد")
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		var stepRaw []byte
		var status string
		var good, defect, scrap, labor, machine decimal.Decimal
		err = tx.QueryRow(ctx, `SELECT specification,status,good_quantity,defective_quantity,scrap_quantity,labor_minutes,machine_minutes FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenantID, orderID, operationID).Scan(&stepRaw, &status, &good, &defect, &scrap, &labor, &machine)
		if err == pgx.ErrNoRows {
			return apperror.New("OPERATION_NOT_FOUND", "عملیات این دستور یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		var step domain.RoutingStep
		if err := json.Unmarshal(stepRaw, &step); err != nil {
			return err
		}
		next := status
		delta := in.GoodQuantity.Add(in.DefectiveQuantity).Add(in.ScrapQuantity).Add(in.LaborMinutes).Add(in.MachineMinutes)
		switch in.Action {
		case "start":
			if status != "pending" {
				return bad("INVALID_OPERATION_STATE", "فقط عملیات شروع‌نشده قابل شروع است")
			}
			next = "in_progress"
			if len(step.DependsOn) > 0 {
				var done int
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND step_key=ANY($3)AND status='completed'`, tenantID, orderID, step.DependsOn).Scan(&done); err != nil {
					return err
				}
				if done != len(step.DependsOn) {
					return bad("DEPENDENCIES_PENDING", "ابتدا مراحل پیش‌نیاز را تکمیل کنید")
				}
			}
		case "hold":
			if status != "in_progress" || in.Reason == "" {
				return bad("INVALID_OPERATION_STATE", "توقف فقط برای عملیات در جریان و با علت مجاز است")
			}
			next = "on_hold"
		case "resume":
			if status != "on_hold" {
				return bad("INVALID_OPERATION_STATE", "فقط عملیات متوقف قابل ادامه است")
			}
			next = "in_progress"
		case "report", "complete":
			if status != "in_progress" {
				return bad("INVALID_OPERATION_STATE", "ثبت گزارش فقط روی عملیات در جریان مجاز است")
			}
			if in.Action == "report" && !delta.IsPositive() {
				return bad("EMPTY_OPERATION_REPORT", "حداقل یک مقدار یا زمان را ثبت کنید")
			}
			if in.Action == "complete" {
				var hasInspection bool
				if delta.IsPositive() {
					if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_quality_inspections WHERE tenant_id=$1 AND production_order_id=$2 AND target_type='operation'AND target_id=$3)`, tenantID, orderID, operationID).Scan(&hasInspection); err != nil {
						return err
					}
				}
				if delta.IsPositive() && (step.QualityTemplateID != nil || hasInspection) {
					return bad("QUALITY_AFTER_REPORT", "ابتدا گزارش مقدار و زمان را ثبت کنید، سپس بازرسی و تکمیل مرحله را انجام دهید")
				}
				if err := validateTargetQuality(ctx, tx, tenantID, orderID, operationID, "operation", step.QualityTemplateID); err != nil {
					return err
				}
				next = "completed"
			}
		case "correct":
			if !contextkey.IsOwner(ctx) && !contextkey.HasPermission(ctx, "prd:order:correct") {
				return apperror.New("CORRECTION_DENIED", "اصلاح عملیات به مجوز اصلاح نیاز دارد", 403)
			}
			if status != "completed" || in.Reason == "" {
				return bad("INVALID_OPERATION_STATE", "بازگشایی عملیات تکمیل‌شده به علت نیاز دارد")
			}
			var used bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND status<>'pending'AND specification->'depends_on' ? $3)`, tenantID, orderID, step.Key).Scan(&used); err != nil {
				return err
			}
			if used {
				return bad("OPERATION_DEPENDENTS_STARTED", "مرحله وابسته شروع شده است؛ ابتدا وابستگی‌ها را از آخر تعیین تکلیف کنید")
			}
			next = "in_progress"
		default:
			return bad("INVALID_ACTION", "عملیات درخواستی معتبر نیست")
		}
		if in.Action != "report" && in.Action != "complete" && delta.IsPositive() {
			return bad("UNEXPECTED_PROGRESS", "مقدار و زمان فقط همراه گزارش یا تکمیل عملیات ثبت می‌شوند")
		}
		if good.Add(defect).Add(scrap).Add(in.GoodQuantity).Add(in.DefectiveQuantity).Add(in.ScrapQuantity).GreaterThan(o.Planned) {
			if !contextkey.IsOwner(ctx) && !contextkey.HasPermission(ctx, "prd:receipt:overproduce") {
				return apperror.New("OVERPRODUCTION_DENIED", "گزارش بیش از برنامه به مجوز مازاد نیاز دارد", 403)
			}
			if in.Reason == "" {
				return bad("REASON_REQUIRED", "علت تولید بیش از برنامه را وارد کنید")
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE production_operations SET status=$4,good_quantity=good_quantity+$5,defective_quantity=defective_quantity+$6,scrap_quantity=scrap_quantity+$7,labor_minutes=labor_minutes+$8,machine_minutes=machine_minutes+$9,
   started_at=CASE WHEN $4::text='in_progress' THEN COALESCE(started_at,now())ELSE started_at END,
   ended_at=CASE WHEN $4::text='completed' THEN now()WHEN $4::text='in_progress' THEN NULL ELSE ended_at END,updated_at=now()WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3`, tenantID, orderID, operationID, next, in.GoodQuantity, in.DefectiveQuantity, in.ScrapQuantity, in.LaborMinutes, in.MachineMinutes); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO production_operation_events(tenant_id,production_order_id,operation_id,request_key,action,payload,user_id)VALUES($1,$2,$3,$4,$5,$6,$7)RETURNING id`, tenantID, orderID, operationID, in.RequestKey, in.Action, payload, userID).Scan(&eventID); err != nil {
			return err
		}
		if o.Status == "released" {
			if err := setOrderState(ctx, tx, tenantID, userID, o, "in_progress", "شروع عملیات مسیر"); err != nil {
				return err
			}
		}
		return auditProduction(ctx, tx, tenantID, userID, operationID, "production_operation", in.Action, map[string]string{"status": status}, in)
	})
	return eventID, err
}
func validateReceiptOperations(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID, qty, waste decimal.Decimal, kind string, outputID *uuid.UUID, outputPlanned, primaryPlanned decimal.Decimal) error {
	var has bool
	var good, scrap decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT count(*)>0,COALESCE(MIN(CASE WHEN $3::text='defective' THEN defective_quantity ELSE good_quantity END),0),COALESCE(MIN(scrap_quantity),0)FROM production_operations o
 WHERE tenant_id=$1 AND production_order_id=$2 AND NOT EXISTS(SELECT 1 FROM production_operations other WHERE other.tenant_id=$1 AND other.production_order_id=$2 AND other.specification->'depends_on' ? o.step_key)`, tenantID, orderID, kind).Scan(&has, &good, &scrap); err != nil {
		return err
	}
	if !has {
		return nil
	}
	var received, wasted decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(CASE WHEN $3::text='defective' THEN CASE WHEN output_kind='defective' THEN quantity ELSE defective_quantity END WHEN output_kind='healthy' THEN quantity ELSE 0 END),0),COALESCE(SUM(wasted_quantity),0)FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2 AND status='posted'AND($4::uuid IS NULL OR order_output_id=$4)`, tenantID, orderID, kind, outputID).Scan(&received, &wasted); err != nil {
		return err
	}
	if outputID != nil {
		good = good.Mul(outputPlanned).Div(primaryPlanned)
		scrap = scrap.Mul(outputPlanned).Div(primaryPlanned)
	}
	if received.Add(qty).GreaterThan(good) || wasted.Add(waste).GreaterThan(scrap) {
		return bad("OPERATION_OUTPUT_PENDING", "مقدار رسید از خروجی سالم یا ضایعات گزارش‌شده در مراحل نهایی بیشتر است")
	}
	return nil
}
func validateIssueOperation(ctx context.Context, tx pgx.Tx, tenantID, orderID, issueID uuid.UUID) error {
	var id *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT operation_id FROM material_issues WHERE tenant_id=$1 AND id=$2`, tenantID, issueID).Scan(&id); err != nil {
		return err
	}
	if id == nil {
		return nil
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3`, tenantID, orderID, id).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return bad("INVALID_OPERATION", "عملیات به این دستور تعلق ندارد")
		}
		return err
	}
	if status != "in_progress" {
		return bad("OPERATION_NOT_RUNNING", "مصرف مرحله‌ای فقط روی عملیات در جریان ثبت قطعی می‌شود")
	}
	return nil
}

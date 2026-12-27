package usecase

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
	"strings"
	"time"
)

type ContractorReader func(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) (string, error)

func (f *CostFlow) WithContractors(r ContractorReader) *CostFlow { f.contractors = r; return f }

type SubcontractInput struct {
	ContractorID       uuid.UUID       `json:"contractor_id"`
	OperationID        *uuid.UUID      `json:"operation_id"`
	Mode               string          `json:"mode"`
	SourceWarehouseID  uuid.UUID       `json:"source_warehouse_id"`
	CustodyWarehouseID uuid.UUID       `json:"custody_warehouse_id"`
	Planned            decimal.Decimal `json:"planned_quantity"`
	Description        string          `json:"description"`
	RequestKey         string          `json:"request_key"`
}
type SubcontractLine struct {
	VariantID uuid.UUID       `json:"variant_id"`
	UnitID    *uuid.UUID      `json:"unit_id"`
	Quantity  decimal.Decimal `json:"quantity"`
	BatchID   *uuid.UUID      `json:"batch_id"`
	Serials   []string        `json:"serials"`
}
type SubcontractEventInput struct {
	Kind       string            `json:"kind"`
	RequestKey string            `json:"request_key"`
	Reason     string            `json:"reason"`
	Date       string            `json:"date"`
	SourceID   *uuid.UUID        `json:"source_id"`
	Lines      []SubcontractLine `json:"lines"`
}
type SubcontractQuantity struct {
	VariantID uuid.UUID       `json:"variant_id"`
	Quantity  decimal.Decimal `json:"quantity"`
	Name      string          `json:"name"`
}

func (f *CostFlow) CreateSubcontract(ctx context.Context, tenant, user, order uuid.UUID, in SubcontractInput) (uuid.UUID, error) {
	var id uuid.UUID
	if in.Mode != "company_materials" && in.Mode != "contractor_materials" || !in.Planned.IsPositive() || in.RequestKey == "" || len(in.RequestKey) > 200 || len(in.Description) > 4000 {
		return id, bad("INVALID_SUBCONTRACT", "روش، مقدار و کلید یکتای پیمانکاری معتبر را وارد کنید")
	}
	if f.contractors == nil {
		return id, apperror.New("CONTRACTOR_UNAVAILABLE", "اتصال رسمی طرف حساب در دسترس نیست", 503)
	}
	payload, _ := json.Marshal(in)
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		var equal bool
		err = tx.QueryRow(ctx, `SELECT id,payload=$3::jsonb AND production_order_id=$4 FROM production_subcontracts WHERE tenant_id=$1 AND request_key=$2`, tenant, in.RequestKey, payload, order).Scan(&id, &equal)
		if err == nil {
			if !equal {
				return apperror.New("IDEMPOTENCY_CONFLICT", "کلید پیمانکاری با داده دیگری ثبت شده است", 409)
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if o.Status == "closed" || o.Status == "cancelled" || o.Status == "completed" {
			return bad("ORDER_CLOSED", "دستور پایان‌یافته پیمانکاری جدید نمی‌پذیرد")
		}
		name, err := f.contractors(ctx, tx, tenant, in.ContractorID)
		if err != nil {
			if err == pgx.ErrNoRows {
				return bad("INVALID_CONTRACTOR", "طرف حساب تجاری فعال از همین شرکت انتخاب کنید")
			}
			return err
		}
		if in.SourceWarehouseID == in.CustodyWarehouseID {
			return bad("CUSTODY_WAREHOUSE_REQUIRED", "موقعیت موجودی نزد پیمانکار باید از انبار مبدأ جدا باشد")
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*)FROM warehouses WHERE tenant_id=$1 AND id=ANY($2)AND is_active`, tenant, []uuid.UUID{in.SourceWarehouseID, in.CustodyWarehouseID}).Scan(&count); err != nil {
			return err
		}
		if count != 2 {
			return bad("INVALID_WAREHOUSE", "انبارهای فعال همین شرکت را انتخاب کنید")
		}
		if in.OperationID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3)`, tenant, order, in.OperationID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return bad("INVALID_OPERATION", "عملیات متعلق به این دستور نیست")
			}
		}
		err = tx.QueryRow(ctx, `INSERT INTO production_subcontracts(tenant_id,production_order_id,contractor_id,contractor_name,operation_id,mode,source_warehouse_id,custody_warehouse_id,planned_quantity,description,request_key,payload,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)RETURNING id`, tenant, order, in.ContractorID, name, in.OperationID, in.Mode, in.SourceWarehouseID, in.CustodyWarehouseID, in.Planned, in.Description, in.RequestKey, payload, user).Scan(&id)
		if err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_subcontract", "created", nil, in)
	})
	return id, err
}
func (f *CostFlow) SubcontractEvent(ctx context.Context, tenant, user, order, sub uuid.UUID, in SubcontractEventInput) (uuid.UUID, error) {
	var id uuid.UUID
	in.Reason = strings.TrimSpace(in.Reason)
	if in.RequestKey == "" || len(in.RequestKey) > 200 || in.Reason == "" || len(in.Reason) > 4000 {
		return id, bad("INVALID_SUBCONTRACT_EVENT", "کلید یکتا و علت رویداد الزامی است")
	}
	payload, _ := json.Marshal(in)
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		var equal bool
		err = tx.QueryRow(ctx, `SELECT id,payload=$4::jsonb FROM production_subcontract_events WHERE tenant_id=$1 AND production_order_id=$2 AND subcontract_id=$3 AND request_key=$5`, tenant, order, sub, payload, in.RequestKey).Scan(&id, &equal)
		if err == nil {
			if !equal {
				return apperror.New("IDEMPOTENCY_CONFLICT", "کلید رویداد با داده دیگری ثبت شده است", 409)
			}
			return nil
		}
		if err != pgx.ErrNoRows {
			return err
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		if o.Status != "released" && o.Status != "in_progress" {
			return bad("ORDER_NOT_RUNNING", "ابتدا دستور را آزاد کنید")
		}
		var mode, status string
		var source, custody uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT mode,status,source_warehouse_id,custody_warehouse_id FROM production_subcontracts WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenant, order, sub).Scan(&mode, &status, &source, &custody); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("NOT_FOUND", "پیمانکاری یافت نشد", 404)
			}
			return err
		}
		if status != "open" {
			return bad("SUBCONTRACT_CLOSED", "پیمانکاری بسته است")
		}
		id = uuid.New()
		var invID *uuid.UUID
		quantities := []SubcontractQuantity{}
		switch in.Kind {
		case "send", "return", "scrap", "shortage":
			if mode != "company_materials" {
				return bad("NO_COMPANY_MATERIALS", "این روش تأمین، مواد متعلق به شرکت ندارد")
			}
			if len(in.Lines) == 0 || len(in.Lines) > 200 {
				return bad("LINES_REQUIRED", "اقلام سند انبار را مشخص کنید")
			}
			date, err := time.Parse("2006-01-02", in.Date)
			if err != nil {
				return bad("INVALID_DATE", "تاریخ رویداد معتبر نیست")
			}
			code, warehouse := "INV_I_TRANSFER", source
			var dest *uuid.UUID
			if in.Kind == "send" {
				dest = &custody
			} else if in.Kind == "return" {
				warehouse = custody
				dest = &source
			} else if in.Kind == "scrap" {
				warehouse = custody
				code = "INV_I_SCRAP"
			} else {
				warehouse = custody
				code = "INV_I_SHORTAGE"
			}
			typ, err := f.inv.TypeIDInTx(ctx, tx, code)
			if err != nil {
				return err
			}
			doc, _, err := f.inv.PostInTx(ctx, tx, tenant, user, &invdomain.SaveTransactionInput{TypeID: typ, WarehouseID: warehouse, DestinationWarehouseID: dest, DocumentDate: date, FiscalYearID: o.fy(), Description: in.Reason, Lines: inventorySubcontractLines(in.Lines)}, &transactions.SourceRef{Module: mfgModule, DocumentID: id, DocumentNumber: o.OrderNo, RespectReservations: true}, false)
			if err != nil {
				return err
			}
			invID = &doc
		case "consume", "receive", "service":
			if in.SourceID == nil {
				return bad("SOURCE_REQUIRED", "سند رسمی مبدأ را انتخاب کنید")
			}
			var duplicate bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_subcontract_events WHERE tenant_id=$1 AND kind=$2 AND source_id=$3 AND status='posted')`, tenant, in.Kind, in.SourceID).Scan(&duplicate); err != nil {
				return err
			}
			if duplicate {
				return bad("SOURCE_ALREADY_LINKED", "این سند قبلاً به پیمانکاری تخصیص یافته است")
			}
			if in.Kind == "consume" {
				if mode != "company_materials" {
					return bad("NO_COMPANY_MATERIALS", "در روش مواد پیمانکار، مصرف مواد شرکت مجاز نیست")
				}
				if err := tx.QueryRow(ctx, `SELECT inventory_transaction_id FROM material_issues WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 AND status='posted'AND warehouse_id=$4`, tenant, order, in.SourceID, custody).Scan(&invID); err != nil {
					if err == pgx.ErrNoRows {
						return bad("INVALID_SUBCONTRACT_ISSUE", "حواله قطعی همین دستور از انبار نزد پیمانکار انتخاب کنید")
					}
					return err
				}
			}
			if in.Kind == "receive" {
				if err := tx.QueryRow(ctx, `SELECT inventory_transaction_id FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 AND status='posted'AND(order_output_id IS NULL OR EXISTS(SELECT 1 FROM production_order_outputs x WHERE x.id=order_output_id AND x.tenant_id=$1 AND x.role='main'))`, tenant, order, in.SourceID).Scan(&invID); err != nil {
					if err == pgx.ErrNoRows {
						return bad("INVALID_SUBCONTRACT_RECEIPT", "رسید قطعی همین دستور را انتخاب کنید")
					}
					return err
				}
			}
			if in.Kind == "service" {
				var valid bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_order_costs WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 AND source_journal_line_id IS NOT NULL AND absorbed_at IS NOT NULL AND cost_type='overhead')`, tenant, order, in.SourceID).Scan(&valid); err != nil {
					return err
				}
				if !valid {
					return bad("INVALID_SUBCONTRACT_COST", "هزینه خدمت را ابتدا از ردیف معتبر حسابداری به دستور تخصیص دهید؛ سند هزینه دوم ایجاد نمی‌شود")
				}
			}
		default:
			return bad("INVALID_SUBCONTRACT_ACTION", "نوع رویداد معتبر نیست")
		}
		if invID != nil {
			rows, err := tx.Query(ctx, `SELECT l.variant_id,l.base_quantity,c.display_name FROM inventory_transaction_lines l JOIN inventory_transactions t ON t.id=l.transaction_id AND t.tenant_id=$1 JOIN variant_catalog c ON c.variant_id=l.variant_id AND c.tenant_id=$1 WHERE l.transaction_id=$2 ORDER BY l.line_no`, tenant, invID)
			if err != nil {
				return err
			}
			for rows.Next() {
				var q SubcontractQuantity
				if err := rows.Scan(&q.VariantID, &q.Quantity, &q.Name); err != nil {
					rows.Close()
					return err
				}
				quantities = append(quantities, q)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
		}
		raw, _ := json.Marshal(quantities)
		if _, err := tx.Exec(ctx, `INSERT INTO production_subcontract_events(id,tenant_id,production_order_id,subcontract_id,kind,request_key,payload,inventory_transaction_id,source_id,quantities,reason,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, tenant, order, sub, in.Kind, in.RequestKey, payload, invID, in.SourceID, raw, in.Reason, user); err != nil {
			return err
		}
		if _, err := subcontractBalance(ctx, tx, tenant, order, sub, true); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, id, "production_subcontract_event", in.Kind, nil, in)
	})
	return id, err
}
func subcontractBalance(ctx context.Context, tx pgx.Tx, tenant, order, sub uuid.UUID, nonnegative bool) (map[uuid.UUID]decimal.Decimal, error) {
	rows, err := tx.Query(ctx, `SELECT q->>'variant_id',SUM((q->>'quantity')::numeric*CASE WHEN kind='send'THEN 1 ELSE -1 END)FROM production_subcontract_events e CROSS JOIN LATERAL jsonb_array_elements(e.quantities)q WHERE tenant_id=$1 AND production_order_id=$2 AND subcontract_id=$3 AND status='posted'AND kind IN('send','return','consume','scrap','shortage')GROUP BY q->>'variant_id'`, tenant, order, sub)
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
		if nonnegative && q.IsNegative() {
			return nil, bad("SUBCONTRACT_MATERIAL_OVERUSED", "مصرف، برگشت یا کسری از مواد تحویل‌شده به این پیمانکاری بیشتر است")
		}
		out[id] = q
	}
	return out, rows.Err()
}

func (f *CostFlow) ReverseSubcontractEvent(ctx context.Context, tenant, user, order, sub, event uuid.UUID, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return bad("REASON_REQUIRED", "علت اصلاح رویداد را وارد کنید")
	}
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		var subStatus string
		if err := tx.QueryRow(ctx, `SELECT status FROM production_subcontracts WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenant, order, sub).Scan(&subStatus); err != nil {
			return err
		}
		if subStatus != "open" {
			return bad("SUBCONTRACT_CLOSED", "پیمانکاری بسته است")
		}
		var kind, status string
		var invID *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT kind,status,inventory_transaction_id FROM production_subcontract_events WHERE tenant_id=$1 AND production_order_id=$2 AND subcontract_id=$3 AND id=$4 FOR UPDATE`, tenant, order, sub, event).Scan(&kind, &status, &invID); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("NOT_FOUND", "رویداد یافت نشد", 404)
			}
			return err
		}
		if status == "reversed" {
			return nil
		}
		if invID != nil && (kind == "send" || kind == "return" || kind == "scrap" || kind == "shortage") {
			if err := f.inv.CancelSourceInTx(ctx, tx, tenant, user, *invID, reason); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE production_subcontract_events SET status='reversed',reversed_by=$5,reversed_at=now(),reverse_reason=$6 WHERE tenant_id=$1 AND production_order_id=$2 AND subcontract_id=$3 AND id=$4`, tenant, order, sub, event, user, reason); err != nil {
			return err
		}
		if _, err := subcontractBalance(ctx, tx, tenant, order, sub, true); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, event, "production_subcontract_event", "reversed", nil, map[string]string{"reason": reason})
	})
}
func (f *CostFlow) CloseSubcontract(ctx context.Context, tenant, user, order, sub uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := lockOrder(ctx, tx, tenant, order); err != nil {
			return err
		}
		var planned decimal.Decimal
		var status string
		if err := tx.QueryRow(ctx, `SELECT planned_quantity,status FROM production_subcontracts WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenant, order, sub).Scan(&planned, &status); err != nil {
			return err
		}
		if status == "completed" {
			return nil
		}
		if status != "open" {
			return bad("SUBCONTRACT_CLOSED", "پیمانکاری باز نیست")
		}
		balances, err := subcontractBalance(ctx, tx, tenant, order, sub, true)
		if err != nil {
			return err
		}
		for _, q := range balances {
			if !q.IsZero() {
				return bad("SUBCONTRACT_STOCK_REMAINS", "مواد نزد پیمانکار هنوز با مصرف، برگشت یا ضایعات/کسری رسمی تعیین تکلیف نشده‌اند")
			}
		}
		var received decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(r.quantity+r.defective_quantity+r.wasted_quantity),0)FROM production_subcontract_events e JOIN production_receipts r ON r.id=e.source_id AND r.tenant_id=e.tenant_id WHERE e.tenant_id=$1 AND e.production_order_id=$2 AND e.subcontract_id=$3 AND e.kind='receive'AND e.status='posted'AND r.status='posted'`, tenant, order, sub).Scan(&received); err != nil {
			return err
		}
		if received.LessThan(planned) {
			return bad("SUBCONTRACT_OUTPUT_PENDING", "مقدار دریافت‌شده پیمانکاری کمتر از مقدار سفارش است")
		}
		if _, err := tx.Exec(ctx, `UPDATE production_subcontracts SET status='completed'WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3`, tenant, order, sub); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, sub, "production_subcontract", "completed", nil, map[string]any{"received": received})
	})
}
func (f *CostFlow) Subcontracts(ctx context.Context, tenant, order uuid.UUID) ([]json.RawMessage, error) {
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenant, order).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور یافت نشد", 404)
	}
	rows, err := f.db.Query(ctx, `SELECT to_jsonb(s)-'payload'||jsonb_build_object('source_warehouse_name',sw.name,'custody_warehouse_name',cw.name,'events',COALESCE((SELECT jsonb_agg(to_jsonb(e)-'payload'ORDER BY e.created_at,e.id)FROM production_subcontract_events e WHERE e.tenant_id=$1 AND e.subcontract_id=s.id),'[]'::jsonb),'service_cost',COALESCE((SELECT SUM(c.amount)FROM production_subcontract_events e JOIN production_order_costs c ON c.id=e.source_id AND c.tenant_id=e.tenant_id WHERE e.tenant_id=$1 AND e.subcontract_id=s.id AND e.kind='service'AND e.status='posted'),0))FROM production_subcontracts s JOIN warehouses sw ON sw.id=s.source_warehouse_id AND sw.tenant_id=s.tenant_id JOIN warehouses cw ON cw.id=s.custody_warehouse_id AND cw.tenant_id=s.tenant_id WHERE s.tenant_id=$1 AND s.production_order_id=$2 ORDER BY s.created_at,s.id`, tenant, order)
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
func guardSubcontractSource(ctx context.Context, tx pgx.Tx, tenant, source uuid.UUID, kind string) error {
	var linked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_subcontract_events WHERE tenant_id=$1 AND source_id=$2 AND kind=$3 AND status='posted')`, tenant, source, kind).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return bad("SOURCE_LINKED_TO_SUBCONTRACT", "ابتدا ارتباط سند با رویداد پیمانکاری را با علت اصلاح کنید")
	}
	return nil
}
func validateSubcontractsComplete(ctx context.Context, tx pgx.Tx, tenant, order uuid.UUID) error {
	var pending bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_subcontracts WHERE tenant_id=$1 AND production_order_id=$2 AND status='open')`, tenant, order).Scan(&pending); err != nil {
		return err
	}
	if pending {
		return bad("SUBCONTRACTS_PENDING", "ابتدا سفارش‌های پیمانکاری باز را تعیین تکلیف کنید")
	}
	return nil
}

func inventorySubcontractLines(lines []SubcontractLine) []invdomain.TransactionLineInput {
	out := make([]invdomain.TransactionLineInput, 0, len(lines))
	for _, l := range lines {
		out = append(out, invdomain.TransactionLineInput{VariantID: l.VariantID, UnitID: l.UnitID, Quantity: l.Quantity, BatchID: l.BatchID, Serials: l.Serials})
	}
	return out
}

func (f *CostFlow) ChangeSubcontractState(ctx context.Context, tenant, user, order, sub uuid.UUID, target, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return bad("REASON_REQUIRED", "علت تغییر وضعیت را وارد کنید")
	}
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		var state string
		if err := tx.QueryRow(ctx, `SELECT status FROM production_subcontracts WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenant, order, sub).Scan(&state); err != nil {
			return err
		}
		if state == target {
			return nil
		}
		if target == "cancelled" && state == "open" {
			var used bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_subcontract_events WHERE tenant_id=$1 AND subcontract_id=$2 AND status='posted')`, tenant, sub).Scan(&used); err != nil {
				return err
			}
			if used {
				return bad("SUBCONTRACT_HAS_EVENTS", "پیش از لغو، رویدادهای فعال را با علت برگشت دهید")
			}
		} else if !(target == "open" && state == "completed") {
			return bad("INVALID_STATE", "این تغییر وضعیت مجاز نیست")
		}
		if _, err := tx.Exec(ctx, `UPDATE production_subcontracts SET status=$4 WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3`, tenant, order, sub, target); err != nil {
			return err
		}
		return auditProduction(ctx, tx, tenant, user, sub, "production_subcontract", "state_changed", map[string]string{"status": state}, map[string]string{"status": target, "reason": reason})
	})
}

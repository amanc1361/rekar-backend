package usecase

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/shopspring/decimal"
)

// AllowedOrderTransition is independent of UI and role names.
func AllowedOrderTransition(from, to domain.ProductionOrderStatus) bool {
	switch from {
	case domain.OrderStatusDraft:
		return to == domain.OrderStatusApproved || to == domain.OrderStatusCancelled
	case domain.OrderStatusApproved:
		return to == domain.OrderStatusReleased || to == domain.OrderStatusCancelled
	case domain.OrderStatusReleased:
		return to == domain.OrderStatusInProgress || to == domain.OrderStatusCancelled
	case domain.OrderStatusInProgress:
		return to == domain.OrderStatusOnHold || to == domain.OrderStatusCompleted || to == domain.OrderStatusCancelled
	case domain.OrderStatusOnHold:
		return to == domain.OrderStatusInProgress || to == domain.OrderStatusCancelled
	case domain.OrderStatusCompleted:
		return to == domain.OrderStatusClosed || to == domain.OrderStatusInProgress
	}
	return false
}

// snapshotOrderBOM runs while the order is locked. The BOM header lock serializes
// with BOMRepo.Update, which changes the header before replacing its items.
func snapshotOrderBOM(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID) error {
	var bomID uuid.UUID
	var captured bool
	var status string
	if err := tx.QueryRow(ctx, `SELECT bom_id, bom_snapshot IS NOT NULL, status FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenantID, orderID).Scan(&bomID, &captured, &status); err != nil {
		return err
	}
	if captured {
		return nil
	}
	var purpose string
	if err := tx.QueryRow(ctx, `SELECT purpose FROM bills_of_materials WHERE tenant_id=$1 AND id=$2`, tenantID, bomID).Scan(&purpose); err != nil {
		return err
	}
	if purpose == "rework" && status == "draft" {
		var linked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_rework_links WHERE tenant_id=$1 AND rework_order_id=$2)`, tenantID, orderID).Scan(&linked); err != nil {
			return err
		}
		if !linked {
			return bad("REWORK_SOURCE_REQUIRED", "فرمول دوباره‌کاری ابتدا باید به رسید معیوب مبدأ متصل شود")
		}
	}
	var active bool
	if err := tx.QueryRow(ctx, `SELECT is_active FROM bills_of_materials WHERE tenant_id=$1 AND id=$2 FOR SHARE`, tenantID, bomID).Scan(&active); err != nil {
		return err
	}
	if !active && status == "draft" {
		return bad("BOM_INACTIVE", "فرمول دستور غیرفعال است")
	}
	_, err := tx.Exec(ctx, `UPDATE production_orders o SET bom_snapshot = (
   SELECT to_jsonb(b) || jsonb_build_object('output_variant_id',COALESCE(b.output_variant_id,(SELECT id FROM product_variants WHERE tenant_id=$1 AND product_id=b.product_id ORDER BY is_default DESC,created_at LIMIT 1)),'items', COALESCE((
     SELECT jsonb_agg(to_jsonb(bi) || jsonb_build_object(
       'unit', COALESCE(u.name,NULLIF(bi.unit,''),bu.name,''),
       'factor', COALESCE(pu.conversion_factor,1),'component_variant_id',COALESCE(bi.component_variant_id,(SELECT id FROM product_variants WHERE tenant_id=$1 AND product_id=bi.component_product_id ORDER BY is_default DESC,created_at LIMIT 1)), 'base_unit', COALESCE(bu.name,bi.unit,''),
       'component_code',p.code,'component_name',p.name,'component_type',p.product_type)
       ORDER BY bi.sort_order,bi.created_at,bi.id)
     FROM bom_items bi JOIN products p ON p.id=bi.component_product_id AND p.tenant_id=$1
       LEFT JOIN units u ON u.id=bi.unit_id
       LEFT JOIN units bu ON bu.id=p.base_unit_id
       LEFT JOIN product_units pu ON pu.product_id=bi.component_product_id AND pu.unit_id=bi.unit_id
     WHERE bi.bom_id=b.id AND bi.tenant_id=$1),'[]'::jsonb))
   FROM bills_of_materials b WHERE b.tenant_id=$1 AND b.id=o.bom_id),
   bom_snapshot_at=now(), snapshot_origin=CASE WHEN o.status::text='draft' THEN 'captured' ELSE 'legacy_current' END
   WHERE o.tenant_id=$1 AND o.id=$2 AND o.bom_snapshot IS NULL`, tenantID, orderID)
	return err
}

func auditProduction(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, resource, action string, before, after any) error {
	b, err := json.Marshal(before)
	if err != nil {
		return err
	}
	a, err := json.Marshal(after)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs(tenant_id,user_id,resource,resource_id,action,old_data,new_data)
 VALUES($1,NULLIF($2,'00000000-0000-0000-0000-000000000000'::uuid),$3,$4,$5,$6,$7)`, tenantID, userID, resource, id, action, b, a)
	return err
}

func setOrderState(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, o *orderHead, target, reason string) error {
	if target == o.Status {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO production_order_status_history(tenant_id,production_order_id,from_status,to_status,reason,user_id)
 VALUES($1,$2,$3,$4,$5,NULLIF($6,'00000000-0000-0000-0000-000000000000'::uuid))`, tenantID, o.ID, o.Status, target, reason, userID)
	if err != nil {
		return err
	}
	if err = auditProduction(ctx, tx, tenantID, userID, o.ID, "production_order", "status_changed", map[string]string{"status": o.Status}, map[string]string{"status": target, "reason": reason}); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE production_orders SET status=$3::production_order_status,
 actual_start_date=CASE WHEN $3::text='in_progress' THEN COALESCE(actual_start_date,CURRENT_DATE) ELSE actual_start_date END,
 actual_end_date=CASE WHEN $3::text='in_progress' AND status::text='completed' THEN NULL WHEN $3::text='completed' THEN COALESCE(actual_end_date,CURRENT_DATE) ELSE actual_end_date END,
 updated_at=now() WHERE tenant_id=$1 AND id=$2`, tenantID, o.ID, target)
	o.Status = target
	return err
}

func pendingDocuments(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var pending bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM material_issues WHERE production_order_id=$1 AND status='draft')
 OR EXISTS(SELECT 1 FROM material_returns WHERE production_order_id=$1 AND status='draft')
 OR EXISTS(SELECT 1 FROM production_receipts WHERE production_order_id=$1 AND status='draft')`, id).Scan(&pending)
	return pending, err
}

// TransitionOrder locks the same row as all stock and costing mutations.
func (f *CostFlow) TransitionOrder(ctx context.Context, tenantID, userID, orderID uuid.UUID, target domain.ProductionOrderStatus, reason string) error {
	return f.TransitionOrderFrom(ctx, tenantID, userID, orderID, target, reason)
}
func (f *CostFlow) TransitionOrderFrom(ctx context.Context, tenantID, userID, orderID uuid.UUID, target domain.ProductionOrderStatus, reason string, expected ...domain.ProductionOrderStatus) error {
	reason = strings.TrimSpace(reason)
	return f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		if o.Status == string(target) {
			return nil
		} // retry after a lost response
		if len(expected) > 0 {
			matches := false
			for _, state := range expected {
				if o.Status == string(state) {
					matches = true
				}
			}
			if !matches {
				return bad("INVALID_STATE", "وضعیت فعلی دستور با این عملیات سازگار نیست")
			}
		}
		if o.Status == "completed" && target == domain.OrderStatusInProgress {
			if o.CostStatus == "final" {
				return bad("ORDER_COST_FINAL", "دستور با بهای نهایی قابل بازگشایی عملیاتی نیست")
			}
			if !contextkey.IsOwner(ctx) && !contextkey.HasPermission(ctx, "prd:order:correct") {
				return apperror.New("CORRECTION_DENIED", "بازگشایی دستور تکمیل‌شده به مجوز اصلاح نیاز دارد", 403)
			}
			if reason == "" {
				return bad("REASON_REQUIRED", "دلیل اصلاح دستور را وارد کنید")
			}
		}
		if !AllowedOrderTransition(domain.ProductionOrderStatus(o.Status), target) {
			return bad("INVALID_STATE", "این تغییر وضعیت برای دستور تولید مجاز نیست")
		}
		if (target == domain.OrderStatusCancelled || target == domain.OrderStatusOnHold) && reason == "" {
			return bad("REASON_REQUIRED", "دلیل تغییر وضعیت را وارد کنید")
		}
		if target == domain.OrderStatusApproved || target == domain.OrderStatusReleased || target == domain.OrderStatusInProgress {
			if err := snapshotOrderBOM(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
		}
		if target == domain.OrderStatusApproved || target == domain.OrderStatusReleased || target == domain.OrderStatusInProgress {
			if err := validateMainOutput(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
			if err := freezeOrderStandard(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
			if err := freezeOrderRouting(ctx, tx, tenantID, o, target); err != nil {
				return err
			}
		}
		if target == domain.OrderStatusApproved || target == domain.OrderStatusReleased {
			if err := f.validateDemands(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
		}
		if target == domain.OrderStatusReleased {
			available, err := f.materialAvailabilityInTx(ctx, tx, tenantID, orderID)
			if err != nil {
				return err
			}
			if !available.AllSufficient {
				return bad("MATERIAL_SHORTAGE", "مواد کافی پس از کسر رزروهای موجود نیست؛ بررسی تأمین مواد دستور را باز کنید")
			}
		}
		if target == domain.OrderStatusCompleted || target == domain.OrderStatusClosed {
			if err := validateSubcontractsComplete(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
			if err := validateOutputsComplete(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
			if err := validateReworkConsumption(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
			var incomplete bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND status<>'completed')`, tenantID, orderID).Scan(&incomplete); err != nil {
				return err
			}
			if incomplete {
				return bad("OPERATIONS_PENDING", "ابتدا عملیات مسیر را تکمیل کنید")
			}

			pending, err := pendingDocuments(ctx, tx, orderID)
			if err != nil {
				return err
			}
			if pending {
				return bad("DRAFTS_PENDING", "ابتدا اسناد پیش‌نویس دستور را ثبت یا حذف کنید")
			}
			c, err := loadOrderCost(ctx, tx, orderID)
			if err != nil {
				return err
			}
			if !c.Received.Add(c.Defective).Add(c.Wasted).IsPositive() {
				return bad("NO_PRODUCTION", "دستور بدون خروجی ثبت‌شده قابل تکمیل نیست")
			}
			if target == domain.OrderStatusClosed {
				var pendingQuality bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_quality_inspections q WHERE tenant_id=$1 AND production_order_id=$2 AND (approved_at IS NULL OR (result<>'pass'AND NOT(target_type='receipt'AND EXISTS(
 SELECT 1 FROM production_receipts handled WHERE handled.tenant_id=$1 AND handled.production_order_id=$2 AND handled.id=q.target_id AND handled.status='posted'AND (handled.output_kind='defective' OR handled.defective_quantity>0)AND((handled.defect_type='reworkable'AND q.disposition='rework')OR(handled.defect_type='irreparable'AND q.disposition='scrap'))))))
 AND ((target_type='material'AND EXISTS(SELECT 1 FROM material_issues i WHERE i.tenant_id=$1 AND i.production_order_id=$2 AND i.id=q.target_id AND i.status<>'cancelled'))
 OR(target_type='receipt'AND EXISTS(SELECT 1 FROM production_receipts i WHERE i.tenant_id=$1 AND i.production_order_id=$2 AND i.id=q.target_id AND i.status<>'cancelled'))
 OR target_type='operation') AND NOT EXISTS(SELECT 1 FROM production_quality_inspections n WHERE n.tenant_id=q.tenant_id AND n.supersedes_id=q.id))`, tenantID, orderID).Scan(&pendingQuality); err != nil {
					return err
				}
				if pendingQuality {
					return bad("QUALITY_PENDING", "بازرسی تأییدنشده یا منتظر بررسی وجود دارد")
				}
				if !c.Total().Sub(c.Allocated).Round(2).IsZero() {
					return bad("WIP_REMAINS", "بهای در جریان ساخت یا هزینه تخصیص‌نیافته باقی مانده است")
				}
				var unabsorbed bool
				if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_order_costs WHERE production_order_id=$1 AND absorbed_at IS NULL AND amount<>0)`, orderID).Scan(&unabsorbed); err != nil {
					return err
				}
				if unabsorbed {
					return bad("COSTS_PENDING", "هزینه جذب‌نشده وجود دارد")
				}
				if _, err := tx.Exec(ctx, `UPDATE production_orders SET cost_status='final',cost_finalized_at=now() WHERE tenant_id=$1 AND id=$2`, tenantID, orderID); err != nil {
					return err
				}
			}
			if err := refreshOrderCost(ctx, tx, orderID); err != nil {
				return err
			}
		}
		if target == domain.OrderStatusCancelled {
			if err := validateSubcontractsComplete(ctx, tx, tenantID, orderID); err != nil {
				return err
			}
			var documents bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM material_issues WHERE production_order_id=$1 AND status<>'cancelled')
    OR EXISTS(SELECT 1 FROM material_returns WHERE production_order_id=$1 AND status<>'cancelled')
    OR EXISTS(SELECT 1 FROM production_receipts WHERE production_order_id=$1 AND status<>'cancelled')
    OR EXISTS(SELECT 1 FROM production_order_costs WHERE production_order_id=$1)`, orderID).Scan(&documents); err != nil {
				return err
			}
			if documents {
				return bad("ORDER_HAS_DOCUMENTS", "پیش از لغو، اسناد و هزینه‌های مرتبط را تعیین تکلیف کنید")
			}
		}
		return setOrderState(ctx, tx, tenantID, userID, o, string(target), reason)
	})
}

type OrderStatusEvent struct {
	ID        uuid.UUID  `json:"id"`
	From      string     `json:"from_status"`
	To        string     `json:"to_status"`
	Reason    string     `json:"reason"`
	UserID    *uuid.UUID `json:"user_id"`
	CreatedAt time.Time  `json:"created_at"`
}

func (f *CostFlow) OrderHistory(ctx context.Context, tenantID, orderID uuid.UUID) ([]OrderStatusEvent, error) {
	var exists bool
	if err := f.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders WHERE tenant_id=$1 AND id=$2)`, tenantID, orderID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, apperror.New("NOT_FOUND", "دستور تولید یافت نشد", 404)
	}
	rows, err := f.db.Query(ctx, `SELECT id,from_status,to_status,reason,user_id,created_at FROM production_order_status_history WHERE tenant_id=$1 AND production_order_id=$2 ORDER BY created_at,id`, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OrderStatusEvent{}
	for rows.Next() {
		var e OrderStatusEvent
		if err := rows.Scan(&e.ID, &e.From, &e.To, &e.Reason, &e.UserID, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// WIP is accumulated order cost less allocations, never warehouse semi-finished stock.
func WIP(material, labor, overhead, allocated decimal.Decimal) decimal.Decimal {
	return material.Add(labor).Add(overhead).Sub(allocated)
}

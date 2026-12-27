package usecase

import (
	"context"
	"errors"
	"sort"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// PostReceiptWithIssues posts existing draft material issues and their receipt
// in one database transaction. Retrying the identical batch is safe.
func (f *CostFlow) PostReceiptWithIssues(ctx context.Context, tenantID, userID, receiptID uuid.UUID, issueIDs, costIDs []uuid.UUID) error {
	if receiptID == uuid.Nil {
		return bad("INVALID_RECEIPT", "رسید تولید نامعتبر است")
	}
	ids := append([]uuid.UUID(nil), issueIDs...)
	if len(ids) == 0 {
		return bad("NO_MATERIAL_ISSUE", "برای بهای مستقل رسید، حواله مواد همین رسید را انتخاب کنید")
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for i, id := range ids {
		if id == uuid.Nil || i > 0 && id == ids[i-1] {
			return bad("INVALID_ISSUES", "شناسه حواله تکراری یا نامعتبر است")
		}
	}
	costs := append([]uuid.UUID(nil), costIDs...)
	sort.Slice(costs, func(i, j int) bool { return costs[i].String() < costs[j].String() })
	for i, id := range costs {
		if id == uuid.Nil || i > 0 && id == costs[i-1] {
			return bad("INVALID_COSTS", "شناسه هزینه تکراری یا نامعتبر است")
		}
	}
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var orderID uuid.UUID
		var status, pricing string
		err := tx.QueryRow(ctx, `SELECT production_order_id,status,pricing_mode FROM production_receipts WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, receiptID).Scan(&orderID, &status, &pricing)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("NOT_FOUND", "رسید یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if status == "posted" {
			if pricing != "receipt" {
				return apperror.New("IDEMPOTENCY_CONFLICT", "این رسید از مسیر دیگری ثبت شده است", 409)
			}
			rows, err := tx.Query(ctx, `SELECT id FROM material_issues WHERE tenant_id=$1 AND receipt_id=$2 ORDER BY id`, tenantID, receiptID)
			if err != nil {
				return err
			}
			var linked []uuid.UUID
			for rows.Next() {
				var id uuid.UUID
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				linked = append(linked, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			if len(linked) != len(ids) {
				return apperror.New("IDEMPOTENCY_CONFLICT", "این رسید قبلاً با حواله‌های دیگری ثبت شده است", 409)
			}
			for i := range ids {
				if linked[i] != ids[i] {
					return apperror.New("IDEMPOTENCY_CONFLICT", "این رسید قبلاً با حواله‌های دیگری ثبت شده است", 409)
				}
			}
			rows, err = tx.Query(ctx, `SELECT id FROM production_order_costs WHERE tenant_id=$1 AND receipt_id=$2 ORDER BY id`, tenantID, receiptID)
			if err != nil {
				return err
			}
			var linkedCosts []uuid.UUID
			for rows.Next() {
				var id uuid.UUID
				if err := rows.Scan(&id); err != nil {
					rows.Close()
					return err
				}
				linkedCosts = append(linkedCosts, id)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			if len(linkedCosts) != len(costs) {
				return apperror.New("IDEMPOTENCY_CONFLICT", "این رسید قبلاً با هزینه‌های دیگری ثبت شده است", 409)
			}
			for i := range costs {
				if linkedCosts[i] != costs[i] {
					return apperror.New("IDEMPOTENCY_CONFLICT", "این رسید قبلاً با هزینه‌های دیگری ثبت شده است", 409)
				}
			}
			return nil
		}
		if status != "draft" {
			return bad("INVALID_STATE", "فقط رسید پیش‌نویس قابل ثبت قطعی است")
		}
		var incompatible bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2 AND status='posted' AND pricing_mode='order')
			OR EXISTS(SELECT 1 FROM material_issues WHERE tenant_id=$1 AND production_order_id=$2 AND status='posted' AND receipt_id IS NULL)
			OR EXISTS(SELECT 1 FROM production_order_costs WHERE tenant_id=$1 AND production_order_id=$2 AND receipt_id IS NULL AND NOT(id = ANY($3::uuid[])))`, tenantID, orderID, costs).Scan(&incompatible); err != nil {
			return err
		}
		if incompatible {
			return bad("RECEIPT_COST_MODE_CONFLICT", "این دستور دارای هزینه یا حواله تجمیعی است؛ روش بهای رسیدی را نمی‌توان با آن ترکیب کرد")
		}
		for _, id := range costs {
			var costOrder uuid.UUID
			var linked *uuid.UUID
			err := tx.QueryRow(ctx, `SELECT production_order_id,receipt_id FROM production_order_costs WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id).Scan(&costOrder, &linked)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.New("NOT_FOUND", "هزینه یافت نشد", 404)
			}
			if err != nil {
				return err
			}
			if costOrder != orderID || linked != nil && *linked != receiptID {
				return bad("INVALID_COST", "هزینه باید متعلق به همین دستور و رسید باشد")
			}
			if _, err := tx.Exec(ctx, `UPDATE production_order_costs SET receipt_id=$3 WHERE tenant_id=$1 AND id=$2`, tenantID, id, receiptID); err != nil {
				return err
			}
			if linked == nil {
				if err := auditProduction(ctx, tx, tenantID, userID, id, "production_cost", "receipt_linked", map[string]any{"receipt_id": nil}, map[string]any{"receipt_id": receiptID}); err != nil {
					return err
				}
			}
		}
		var omitted bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_order_costs WHERE tenant_id=$1 AND receipt_id=$2 AND NOT(id=ANY($3::uuid[])))`, tenantID, receiptID, costs).Scan(&omitted); err != nil {
			return err
		}
		if omitted {
			return bad("RECEIPT_COSTS_OMITTED", "همه هزینه‌های متصل به این رسید باید در ثبت انتخاب شوند")
		}
		for _, id := range ids {
			var linked *uuid.UUID
			var issueOrder uuid.UUID
			var issueStatus string
			err := tx.QueryRow(ctx, `SELECT production_order_id,status,receipt_id FROM material_issues WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id).Scan(&issueOrder, &issueStatus, &linked)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.New("NOT_FOUND", "حواله یافت نشد", 404)
			}
			if err != nil {
				return err
			}
			if issueOrder != orderID || issueStatus != "draft" || linked != nil && *linked != receiptID {
				return bad("INVALID_ISSUE", "حواله باید پیش‌نویس و متعلق به همین دستور و رسید باشد")
			}
			if _, err := tx.Exec(ctx, `UPDATE material_issues SET receipt_id=$3 WHERE tenant_id=$1 AND id=$2`, tenantID, id, receiptID); err != nil {
				return err
			}
			if linked == nil {
				if err := auditProduction(ctx, tx, tenantID, userID, id, "material_issue", "receipt_linked", map[string]any{"receipt_id": nil}, map[string]any{"receipt_id": receiptID}); err != nil {
					return err
				}
			}
			if err := f.postIssueInTx(ctx, tx, tenantID, userID, id); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE production_receipts SET pricing_mode='receipt' WHERE tenant_id=$1 AND id=$2`, tenantID, receiptID); err != nil {
			return err
		}
		return f.postReceiptInTx(ctx, tx, tenantID, userID, receiptID)
	})
}

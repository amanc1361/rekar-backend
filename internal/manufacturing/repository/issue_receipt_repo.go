package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ─── Material Issue Repo ──────────────────────────────────────────

type MaterialIssueRepo struct{ db *pgxpool.Pool }

func NewMaterialIssueRepo(db *pgxpool.Pool) *MaterialIssueRepo {
	return &MaterialIssueRepo{db: db}
}

func (r *MaterialIssueRepo) Create(ctx context.Context, m *domain.MaterialIssue, items []*domain.MaterialIssueItem) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockOperationalOrder(ctx, tx, m.TenantID, m.ProductionOrderID); err != nil {
		return err
	}
	if err := requireTenantReference(ctx, tx, m.TenantID, "warehouses", m.WarehouseID); err != nil {
		return err
	}
	for _, it := range items {
		if err := requireTenantReference(ctx, tx, m.TenantID, "products", &it.ProductID); err != nil {
			return err
		}
		if it.VariantID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_variants WHERE tenant_id=$1 AND product_id=$2 AND id=$3 AND is_active)`, m.TenantID, it.ProductID, it.VariantID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return apperror.New("INVALID_VARIANT", "گونه به کالای این شرکت تعلق ندارد", 400)
			}
		}
		if it.BatchID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_batches b JOIN product_variants v ON v.id=b.variant_id WHERE b.tenant_id=$1 AND b.id=$2 AND v.product_id=$3 AND ($4::uuid IS NULL OR v.id=$4))`, m.TenantID, it.BatchID, it.ProductID, it.VariantID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return apperror.New("INVALID_BATCH", "بچ به کالا یا گونه این شرکت تعلق ندارد", 400)
			}
		}
		if it.UnitID != nil {
			var valid bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products p WHERE p.tenant_id=$1 AND p.id=$2 AND
      (p.base_unit_id=$3 OR EXISTS(SELECT 1 FROM product_units pu WHERE pu.product_id=p.id AND pu.unit_id=$3 AND pu.is_active)))`, m.TenantID, it.ProductID, it.UnitID).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return apperror.New("INVALID_UNIT", "واحد ماده از واحدهای فعال کالای انتخابی نیست", 400)
			}
		}
	}

	if m.OperationID != nil {
		var valid bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3)`, m.TenantID, m.ProductionOrderID, m.OperationID).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return apperror.New("INVALID_OPERATION", "عملیات به این دستور شرکت تعلق ندارد", 400)
		}
	}
	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO material_issues
		(id, tenant_id, production_order_id, issue_no, issue_date, warehouse_id, status, total_cost, notes,operation_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10)`,
		m.ID, m.TenantID, m.ProductionOrderID, m.IssueNo, m.IssueDate,
		m.WarehouseID, m.Status, m.TotalCost, m.Notes, m.OperationID,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("ISSUE_NO_TAKEN", "شماره حواله تکراری", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}

	for _, it := range items {
		if it.ID == uuid.Nil {
			it.ID = uuid.New()
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO material_issue_items
			(id, tenant_id, issue_id, product_id, quantity, unit, unit_cost, total_cost, sort_order, notes, unit_id,variant_id,batch_id,serials)
			VALUES ($1,$2,$3,$4,$5,COALESCE((SELECT name FROM units WHERE id = $11), $6),$7,$8,$9,NULLIF($10,''),$11,$12,$13,$14)`,
			it.ID, m.TenantID, m.ID, it.ProductID, it.Quantity, it.Unit,
			it.UnitCost, it.TotalCost, it.SortOrder, it.Notes, it.UnitID, it.VariantID, it.BatchID, nonNilSerials(it.Serials),
		)
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return tx.Commit(ctx)
}

func (r *MaterialIssueRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.MaterialIssueStatus, journalEntryID *uuid.UUID) error {
	now := time.Now()
	var setPosted string
	args := []any{tenantID, id, status}
	if status == domain.IssueStatusPosted {
		setPosted = ", posted_at = $4, journal_entry_id = $5"
		args = append(args, now, journalEntryID)
	}
	q := fmt.Sprintf(`UPDATE material_issues SET status = $3%s, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2`, setPosted)
	ct, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ISSUE_NOT_FOUND", "حواله یافت نشد", 404)
	}
	return nil
}

func (r *MaterialIssueRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx,
		`DELETE FROM material_issues WHERE tenant_id = $1 AND id = $2 AND status = 'draft'`,
		tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ISSUE_NOT_DELETABLE",
			"حواله یافت نشد یا قابل حذف نیست (فقط پیش‌نویس‌ها)", 400)
	}
	return nil
}

func (r *MaterialIssueRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.MaterialIssue, error) {
	m := &domain.MaterialIssue{}
	err := r.db.QueryRow(ctx, `
		SELECT m.id, m.tenant_id, m.production_order_id, m.issue_no, m.issue_date,
		       m.warehouse_id, m.status, m.total_cost, m.journal_entry_id, m.is_legacy, m.inventory_transaction_id,
		       COALESCE(m.notes,''),m.operation_id, m.posted_at, m.created_at, m.updated_at,
		       o.order_no, COALESCE(w.name,'')
		FROM material_issues m
		JOIN production_orders o ON o.id = m.production_order_id AND o.tenant_id = m.tenant_id
		LEFT JOIN warehouses w ON w.id = m.warehouse_id AND w.tenant_id = m.tenant_id
		WHERE m.tenant_id = $1 AND m.id = $2`, tenantID, id,
	).Scan(
		&m.ID, &m.TenantID, &m.ProductionOrderID, &m.IssueNo, &m.IssueDate,
		&m.WarehouseID, &m.Status, &m.TotalCost, &m.JournalEntryID, &m.IsLegacy, &m.InventoryTransactionID,
		&m.Notes, &m.OperationID, &m.PostedAt, &m.CreatedAt, &m.UpdatedAt,
		&m.OrderNo, &m.WarehouseName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ISSUE_NOT_FOUND", "حواله یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}

	if m.Items, err = r.items(ctx, id); err != nil {
		return nil, err
	}
	return m, nil
}

func (r *MaterialIssueRepo) ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.MaterialIssue, error) {
	rows, err := r.db.Query(ctx, `
		SELECT m.id, m.tenant_id, m.production_order_id, m.issue_no, m.issue_date,
		       m.warehouse_id, m.status, m.total_cost, m.journal_entry_id, m.is_legacy, m.inventory_transaction_id,
		       COALESCE(m.notes,''),m.operation_id, m.posted_at, m.created_at, m.updated_at,
		       o.order_no, COALESCE(w.name,'')
		FROM material_issues m
		JOIN production_orders o ON o.id = m.production_order_id AND o.tenant_id = m.tenant_id
		LEFT JOIN warehouses w ON w.id = m.warehouse_id AND w.tenant_id = m.tenant_id
		WHERE m.tenant_id = $1 AND m.production_order_id = $2
		ORDER BY m.created_at DESC`, tenantID, orderID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.MaterialIssue, 0)
	for rows.Next() {
		m := &domain.MaterialIssue{}
		if err := rows.Scan(
			&m.ID, &m.TenantID, &m.ProductionOrderID, &m.IssueNo, &m.IssueDate,
			&m.WarehouseID, &m.Status, &m.TotalCost, &m.JournalEntryID, &m.IsLegacy, &m.InventoryTransactionID,
			&m.Notes, &m.OperationID, &m.PostedAt, &m.CreatedAt, &m.UpdatedAt,
			&m.OrderNo, &m.WarehouseName,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	for _, m := range out {
		if m.Items, err = r.items(ctx, m.ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *MaterialIssueRepo) NextIssueNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	prefix := "MI-" + time.Now().Format("20060102") + "-"
	var maxNum int
	q := fmt.Sprintf(`
		SELECT COALESCE(MAX(SUBSTRING(issue_no FROM %d)::int), 0)
		FROM material_issues
		WHERE tenant_id = $1 AND issue_no LIKE $2`, len(prefix)+1)
	err := r.db.QueryRow(ctx, q, tenantID, prefix+"%").Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxNum+1), nil
}

// ─── Production Receipt Repo ──────────────────────────────────────

type ProductionReceiptRepo struct{ db *pgxpool.Pool }

func NewProductionReceiptRepo(db *pgxpool.Pool) *ProductionReceiptRepo {
	return &ProductionReceiptRepo{db: db}
}

func (r *ProductionReceiptRepo) Create(ctx context.Context, rec *domain.ProductionReceipt) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockOperationalOrder(ctx, tx, rec.TenantID, rec.ProductionOrderID); err != nil {
		return err
	}
	if err := requireTenantReference(ctx, tx, rec.TenantID, "warehouses", rec.WarehouseID); err != nil {
		return err
	}

	var hasOutputs bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_order_outputs WHERE tenant_id=$1 AND production_order_id=$2)`, rec.TenantID, rec.ProductionOrderID).Scan(&hasOutputs); err != nil {
		return err
	}
	if hasOutputs {
		var id, variant uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id,variant_id FROM production_order_outputs WHERE tenant_id=$1 AND production_order_id=$2 AND(($3::uuid IS NOT NULL AND id=$3)OR($3::uuid IS NULL AND role='main'))`, rec.TenantID, rec.ProductionOrderID, rec.OrderOutputID).Scan(&id, &variant); err != nil {
			if err == pgx.ErrNoRows {
				return apperror.New("INVALID_OUTPUT", "خروجی متعلق به این دستور نیست", 400)
			}
			return err
		}
		if rec.VariantID != nil && *rec.VariantID != variant {
			return apperror.New("OUTPUT_VARIANT_MISMATCH", "گونه رسید با خروجی انتخابی سازگار نیست", 400)
		}
		rec.OrderOutputID = &id
		rec.VariantID = &variant
	} else if rec.OrderOutputID != nil {
		return apperror.New("INVALID_OUTPUT", "دستور برنامه چندمحصولی ندارد", 400)
	}
	if rec.VariantID != nil && !hasOutputs {
		var valid bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_orders o JOIN product_variants v ON v.product_id=o.product_id AND v.tenant_id=o.tenant_id WHERE o.tenant_id=$1 AND o.id=$2 AND v.id=$3 AND v.is_active)`, rec.TenantID, rec.ProductionOrderID, rec.VariantID).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return apperror.New("INVALID_VARIANT", "گونه خروجی به محصول دستور این شرکت تعلق ندارد", 400)
		}
	}
	if rec.ProductionDate != nil && rec.ExpirationDate != nil && rec.ExpirationDate.Before(*rec.ProductionDate) {
		return apperror.New("INVALID_EXPIRATION", "تاریخ انقضا قبل از تولید است", 400)
	}
	if rec.ScrapValuationMethod == "" {
		rec.ScrapValuationMethod = "absorb"
	}
	if err := requireTenantReference(ctx, tx, rec.TenantID, "product_variants", rec.ScrapVariantID); err != nil {
		return err
	}
	if err := requireTenantReference(ctx, tx, rec.TenantID, "warehouses", rec.ScrapWarehouseID); err != nil {
		return err
	}
	if err := requireTenantReference(ctx, tx, rec.TenantID, "warehouses", rec.DefectiveWarehouseID); err != nil {
		return err
	}
	if rec.ID == uuid.Nil {
		rec.ID = uuid.New()
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO production_receipts
		(id, tenant_id, production_order_id, receipt_no, receipt_date, warehouse_id,
		 quantity, wasted_quantity, unit_cost, total_cost, status, notes,overproduction_reason,variant_id,batch_number,serials,production_date,expiration_date,output_kind,defect_type,defect_reason,order_output_id,scrap_valuation_method,scrap_variant_id,scrap_warehouse_id,scrap_recovery_value,defect_recovery_value,defective_quantity,defective_warehouse_id,actual_minutes,defective_batch_number,defective_serials,defective_production_date,defective_expiration_date)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,''),$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,$30,$31,$32,$33,$34)`,
		rec.ID, rec.TenantID, rec.ProductionOrderID, rec.ReceiptNo, rec.ReceiptDate,
		rec.WarehouseID, rec.Quantity, rec.WastedQuantity, rec.UnitCost, rec.TotalCost,
		rec.Status, rec.Notes, rec.OverproductionReason, rec.VariantID, rec.BatchNumber, nonNilSerials(rec.Serials), rec.ProductionDate, rec.ExpirationDate, rec.OutputKind, rec.DefectType, rec.DefectReason, rec.OrderOutputID, rec.ScrapValuationMethod, rec.ScrapVariantID, rec.ScrapWarehouseID, rec.ScrapRecoveryValue, rec.DefectRecoveryValue, rec.DefectiveQuantity, rec.DefectiveWarehouseID, rec.ActualMinutes, rec.DefectiveBatchNumber, nonNilSerials(rec.DefectiveSerials), rec.DefectiveProductionDate, rec.DefectiveExpirationDate,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("RECEIPT_NO_TAKEN", "شماره رسید تکراری", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return tx.Commit(ctx)
}

func (r *ProductionReceiptRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.ProductionReceiptStatus, journalEntryID *uuid.UUID) error {
	now := time.Now()
	var setPosted string
	args := []any{tenantID, id, status}
	if status == domain.ReceiptStatusPosted {
		setPosted = ", posted_at = $4, journal_entry_id = $5"
		args = append(args, now, journalEntryID)
	}
	q := fmt.Sprintf(`UPDATE production_receipts SET status = $3%s, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2`, setPosted)
	ct, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("RECEIPT_NOT_FOUND", "رسید یافت نشد", 404)
	}
	return nil
}

func (r *ProductionReceiptRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	ct, err := r.db.Exec(ctx,
		`DELETE FROM production_receipts WHERE tenant_id = $1 AND id = $2 AND status = 'draft'`,
		tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("RECEIPT_NOT_DELETABLE",
			"رسید یافت نشد یا قابل حذف نیست (فقط پیش‌نویس‌ها)", 400)
	}
	return nil
}

func (r *ProductionReceiptRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductionReceipt, error) {
	rec := &domain.ProductionReceipt{}
	err := r.db.QueryRow(ctx, `
		SELECT r.id, r.tenant_id, r.production_order_id, r.receipt_no, r.receipt_date,
		       r.warehouse_id, r.quantity, r.wasted_quantity, r.unit_cost, r.total_cost,
		       r.status, r.journal_entry_id, r.is_legacy, r.inventory_transaction_id, COALESCE(r.notes,''), r.overproduction_reason,r.variant_id,r.batch_number,r.serials,r.production_date,r.expiration_date,r.output_kind,r.defect_type,r.defect_reason,r.order_output_id,r.allocation_snapshot,r.pricing_mode,r.scrap_valuation_method,r.scrap_variant_id,r.scrap_warehouse_id,r.scrap_recovery_value,r.scrap_inventory_transaction_id,r.defect_recovery_value,r.defect_loss,r.defective_quantity,r.defective_warehouse_id,r.defective_inventory_transaction_id,r.defective_inventory_value,r.actual_minutes,r.defective_batch_number,r.defective_serials,r.defective_production_date,r.defective_expiration_date,r.posted_at,
		       r.created_at, r.updated_at,
		       o.order_no, COALESCE(w.name,''), p.code, p.name
		FROM production_receipts r
		JOIN production_orders o ON o.id = r.production_order_id AND o.tenant_id = r.tenant_id
		LEFT JOIN product_variants rv ON rv.id=r.variant_id AND rv.tenant_id=r.tenant_id
 JOIN products p ON p.id = COALESCE(rv.product_id,o.product_id)
		LEFT JOIN warehouses w ON w.id = r.warehouse_id AND w.tenant_id = r.tenant_id
		WHERE r.tenant_id = $1 AND r.id = $2`, tenantID, id,
	).Scan(
		&rec.ID, &rec.TenantID, &rec.ProductionOrderID, &rec.ReceiptNo, &rec.ReceiptDate,
		&rec.WarehouseID, &rec.Quantity, &rec.WastedQuantity, &rec.UnitCost, &rec.TotalCost,
		&rec.Status, &rec.JournalEntryID, &rec.IsLegacy, &rec.InventoryTransactionID, &rec.Notes, &rec.OverproductionReason, &rec.VariantID, &rec.BatchNumber, &rec.Serials, &rec.ProductionDate, &rec.ExpirationDate, &rec.OutputKind, &rec.DefectType, &rec.DefectReason, &rec.OrderOutputID, &rec.AllocationSnapshot, &rec.PricingMode, &rec.ScrapValuationMethod, &rec.ScrapVariantID, &rec.ScrapWarehouseID, &rec.ScrapRecoveryValue, &rec.ScrapInventoryTransactionID, &rec.DefectRecoveryValue, &rec.DefectLoss, &rec.DefectiveQuantity, &rec.DefectiveWarehouseID, &rec.DefectiveInventoryTransactionID, &rec.DefectiveInventoryValue, &rec.ActualMinutes, &rec.DefectiveBatchNumber, &rec.DefectiveSerials, &rec.DefectiveProductionDate, &rec.DefectiveExpirationDate, &rec.PostedAt,
		&rec.CreatedAt, &rec.UpdatedAt,
		&rec.OrderNo, &rec.WarehouseName, &rec.ProductCode, &rec.ProductName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("RECEIPT_NOT_FOUND", "رسید تولید یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return rec, nil
}

func (r *ProductionReceiptRepo) ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionReceipt, error) {
	rows, err := r.db.Query(ctx, `
		SELECT r.id, r.tenant_id, r.production_order_id, r.receipt_no, r.receipt_date,
		       r.warehouse_id, r.quantity, r.wasted_quantity, r.unit_cost, r.total_cost,
		       r.status, r.journal_entry_id, r.is_legacy, r.inventory_transaction_id, COALESCE(r.notes,''), r.overproduction_reason,r.variant_id,r.batch_number,r.serials,r.production_date,r.expiration_date,r.output_kind,r.defect_type,r.defect_reason,r.order_output_id,r.allocation_snapshot,r.pricing_mode,r.scrap_valuation_method,r.scrap_variant_id,r.scrap_warehouse_id,r.scrap_recovery_value,r.scrap_inventory_transaction_id,r.defect_recovery_value,r.defect_loss,r.defective_quantity,r.defective_warehouse_id,r.defective_inventory_transaction_id,r.defective_inventory_value,r.actual_minutes,r.defective_batch_number,r.defective_serials,r.defective_production_date,r.defective_expiration_date,r.posted_at,
		       r.created_at, r.updated_at,
		       o.order_no, COALESCE(w.name,''), p.code, p.name
		FROM production_receipts r
		JOIN production_orders o ON o.id = r.production_order_id AND o.tenant_id = r.tenant_id
		LEFT JOIN product_variants rv ON rv.id=r.variant_id AND rv.tenant_id=r.tenant_id
 JOIN products p ON p.id = COALESCE(rv.product_id,o.product_id)
		LEFT JOIN warehouses w ON w.id = r.warehouse_id AND w.tenant_id = r.tenant_id
		WHERE r.tenant_id = $1 AND r.production_order_id = $2
		ORDER BY r.created_at DESC`, tenantID, orderID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.ProductionReceipt, 0)
	for rows.Next() {
		rec := &domain.ProductionReceipt{}
		if err := rows.Scan(
			&rec.ID, &rec.TenantID, &rec.ProductionOrderID, &rec.ReceiptNo, &rec.ReceiptDate,
			&rec.WarehouseID, &rec.Quantity, &rec.WastedQuantity, &rec.UnitCost, &rec.TotalCost,
			&rec.Status, &rec.JournalEntryID, &rec.IsLegacy, &rec.InventoryTransactionID, &rec.Notes, &rec.OverproductionReason, &rec.VariantID, &rec.BatchNumber, &rec.Serials, &rec.ProductionDate, &rec.ExpirationDate, &rec.OutputKind, &rec.DefectType, &rec.DefectReason, &rec.OrderOutputID, &rec.AllocationSnapshot, &rec.PricingMode, &rec.ScrapValuationMethod, &rec.ScrapVariantID, &rec.ScrapWarehouseID, &rec.ScrapRecoveryValue, &rec.ScrapInventoryTransactionID, &rec.DefectRecoveryValue, &rec.DefectLoss, &rec.DefectiveQuantity, &rec.DefectiveWarehouseID, &rec.DefectiveInventoryTransactionID, &rec.DefectiveInventoryValue, &rec.ActualMinutes, &rec.DefectiveBatchNumber, &rec.DefectiveSerials, &rec.DefectiveProductionDate, &rec.DefectiveExpirationDate, &rec.PostedAt,
			&rec.CreatedAt, &rec.UpdatedAt,
			&rec.OrderNo, &rec.WarehouseName, &rec.ProductCode, &rec.ProductName,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, rec)
	}
	return out, nil
}

func (r *ProductionReceiptRepo) NextReceiptNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	prefix := "PR-" + time.Now().Format("20060102") + "-"
	var maxNum int
	q := fmt.Sprintf(`
		SELECT COALESCE(MAX(SUBSTRING(receipt_no FROM %d)::int), 0)
		FROM production_receipts
		WHERE tenant_id = $1 AND receipt_no LIKE $2`, len(prefix)+1)
	err := r.db.QueryRow(ctx, q, tenantID, prefix+"%").Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxNum+1), nil
}

// ── Material Issue: List (مستقل از سفارش) ─────────────────────────

func (r *MaterialIssueRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.MaterialIssueListFilter) ([]*domain.MaterialIssue, int64, error) {
	args := []any{tenantID}
	conds := []string{"m.tenant_id = $1"}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "m.status = $"+itoa(len(args)))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(m.issue_no ILIKE $"+i+" OR o.order_no ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM material_issues m JOIN production_orders o ON o.id = m.production_order_id AND o.tenant_id = m.tenant_id WHERE `+where, args...,
	).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	per := filter.PerPage
	if per < 1 || per > 200 {
		per = 50
	}
	args = append(args, per, (page-1)*per)

	q := `SELECT m.id, m.tenant_id, m.production_order_id, m.issue_no, m.issue_date,
	             m.warehouse_id, m.status, m.total_cost, m.journal_entry_id, m.is_legacy, m.inventory_transaction_id,
	             COALESCE(m.notes,''),m.operation_id, m.posted_at, m.created_at, m.updated_at,
	             o.order_no, COALESCE(w.name,'')
	      FROM material_issues m
	      JOIN production_orders o ON o.id = m.production_order_id AND o.tenant_id = m.tenant_id
	      LEFT JOIN warehouses w ON w.id = m.warehouse_id AND w.tenant_id = m.tenant_id
	      WHERE ` + where + `
	      ORDER BY m.created_at DESC
	      LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.MaterialIssue, 0)
	for rows.Next() {
		m := &domain.MaterialIssue{}
		if err := rows.Scan(
			&m.ID, &m.TenantID, &m.ProductionOrderID, &m.IssueNo, &m.IssueDate,
			&m.WarehouseID, &m.Status, &m.TotalCost, &m.JournalEntryID, &m.IsLegacy, &m.InventoryTransactionID,
			&m.Notes, &m.OperationID, &m.PostedAt, &m.CreatedAt, &m.UpdatedAt,
			&m.OrderNo, &m.WarehouseName,
		); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, m)
	}
	return out, total, nil
}

// ── Production Receipt: List (مستقل از سفارش) ─────────────────────

func (r *ProductionReceiptRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.ProductionReceiptListFilter) ([]*domain.ProductionReceipt, int64, error) {
	args := []any{tenantID}
	conds := []string{"r.tenant_id = $1"}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "r.status = $"+itoa(len(args)))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(r.receipt_no ILIKE $"+i+" OR o.order_no ILIKE $"+i+" OR p.name ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM production_receipts r
		 JOIN production_orders o ON o.id = r.production_order_id AND o.tenant_id = r.tenant_id
		 LEFT JOIN product_variants rv ON rv.id=r.variant_id AND rv.tenant_id=r.tenant_id
 JOIN products p ON p.id = COALESCE(rv.product_id,o.product_id)
		 WHERE `+where, args...,
	).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}

	page := filter.Page
	if page < 1 {
		page = 1
	}
	per := filter.PerPage
	if per < 1 || per > 200 {
		per = 50
	}
	args = append(args, per, (page-1)*per)

	q := `SELECT r.id, r.tenant_id, r.production_order_id, r.receipt_no, r.receipt_date,
	             r.warehouse_id, r.quantity, r.wasted_quantity, r.unit_cost, r.total_cost,
	             r.status, r.journal_entry_id, r.is_legacy, r.inventory_transaction_id, COALESCE(r.notes,''), r.overproduction_reason,r.variant_id,r.batch_number,r.serials,r.production_date,r.expiration_date,r.output_kind,r.defect_type,r.defect_reason,r.order_output_id,r.allocation_snapshot,r.pricing_mode,r.scrap_valuation_method,r.scrap_variant_id,r.scrap_warehouse_id,r.scrap_recovery_value,r.scrap_inventory_transaction_id,r.defect_recovery_value,r.defect_loss,r.defective_quantity,r.defective_warehouse_id,r.defective_inventory_transaction_id,r.defective_inventory_value,r.actual_minutes,r.defective_batch_number,r.defective_serials,r.defective_production_date,r.defective_expiration_date,r.posted_at,
	             r.created_at, r.updated_at,
	             o.order_no, COALESCE(w.name,''), p.code, p.name
	      FROM production_receipts r
	      JOIN production_orders o ON o.id = r.production_order_id AND o.tenant_id = r.tenant_id
	      LEFT JOIN product_variants rv ON rv.id=r.variant_id AND rv.tenant_id=r.tenant_id
 JOIN products p ON p.id = COALESCE(rv.product_id,o.product_id)
	      LEFT JOIN warehouses w ON w.id = r.warehouse_id AND w.tenant_id = r.tenant_id
	      WHERE ` + where + `
	      ORDER BY r.created_at DESC
	      LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.ProductionReceipt, 0)
	for rows.Next() {
		rec := &domain.ProductionReceipt{}
		if err := rows.Scan(
			&rec.ID, &rec.TenantID, &rec.ProductionOrderID, &rec.ReceiptNo, &rec.ReceiptDate,
			&rec.WarehouseID, &rec.Quantity, &rec.WastedQuantity, &rec.UnitCost, &rec.TotalCost,
			&rec.Status, &rec.JournalEntryID, &rec.IsLegacy, &rec.InventoryTransactionID, &rec.Notes, &rec.OverproductionReason, &rec.VariantID, &rec.BatchNumber, &rec.Serials, &rec.ProductionDate, &rec.ExpirationDate, &rec.OutputKind, &rec.DefectType, &rec.DefectReason, &rec.OrderOutputID, &rec.AllocationSnapshot, &rec.PricingMode, &rec.ScrapValuationMethod, &rec.ScrapVariantID, &rec.ScrapWarehouseID, &rec.ScrapRecoveryValue, &rec.ScrapInventoryTransactionID, &rec.DefectRecoveryValue, &rec.DefectLoss, &rec.DefectiveQuantity, &rec.DefectiveWarehouseID, &rec.DefectiveInventoryTransactionID, &rec.DefectiveInventoryValue, &rec.ActualMinutes, &rec.DefectiveBatchNumber, &rec.DefectiveSerials, &rec.DefectiveProductionDate, &rec.DefectiveExpirationDate, &rec.PostedAt,
			&rec.CreatedAt, &rec.UpdatedAt,
			&rec.OrderNo, &rec.WarehouseName, &rec.ProductCode, &rec.ProductName,
		); err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, rec)
	}
	return out, total, nil
}

// items — ردیف‌های یک حواله (برای جزئیات و برای فهرست حواله‌های یک سفارش)
func (r *MaterialIssueRepo) items(ctx context.Context, issueID uuid.UUID) ([]*domain.MaterialIssueItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT mi.id, mi.tenant_id, mi.issue_id, mi.product_id, mi.quantity, mi.unit,
		       mi.unit_cost, mi.total_cost, mi.sort_order, COALESCE(mi.notes,''), mi.created_at,
		       p.code, p.name,mi.unit_id,mi.variant_id,mi.batch_id,mi.serials
		FROM material_issue_items mi
		JOIN products p ON p.id = mi.product_id
		WHERE mi.issue_id = $1
		ORDER BY mi.sort_order, mi.created_at`, issueID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.MaterialIssueItem, 0)
	for rows.Next() {
		it := &domain.MaterialIssueItem{}
		if err := rows.Scan(
			&it.ID, &it.TenantID, &it.IssueID, &it.ProductID, &it.Quantity, &it.Unit,
			&it.UnitCost, &it.TotalCost, &it.SortOrder, &it.Notes, &it.CreatedAt,
			&it.ProductCode, &it.ProductName, &it.UnitID, &it.VariantID, &it.BatchID, &it.Serials,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func nonNilSerials(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

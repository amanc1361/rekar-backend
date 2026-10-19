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

	if m.ID == uuid.Nil {
		m.ID = uuid.New()
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO material_issues
		(id, tenant_id, production_order_id, issue_no, issue_date, warehouse_id, status, total_cost, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''))`,
		m.ID, m.TenantID, m.ProductionOrderID, m.IssueNo, m.IssueDate,
		m.WarehouseID, m.Status, m.TotalCost, m.Notes,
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
			(id, tenant_id, issue_id, product_id, quantity, unit, unit_cost, total_cost, sort_order, notes, unit_id)
			VALUES ($1,$2,$3,$4,$5,COALESCE((SELECT name FROM units WHERE id = $11), $6),$7,$8,$9,NULLIF($10,''),$11)`,
			it.ID, m.TenantID, m.ID, it.ProductID, it.Quantity, it.Unit,
			it.UnitCost, it.TotalCost, it.SortOrder, it.Notes, it.UnitID,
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
		       COALESCE(m.notes,''), m.posted_at, m.created_at, m.updated_at,
		       o.order_no, COALESCE(w.name,'')
		FROM material_issues m
		JOIN production_orders o ON o.id = m.production_order_id
		LEFT JOIN warehouses w ON w.id = m.warehouse_id
		WHERE m.tenant_id = $1 AND m.id = $2`, tenantID, id,
	).Scan(
		&m.ID, &m.TenantID, &m.ProductionOrderID, &m.IssueNo, &m.IssueDate,
		&m.WarehouseID, &m.Status, &m.TotalCost, &m.JournalEntryID, &m.IsLegacy, &m.InventoryTransactionID,
		&m.Notes, &m.PostedAt, &m.CreatedAt, &m.UpdatedAt,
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
		       COALESCE(m.notes,''), m.posted_at, m.created_at, m.updated_at,
		       o.order_no, COALESCE(w.name,'')
		FROM material_issues m
		JOIN production_orders o ON o.id = m.production_order_id
		LEFT JOIN warehouses w ON w.id = m.warehouse_id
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
			&m.Notes, &m.PostedAt, &m.CreatedAt, &m.UpdatedAt,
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
	if rec.ID == uuid.Nil {
		rec.ID = uuid.New()
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO production_receipts
		(id, tenant_id, production_order_id, receipt_no, receipt_date, warehouse_id,
		 quantity, wasted_quantity, unit_cost, total_cost, status, notes)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12,''))`,
		rec.ID, rec.TenantID, rec.ProductionOrderID, rec.ReceiptNo, rec.ReceiptDate,
		rec.WarehouseID, rec.Quantity, rec.WastedQuantity, rec.UnitCost, rec.TotalCost,
		rec.Status, rec.Notes,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("RECEIPT_NO_TAKEN", "شماره رسید تکراری", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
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
		       r.status, r.journal_entry_id, r.is_legacy, r.inventory_transaction_id, COALESCE(r.notes,''), r.posted_at,
		       r.created_at, r.updated_at,
		       o.order_no, COALESCE(w.name,''), p.code, p.name
		FROM production_receipts r
		JOIN production_orders o ON o.id = r.production_order_id
		JOIN products p ON p.id = o.product_id
		LEFT JOIN warehouses w ON w.id = r.warehouse_id
		WHERE r.tenant_id = $1 AND r.id = $2`, tenantID, id,
	).Scan(
		&rec.ID, &rec.TenantID, &rec.ProductionOrderID, &rec.ReceiptNo, &rec.ReceiptDate,
		&rec.WarehouseID, &rec.Quantity, &rec.WastedQuantity, &rec.UnitCost, &rec.TotalCost,
		&rec.Status, &rec.JournalEntryID, &rec.IsLegacy, &rec.InventoryTransactionID, &rec.Notes, &rec.PostedAt,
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
		       r.status, r.journal_entry_id, r.is_legacy, r.inventory_transaction_id, COALESCE(r.notes,''), r.posted_at,
		       r.created_at, r.updated_at,
		       o.order_no, COALESCE(w.name,''), p.code, p.name
		FROM production_receipts r
		JOIN production_orders o ON o.id = r.production_order_id
		JOIN products p ON p.id = o.product_id
		LEFT JOIN warehouses w ON w.id = r.warehouse_id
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
			&rec.Status, &rec.JournalEntryID, &rec.IsLegacy, &rec.InventoryTransactionID, &rec.Notes, &rec.PostedAt,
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
		`SELECT COUNT(*) FROM material_issues m JOIN production_orders o ON o.id = m.production_order_id WHERE `+where, args...,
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
	             COALESCE(m.notes,''), m.posted_at, m.created_at, m.updated_at,
	             o.order_no, COALESCE(w.name,'')
	      FROM material_issues m
	      JOIN production_orders o ON o.id = m.production_order_id
	      LEFT JOIN warehouses w ON w.id = m.warehouse_id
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
			&m.Notes, &m.PostedAt, &m.CreatedAt, &m.UpdatedAt,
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
		 JOIN production_orders o ON o.id = r.production_order_id
		 JOIN products p ON p.id = o.product_id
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
	             r.status, r.journal_entry_id, r.is_legacy, r.inventory_transaction_id, COALESCE(r.notes,''), r.posted_at,
	             r.created_at, r.updated_at,
	             o.order_no, COALESCE(w.name,''), p.code, p.name
	      FROM production_receipts r
	      JOIN production_orders o ON o.id = r.production_order_id
	      JOIN products p ON p.id = o.product_id
	      LEFT JOIN warehouses w ON w.id = r.warehouse_id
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
			&rec.Status, &rec.JournalEntryID, &rec.IsLegacy, &rec.InventoryTransactionID, &rec.Notes, &rec.PostedAt,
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
		       p.code, p.name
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
			&it.ProductCode, &it.ProductName,
		); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

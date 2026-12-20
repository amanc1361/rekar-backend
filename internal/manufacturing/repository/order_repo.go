package repository

import (
	"context"
	"encoding/json"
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

type ProductionOrderRepo struct{ db *pgxpool.Pool }

func NewProductionOrderRepo(db *pgxpool.Pool) *ProductionOrderRepo {
	return &ProductionOrderRepo{db: db}
}

const orderSelectColumns = `o.id, o.tenant_id, o.fiscal_year_id, o.order_no, o.product_id, o.bom_id,
	o.planned_quantity, o.produced_quantity, o.wasted_quantity,
	o.source_warehouse_id, o.destination_warehouse_id, o.cost_center_id, o.status,
	o.planned_start_date, o.planned_end_date, o.actual_start_date, o.actual_end_date,
	o.total_material_cost, COALESCE(o.overhead_cost,0), COALESCE(o.labor_cost,0), COALESCE(o.total_cost,0),
	COALESCE(o.cost_alloc_method,'by_actual_materials'), COALESCE(o.scrap_method,'absorb'),
	o.unit_cost, COALESCE(o.notes,''), o.created_at, o.updated_at,
	p.code, p.name, b.code, COALESCE(sw.name,''), COALESCE(dw.name,''),
	o.sales_document_id, o.sales_line_id, o.bom_snapshot, COALESCE(o.snapshot_origin,''), o.cost_status,o.routing_id,o.routing_snapshot`

func scanOrder(row pgx.Row) (*domain.ProductionOrder, error) {
	o := &domain.ProductionOrder{}
	var snapshot, routing []byte
	err := row.Scan(
		&o.ID, &o.TenantID, &o.FiscalYearID, &o.OrderNo, &o.ProductID, &o.BOMID,
		&o.PlannedQuantity, &o.ProducedQuantity, &o.WastedQuantity,
		&o.SourceWarehouseID, &o.DestinationWarehouseID, &o.CostCenterID, &o.Status,
		&o.PlannedStartDate, &o.PlannedEndDate, &o.ActualStartDate, &o.ActualEndDate,
		&o.TotalMaterialCost, &o.OverheadCost, &o.LaborCost, &o.TotalCost,
		&o.CostAllocMethod, &o.ScrapMethod,
		&o.UnitCost, &o.Notes, &o.CreatedAt, &o.UpdatedAt,
		&o.ProductCode, &o.ProductName, &o.BOMCode, &o.SourceWarehouseName, &o.DestWarehouseName,
		&o.SalesDocumentID, &o.SalesLineID, &snapshot, &o.SnapshotOrigin, &o.CostStatus, &o.RoutingID, &routing,
	)
	if err != nil {
		return nil, err
	}
	if len(snapshot) > 0 {
		if err := json.Unmarshal(snapshot, &o.BOMSnapshot); err != nil {
			return nil, err
		}
	}
	if len(routing) > 0 {
		if err := json.Unmarshal(routing, &o.RoutingSnapshot); err != nil {
			return nil, err
		}
	}
	return o, nil
}

const orderJoins = `FROM production_orders o
	JOIN products p ON p.id = o.product_id AND p.tenant_id = o.tenant_id
	JOIN bills_of_materials b ON b.id = o.bom_id AND b.tenant_id = o.tenant_id
	LEFT JOIN warehouses sw ON sw.id = o.source_warehouse_id AND sw.tenant_id = o.tenant_id
	LEFT JOIN warehouses dw ON dw.id = o.destination_warehouse_id AND dw.tenant_id = o.tenant_id`

func (r *ProductionOrderRepo) Create(ctx context.Context, o *domain.ProductionOrder) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := requireOrderReferences(ctx, tx, o); err != nil {
		return err
	}

	if o.ID == uuid.Nil {
		o.ID = uuid.New()
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO production_orders
		(id, tenant_id, fiscal_year_id, order_no, product_id, bom_id, planned_quantity,
		 source_warehouse_id, destination_warehouse_id, status,
		 planned_start_date, planned_end_date, cost_alloc_method, scrap_method, notes,
		 sales_document_id, sales_line_id, cost_center_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NULLIF($15,''),$16,$17,$18)`,
		o.ID, o.TenantID, o.FiscalYearID, o.OrderNo, o.ProductID, o.BOMID, o.PlannedQuantity,
		o.SourceWarehouseID, o.DestinationWarehouseID, o.Status,
		o.PlannedStartDate, o.PlannedEndDate, string(o.CostAllocMethod), string(o.ScrapMethod), o.Notes,
		o.SalesDocumentID, o.SalesLineID, o.CostCenterID,
	)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			return apperror.New("ORDER_NO_TAKEN", "این شماره سفارش قبلاً ثبت شده است", 409)
		}
		return apperror.ErrInternal.Wrap(err)
	}
	return tx.Commit(ctx)
}

func (r *ProductionOrderRepo) Update(ctx context.Context, o *domain.ProductionOrder) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := lockOperationalOrder(ctx, tx, o.TenantID, o.ID); err != nil {
		return err
	}
	if err := requireOrderReferences(ctx, tx, o); err != nil {
		return err
	}

	ct, err := tx.Exec(ctx, `
		UPDATE production_orders SET
			planned_quantity = $3,
			source_warehouse_id = $4,
			destination_warehouse_id = $5,
			planned_start_date = $6,
			planned_end_date = $7,
			cost_alloc_method = $9,
			scrap_method = $10,
			notes = NULLIF($8,''),
			cost_center_id = $11,
			updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2 AND status = 'draft'`,
		o.TenantID, o.ID, o.PlannedQuantity,
		o.SourceWarehouseID, o.DestinationWarehouseID,
		o.PlannedStartDate, o.PlannedEndDate, o.Notes,
		string(o.CostAllocMethod), string(o.ScrapMethod), o.CostCenterID,
	)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ORDER_NOT_EDITABLE", "سفارش یافت نشد یا قابل ویرایش نیست (فقط در حالت پیش‌نویس)", 400)
	}
	return tx.Commit(ctx)
}

func (r *ProductionOrderRepo) UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status domain.ProductionOrderStatus) error {
	var setExtra string
	now := time.Now()
	args := []any{tenantID, id, status}
	switch status {
	case domain.OrderStatusInProgress:
		setExtra = ", actual_start_date = COALESCE(actual_start_date, $4::date)"
		args = append(args, now)
	case domain.OrderStatusCompleted:
		setExtra = ", actual_end_date = COALESCE(actual_end_date, $4::date)"
		args = append(args, now)
	}
	q := fmt.Sprintf(`UPDATE production_orders SET status = $3 %s, updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2`, setExtra)
	ct, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("ORDER_NOT_FOUND", "سفارش تولید یافت نشد", 404)
	}
	return nil
}

func (r *ProductionOrderRepo) UpdateProgress(ctx context.Context, tenantID, id uuid.UUID, producedQty, wastedQty, totalCost, unitCost string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE production_orders SET
			produced_quantity = $3,
			wasted_quantity = $4,
			total_material_cost = $5,
			unit_cost = $6,
			updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2`,
		tenantID, id, producedQty, wastedQty, totalCost, unitCost)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// UpdateCosting — به‌روزرسانی کامل بهای تمام‌شده (مواد + سربار + دستمزد + کل)
func (r *ProductionOrderRepo) UpdateCosting(
	ctx context.Context, tenantID, id uuid.UUID,
	materialCost, overheadCost, laborCost, totalCost, unitCost string,
) error {
	_, err := r.db.Exec(ctx, `
		UPDATE production_orders SET
			total_material_cost = $3,
			overhead_cost = $4,
			labor_cost = $5,
			total_cost = $6,
			unit_cost = $7,
			updated_at = NOW()
		WHERE tenant_id = $1 AND id = $2`,
		tenantID, id, materialCost, overheadCost, laborCost, totalCost, unitCost)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

func (r *ProductionOrderRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM production_orders WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id).Scan(&status); err != nil {
		if err == pgx.ErrNoRows {
			return apperror.New("ORDER_NOT_FOUND", "دستور تولید یافت نشد", 404)
		}
		return err
	}
	if status != "draft" {
		return apperror.New("ORDER_NOT_DELETABLE", "فقط پیش‌نویس بدون سند مرتبط قابل حذف است", 409)
	}
	var used bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM material_issues WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM material_returns WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM production_receipts WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM production_order_costs WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM production_order_outputs WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM production_demand_allocations WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM production_subcontracts WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM production_cost_events WHERE production_order_id=$1)
 OR EXISTS(SELECT 1 FROM production_order_status_history WHERE production_order_id=$1)`, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return apperror.New("ORDER_HAS_DOCUMENTS", "دستور دارای سابقه یا سند مرتبط قابل حذف ساده نیست", 409)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenantID, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *ProductionOrderRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductionOrder, error) {
	o, err := scanOrder(r.db.QueryRow(ctx,
		`SELECT `+orderSelectColumns+` `+orderJoins+`
		 WHERE o.tenant_id = $1 AND o.id = $2`, tenantID, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("ORDER_NOT_FOUND", "سفارش تولید یافت نشد", 404)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return o, nil
}

func (r *ProductionOrderRepo) GetByOrderNo(ctx context.Context, tenantID uuid.UUID, orderNo string) (*domain.ProductionOrder, error) {
	o, err := scanOrder(r.db.QueryRow(ctx,
		`SELECT `+orderSelectColumns+` `+orderJoins+`
		 WHERE o.tenant_id = $1 AND o.order_no = $2`, tenantID, orderNo))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return o, nil
}

func (r *ProductionOrderRepo) List(ctx context.Context, tenantID uuid.UUID, filter domain.ProductionOrderListFilter) ([]*domain.ProductionOrder, int64, error) {
	args := []any{tenantID}
	conds := []string{"o.tenant_id = $1"}
	if filter.Status != nil {
		args = append(args, *filter.Status)
		conds = append(conds, "o.status = $"+itoa(len(args)))
	}
	if filter.ProductID != nil {
		args = append(args, *filter.ProductID)
		conds = append(conds, "o.product_id = $"+itoa(len(args)))
	}
	if s := strings.TrimSpace(filter.Search); s != "" {
		args = append(args, "%"+s+"%")
		i := itoa(len(args))
		conds = append(conds, "(o.order_no ILIKE $"+i+" OR p.name ILIKE $"+i+" OR p.code ILIKE $"+i+")")
	}
	where := strings.Join(conds, " AND ")

	var total int64
	if err := r.db.QueryRow(ctx,
		`SELECT COUNT(*) FROM production_orders o JOIN products p ON p.id = o.product_id AND p.tenant_id = o.tenant_id WHERE `+where, args...,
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
	q := `SELECT ` + orderSelectColumns + ` ` + orderJoins + `
		WHERE ` + where + `
		ORDER BY o.created_at DESC
		LIMIT $` + itoa(len(args)-1) + ` OFFSET $` + itoa(len(args))

	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := make([]*domain.ProductionOrder, 0)
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, o)
	}
	return out, total, nil
}

// NextOrderNo — تولید شماره سفارش به فرمت PO-YYYYMMDD-NNNN
func (r *ProductionOrderRepo) NextOrderNo(ctx context.Context, tenantID uuid.UUID) (string, error) {
	prefix := "PO-" + time.Now().Format("20060102") + "-"
	var maxNum int
	// طول prefix یک عدد امن سمت‌سرور است؛ مستقیم در کوئری می‌گذاریم تا
	// ابهام نوع پارامتر در SUBSTRING(... FROM $n) پیش نیاید.
	q := fmt.Sprintf(`
		SELECT COALESCE(MAX(SUBSTRING(order_no FROM %d)::int), 0)
		FROM production_orders
		WHERE tenant_id = $1 AND order_no LIKE $2`, len(prefix)+1)
	err := r.db.QueryRow(ctx, q, tenantID, prefix+"%").Scan(&maxNum)
	if err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("%s%04d", prefix, maxNum+1), nil
}

// ListBySalesDocument — سفارش‌های تولید یک فاکتور (MTO)
func (r *ProductionOrderRepo) ListBySalesDocument(ctx context.Context, tenantID, documentID uuid.UUID) ([]*domain.ProductionOrder, error) {
	rows, err := r.db.Query(ctx, `SELECT `+orderSelectColumns+`
		FROM production_orders o
		JOIN products p ON p.id = o.product_id AND p.tenant_id = o.tenant_id
		JOIN bills_of_materials b ON b.id = o.bom_id AND b.tenant_id = o.tenant_id
		LEFT JOIN warehouses sw ON sw.id = o.source_warehouse_id AND sw.tenant_id = o.tenant_id
		LEFT JOIN warehouses dw ON dw.id = o.destination_warehouse_id AND dw.tenant_id = o.tenant_id
		WHERE o.tenant_id = $1 AND o.sales_document_id = $2
		ORDER BY o.created_at`, tenantID, documentID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.ProductionOrder{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, o)
	}
	return out, nil
}

// DefaultWarehouse — انبار پیش‌فرض فعال شرکت (وگرنه نخستین انبار فعال)
func (r *ProductionOrderRepo) DefaultWarehouse(ctx context.Context, tenantID uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT id FROM warehouses WHERE tenant_id = $1 AND is_active ORDER BY is_default DESC, created_at LIMIT 1`, tenantID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return &id, nil
}

// ValidateProductionCostCenter — مرکز هزینه‌ی تولیدیِ فعال همین شرکت با تفصیلی حسابداری
func (r *ProductionOrderRepo) ValidateProductionCostCenter(ctx context.Context, tenantID, id uuid.UUID) error {
	var ok bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM cost_centers WHERE tenant_id = $1 AND id = $2 AND is_active
	                              AND center_type = 'production' AND accounting_detail_id IS NOT NULL)`, tenantID, id).Scan(&ok); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if !ok {
		return apperror.New("INVALID_COST_CENTER", "مرکز هزینه باید مرکز هزینه‌ی تولیدیِ فعال (با تفصیلی حسابداری) باشد", 400)
	}
	return nil
}

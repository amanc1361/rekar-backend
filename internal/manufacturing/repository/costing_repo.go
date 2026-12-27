package repository

import (
	"context"
	"encoding/json"
	"errors"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ── Production Order Costs ────────────────────────────────────────

type SourceCostPreviewer interface {
	PreviewInTx(context.Context, pgx.Tx, uuid.UUID, *pc.Request) (*pc.Result, error)
}
type ProductionCostRepo struct {
	db        *pgxpool.Pool
	previewer SourceCostPreviewer
}

func (r *ProductionCostRepo) WithSourcePreviewer(p SourceCostPreviewer) *ProductionCostRepo {
	r.previewer = p
	return r
}

func NewProductionCostRepo(db *pgxpool.Pool) *ProductionCostRepo {
	return &ProductionCostRepo{db: db}
}

func (r *ProductionCostRepo) Add(ctx context.Context, tenantID uuid.UUID, in *domain.AddProductionCostInput) (*domain.ProductionOrderCost, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	c, err := r.AddInTx(ctx, tx, tenantID, in)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return c, nil
}
func (r *ProductionCostRepo) AddInTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *domain.AddProductionCostInput) (*domain.ProductionOrderCost, error) {
	var err error

	if err := in.NormalizeCostBasis(); err != nil {
		return nil, apperror.New("INVALID_COST_BASIS", err.Error(), 400)
	}
	if in.ReceiptID != nil {
		in.Description = strings.TrimSpace(in.Description)
		if in.Description == "" {
			return nil, apperror.New("COST_DESCRIPTION_REQUIRED", "شرح هزینه این رسید را وارد کنید", 400)
		}
	}
	in.Amount = in.Amount.Round(2)
	if !in.Amount.IsPositive() {
		return nil, apperror.New("INVALID_AMOUNT", "مبلغ باید با دقت ریالی سیستم بزرگ‌تر از صفر باشد", 400)
	}
	var status, cost string
	if err := tx.QueryRow(ctx, `SELECT status,cost_status FROM production_orders WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, in.ProductionOrderID).Scan(&status, &cost); err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperror.New("ORDER_NOT_FOUND", "دستور تولید یافت نشد", 404)
		}
		return nil, err
	}
	in.RequestKey = strings.TrimSpace(in.RequestKey)
	if len(in.RequestKey) > 200 {
		return nil, apperror.New("INVALID_REQUEST_KEY", "کلید درخواست بیش از حد طولانی است", 400)
	}
	if in.RequestKey != "" {
		old := &domain.ProductionOrderCost{}
		err := tx.QueryRow(ctx, `SELECT id,tenant_id,production_order_id,cost_type,COALESCE(description,''),amount,source_account_id,created_at,source_journal_line_id,request_key,operation_id,calculation_basis,basis_quantity,unit_rate,work_label,cost_date,receipt_id
    FROM production_order_costs WHERE tenant_id=$1 AND production_order_id=$2 AND request_key=$3`, tenantID, in.ProductionOrderID, in.RequestKey).Scan(&old.ID, &old.TenantID, &old.ProductionOrderID, &old.CostType, &old.Description, &old.Amount, &old.SourceAccountID, &old.CreatedAt, &old.SourceJournalLineID, &old.RequestKey, &old.OperationID, &old.CalculationBasis, &old.BasisQuantity, &old.UnitRate, &old.WorkLabel, &old.CostDate, &old.ReceiptID)
		if err == nil {
			sameUUID := func(a, b *uuid.UUID) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }
			if old.CalculationBasis != in.CalculationBasis || !old.BasisQuantity.Equal(in.BasisQuantity) || !old.UnitRate.Equal(in.UnitRate) || old.WorkLabel != in.WorkLabel || (in.CostDate != nil && old.CostDate.Format("2006-01-02") != in.CostDate.Format("2006-01-02")) || old.CostType != in.CostType || !old.Amount.Equal(in.Amount.Round(2)) || old.Description != in.Description || !sameUUID(old.SourceJournalLineID, in.SourceJournalLineID) || !sameUUID(old.SourceAccountID, in.SourceAccountID) || !sameUUID(old.OperationID, in.OperationID) || !sameUUID(old.ReceiptID, in.ReceiptID) {
				return nil, apperror.New("IDEMPOTENCY_CONFLICT", "این کلید درخواست قبلاً با اطلاعات دیگری ثبت شده است", 409)
			}
			return old, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
	}
	if in.RequestKey == "default-overhead" {
		var applied bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_overhead_applications WHERE tenant_id=$1 AND production_order_id=$2 AND group_code='default'AND status='applied')`, tenantID, in.ProductionOrderID).Scan(&applied); err != nil {
			return nil, err
		}
		if applied {
			return nil, apperror.New("OVERHEAD_ALREADY_APPLIED", "قاعده اختصاصی گروه پیش‌فرض قبلاً اعمال شده است", 409)
		}
	}
	if status == "closed" || status == "cancelled" || cost == "final" {
		return nil, apperror.New("ORDER_CLOSED", "دستور بسته است و هزینه جدید نمی‌پذیرد", 400)
	}
	if in.ReceiptID != nil {
		var receiptStatus string
		err := tx.QueryRow(ctx, `SELECT status FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3 FOR UPDATE`, tenantID, in.ProductionOrderID, in.ReceiptID).Scan(&receiptStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("RECEIPT_NOT_FOUND", "رسید همین دستور یافت نشد", 404)
		}
		if err != nil {
			return nil, err
		}
		if receiptStatus != "draft" {
			return nil, apperror.New("RECEIPT_NOT_DRAFT", "هزینه فقط به رسید پیش‌نویس افزوده می‌شود", 400)
		}
	}

	if in.OperationID != nil {
		var valid bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_operations WHERE tenant_id=$1 AND production_order_id=$2 AND id=$3)`, tenantID, in.ProductionOrderID, in.OperationID).Scan(&valid); err != nil {
			return nil, err
		}
		if !valid {
			return nil, apperror.New("INVALID_OPERATION", "عملیات هزینه به همین دستور شرکت تعلق ندارد", 400)
		}
	}
	if err := requireTenantReference(ctx, tx, tenantID, "ledger_accounts", in.SourceAccountID); err != nil {
		return nil, err
	}
	// Final journal source lines are immutable. Locking a line serializes its
	// allocations across different orders and prevents over-allocation.
	if in.SourceJournalLineID != nil {
		var capacity, used decimal.Decimal
		var accountID uuid.UUID
		var sourceDate time.Time
		err := tx.QueryRow(ctx, `SELECT l.debit-l.credit,l.account_id,j.entry_date FROM journal_lines l JOIN journal_entries j ON j.id=l.entry_id
    WHERE l.id=$1 AND j.tenant_id=$2 AND j.status='final' AND j.deleted_at IS NULL AND COALESCE(j.source_module,'') NOT IN ('MFG','INV')
 AND NOT EXISTS(SELECT 1 FROM journal_entries rev WHERE rev.source_ref=j.id AND rev.source='reversal' AND rev.deleted_at IS NULL AND rev.status<>'voided') FOR UPDATE OF l`, in.SourceJournalLineID, tenantID).Scan(&capacity, &accountID, &sourceDate)
		if err == pgx.ErrNoRows {
			return nil, apperror.New("INVALID_COST_SOURCE", "ردیف هزینه باید از سند قطعی معتبر همین شرکت باشد", 400)
		}
		if err != nil {
			return nil, err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0) FROM production_order_costs WHERE source_journal_line_id=$1`, in.SourceJournalLineID).Scan(&used); err != nil {
			return nil, err
		}
		// A previously posted expense must already have been reclassified to WIP.
		// Resolve that account through the central template rather than hard-coding it.
		if r.previewer == nil {
			return nil, apperror.New("COST_SOURCE_UNAVAILABLE", "اعتبارسنجی منبع هزینه در دسترس نیست", 503)
		}
		var center *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT COALESCE(
  (SELECT c.accounting_detail_id FROM production_orders o JOIN cost_centers c ON c.id=o.cost_center_id AND c.tenant_id=o.tenant_id WHERE o.tenant_id=$1 AND o.id=$2),
  (SELECT accounting_detail_id FROM cost_centers WHERE tenant_id=$1 AND center_type='production' AND is_active AND accounting_detail_id IS NOT NULL ORDER BY name LIMIT 1))`, tenantID, in.ProductionOrderID).Scan(&center); err != nil {
			return nil, err
		}
		details := map[string]uuid.UUID{}
		if center != nil {
			details["COSTCENTER_TAFS"] = *center
		}
		key := "MFG_LABOR_AMOUNT"
		if in.CostType == domain.CostTypeOverhead {
			key = "MFG_OVERHEAD_AMOUNT"
		}
		preview, err := r.previewer.PreviewInTx(ctx, tx, tenantID, &pc.Request{DocumentTypeCode: "PRODUCTION_COST", DocumentDate: sourceDate, Amounts: map[string]decimal.Decimal{key: decimal.NewFromInt(1)}, Details: details})
		if err != nil {
			return nil, err
		}
		matches := false
		for _, line := range preview.Lines {
			if line.Debit.IsPositive() && line.MoenID == accountID {
				matches = true
				if line.TafsiliID != nil {
					if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM journal_line_tafsilis WHERE line_id=$1 AND tafsili_id=$2)`, in.SourceJournalLineID, line.TafsiliID).Scan(&matches); err != nil {
						return nil, err
					}
				}
			}
		}
		if !matches {
			return nil, apperror.New("COST_SOURCE_NOT_WIP", "هزینه قبلی باید ابتدا از مسیر حسابداری به حساب در جریان ساختِ قالب تولید منتقل شود؛ در تولید فقط تخصیص انجام می‌شود", 400)
		}
		if !capacity.IsPositive() || in.Amount.GreaterThan(capacity.Sub(used)) {
			return nil, apperror.New("COST_SOURCE_EXCEEDED", "مبلغ تخصیص از مانده ردیف هزینه بیشتر است", 400)
		}
	}
	c := &domain.ProductionOrderCost{}
	err = tx.QueryRow(ctx, `INSERT INTO production_order_costs(tenant_id,production_order_id,cost_type,description,amount,source_account_id,source_journal_line_id,request_key,operation_id,calculation_basis,basis_quantity,unit_rate,work_label,cost_date,receipt_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),$9,$10,$11,$12,$13,COALESCE($14::date,CURRENT_DATE),$15)
 RETURNING id,tenant_id,production_order_id,cost_type,COALESCE(description,''),amount,source_account_id,created_at,source_journal_line_id,COALESCE(request_key,''),operation_id,calculation_basis,basis_quantity,unit_rate,work_label,cost_date,receipt_id`, tenantID, in.ProductionOrderID, in.CostType, in.Description, in.Amount, in.SourceAccountID, in.SourceJournalLineID, in.RequestKey, in.OperationID, in.CalculationBasis, in.BasisQuantity, in.UnitRate, in.WorkLabel, in.CostDate, in.ReceiptID).Scan(&c.ID, &c.TenantID, &c.ProductionOrderID, &c.CostType, &c.Description, &c.Amount, &c.SourceAccountID, &c.CreatedAt, &c.SourceJournalLineID, &c.RequestKey, &c.OperationID, &c.CalculationBasis, &c.BasisQuantity, &c.UnitRate, &c.WorkLabel, &c.CostDate, &c.ReceiptID)
	if err != nil {
		return nil, err
	}
	if in.SourceJournalLineID != nil {
		if _, err := tx.Exec(ctx, `UPDATE production_order_costs SET absorbed_at=now() WHERE id=$1`, c.ID); err != nil {
			return nil, err
		}
	}
	data, err := json.Marshal(map[string]any{"production_order_id": c.ProductionOrderID, "amount": c.Amount.String(), "source_journal_line_id": c.SourceJournalLineID})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(tenant_id,user_id,resource,resource_id,action,new_data) VALUES($1,NULLIF($2,'00000000-0000-0000-0000-000000000000'::uuid),'production_cost',$3,'created',$4)`, tenantID, contextkey.UserID(ctx), c.ID, data); err != nil {
		return nil, err
	}

	return c, nil
}

func (r *ProductionCostRepo) ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*domain.ProductionOrderCost, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, production_order_id, cost_type, COALESCE(description,''), amount, source_account_id, created_at, source_journal_line_id,COALESCE(request_key,''),operation_id,calculation_basis,basis_quantity,unit_rate,work_label,cost_date,receipt_id
		FROM production_order_costs
		WHERE tenant_id = $1 AND production_order_id = $2
		ORDER BY created_at`, tenantID, orderID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var out []*domain.ProductionOrderCost
	for rows.Next() {
		c := &domain.ProductionOrderCost{}
		if err := rows.Scan(&c.ID, &c.TenantID, &c.ProductionOrderID, &c.CostType,
			&c.Description, &c.Amount, &c.SourceAccountID, &c.CreatedAt, &c.SourceJournalLineID, &c.RequestKey, &c.OperationID, &c.CalculationBasis, &c.BasisQuantity, &c.UnitRate, &c.WorkLabel, &c.CostDate, &c.ReceiptID); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *ProductionCostRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var orderID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT production_order_id FROM production_order_costs WHERE tenant_id=$1 AND id=$2`, tenantID, id).Scan(&orderID); err != nil {
		if err == pgx.ErrNoRows {
			return apperror.New("COST_NOT_FOUND", "هزینه یافت نشد", 404)
		}
		return err
	}
	var status, cost string
	if err := tx.QueryRow(ctx, `SELECT status,cost_status FROM production_orders WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, orderID).Scan(&status, &cost); err != nil {
		return err
	}
	if status == "closed" || status == "cancelled" || cost == "final" {
		return apperror.New("ORDER_CLOSED", "هزینه دستور بسته قابل حذف نیست", 400)
	}
	var linked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_overhead_applications WHERE tenant_id=$1 AND production_cost_id=$2 AND status='applied')`, tenantID, id).Scan(&linked); err != nil {
		return err
	}
	if linked {
		return apperror.New("OVERHEAD_APPLICATION_LINKED", "ابتدا تخصیص قاعده سربار را با علت برگشت دهید", 409)
	}
	ct, err := tx.Exec(ctx, `DELETE FROM production_order_costs WHERE tenant_id=$1 AND id=$2 AND absorbed_at IS NULL`, tenantID, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return apperror.New("COST_ABSORBED", "هزینه جذب‌شده فقط از مسیر اصلاح اسناد قابل تغییر است", 409)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO audit_logs(tenant_id,user_id,resource,resource_id,action) VALUES($1,NULLIF($2,'00000000-0000-0000-0000-000000000000'::uuid),'production_cost',$3,'deleted_draft')`, tenantID, contextkey.UserID(ctx), id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// SumByType — جمع سربار و دستمزد یک سفارش
func (r *ProductionCostRepo) SumByType(ctx context.Context, tenantID, orderID uuid.UUID) (overhead, labor decimal.Decimal, err error) {
	rows, err := r.db.Query(ctx, `
		SELECT cost_type, COALESCE(SUM(amount),0)
		FROM production_order_costs
		WHERE tenant_id=$1 AND production_order_id=$2
		GROUP BY cost_type`, tenantID, orderID)
	if err != nil {
		return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	overhead, labor = decimal.Zero, decimal.Zero
	for rows.Next() {
		var ct string
		var amt decimal.Decimal
		if err := rows.Scan(&ct, &amt); err != nil {
			return decimal.Zero, decimal.Zero, apperror.ErrInternal.Wrap(err)
		}
		switch domain.ProdCostType(ct) {
		case domain.CostTypeOverhead:
			overhead = amt
		case domain.CostTypeLabor:
			labor = amt
		}
	}
	return overhead, labor, rows.Err()
}

// ── Manufacturing Settings ────────────────────────────────────────

type ManufacturingSettingsRepo struct{ db *pgxpool.Pool }

func NewManufacturingSettingsRepo(db *pgxpool.Pool) *ManufacturingSettingsRepo {
	return &ManufacturingSettingsRepo{db: db}
}

func (r *ManufacturingSettingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (*domain.ManufacturingSettings, error) {
	s := &domain.ManufacturingSettings{}
	err := r.db.QueryRow(ctx, `
		SELECT tenant_id, default_overhead_percent, default_labor_per_unit,
		       overhead_account_id, labor_account_id, auto_apply_defaults, created_at, updated_at
		FROM manufacturing_settings WHERE tenant_id = $1`, tenantID,
	).Scan(&s.TenantID, &s.DefaultOverheadPercent, &s.DefaultLaborPerUnit,
		&s.OverheadAccountID, &s.LaborAccountID, &s.AutoApplyDefaults, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// پیش‌فرض خالی (هنوز تنظیم نشده)
			return &domain.ManufacturingSettings{
				TenantID:               tenantID,
				DefaultOverheadPercent: decimal.Zero,
				DefaultLaborPerUnit:    decimal.Zero,
				AutoApplyDefaults:      false,
			}, nil
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return s, nil
}

func (r *ManufacturingSettingsRepo) Upsert(ctx context.Context, s *domain.ManufacturingSettings) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO manufacturing_settings
			(tenant_id, default_overhead_percent, default_labor_per_unit,
			 overhead_account_id, labor_account_id, auto_apply_defaults, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,NOW())
		ON CONFLICT (tenant_id) DO UPDATE SET
			default_overhead_percent = EXCLUDED.default_overhead_percent,
			default_labor_per_unit   = EXCLUDED.default_labor_per_unit,
			overhead_account_id      = EXCLUDED.overhead_account_id,
			labor_account_id         = EXCLUDED.labor_account_id,
			auto_apply_defaults      = EXCLUDED.auto_apply_defaults,
			updated_at               = NOW()`,
		s.TenantID, s.DefaultOverheadPercent, s.DefaultLaborPerUnit,
		s.OverheadAccountID, s.LaborAccountID, s.AutoApplyDefaults)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

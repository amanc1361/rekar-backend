package usecase

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type DemandSource struct {
	Kind      string           `json:"source_type"`
	OrderID   uuid.UUID        `json:"source_order_id"`
	LineID    uuid.UUID        `json:"source_line_id"`
	ProductID uuid.UUID        `json:"product_id"`
	VariantID *uuid.UUID       `json:"variant_id"`
	Number    string           `json:"number"`
	Customer  string           `json:"customer"`
	Status    string           `json:"status"`
	Quantity  decimal.Decimal  `json:"quantity"`
	Delivered *decimal.Decimal `json:"delivered_quantity"`
}
type DemandReader interface {
	ReadInTx(context.Context, pgx.Tx, uuid.UUID, string, uuid.UUID) (DemandSource, error)
	ListInTx(context.Context, pgx.Tx, uuid.UUID, string, uuid.UUID, int) ([]DemandSource, int64, error)
}

func (f *CostFlow) WithDemands(r DemandReader) *CostFlow { f.demands = r; return f }

type DemandAllocation struct {
	SourceType   string          `json:"source_type"`
	SourceLineID uuid.UUID       `json:"source_line_id"`
	Quantity     decimal.Decimal `json:"quantity"`
}
type DemandView struct {
	ID uuid.UUID `json:"id"`
	DemandAllocation
	Snapshot  DemandSource    `json:"snapshot"`
	Current   *DemandSource   `json:"current"`
	Changed   bool            `json:"changed"`
	Produced  decimal.Decimal `json:"produced_quantity"`
	Remaining decimal.Decimal `json:"remaining_quantity"`
}

func (f *CostFlow) SaveDemands(ctx context.Context, tenant, user, order uuid.UUID, in []DemandAllocation) error {
	if f.demands == nil {
		return apperror.New("DEMAND_UNAVAILABLE", "اتصال رسمی تقاضای فروش در دسترس نیست", 503)
	}
	if len(in) > 200 {
		return bad("TOO_MANY_DEMANDS", "حداکثر ۲۰۰ تقاضا در هر دستور مجاز است")
	}
	return f.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('production-demand:'||$1::text,0))`, tenant); err != nil {
			return err
		}
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		if o.Status != "draft" {
			return bad("ORDER_NOT_EDITABLE", "تخصیص تقاضا فقط در پیش‌نویس قابل تغییر است")
		}
		total := decimal.Zero
		seen := map[string]bool{}
		snapshots := []DemandSource{}
		var expected *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT COALESCE(b.output_variant_id,(SELECT id FROM product_variants WHERE tenant_id=$1 AND product_id=o.product_id ORDER BY is_default DESC,created_at LIMIT 1))FROM production_orders o JOIN bills_of_materials b ON b.id=o.bom_id AND b.tenant_id=o.tenant_id WHERE o.tenant_id=$1 AND o.id=$2`, tenant, order).Scan(&expected); err != nil {
			return err
		}
		for _, a := range in {
			key := a.SourceType + a.SourceLineID.String()
			if seen[key] || !a.Quantity.IsPositive() || !a.Quantity.Equal(a.Quantity.Round(4)) {
				return bad("INVALID_DEMAND", "تقاضای تکراری یا مقدار نامعتبر است")
			}
			seen[key] = true
			source, err := f.demands.ReadInTx(ctx, tx, tenant, a.SourceType, a.SourceLineID)
			if err != nil {
				if err == pgx.ErrNoRows {
					return bad("INVALID_DEMAND_REFERENCE", "تقاضا متعلق به شرکت فعال نیست یا وجود ندارد")
				}
				return err
			}
			if source.ProductID != o.ProductID || (source.VariantID != nil && (expected == nil || *source.VariantID != *expected)) {
				return bad("DEMAND_PRODUCT_MISMATCH", "تقاضا باید متعلق به محصول و گونه خروجی اصلی باشد")
			}
			if source.VariantID == nil {
				var variable bool
				if err := tx.QueryRow(ctx, `SELECT structure_type='variable'FROM products WHERE tenant_id=$1 AND id=$2`, tenant, o.ProductID).Scan(&variable); err != nil {
					return err
				}
				if variable {
					return bad("DEMAND_VARIANT_REQUIRED", "سفارش قدیمی این کالای متغیر گونه مشخص ندارد؛ تقاضای مبتنی بر گونه انتخاب کنید")
				}
			}
			if !demandActive(source) {
				return bad("DEMAND_NOT_ACTIVE", "سفارش فروش معتبر و تأییدشده نیست")
			}
			var used decimal.Decimal
			if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(a.quantity),0)FROM production_demand_allocations a JOIN production_orders o ON o.id=a.production_order_id AND o.tenant_id=a.tenant_id WHERE a.tenant_id=$1 AND a.source_type=$2 AND a.source_line_id=$3 AND a.production_order_id<>$4 AND o.status<>'cancelled'`, tenant, a.SourceType, a.SourceLineID, order).Scan(&used); err != nil {
				return err
			}
			if used.Add(a.Quantity).GreaterThan(source.Quantity) {
				return bad("DEMAND_OVERALLOCATED", "تخصیص از مقدار باقی‌مانده سفارش فروش بیشتر است")
			}
			total = total.Add(a.Quantity)
			snapshots = append(snapshots, source)
		}
		if total.GreaterThan(o.Planned) {
			return bad("DEMAND_EXCEEDS_PLAN", "جمع تقاضاها از برنامه خروجی اصلی بیشتر است")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM production_demand_allocations WHERE tenant_id=$1 AND production_order_id=$2`, tenant, order); err != nil {
			return err
		}
		for i, a := range in {
			raw, _ := json.Marshal(snapshots[i])
			if _, err := tx.Exec(ctx, `INSERT INTO production_demand_allocations(tenant_id,production_order_id,source_type,source_line_id,source_order_id,quantity,sequence,source_snapshot,created_by)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, tenant, order, a.SourceType, a.SourceLineID, snapshots[i].OrderID, a.Quantity, i, raw, user); err != nil {
				return err
			}
		}
		return auditProduction(ctx, tx, tenant, user, order, "production_order", "demands_saved", nil, in)
	})
}
func demandActive(s DemandSource) bool {
	if s.Kind == "sales_order" {
		return s.Status == "confirmed" || s.Status == "invoiced"
	}
	return s.Status == "paid" || s.Status == "processing" || s.Status == "shipped" || s.Status == "delivered"
}
func (f *CostFlow) DemandOptions(ctx context.Context, tenant, order uuid.UUID, kind string, page int) ([]DemandSource, int64, error) {
	if f.demands == nil {
		return nil, 0, apperror.New("DEMAND_UNAVAILABLE", "اتصال تقاضا در دسترس نیست", 503)
	}
	if page < 1 {
		page = 1
	}
	var out []DemandSource
	var total int64
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		out, total, err = f.demands.ListInTx(ctx, tx, tenant, kind, o.ProductID, page)
		return err
	})
	return out, total, err
}
func (f *CostFlow) Demands(ctx context.Context, tenant, order uuid.UUID) (map[string]any, error) {
	out := map[string]any{}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenant, order)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id,source_type,source_line_id,quantity,source_snapshot FROM production_demand_allocations WHERE tenant_id=$1 AND production_order_id=$2 ORDER BY sequence,id`, tenant, order)
		if err != nil {
			return err
		}
		allocs := []DemandView{}
		for rows.Next() {
			var a DemandView
			var raw []byte
			if err := rows.Scan(&a.ID, &a.SourceType, &a.SourceLineID, &a.Quantity, &raw); err != nil {
				rows.Close()
				return err
			}
			if err := json.Unmarshal(raw, &a.Snapshot); err != nil {
				rows.Close()
				return err
			}
			allocs = append(allocs, a)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		var good decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(r.quantity),0)FROM production_receipts r LEFT JOIN production_order_outputs x ON x.id=r.order_output_id WHERE r.tenant_id=$1 AND r.production_order_id=$2 AND r.status='posted'AND r.output_kind='healthy'AND(x.id IS NULL OR x.role='main')`, tenant, order).Scan(&good); err != nil {
			return err
		}
		total := decimal.Zero
		remaining := good
		for i := range allocs {
			a := &allocs[i]
			a.Produced = decimal.Min(a.Quantity, decimal.Max(remaining, decimal.Zero))
			remaining = remaining.Sub(a.Produced)
			a.Remaining = a.Quantity.Sub(a.Produced)
			total = total.Add(a.Quantity)
			if f.demands != nil {
				source, err := f.demands.ReadInTx(ctx, tx, tenant, a.SourceType, a.SourceLineID)
				if err != nil {
					if err != pgx.ErrNoRows {
						return fmt.Errorf("read sales demand: %w", err)
					}
					a.Changed = true
				} else {
					a.Current = &source
					a.Changed = source.Quantity.Cmp(a.Snapshot.Quantity) != 0 || source.Status != a.Snapshot.Status || !demandActive(source)
				}
			}
		}
		out["rows"] = allocs
		out["stock_planned_quantity"] = o.Planned.Sub(total)
		out["stock_produced_quantity"] = decimal.Max(remaining, decimal.Zero)
		out["allocation_policy"] = "sequence"
		return nil
	})
	return out, err
}

func (f *CostFlow) validateDemands(ctx context.Context, tx pgx.Tx, tenant, order uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT source_type,source_line_id FROM production_demand_allocations WHERE tenant_id=$1 AND production_order_id=$2`, tenant, order)
	if err != nil {
		return err
	}
	type ref struct {
		kind string
		id   uuid.UUID
	}
	refs := []ref{}
	for rows.Next() {
		var v ref
		if err := rows.Scan(&v.kind, &v.id); err != nil {
			rows.Close()
			return err
		}
		refs = append(refs, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if len(refs) == 0 {
		return nil
	}
	if f.demands == nil {
		return apperror.New("DEMAND_UNAVAILABLE", "اتصال رسمی تقاضا در دسترس نیست", 503)
	}
	var planned, total decimal.Decimal
	var product uuid.UUID
	var expected *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT o.planned_quantity,o.product_id,NULLIF(o.bom_snapshot->>'output_variant_id','')::uuid,COALESCE((SELECT SUM(quantity)FROM production_demand_allocations WHERE tenant_id=$1 AND production_order_id=$2),0)FROM production_orders o WHERE o.tenant_id=$1 AND o.id=$2`, tenant, order).Scan(&planned, &product, &expected, &total); err != nil {
		return err
	}
	if total.GreaterThan(planned) {
		return bad("DEMAND_EXCEEDS_PLAN", "جمع تقاضاها از برنامه فعلی دستور بیشتر است")
	}
	for _, r := range refs {
		s, err := f.demands.ReadInTx(ctx, tx, tenant, r.kind, r.id)
		if err != nil {
			if err == pgx.ErrNoRows {
				return bad("DEMAND_CHANGED", "تقاضای مرتبط حذف یا جابه‌جا شده است")
			}
			return err
		}
		if s.ProductID != product || (s.VariantID != nil && (expected == nil || *s.VariantID != *expected)) {
			return bad("DEMAND_PRODUCT_MISMATCH", "کالا یا گونه تقاضای مرتبط تغییر کرده است")
		}
		var allocated decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(a.quantity),0)FROM production_demand_allocations a JOIN production_orders o ON o.id=a.production_order_id AND o.tenant_id=a.tenant_id WHERE a.tenant_id=$1 AND a.source_type=$2 AND a.source_line_id=$3 AND o.status<>'cancelled'`, tenant, r.kind, r.id).Scan(&allocated); err != nil {
			return err
		}
		if !demandActive(s) || allocated.GreaterThan(s.Quantity) {
			return bad("DEMAND_CHANGED", "سفارش فروش تغییر یا لغو شده؛ تخصیص تقاضا را پیش از آزادسازی بررسی کنید")
		}
	}
	return nil
}

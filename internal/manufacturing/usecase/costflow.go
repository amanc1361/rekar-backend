package usecase

// CostFlow — مالکیت بهای تمام‌شده‌ی تولید:
//   - Inventory مالک بهای گردش موجودی: حواله‌ی مواد (ارسال به خط تولید) بهای واقعی را از Inventory می‌گیرد،
//     برگشت مواد با همان بهای خروج اصلی (ردیف مبدأ) به انبار برمی‌گردد، و ارزش محصول پس از رسید مال Inventory است.
//   - Production مالک بهای دستور تولید (مواد خالص + دستمزد + سربار) و تخصیص آن به رسیدها و ضایعات.
//   - Accounting فقط نتیجه را ثبت می‌کند: اثر مالی اسناد انبار با قالب‌های خود Inventory، و جذب دستمزد/سربار و
//     سهم ضایعات با قالب «بهای تبدیل تولید» موتور مرکزی (AmountKey؛ بدون کد حساب در کد).
// اسناد «قدیمی» (پیش از این قواعد؛ بهای دستی، بدون سند انبار) دست نمی‌خورند.

import (
	"context"
	"errors"
	"fmt"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"

	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	invdomain "github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

const (
	mfgModule         = "MFG"
	typeIssueToProd   = "INV_I_TO_PRODUCTION"
	typeReturnProd    = "INV_R_RETURN_PRODUCTION"
	typeProduction    = "INV_R_PRODUCTION"
	docProductionCost = "PRODUCTION_COST"
)

// CostInventory — موتور اسناد انبار (Inventory) در تراکنش فراخوان
type CostInventory interface {
	TrackingInfo(context.Context, uuid.UUID, uuid.UUID, *uuid.UUID) (*transactions.TrackingInfo, error)
	StockBalanceInTx(context.Context, pgx.Tx, uuid.UUID, uuid.UUID, uuid.UUID) (transactions.StockBalance, error)
	TypeIDInTx(ctx context.Context, tx pgx.Tx, code string) (uuid.UUID, error)
	TypeID(ctx context.Context, code string) (uuid.UUID, error)
	PostInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *invdomain.SaveTransactionInput, src *transactions.SourceRef, reactivateSerials bool) (uuid.UUID, *transactions.FinalizeResult, error)
	PostReceiptWithLineTotalsInTx(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, in *invdomain.SaveTransactionInput, src *transactions.SourceRef, totals map[int]decimal.Decimal, reactivateSerials bool) (uuid.UUID, *transactions.FinalizeResult, error)
	CancelSourceInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, id uuid.UUID, reason string) error
}

// CostPoster — موتور مرکزی ثبت حسابداری
type CostPoster interface {
	Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error)
	Reverse(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID string, date time.Time, reason string) (string, *uuid.UUID, error)
}

type CostFlow struct {
	costWriter  ProductionCostWriter
	contractors ContractorReader
	demands     DemandReader
	db          *pgxpool.Pool
	inv         CostInventory
	poster      CostPoster
}

func NewCostFlow(db *pgxpool.Pool, inv CostInventory, poster CostPoster) *CostFlow {
	return &CostFlow{db: db, inv: inv, poster: poster}
}

func bad(code, msg string) error { return apperror.New(code, msg, 400) }

func (f *CostFlow) inTx(ctx context.Context, fn func(pgx.Tx) error) error {
	tx, err := f.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// orderHead — دستور تولید قفل‌شده برای تغییر بها
type orderHead struct {
	ID, ProductID                  uuid.UUID
	FiscalYearID                   *uuid.UUID // اختیاری؛ خالی ← Inventory دوره را از تاریخ سند پیدا می‌کند
	SourceWarehouse, DestWarehouse *uuid.UUID
	OrderNo, Status, ScrapMethod   string
	CostStatus                     string
	Planned                        decimal.Decimal
}

func (o *orderHead) fy() uuid.UUID {
	if o.FiscalYearID == nil {
		return uuid.Nil
	}
	return *o.FiscalYearID
}

// warehouse — انبار سند یا انبار پیش‌فرض دستور (مبدأ برای مواد، مقصد برای محصول)
func warehouse(doc *uuid.UUID, fallback *uuid.UUID, what string) (uuid.UUID, error) {
	if doc != nil && *doc != uuid.Nil {
		return *doc, nil
	}
	if fallback != nil && *fallback != uuid.Nil {
		return *fallback, nil
	}
	return uuid.Nil, bad("NO_WAREHOUSE", "انبار "+what+" مشخص نیست (نه روی سند، نه روی دستور تولید)")
}

func lockOrder(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID) (*orderHead, error) {
	o := &orderHead{}
	err := tx.QueryRow(ctx, `SELECT id, fiscal_year_id, product_id, order_no, status, scrap_method, cost_status, planned_quantity, source_warehouse_id, destination_warehouse_id
	                           FROM production_orders WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, orderID).
		Scan(&o.ID, &o.FiscalYearID, &o.ProductID, &o.OrderNo, &o.Status, &o.ScrapMethod, &o.CostStatus, &o.Planned, &o.SourceWarehouse, &o.DestWarehouse)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "دستور تولید یافت نشد", 404)
	}
	return o, err
}

func (o *orderHead) requireOpen() error {
	if o.CostStatus == "final" || o.Status == "completed" || o.Status == "cancelled" || o.Status == "closed" {
		return bad("ORDER_COST_FINAL", "بهای این دستور تولید نهایی شده (یا دستور بسته است) و سند جدید یا ابطال بر آن ممکن نیست")
	}
	return nil
}

func defaultVariant(ctx context.Context, tx pgx.Tx, productID uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM product_variants WHERE product_id = $1 ORDER BY is_default DESC, created_at LIMIT 1`, productID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return id, bad("NO_VARIANT", "کالا گونه‌ی انبارپذیر ندارد")
	}
	return id, err
}

type invLine struct {
	ID              uuid.UUID
	UnitCost, Total decimal.Decimal
}

// inventoryLines — ردیف‌های سند انبار به ترتیب ثبت (بهای واقعی تعیین‌شده توسط Inventory)
func inventoryLines(ctx context.Context, tx pgx.Tx, txID uuid.UUID) ([]invLine, error) {
	rows, err := tx.Query(ctx, `SELECT id, unit_cost, total_cost FROM inventory_transaction_lines WHERE transaction_id = $1 ORDER BY line_no`, txID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []invLine
	for rows.Next() {
		var l invLine
		if err := rows.Scan(&l.ID, &l.UnitCost, &l.Total); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ── حواله‌ی مواد ────────────────────────────────────────────────────────────

// PostIssue — ثبت قطعی حواله: سند انبار «ارسال به خط تولید»؛ بهای هر ردیف را Inventory تعیین می‌کند
func (f *CostFlow) PostIssue(ctx context.Context, tenantID, userID, issueID uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error { return f.postIssueInTx(ctx, tx, tenantID, userID, issueID) })
}

func (f *CostFlow) postIssueInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, issueID uuid.UUID) error {
	var orderID uuid.UUID
	var docWarehouse *uuid.UUID
	var status, issueNo string
	var date time.Time
	var legacy bool
	err := tx.QueryRow(ctx, `SELECT production_order_id, warehouse_id, status, issue_no, issue_date, is_legacy FROM material_issues
		                          WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, issueID).Scan(&orderID, &docWarehouse, &status, &issueNo, &date, &legacy)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New("NOT_FOUND", "حواله یافت نشد", 404)
	} else if err != nil {
		return err
	}
	if status == "posted" {
		return nil
	}
	if status != "draft" {
		return bad("INVALID_STATE", "فقط حواله‌ی پیش‌نویس قابل ثبت قطعی است")
	}
	o, err := lockOrder(ctx, tx, tenantID, orderID)
	if err != nil {
		return err
	}
	if err := o.requireOpen(); err != nil {
		return err
	}
	if o.Status != "in_progress" && o.Status != "released" {
		return bad("ORDER_NOT_RELEASED", "ابتدا دستور تولید را آزادسازی کنید؛ دستور متوقف یا تکمیل‌شده عملیات جدید نمی‌پذیرد")
	}
	if err := snapshotOrderBOM(ctx, tx, tenantID, o.ID); err != nil {
		return err
	}
	if err := validateTargetQuality(ctx, tx, tenantID, orderID, issueID, "material", nil); err != nil {
		return err
	}
	if err := validateIssueOperation(ctx, tx, tenantID, orderID, issueID); err != nil {
		return err
	}
	warehouseID, err := warehouse(docWarehouse, o.SourceWarehouse, "مبدأ مواد")
	if err != nil {
		return err
	}
	type item struct {
		ID, VariantID uuid.UUID
		UnitID        *uuid.UUID
		Qty           decimal.Decimal
		Batch         *uuid.UUID
		Serials       []string
	}
	rows, err := tx.Query(ctx, `SELECT i.id, COALESCE(i.variant_id,(SELECT variant_id FROM inventory_batches WHERE id=i.batch_id),(SELECT NULLIF(bi->>'component_variant_id','')::uuid FROM production_orders po CROSS JOIN LATERAL jsonb_array_elements(po.bom_snapshot->'items')bi WHERE po.id=$2 AND po.tenant_id=$3 AND bi->>'component_product_id'=i.product_id::text LIMIT 1), (SELECT v.id FROM product_variants v WHERE v.product_id = i.product_id ORDER BY v.is_default DESC, v.created_at LIMIT 1)),
		                                   i.unit_id, i.quantity,i.batch_id,i.serials
		                              FROM material_issue_items i WHERE i.issue_id = $1 ORDER BY i.sort_order, i.created_at`, issueID, orderID, tenantID)
	if err != nil {
		return err
	}
	var items []item
	for rows.Next() {
		var it item
		var v *uuid.UUID
		if err := rows.Scan(&it.ID, &v, &it.UnitID, &it.Qty, &it.Batch, &it.Serials); err != nil {
			rows.Close()
			return err
		}
		if v == nil {
			rows.Close()
			return bad("NO_VARIANT", "کالای یکی از ردیف‌ها گونه‌ی انبارپذیر ندارد")
		}
		it.VariantID = *v
		items = append(items, it)
	}
	rows.Close()
	if len(items) == 0 {
		return bad("NO_ITEMS", "حواله ردیفی ندارد")
	}
	typeID, err := f.inv.TypeIDInTx(ctx, tx, typeIssueToProd)
	if err != nil {
		return err
	}
	in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: warehouseID, DocumentDate: date, FiscalYearID: o.fy(),
		Description: fmt.Sprintf("حواله‌ی مواد %s — دستور تولید %s", issueNo, o.OrderNo)}
	for _, it := range items {
		in.Lines = append(in.Lines, invdomain.TransactionLineInput{VariantID: it.VariantID, UnitID: it.UnitID, Quantity: it.Qty, BatchID: it.Batch, Serials: it.Serials})
	}
	invID, res, err := f.inv.PostInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: mfgModule, RespectReservations: true, DocumentID: issueID, DocumentNumber: issueNo}, false)
	if err != nil {
		return err
	}
	lines, err := inventoryLines(ctx, tx, invID)
	if err != nil {
		return err
	}
	if len(lines) != len(items) {
		return fmt.Errorf("ردیف‌های سند انبار (%d) با ردیف‌های حواله (%d) نمی‌خواند", len(lines), len(items))
	}
	for i, it := range items {
		if _, err := tx.Exec(ctx, `UPDATE material_issue_items SET variant_id = $2, unit_cost = $3, total_cost = $4, inventory_line_id = $5,batch_id=(SELECT batch_id FROM inventory_transaction_lines WHERE id=$5),serials=ARRAY(SELECT serial_number FROM inventory_transaction_line_serials WHERE line_id=$5 ORDER BY serial_number) WHERE id = $1`,
			it.ID, it.VariantID, lines[i].UnitCost, lines[i].Total, lines[i].ID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE material_issues SET status = 'posted', posted_at = now(), updated_at = now(), total_cost = $2, inventory_transaction_id = $3, warehouse_id = $4 WHERE id = $1`,
		issueID, res.TotalCost, invID, warehouseID); err != nil {
		return err
	}
	if o.Status == "released" {
		if err := setOrderState(ctx, tx, tenantID, userID, o, "in_progress", "ثبت حواله مواد"); err != nil {
			return err
		}
	}
	if err := auditProduction(ctx, tx, tenantID, userID, issueID, "material_issue", "posted", nil, map[string]any{"inventory_transaction_id": invID}); err != nil {
		return err
	}
	return refreshOrderCost(ctx, tx, o.ID)
}

// CancelIssue — ابطال کنترل‌شده: Inventory سند را برمی‌گرداند (اثر مالی هم). اگر بهای حواله به رسیدی تخصیص یافته
// یا برگشتی از آن ثبت شده، ابطال مجاز نیست (اول آن‌ها).
func (f *CostFlow) CancelIssue(ctx context.Context, tenantID, userID, issueID uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error { return f.cancelIssueInTx(ctx, tx, tenantID, userID, issueID) })
}

func (f *CostFlow) cancelIssueInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, issueID uuid.UUID) error {
	var invID *uuid.UUID
	var receiptID *uuid.UUID
	var orderID uuid.UUID
	var status string
	if err := tx.QueryRow(ctx, `SELECT production_order_id, status, inventory_transaction_id, receipt_id FROM material_issues WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
		tenantID, issueID).Scan(&orderID, &status, &invID, &receiptID); err != nil {
		return err
	}
	if status == "cancelled" {
		return nil
	}
	if status != "posted" {
		return bad("INVALID_STATE", "فقط حواله‌ی ثبت‌شده قابل ابطال است")
	}
	o, err := lockOrder(ctx, tx, tenantID, orderID)
	if err != nil {
		return err
	}
	if err := o.requireOpen(); err != nil {
		return err
	}
	if err := guardSubcontractSource(ctx, tx, tenantID, issueID, "consume"); err != nil {
		return err
	}
	var blocked bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM production_receipts WHERE production_order_id = $1 AND status = 'posted' AND NOT is_legacy AND ($3::uuid IS NULL OR id=$3))
		                          OR EXISTS (SELECT 1 FROM material_return_items ri JOIN material_returns r ON r.id = ri.return_id
		                                      JOIN material_issue_items ii ON ii.id = ri.issue_item_id WHERE ii.issue_id = $2 AND r.status <> 'cancelled')`,
		orderID, issueID, receiptID).Scan(&blocked); err != nil {
		return err
	}
	if blocked {
		return bad("ISSUE_IN_USE", "بهای این حواله در رسید محصول یا برگشت مواد به کار رفته؛ اول رسیدها و برگشت‌های دستور را ابطال کنید")
	}
	if invID != nil {
		if err := f.inv.CancelSourceInTx(ctx, tx, tenantID, userID, *invID, "ابطال حواله‌ی مواد تولید"); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE material_issues SET status = 'cancelled', updated_at = now() WHERE id = $1`, issueID); err != nil {
		return err
	}
	if err := auditProduction(ctx, tx, tenantID, userID, issueID, "material_issue", "cancelled", nil, map[string]any{"inventory_transaction_id": invID}); err != nil {
		return err
	}
	return refreshOrderCost(ctx, tx, orderID)
}

// ── برگشت مواد ──────────────────────────────────────────────────────────────

type ReturnItemInput struct {
	Serials     []string        `json:"serials"`
	IssueItemID uuid.UUID       `json:"issue_item_id"`
	Quantity    decimal.Decimal `json:"quantity"`
	Notes       string          `json:"notes"`
}
type CreateReturnInput struct {
	ProductionOrderID uuid.UUID         `json:"production_order_id"`
	ReturnDate        time.Time         `json:"-"`
	WarehouseID       uuid.UUID         `json:"warehouse_id"`
	Notes             string            `json:"notes"`
	Items             []ReturnItemInput `json:"items"`
}

// CreateReturn — پیش‌نویس برگشت مواد؛ هر ردیف به ردیف حواله‌ی ثبت‌شده (غیرقدیمی) همان دستور، حداکثر تا مانده‌ی قابل برگشت
func (f *CostFlow) CreateReturn(ctx context.Context, tenantID uuid.UUID, in CreateReturnInput) (uuid.UUID, error) {
	var id uuid.UUID
	if len(in.Items) == 0 {
		return id, bad("NO_ITEMS", "حداقل یک ردیف برگشتی لازم است")
	}
	if in.WarehouseID == uuid.Nil {
		return id, bad("NO_WAREHOUSE", "انبار برگشت مواد مشخص نیست")
	}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenantID, in.ProductionOrderID)
		if err != nil {
			return err
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		var validWarehouse bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM warehouses WHERE tenant_id=$1 AND id=$2 AND is_active)`, tenantID, in.WarehouseID).Scan(&validWarehouse); err != nil {
			return err
		}
		if !validWarehouse {
			return bad("INVALID_WAREHOUSE", "انبار برگشت متعلق به شرکت فعال نیست یا غیرفعال است")
		}
		// A tenant lock prevents number collisions between returns for different orders.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, tenantID.String()+"/material-return"); err != nil {
			return err
		}
		var n int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(SUBSTRING(return_no FROM 4)::bigint),0) + 1 FROM material_returns WHERE tenant_id = $1 AND return_no ~ '^MR-[0-9]+$'`, tenantID).Scan(&n); err != nil {
			return err
		}
		if in.ReturnDate.IsZero() {
			in.ReturnDate = time.Now()
		}
		if err := tx.QueryRow(ctx, `INSERT INTO material_returns (tenant_id, production_order_id, return_no, return_date, warehouse_id, notes)
		                            VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
			tenantID, o.ID, fmt.Sprintf("MR-%d", n), in.ReturnDate, in.WarehouseID, in.Notes).Scan(&id); err != nil {
			return err
		}
		for i, it := range in.Items {
			if !it.Quantity.IsPositive() {
				return bad("INVALID_QTY", "مقدار برگشتی باید بزرگ‌تر از صفر باشد")
			}
			var variant uuid.UUID
			var issued, returned decimal.Decimal
			err := tx.QueryRow(ctx, `SELECT ii.variant_id, ii.quantity,
			        COALESCE((SELECT SUM(ri.quantity) FROM material_return_items ri JOIN material_returns r ON r.id = ri.return_id
			                   WHERE ri.issue_item_id = ii.id AND r.status <> 'cancelled'), 0)
			   FROM material_issue_items ii JOIN material_issues m ON m.id = ii.issue_id
			  WHERE ii.id = $1 AND m.tenant_id = $2 AND m.production_order_id = $3 AND m.status = 'posted' AND NOT m.is_legacy AND ii.inventory_line_id IS NOT NULL`,
				it.IssueItemID, tenantID, o.ID).Scan(&variant, &issued, &returned)
			if errors.Is(err, pgx.ErrNoRows) {
				return bad("INVALID_ISSUE_ITEM", "ردیف برگشتی باید به ردیف یک حواله‌ی ثبت‌شده‌ی همین دستور تولید (پس از قواعد جدید) اشاره کند")
			} else if err != nil {
				return err
			}
			if it.Quantity.GreaterThan(issued.Sub(returned)) {
				return bad("RETURN_EXCEEDS", fmt.Sprintf("مقدار برگشتی ردیف %d از مانده‌ی قابل برگشت (%s) بیشتر است", i+1, issued.Sub(returned).String()))
			}
			if len(it.Serials) > 0 {
				var valid bool
				if err := tx.QueryRow(ctx, `SELECT $2::text[] <@ serials AND NOT EXISTS(SELECT 1 FROM material_return_items ri JOIN material_returns r ON r.id=ri.return_id WHERE ri.issue_item_id=$1 AND r.status<>'cancelled'AND ri.serials && $2::text[])FROM material_issue_items WHERE id=$1`, it.IssueItemID, it.Serials).Scan(&valid); err != nil {
					return err
				}
				if !valid {
					return bad("INVALID_RETURN_SERIALS", "سریال برگشتی باید از حواله اصلی و هنوز برگشت‌نشده باشد")
				}
			}
			if _, err := tx.Exec(ctx, `INSERT INTO material_return_items (tenant_id, return_id, issue_item_id, variant_id, quantity, sort_order, notes,serials)
			                           VALUES ($1, $2, $3, $4, $5, $6, $7,$8)`, tenantID, id, it.IssueItemID, variant, it.Quantity, i+1, it.Notes, nonNilStrings(it.Serials)); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}

// PostReturn — سند انبار «برگشت از خط تولید» با ردیف مبدأ = ردیف حواله؛ Inventory بهای همان خروج را برمی‌گرداند
func (f *CostFlow) PostReturn(ctx context.Context, tenantID, userID, returnID uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var orderID, warehouseID uuid.UUID
		var status, no string
		var date time.Time
		if err := tx.QueryRow(ctx, `SELECT production_order_id, warehouse_id, status, return_no, return_date FROM material_returns WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			tenantID, returnID).Scan(&orderID, &warehouseID, &status, &no, &date); err != nil {
			return err
		}
		if status == "posted" {
			return nil
		}
		if status != "draft" {
			return bad("INVALID_STATE", "فقط برگشت پیش‌نویس قابل ثبت قطعی است")
		}
		var pricedReceipt bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM material_return_items ri JOIN material_issue_items ii ON ii.id=ri.issue_item_id JOIN material_issues mi ON mi.id=ii.issue_id JOIN production_receipts pr ON pr.id=mi.receipt_id AND pr.tenant_id=mi.tenant_id WHERE ri.return_id=$1 AND mi.tenant_id=$2 AND pr.status='posted' AND pr.pricing_mode='receipt')`, returnID, tenantID).Scan(&pricedReceipt); err != nil {
			return err
		}
		if pricedReceipt {
			return bad("RECEIPT_COST_LOCKED", "مواد این حواله در بهای رسید قطعی استفاده شده‌اند؛ ابتدا رسید را باطل کنید")
		}
		o, err := lockOrder(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		if o.Status != "in_progress" && o.Status != "released" {
			return bad("ORDER_NOT_RELEASED", "ابتدا دستور تولید را آزادسازی کنید؛ دستور متوقف یا تکمیل‌شده عملیات جدید نمی‌پذیرد")
		}
		if err := snapshotOrderBOM(ctx, tx, tenantID, o.ID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT ri.id, ri.variant_id, ri.quantity, ii.inventory_line_id, ii.unit_id,ri.serials,COALESCE(b.batch_number,''),b.production_date,b.expiration_date FROM material_return_items ri
		                              JOIN material_issue_items ii ON ii.id = ri.issue_item_id LEFT JOIN inventory_transaction_lines il ON il.id=ii.inventory_line_id LEFT JOIN inventory_batches b ON b.id=il.batch_id WHERE ri.return_id = $1 ORDER BY ri.sort_order`, returnID)
		if err != nil {
			return err
		}
		type it struct {
			ID, Variant       uuid.UUID
			Qty               decimal.Decimal
			Src               *uuid.UUID
			Unit              *uuid.UUID
			Serials           []string
			Batch             string
			Produced, Expires *time.Time
		}
		var items []it
		for rows.Next() {
			var x it
			if err := rows.Scan(&x.ID, &x.Variant, &x.Qty, &x.Src, &x.Unit, &x.Serials, &x.Batch, &x.Produced, &x.Expires); err != nil {
				rows.Close()
				return err
			}
			items = append(items, x)
		}
		rows.Close()
		typeID, err := f.inv.TypeIDInTx(ctx, tx, typeReturnProd)
		if err != nil {
			return err
		}
		in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: warehouseID, DocumentDate: date, FiscalYearID: o.fy(),
			Description: fmt.Sprintf("برگشت مواد %s — دستور تولید %s", no, o.OrderNo)}
		for _, x := range items {
			in.Lines = append(in.Lines, invdomain.TransactionLineInput{VariantID: x.Variant, UnitID: x.Unit, Quantity: x.Qty, CostSourceLineID: x.Src, Serials: x.Serials, BatchNumber: x.Batch, ProductionDate: x.Produced, ExpirationDate: x.Expires})
		}
		invID, res, err := f.inv.PostInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: mfgModule, DocumentID: returnID, DocumentNumber: no}, true)
		if err != nil {
			return err
		}
		lines, err := inventoryLines(ctx, tx, invID)
		if err != nil {
			return err
		}
		for i, x := range items {
			if _, err := tx.Exec(ctx, `UPDATE material_return_items SET unit_cost = $2, total_cost = $3, inventory_line_id = $4 WHERE id = $1`,
				x.ID, lines[i].UnitCost, lines[i].Total, lines[i].ID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE material_returns SET status = 'posted', posted_at = now(), updated_at = now(), total_cost = $2, inventory_transaction_id = $3 WHERE id = $1`,
			returnID, res.TotalCost, invID); err != nil {
			return err
		}
		if err := auditProduction(ctx, tx, tenantID, userID, returnID, "material_return", "posted", nil, map[string]any{"inventory_transaction_id": invID}); err != nil {
			return err
		}
		return refreshOrderCost(ctx, tx, o.ID)
	})
}

// CancelReturn — ابطال برگشت ثبت‌شده (پیش از تخصیص بهای آن به رسید محصول)
func (f *CostFlow) CancelReturn(ctx context.Context, tenantID, userID, returnID uuid.UUID) error {
	var invID *uuid.UUID
	var orderID uuid.UUID
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var status string
		var posted *time.Time
		if err := tx.QueryRow(ctx, `SELECT production_order_id, status, inventory_transaction_id, posted_at FROM material_returns WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			tenantID, returnID).Scan(&orderID, &status, &invID, &posted); err != nil {
			return err
		}
		if status == "cancelled" {
			return nil
		}
		o, err := lockOrder(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		if status == "posted" {
			var used bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM production_receipts WHERE production_order_id = $1 AND status = 'posted' AND NOT is_legacy AND posted_at > $2)`,
				orderID, posted).Scan(&used); err != nil {
				return err
			}
			if used {
				return bad("RETURN_IN_USE", "پس از این برگشت رسید محصول ثبت شده و بهای دستور تخصیص یافته؛ اول آن رسیدها را ابطال کنید")
			}
		}
		if invID != nil {
			if err := f.inv.CancelSourceInTx(ctx, tx, tenantID, userID, *invID, "ابطال برگشت مواد از تولید"); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE material_returns SET status = 'cancelled', updated_at = now() WHERE id = $1`, returnID); err != nil {
			return err
		}
		if err := auditProduction(ctx, tx, tenantID, userID, returnID, "material_return", "cancelled", nil, map[string]any{"inventory_transaction_id": invID}); err != nil {
			return err
		}
		return refreshOrderCost(ctx, tx, orderID)
	})
}

// ── رسید محصول ──────────────────────────────────────────────────────────────

// productionCenterDetail — تفصیلی مرکز هزینه‌ی تولیدی برای جذب دستمزد/سربار: مرکز هزینه‌ی دستور تولید، وگرنه
// نخستین مرکز هزینه‌ی تولیدی فعال شرکت (سرفصل جذب تولید تفصیلی مرکز هزینه‌ی تولیدی می‌خواهد)
func productionCenterDetail(ctx context.Context, tx pgx.Tx, tenantID, orderID uuid.UUID) (uuid.UUID, error) {
	var detail *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT COALESCE(
	        (SELECT c.accounting_detail_id FROM production_orders o JOIN cost_centers c ON c.id = o.cost_center_id WHERE o.id = $2),
	        (SELECT accounting_detail_id FROM cost_centers WHERE tenant_id = $1 AND center_type = 'production' AND is_active
	           AND accounting_detail_id IS NOT NULL ORDER BY name LIMIT 1))`, tenantID, orderID).Scan(&detail)
	if err != nil {
		return uuid.Nil, err
	}
	if detail == nil {
		return uuid.Nil, bad("NO_PRODUCTION_COST_CENTER", "برای جذب دستمزد و سربار، مرکز هزینه‌ی تولیدی (با تفصیلی حسابداری) لازم است؛ آن را در مراکز هزینه تعریف یا روی دستور تولید تعیین کنید")
	}
	return *detail, nil
}

// orderCost — اجزای بهای دستور تولید تا این لحظه (منبع: اسناد Production؛ بهای مواد از Inventory)
type orderCost struct {
	Material, Labor, Overhead, Allocated, Received, Defective, Wasted decimal.Decimal
}

func (c orderCost) Total() decimal.Decimal { return c.Material.Add(c.Labor).Add(c.Overhead) }

func loadOrderCost(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) (orderCost, error) {
	var invalid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(
 SELECT 1 FROM production_order_costs c JOIN journal_lines l ON l.id=c.source_journal_line_id JOIN journal_entries j ON j.id=l.entry_id
 WHERE c.production_order_id=$1 AND (j.tenant_id<>c.tenant_id OR j.status<>'final' OR j.deleted_at IS NOT NULL OR EXISTS(
 SELECT 1 FROM journal_entries rev WHERE rev.source_ref=j.id AND rev.source='reversal' AND rev.deleted_at IS NULL AND rev.status<>'voided')))`, orderID).Scan(&invalid); err != nil {
		return orderCost{}, err
	}
	if invalid {
		return orderCost{}, bad("COST_SOURCE_INVALIDATED", "سند منبع یکی از هزینه‌های تخصیصی تغییر وضعیت داده یا برگشت خورده است؛ ابتدا تخصیص را اصلاح کنید")
	}

	var c orderCost
	err := tx.QueryRow(ctx, `SELECT
	    COALESCE((SELECT SUM(total_cost) FROM material_issues WHERE production_order_id = $1 AND status = 'posted'), 0)
	  - COALESCE((SELECT SUM(total_cost) FROM material_returns WHERE production_order_id = $1 AND status = 'posted'), 0),
	    COALESCE((SELECT SUM(amount) FROM production_order_costs WHERE production_order_id = $1 AND cost_type = 'labor'), 0),
	    COALESCE((SELECT SUM(amount) FROM production_order_costs WHERE production_order_id = $1 AND cost_type = 'overhead'), 0),
	    COALESCE((SELECT SUM(total_cost + defective_inventory_value + waste_cost + scrap_recovery_value + defect_loss) FROM production_receipts WHERE production_order_id = $1 AND status = 'posted'), 0),
	    COALESCE((SELECT SUM(CASE WHEN r.output_kind='healthy' THEN r.quantity ELSE 0 END) FROM production_receipts r LEFT JOIN production_order_outputs x ON x.id=r.order_output_id WHERE r.production_order_id = $1 AND r.status = 'posted'AND(x.id IS NULL OR x.role='main')), 0),
	    COALESCE((SELECT SUM(r.defective_quantity+CASE WHEN r.output_kind='defective' THEN r.quantity ELSE 0 END) FROM production_receipts r LEFT JOIN production_order_outputs x ON x.id=r.order_output_id WHERE r.production_order_id = $1 AND r.status = 'posted'AND(x.id IS NULL OR x.role='main')), 0),
	    COALESCE((SELECT SUM(r.wasted_quantity) FROM production_receipts r LEFT JOIN production_order_outputs x ON x.id=r.order_output_id WHERE r.production_order_id = $1 AND r.status = 'posted'AND(x.id IS NULL OR x.role='main')), 0)`,
		orderID).Scan(&c.Material, &c.Labor, &c.Overhead, &c.Allocated, &c.Received, &c.Defective, &c.Wasted)
	return c, err
}

// refreshOrderCost — جمع‌های نمایشی دستور تولید از منبع (مواد خالص، دستمزد، سربار، تولید، بهای تخصیص‌یافته، فی)
func refreshOrderCost(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) error {
	c, err := loadOrderCost(ctx, tx, orderID)
	if err != nil {
		return err
	}
	var receiptTotal decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_cost+defective_inventory_value+scrap_recovery_value+defect_loss+waste_cost), 0) FROM production_receipts WHERE production_order_id = $1 AND status = 'posted'`, orderID).Scan(&receiptTotal); err != nil {
		return err
	}
	unit := decimal.Zero
	if c.Received.IsPositive() {
		var primaryValue decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(r.total_cost) FILTER(WHERE r.output_kind='healthy'),0)FROM production_receipts r LEFT JOIN production_order_outputs x ON x.id=r.order_output_id WHERE r.production_order_id=$1 AND r.status='posted'AND(x.id IS NULL OR x.role='main')`, orderID).Scan(&primaryValue); err != nil {
			return err
		}
		unit = primaryValue.Div(c.Received).Round(4)
	}
	_, err = tx.Exec(ctx, `UPDATE production_orders SET total_material_cost = $2, labor_cost = $3, overhead_cost = $4, total_cost = $5,
	        produced_quantity = $6, wasted_quantity = $7, unit_cost = $8, updated_at = now() WHERE id = $1`,
		orderID, c.Material, c.Labor, c.Overhead, receiptTotal, c.Received, c.Wasted, unit)
	return err
}

// EstimateReceipt — برآورد بهای یک رسید پیش‌نویس با همان قاعده‌ی ثبت قطعی (بدون نوشتن): بهای کل دستور تا اکنون
// (مواد خالص حواله−برگشت + دستمزد + سربار) منهای سهم رسیدهای قبلی، به نسبت واحدهای باقی‌مانده؛ سهم ضایعات در روش جدا.
func (f *CostFlow) EstimateReceipt(ctx context.Context, tenantID, orderID uuid.UUID, qty, wasted decimal.Decimal, outputIDs ...*uuid.UUID) (healthy, waste decimal.Decimal, err error) {
	tx, err := f.db.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var planned decimal.Decimal
	var scrap string
	if err = tx.QueryRow(ctx, `SELECT planned_quantity, scrap_method FROM production_orders WHERE tenant_id = $1 AND id = $2`, tenantID, orderID).
		Scan(&planned, &scrap); err != nil {
		return
	}
	c, err := loadOrderCost(ctx, tx, orderID)
	if err != nil {
		return
	}
	units := qty.Add(wasted)
	if !units.IsPositive() {
		return
	}
	alloc, _ := allocate(c, planned, units)
	plan, e := loadOutputs(ctx, tx, tenantID, orderID)
	if e != nil {
		err = e
		return
	}
	if len(plan.Rows) > 0 {
		var id uuid.UUID
		for _, x := range plan.Rows {
			if len(outputIDs) > 0 && outputIDs[0] != nil && *outputIDs[0] == x.ID || ((len(outputIDs) == 0 || outputIDs[0] == nil) && x.Role == "main") {
				id = x.ID
			}
		}
		alloc, err = AllocateOutput(c.Total().Sub(c.Allocated), plan.Method, plan.Rows, id, units)
		if err != nil {
			return
		}
	}
	if scrap == "separate" && wasted.IsPositive() {
		waste = alloc.Mul(wasted).Div(units).Round(2)
	}
	return alloc.Sub(waste), waste, nil
}

// allocate — سهم این رسید از بهای باقی‌مانده‌ی دستور؛ رسیدی که تولید برنامه‌ریزی‌شده را کامل کند همه‌ی باقی‌مانده را می‌برد
func allocate(c orderCost, planned, units decimal.Decimal) (alloc, remaining decimal.Decimal) {
	remaining = c.Total().Sub(c.Allocated)
	done := c.Received.Add(c.Defective).Add(c.Wasted)
	base := planned
	if done.Add(units).GreaterThan(base) {
		base = done.Add(units)
	}
	alloc = remaining
	if left := base.Sub(done); left.GreaterThan(units) {
		alloc = remaining.Mul(units).Div(left).Round(2)
	}
	return alloc, remaining
}

// PostReceipt — ثبت قطعی رسید محصول:
//  1. جذب دستمزد/سربارِ جذب‌نشده‌ی دستور به کالای در جریان ساخت (قالب «بهای تبدیل تولید»)
//  2. تخصیص: (بهای کل تا اکنون − تخصیص‌یافته به رسیدهای قبلی) × واحدهای این رسید ÷ واحدهای باقی‌مانده؛
//     رسیدی که تولید برنامه‌ریزی‌شده را کامل کند همه‌ی باقی‌مانده را می‌برد (چیزی در جریان ساخت نمی‌ماند)
//  3. ضایعات (روش جدا): سهم ضایعات به موجودی ضایعات؛ باقی بهای محصول سالم
//  4. سند انبار «تولید محصولات» با بهای تعیین‌شده‌ی Production — از این پس ارزش محصول مال Inventory است
func (f *CostFlow) PostReceipt(ctx context.Context, tenantID, userID, receiptID uuid.UUID) error {
	return f.inTx(ctx, func(tx pgx.Tx) error { return f.postReceiptInTx(ctx, tx, tenantID, userID, receiptID) })
}

func (f *CostFlow) postReceiptInTx(ctx context.Context, tx pgx.Tx, tenantID, userID, receiptID uuid.UUID) error {
	var orderID uuid.UUID
	var docWarehouse *uuid.UUID
	var status, no, overproductionReason, outputKind, defectType, pricingMode, scrapValuation string
	var variantID, orderOutputID *uuid.UUID
	var scrapVariantID, scrapWarehouseID *uuid.UUID
	var scrapRecovery decimal.Decimal
	var defectRecovery *decimal.Decimal
	var batchNumber string
	var serials []string
	var productionDate, expirationDate *time.Time
	var defectiveBatch string
	var defectiveSerials []string
	var defectiveProductionDate, defectiveExpirationDate *time.Time
	var date time.Time
	var qty, wasted, defectiveQty decimal.Decimal
	var defectiveWarehouse *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT production_order_id, warehouse_id, status, receipt_no, receipt_date, quantity, wasted_quantity,overproduction_reason,variant_id,batch_number,serials,production_date,expiration_date,output_kind,defect_type,order_output_id,pricing_mode,scrap_valuation_method,scrap_variant_id,scrap_warehouse_id,scrap_recovery_value,defect_recovery_value,defective_quantity,defective_warehouse_id,defective_batch_number,defective_serials,defective_production_date,defective_expiration_date
		                             FROM production_receipts WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, receiptID).
		Scan(&orderID, &docWarehouse, &status, &no, &date, &qty, &wasted, &overproductionReason, &variantID, &batchNumber, &serials, &productionDate, &expirationDate, &outputKind, &defectType, &orderOutputID, &pricingMode, &scrapValuation, &scrapVariantID, &scrapWarehouseID, &scrapRecovery, &defectRecovery, &defectiveQty, &defectiveWarehouse, &defectiveBatch, &defectiveSerials, &defectiveProductionDate, &defectiveExpirationDate); err != nil {
		return err
	}
	if status == "posted" {
		return nil
	}
	if status != "draft" {
		return bad("INVALID_STATE", "فقط رسید پیش‌نویس قابل ثبت قطعی است")
	}
	if pricingMode == "order" {
		var linked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM material_issues WHERE tenant_id=$1 AND production_order_id=$2 AND receipt_id IS NOT NULL AND status='draft')
			OR EXISTS(SELECT 1 FROM production_order_costs WHERE tenant_id=$1 AND production_order_id=$2 AND receipt_id IS NOT NULL AND absorbed_at IS NULL)`, tenantID, orderID).Scan(&linked); err != nil {
			return err
		}
		if linked {
			return bad("RECEIPT_LINKED_COST_PENDING", "برای هزینه و حواله متصل به رسید، از ثبت یکپارچه همان رسید استفاده کنید")
		}
	}
	o, err := lockOrder(ctx, tx, tenantID, orderID)
	if err != nil {
		return err
	}
	if err := o.requireOpen(); err != nil {
		return err
	}
	if o.Status != "in_progress" && o.Status != "released" {
		return bad("ORDER_NOT_RELEASED", "ابتدا دستور تولید را آزادسازی کنید؛ دستور متوقف یا تکمیل‌شده عملیات جدید نمی‌پذیرد")
	}
	if err := snapshotOrderBOM(ctx, tx, tenantID, o.ID); err != nil {
		return err
	}
	warehouseID, err := warehouse(docWarehouse, o.DestWarehouse, "مقصد محصول")
	if err != nil {
		return err
	}
	plan, err := loadOutputs(ctx, tx, tenantID, orderID)
	if err != nil {
		return err
	}
	if pricingMode == "receipt" && len(plan.Rows) > 1 {
		return bad("RECEIPT_COST_MULTI_OUTPUT_UNSUPPORTED", "بهای مستقل رسید فعلاً برای دستور تک‌محصولی پشتیبانی می‌شود")
	}
	if pricingMode == "receipt" && o.ScrapMethod == "separate" {
		return bad("SCRAP_POLICY_CONFLICT", "روش جداسازی بهای ضایعات با بهای مستقل رسید سازگار نیست؛ روش جذب را در دستور انتخاب کنید")
	}
	if scrapValuation == "recoverable" && pricingMode != "receipt" {
		return bad("RECOVERY_REQUIRES_RECEIPT_COST", "ارزش بازیافت فقط با بهای مستقل رسید ثبت می‌شود")
	}
	if defectRecovery != nil && (pricingMode != "receipt" || outputKind != "defective" && !defectiveQty.IsPositive()) {
		return bad("INVALID_DEFECT_VALUE", "ارزش قابل بازیافت معیوب فقط برای رسید معیوب با بهای مستقل مجاز است")
	}
	if defectiveQty.IsPositive() && (pricingMode != "receipt" || outputKind != "healthy" || defectiveWarehouse == nil || *defectiveWarehouse == warehouseID) {
		return bad("INVALID_DEFECT_OUTPUT", "برای خروجی ترکیبی، انبار معیوب جدا و بهای مستقل رسید لازم است")
	}
	if outputKind == "defective" || defectiveQty.IsPositive() {
		defectWarehouse := warehouseID
		if defectiveQty.IsPositive() {
			defectWarehouse = *defectiveWarehouse
		}
		var blocked bool
		if err := tx.QueryRow(ctx, `SELECT sale_blocked FROM warehouses WHERE tenant_id=$1 AND id=$2 AND is_active FOR SHARE`, tenantID, defectWarehouse).Scan(&blocked); err != nil {
			return bad("INVALID_DEFECT_WAREHOUSE", "انبار فعال معیوب را انتخاب کنید")
		}
		if !blocked {
			return bad("DEFECT_WAREHOUSE_SALES_ENABLED", "برای محصول معیوب، انباری را انتخاب کنید که فروش از آن مسدود باشد")
		}
	}
	var target *OrderOutput
	if len(plan.Rows) > 0 {
		for i := range plan.Rows {
			if orderOutputID != nil && plan.Rows[i].ID == *orderOutputID || orderOutputID == nil && plan.Rows[i].Role == "main" {
				target = &plan.Rows[i]
			}
		}
		if target == nil {
			return bad("INVALID_OUTPUT", "خروجی این دستور را مشخص کنید")
		}
		orderOutputID = &target.ID
		variantID = &target.VariantID
	}
	plannedLimit := o.Planned
	if target != nil {
		plannedLimit = target.Planned
	}
	units := qty.Add(defectiveQty).Add(wasted)
	if !units.IsPositive() {
		return bad("INVALID_QTY", "مقدار رسید باید بزرگ‌تر از صفر باشد")
	}
	var done decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(quantity+defective_quantity+wasted_quantity),0) FROM production_receipts WHERE tenant_id=$1 AND production_order_id=$2 AND status='posted'AND($3::uuid IS NULL OR order_output_id=$3)`, tenantID, orderID, orderOutputID).Scan(&done); err != nil {
		return err
	}
	if done.Add(units).GreaterThan(plannedLimit) {
		if !contextkey.IsOwner(ctx) && !contextkey.HasPermission(ctx, "prd:receipt:overproduce") {
			return apperror.New("OVERPRODUCTION_DENIED", "ثبت خروجی بیش از برنامه به مجوز جداگانه نیاز دارد", 403)
		}
		if strings.TrimSpace(overproductionReason) == "" {
			return bad("OVERPRODUCTION_REASON_REQUIRED", "علت تولید بیش از برنامه را وارد کنید")
		}
	}
	var needsReworkQC bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_rework_links WHERE tenant_id=$1 AND rework_order_id=$2)AND NOT EXISTS(SELECT 1 FROM production_quality_inspections WHERE tenant_id=$1 AND production_order_id=$2 AND target_type='receipt'AND target_id=$3)`, tenantID, orderID, receiptID).Scan(&needsReworkQC); err != nil {
		return err
	}
	if needsReworkQC && outputKind == "healthy" {
		return bad("REWORK_QUALITY_REQUIRED", "رسید سالم دوباره‌کاری نیازمند بازرسی و تأیید QC است")
	}
	if err := validateTargetQuality(ctx, tx, tenantID, orderID, receiptID, "receipt", nil, func() string {
		if outputKind == "defective" {
			if defectType == "reworkable" {
				return "rework"
			}
			return "scrap"
		}
		return ""
	}()); err != nil {
		return err
	}
	if (outputKind == "defective" || defectiveQty.IsPositive()) && !contextkey.IsOwner(ctx) && !contextkey.HasPermission(ctx, "prd:defect:record") {
		return apperror.New("DEFECT_PERMISSION_REQUIRED", "ثبت معیوب به مجوز جدا نیاز دارد", 403)
	}
	if err := validateReworkConsumption(ctx, tx, tenantID, orderID, done.Add(units)); err != nil {
		return err
	}
	if err := validateReceiptOperations(ctx, tx, tenantID, orderID, qty, wasted, outputKind, orderOutputID, plannedLimit, o.Planned); err != nil {
		return err
	}
	if defectiveQty.IsPositive() {
		if err := validateReceiptOperations(ctx, tx, tenantID, orderID, defectiveQty, decimal.Zero, "defective", orderOutputID, plannedLimit, o.Planned); err != nil {
			return err
		}
	}
	// ۱) جذب دستمزد/سربارِ جذب‌نشده
	var labor, overhead decimal.Decimal
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount) FILTER (WHERE cost_type = 'labor'), 0), COALESCE(SUM(amount) FILTER (WHERE cost_type = 'overhead'), 0)
		                             FROM production_order_costs WHERE production_order_id = $1 AND absorbed_at IS NULL AND ($2='order' AND receipt_id IS NULL OR $2='receipt' AND receipt_id=$3)`, orderID, pricingMode, receiptID).Scan(&labor, &overhead); err != nil {
		return err
	}
	if labor.IsPositive() || overhead.IsPositive() {
		center, err := productionCenterDetail(ctx, tx, tenantID, o.ID)
		if err != nil {
			return err
		}
		res, err := f.poster.Post(ctx, tx, tenantID, userID, &pc.Request{DocumentTypeCode: docProductionCost, DocumentDate: date,
			Details:      map[string]uuid.UUID{"COSTCENTER_TAFS": center},
			SourceModule: mfgModule, SourceDocumentType: "ORDER_COST_ABSORPTION", SourceDocumentID: receiptID.String(), SourceDocumentNumber: o.OrderNo,
			ExtraDescription: "جذب دستمزد و سربار",
			Amounts:          map[string]decimal.Decimal{"MFG_LABOR_AMOUNT": labor, "MFG_OVERHEAD_AMOUNT": overhead}})
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE production_order_costs SET absorbed_at = now(), journal_entry_id = $2 WHERE production_order_id = $1 AND absorbed_at IS NULL AND ($3='order' AND receipt_id IS NULL OR $3='receipt' AND receipt_id=$4)`,
			orderID, res.VoucherID, pricingMode, receiptID); err != nil {
			return err
		}
	}
	// ۲) تخصیص از باقی‌مانده
	c, err := loadOrderCost(ctx, tx, orderID)
	if err != nil {
		return err
	}
	alloc, _ := allocate(c, o.Planned, units)
	var allocationRaw []byte
	if target != nil {
		alloc, err = AllocateOutput(c.Total().Sub(c.Allocated), plan.Method, plan.Rows, target.ID, units)
		if err != nil {
			return err
		}
		allocationRaw = outputSnapshot(plan, *target, c.Total().Sub(c.Allocated), alloc)
	}
	if pricingMode == "receipt" {
		var material, conversion decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(total_cost),0) FROM material_issues WHERE tenant_id=$1 AND receipt_id=$2 AND status='posted'`, tenantID, receiptID).Scan(&material); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(amount),0) FROM production_order_costs WHERE tenant_id=$1 AND receipt_id=$2`, tenantID, receiptID).Scan(&conversion); err != nil {
			return err
		}
		alloc = material.Add(conversion)
	}
	if alloc.IsNegative() {
		return bad("NEGATIVE_COST", "بهای باقی‌مانده‌ی دستور منفی است (برگشت مواد بیش از مصرف ثبت‌شده)؛ اسناد دستور را بررسی کنید")
	}
	// ۳) ضایعات
	waste := decimal.Zero
	if pricingMode == "order" && o.ScrapMethod == "separate" && wasted.IsPositive() {
		waste = alloc.Mul(wasted).Div(units).Round(2)
	}
	if scrapValuation == "recoverable" {
		if !wasted.IsPositive() || scrapVariantID == nil || scrapWarehouseID == nil || !scrapRecovery.IsPositive() || scrapRecovery.GreaterThan(alloc) {
			return bad("INVALID_RECOVERY", "ارزش بازیافت باید مثبت و حداکثر برابر بهای همین رسید باشد")
		}
		if !qty.IsPositive() && !scrapRecovery.Equal(alloc) {
			return bad("UNALLOCATED_RECOVERY_COST", "رسید بدون محصول، باید تمام بهای آن را به ضایعات بازیافتنی تخصیص دهد")
		}
	}
	healthy := alloc.Sub(waste).Sub(scrapRecovery)
	defectLoss := decimal.Zero
	defectValue := decimal.Zero
	if defectiveQty.IsPositive() {
		defectShare := healthy.Mul(defectiveQty).Div(qty.Add(defectiveQty)).Round(2)
		defectValue = defectShare
		if defectRecovery != nil {
			if !defectRecovery.IsPositive() || defectRecovery.GreaterThan(defectShare) {
				return bad("INVALID_DEFECT_VALUE", "ارزش قابل بازیافت معیوب باید مثبت و حداکثر برابر سهم بهای معیوب باشد")
			}
			defectValue = *defectRecovery
			defectLoss = defectShare.Sub(defectValue)
		}
		healthy = healthy.Sub(defectShare)
	} else if defectRecovery != nil {
		if !defectRecovery.IsPositive() || defectRecovery.GreaterThan(healthy) {
			return bad("INVALID_DEFECT_VALUE", "ارزش قابل بازیافت معیوب باید مثبت و حداکثر برابر سهم بهای محصول این رسید باشد")
		}
		defectLoss = healthy.Sub(*defectRecovery)
		healthy = *defectRecovery
	}
	// ۴) رسید انبار محصول
	var invID *uuid.UUID
	receiptValue := decimal.Zero
	if qty.IsPositive() {
		var expected *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT NULLIF(bom_snapshot->>'output_variant_id','')::uuid FROM production_orders WHERE tenant_id=$1 AND id=$2`, tenantID, orderID).Scan(&expected); err != nil {
			return err
		}
		if expected != nil && target == nil {
			if variantID != nil && *expected != *variantID {
				return bad("OUTPUT_VARIANT_MISMATCH", "گونه رسید با نسخه فرمول دستور سازگار نیست")
			}
			variantID = expected
		}
		variant := uuid.Nil
		var err error
		if variantID != nil {
			variant = *variantID
		} else {
			variant, err = defaultVariant(ctx, tx, o.ProductID)
		}
		if err != nil {
			return err
		}
		variantID = &variant
		typeID, err := f.inv.TypeIDInTx(ctx, tx, typeProduction)
		if err != nil {
			return err
		}
		in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: warehouseID, DocumentDate: date, FiscalYearID: o.fy(),
			Description: fmt.Sprintf("رسید محصول %s — دستور تولید %s", no, o.OrderNo),
			Lines:       []invdomain.TransactionLineInput{{VariantID: variant, Quantity: qty, UnitCost: healthy.Div(qty), BatchNumber: batchNumber, Serials: serials, ProductionDate: productionDate, ExpirationDate: expirationDate}}}
		reactivate, err := reworkSerials(ctx, tx, tenantID, orderID, variant, serials)
		if err != nil {
			return err
		}
		id, res, err := f.inv.PostReceiptWithLineTotalsInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: mfgModule, DocumentID: receiptID, DocumentNumber: no}, map[int]decimal.Decimal{1: healthy}, reactivate)
		if err != nil {
			return err
		}
		invID, receiptValue = &id, res.TotalCost
		if defectRecovery != nil && !receiptValue.Equal(*defectRecovery) {
			return bad("DEFECT_VALUE_ROUNDING", "ارزش قطعی انبار با ارزش قابل بازیافت معیوب برابر نیست")
		}
		// اختلاف گرد کردن ارزش رسید انبار با سهم Production: در روش جدا به ضایعات، وگرنه در ارزش رسید دیده نمی‌شود
		if pricingMode == "order" && o.ScrapMethod == "separate" && wasted.IsPositive() {
			waste = alloc.Sub(receiptValue)
		}
	} else if scrapValuation != "recoverable" {
		waste = alloc // همه‌ی واحدهای این رسید ضایعات است
	}
	var defectInvID *uuid.UUID
	if defectiveQty.IsPositive() {
		typeID, err := f.inv.TypeIDInTx(ctx, tx, typeProduction)
		if err != nil {
			return err
		}
		in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: *defectiveWarehouse, DocumentDate: date, FiscalYearID: o.fy(), Description: fmt.Sprintf("رسید معیوب %s — دستور تولید %s", no, o.OrderNo), Lines: []invdomain.TransactionLineInput{{VariantID: *variantID, Quantity: defectiveQty, UnitCost: defectValue.Div(defectiveQty), BatchNumber: defectiveBatch, Serials: defectiveSerials, ProductionDate: defectiveProductionDate, ExpirationDate: defectiveExpirationDate}}}
		defectSourceID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(receiptID.String()+":defective"))
		id, res, err := f.inv.PostReceiptWithLineTotalsInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: mfgModule, DocumentID: defectSourceID, DocumentNumber: no}, map[int]decimal.Decimal{1: defectValue}, false)
		if err != nil {
			return err
		}
		if !res.TotalCost.Equal(defectValue) {
			return bad("DEFECT_VALUE_ROUNDING", "ارزش قطعی موجودی معیوب با سهم بهای آن برابر نیست")
		}
		defectInvID = &id
	}
	var scrapInvID *uuid.UUID
	if scrapValuation == "recoverable" {
		if variantID != nil && *variantID == *scrapVariantID {
			return bad("INVALID_RECOVERY_VARIANT", "کالای بازیافتی باید از گونه محصول دریافتی متفاوت باشد")
		}
		var tracking string
		if err := tx.QueryRow(ctx, `SELECT p.tracking_type FROM product_variants v JOIN products p ON p.id=v.product_id AND p.tenant_id=v.tenant_id WHERE v.tenant_id=$1 AND v.id=$2 AND v.is_active AND p.is_active`, tenantID, scrapVariantID).Scan(&tracking); err != nil {
			return bad("INVALID_RECOVERY_VARIANT", "کالای بازیافتی فعال همین شرکت را انتخاب کنید")
		}
		if tracking != "none" {
			return bad("RECOVERY_TRACKING_UNSUPPORTED", "کالای بازیافتی دارای بچ یا سریال در این گردش پشتیبانی نمی‌شود")
		}
		typeID, err := f.inv.TypeIDInTx(ctx, tx, typeProduction)
		if err != nil {
			return err
		}
		in := &invdomain.SaveTransactionInput{TypeID: typeID, WarehouseID: *scrapWarehouseID, DocumentDate: date, FiscalYearID: o.fy(), Description: fmt.Sprintf("رسید ضایعات بازیافتنی %s — دستور تولید %s", no, o.OrderNo), Lines: []invdomain.TransactionLineInput{{VariantID: *scrapVariantID, Quantity: wasted, UnitCost: scrapRecovery.Div(wasted)}}}
		scrapSourceID := uuid.NewSHA1(uuid.NameSpaceOID, []byte(receiptID.String()+":scrap"))
		id, res, err := f.inv.PostReceiptWithLineTotalsInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: mfgModule, DocumentID: scrapSourceID, DocumentNumber: no}, map[int]decimal.Decimal{1: scrapRecovery}, false)
		if err != nil {
			return err
		}
		if !res.TotalCost.Equal(scrapRecovery) {
			return bad("RECOVERY_ROUNDING", "ارزش قطعی ضایعات با ارزش بازیافت واردشده برابر نیست")
		}
		scrapInvID = &id
	}
	var wasteJE *uuid.UUID
	if waste.IsPositive() {
		res, err := f.poster.Post(ctx, tx, tenantID, userID, &pc.Request{DocumentTypeCode: docProductionCost, DocumentDate: date,
			SourceModule: mfgModule, SourceDocumentType: "RECEIPT_WASTE", SourceDocumentID: receiptID.String(), SourceDocumentNumber: no,
			ExtraDescription: "سهم ضایعات", Amounts: map[string]decimal.Decimal{"MFG_WASTE_AMOUNT": waste}})
		if err != nil {
			return err
		}
		wasteJE = &res.VoucherID
	}
	if defectLoss.IsPositive() {
		res, err := f.poster.Post(ctx, tx, tenantID, userID, &pc.Request{DocumentTypeCode: docProductionCost, DocumentDate: date,
			SourceModule: mfgModule, SourceDocumentType: "RECEIPT_DEFECT_LOSS", SourceDocumentID: receiptID.String(), SourceDocumentNumber: no,
			ExtraDescription: "زیان کاهش ارزش محصول معیوب", Amounts: map[string]decimal.Decimal{"MFG_DEFECT_LOSS": defectLoss}})
		if err != nil {
			return err
		}
		if wasteJE == nil {
			wasteJE = &res.VoucherID
		}
	}
	unit := decimal.Zero
	if qty.IsPositive() {
		unit = receiptValue.Div(qty).Round(4)
	}
	if _, err := tx.Exec(ctx, `UPDATE production_receipts SET status = 'posted', posted_at = now(), updated_at = now(), unit_cost = $2, total_cost = $3,
	        waste_cost = $4, inventory_transaction_id = $5, journal_entry_id = $6, warehouse_id = $7,variant_id=$8,order_output_id=$9,allocation_snapshot=$10,scrap_inventory_transaction_id=$11,defect_loss=$12,defective_inventory_transaction_id=$13,defective_inventory_value=$14,serials=ARRAY(SELECT sn.serial_number FROM inventory_transaction_line_serials sn JOIN inventory_transaction_lines l ON l.id=sn.line_id WHERE l.transaction_id=$5 ORDER BY sn.serial_number),defective_serials=ARRAY(SELECT sn.serial_number FROM inventory_transaction_line_serials sn JOIN inventory_transaction_lines l ON l.id=sn.line_id WHERE l.transaction_id=$13 ORDER BY sn.serial_number) WHERE id = $1`,
		receiptID, unit, receiptValue, waste, invID, wasteJE, warehouseID, variantID, orderOutputID, allocationRaw, scrapInvID, defectLoss, defectInvID, defectValue); err != nil {
		return err
	}
	if scrapInvID != nil {
		if _, err := tx.Exec(ctx, `INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot) VALUES($1,$2,'scrap_recovery',$3,$4,$5,jsonb_build_object('inventory_transaction_id',$6::uuid)) ON CONFLICT(tenant_id,source_type,source_id) DO NOTHING`, tenantID, orderID, receiptID, date, scrapRecovery, scrapInvID); err != nil {
			return err
		}
	}
	if defectLoss.IsPositive() {
		if _, err := tx.Exec(ctx, `INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot) VALUES($1,$2,'defect_loss',$3,$4,$5,'{}'::jsonb) ON CONFLICT(tenant_id,source_type,source_id) DO NOTHING`, tenantID, orderID, receiptID, date, defectLoss); err != nil {
			return err
		}
	}
	if defectInvID != nil {
		if _, err := tx.Exec(ctx, `INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot) VALUES($1,$2,'defective_inventory',$3,$4,$5,jsonb_build_object('inventory_transaction_id',$6::uuid)) ON CONFLICT(tenant_id,source_type,source_id) DO NOTHING`, tenantID, orderID, receiptID, date, defectValue, defectInvID); err != nil {
			return err
		}
	}
	if o.Status == "released" {
		if err := setOrderState(ctx, tx, tenantID, userID, o, "in_progress", "ثبت رسید محصول"); err != nil {
			return err
		}
	}
	if err := auditProduction(ctx, tx, tenantID, userID, receiptID, "production_receipt", "posted", nil, map[string]any{"inventory_transaction_id": invID, "scrap_inventory_transaction_id": scrapInvID}); err != nil {
		return err
	}
	return refreshOrderCost(ctx, tx, orderID)
}

// CancelReceipt — فقط آخرین رسید ثبت‌شده‌ی دستور (تخصیص به ترتیب است): Inventory رسید را برمی‌گرداند، سند ضایعات معکوس می‌شود
func (f *CostFlow) CancelReceipt(ctx context.Context, tenantID, userID, receiptID uuid.UUID) error {
	var invID *uuid.UUID
	var scrapInvID *uuid.UUID
	var defectInvID *uuid.UUID
	var orderID uuid.UUID
	var waste, scrapRecovery, defectLoss decimal.Decimal
	var defectValue decimal.Decimal
	return f.inTx(ctx, func(tx pgx.Tx) error {
		var status string
		if err := tx.QueryRow(ctx, `SELECT production_order_id, status, inventory_transaction_id, waste_cost, scrap_inventory_transaction_id, scrap_recovery_value, defect_loss, defective_inventory_transaction_id, defective_inventory_value FROM production_receipts WHERE tenant_id = $1 AND id = $2 FOR UPDATE`,
			tenantID, receiptID).Scan(&orderID, &status, &invID, &waste, &scrapInvID, &scrapRecovery, &defectLoss, &defectInvID, &defectValue); err != nil {
			return err
		}
		if status == "cancelled" {
			return nil
		}
		if status != "posted" {
			return bad("INVALID_STATE", "فقط رسید ثبت‌شده قابل ابطال است")
		}
		o, err := lockOrder(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		if err := guardSubcontractSource(ctx, tx, tenantID, receiptID, "receive"); err != nil {
			return err
		}
		var reworked bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_rework_links l JOIN production_orders o ON o.id=l.rework_order_id AND o.tenant_id=l.tenant_id WHERE l.tenant_id=$1 AND l.source_receipt_id=$2 AND o.status<>'cancelled')`, tenantID, receiptID).Scan(&reworked); err != nil {
			return err
		}
		if reworked {
			return bad("RECEIPT_HAS_REWORK", "رسید مبدأ دوباره‌کاری فعال است و قابل ابطال نیست")
		}
		if err := o.requireOpen(); err != nil {
			return err
		}
		var later bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM production_receipts r WHERE r.production_order_id = $1 AND r.status = 'posted' AND r.id <> $2
		                             AND r.posted_at > (SELECT posted_at FROM production_receipts WHERE id = $2))`, orderID, receiptID).Scan(&later); err != nil {
			return err
		}
		if later {
			return bad("NOT_LAST_RECEIPT", "بهای رسیدها به ترتیب تخصیص یافته؛ فقط آخرین رسید ثبت‌شده‌ی دستور قابل ابطال است")
		}
		// Cost absorption belongs to the receipt that first posted the unabsorbed
		// rows. Reverse it with that receipt, then make those rows available for a
		// replacement receipt. Source-backed rows have no absorption journal here.
		var absorbed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_order_costs WHERE tenant_id=$1 AND production_order_id=$2 AND journal_entry_id IS NOT NULL AND journal_entry_id IN
			(SELECT id FROM journal_entries WHERE tenant_id=$1 AND source_module=$3 AND source_document_type='ORDER_COST_ABSORPTION' AND source_document_id=$4))`,
			tenantID, orderID, mfgModule, receiptID.String()).Scan(&absorbed); err != nil {
			return err
		}
		if absorbed {
			if _, _, err := f.poster.Reverse(ctx, tx, tenantID, userID, mfgModule, "ORDER_COST_ABSORPTION", receiptID.String(), time.Now(), "ابطال رسید محصول"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE production_order_costs SET absorbed_at=NULL,journal_entry_id=NULL WHERE tenant_id=$1 AND production_order_id=$2 AND journal_entry_id IN
				(SELECT id FROM journal_entries WHERE tenant_id=$1 AND source_module=$3 AND source_document_type='ORDER_COST_ABSORPTION' AND source_document_id=$4)`,
				tenantID, orderID, mfgModule, receiptID.String()); err != nil {
				return err
			}
		}
		if waste.IsPositive() {
			if _, _, err := f.poster.Reverse(ctx, tx, tenantID, userID, mfgModule, "RECEIPT_WASTE", receiptID.String(), time.Now(), "ابطال رسید محصول"); err != nil {
				return err
			}
		}
		if defectLoss.IsPositive() {
			if _, _, err := f.poster.Reverse(ctx, tx, tenantID, userID, mfgModule, "RECEIPT_DEFECT_LOSS", receiptID.String(), time.Now(), "ابطال رسید معیوب"); err != nil {
				return err
			}
		}
		if invID != nil {
			if err := f.inv.CancelSourceInTx(ctx, tx, tenantID, userID, *invID, "ابطال رسید محصول تولیدی"); err != nil {
				return err
			}
		}
		if scrapInvID != nil {
			if err := f.inv.CancelSourceInTx(ctx, tx, tenantID, userID, *scrapInvID, "ابطال رسید ضایعات بازیافتنی"); err != nil {
				return err
			}
		}
		if defectInvID != nil {
			if err := f.inv.CancelSourceInTx(ctx, tx, tenantID, userID, *defectInvID, "ابطال رسید محصول معیوب"); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE production_receipts SET status = 'cancelled', updated_at = now() WHERE id = $1`, receiptID); err != nil {
			return err
		}
		if scrapInvID != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot) VALUES($1,$2,'scrap_recovery_cancel',$3,CURRENT_DATE,$4,jsonb_build_object('inventory_transaction_id',$5::uuid)) ON CONFLICT(tenant_id,source_type,source_id) DO NOTHING`, tenantID, orderID, receiptID, scrapRecovery.Neg(), scrapInvID); err != nil {
				return err
			}
		}
		if defectLoss.IsPositive() {
			if _, err := tx.Exec(ctx, `INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot) VALUES($1,$2,'defect_loss_cancel',$3,CURRENT_DATE,$4,'{}'::jsonb) ON CONFLICT(tenant_id,source_type,source_id) DO NOTHING`, tenantID, orderID, receiptID, defectLoss.Neg()); err != nil {
				return err
			}
		}
		if defectInvID != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO production_cost_events(tenant_id,production_order_id,source_type,source_id,event_date,allocated_amount,source_snapshot) VALUES($1,$2,'defective_inventory_cancel',$3,CURRENT_DATE,$4,'{}'::jsonb) ON CONFLICT(tenant_id,source_type,source_id) DO NOTHING`, tenantID, orderID, receiptID, defectValue.Neg()); err != nil {
				return err
			}
		}
		// Costs survive the cancellation. Release their receipt assignment so a
		// replacement can reuse the same source amounts. Keep the old link in audit.
		costRows, err := tx.Query(ctx, `SELECT id FROM production_order_costs WHERE tenant_id=$1 AND receipt_id=$2 ORDER BY id`, tenantID, receiptID)
		if err != nil {
			return err
		}
		var linkedCosts []uuid.UUID
		for costRows.Next() {
			var id uuid.UUID
			if err := costRows.Scan(&id); err != nil {
				costRows.Close()
				return err
			}
			linkedCosts = append(linkedCosts, id)
		}
		err = costRows.Err()
		costRows.Close()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE production_order_costs SET receipt_id=NULL WHERE tenant_id=$1 AND receipt_id=$2`, tenantID, receiptID); err != nil {
			return err
		}
		for _, id := range linkedCosts {
			if err := auditProduction(ctx, tx, tenantID, userID, id, "production_cost", "receipt_unlinked", map[string]any{"receipt_id": receiptID}, map[string]any{"receipt_id": nil}); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT id FROM material_issues WHERE tenant_id=$1 AND receipt_id=$2 AND status='posted' ORDER BY id`, tenantID, receiptID)
		if err != nil {
			return err
		}
		var linkedIssues []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			linkedIssues = append(linkedIssues, id)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, id := range linkedIssues {
			if err := f.cancelIssueInTx(ctx, tx, tenantID, userID, id); err != nil {
				return err
			}
		}
		if err := auditProduction(ctx, tx, tenantID, userID, receiptID, "production_receipt", "cancelled", nil, map[string]any{"inventory_transaction_id": invID, "scrap_inventory_transaction_id": scrapInvID}); err != nil {
			return err
		}
		return refreshOrderCost(ctx, tx, orderID)
	})
}

// FinalizeCost is retained for existing internal callers. Closing always uses
// the same atomic workflow checks; it cannot finalize an unfinished order.
func (f *CostFlow) FinalizeCost(ctx context.Context, tenantID, orderID uuid.UUID) error {
	return f.TransitionOrder(ctx, tenantID, contextkey.UserID(ctx), orderID, domain.OrderStatusClosed, "")
}

// ── خواندن: برگشت‌ها، مانده‌ی قابل برگشت، ردیابی بها ─────────────────────────

type ReturnItemView struct {
	ID          uuid.UUID       `json:"id"`
	IssueItemID uuid.UUID       `json:"issue_item_id"`
	IssueNo     string          `json:"issue_no"`
	ProductCode string          `json:"product_code"`
	ProductName string          `json:"product_name"`
	Quantity    decimal.Decimal `json:"quantity"`
	UnitCost    decimal.Decimal `json:"unit_cost"`
	TotalCost   decimal.Decimal `json:"total_cost"`
	Notes       string          `json:"notes"`
}
type ReturnView struct {
	ID            uuid.UUID        `json:"id"`
	ReturnNo      string           `json:"return_no"`
	ReturnDate    time.Time        `json:"return_date"`
	WarehouseID   uuid.UUID        `json:"warehouse_id"`
	WarehouseName string           `json:"warehouse_name"`
	Status        string           `json:"status"`
	TotalCost     decimal.Decimal  `json:"total_cost"`
	InventoryNo   *int64           `json:"inventory_number"`
	Notes         string           `json:"notes"`
	Items         []ReturnItemView `json:"items"`
}

func (f *CostFlow) ListReturns(ctx context.Context, tenantID, orderID uuid.UUID) ([]ReturnView, error) {
	rows, err := f.db.Query(ctx, `SELECT r.id, r.return_no, r.return_date, r.warehouse_id, COALESCE(w.name, ''), r.status, r.total_cost, t.transaction_number, r.notes
	                                FROM material_returns r LEFT JOIN warehouses w ON w.id = r.warehouse_id
	                                LEFT JOIN inventory_transactions t ON t.id = r.inventory_transaction_id
	                               WHERE r.tenant_id = $1 AND r.production_order_id = $2 ORDER BY r.created_at`, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	var out []ReturnView
	idx := map[uuid.UUID]int{}
	for rows.Next() {
		var v ReturnView
		if err := rows.Scan(&v.ID, &v.ReturnNo, &v.ReturnDate, &v.WarehouseID, &v.WarehouseName, &v.Status, &v.TotalCost, &v.InventoryNo, &v.Notes); err != nil {
			rows.Close()
			return nil, err
		}
		v.Items = []ReturnItemView{}
		idx[v.ID] = len(out)
		out = append(out, v)
	}
	rows.Close()
	irows, err := f.db.Query(ctx, `SELECT ri.return_id, ri.id, ri.issue_item_id, m.issue_no, COALESCE(p.code, ''), COALESCE(p.name, ''), ri.quantity, ri.unit_cost, ri.total_cost, ri.notes
	                                 FROM material_return_items ri JOIN material_returns r ON r.id = ri.return_id
	                                 JOIN material_issue_items ii ON ii.id = ri.issue_item_id JOIN material_issues m ON m.id = ii.issue_id
	                                 LEFT JOIN products p ON p.id = ii.product_id
	                                WHERE r.tenant_id = $1 AND r.production_order_id = $2 ORDER BY ri.sort_order`, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var rid uuid.UUID
		var it ReturnItemView
		if err := irows.Scan(&rid, &it.ID, &it.IssueItemID, &it.IssueNo, &it.ProductCode, &it.ProductName, &it.Quantity, &it.UnitCost, &it.TotalCost, &it.Notes); err != nil {
			return nil, err
		}
		if i, ok := idx[rid]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, irows.Err()
}

type ReturnableItem struct {
	Serials     []string        `json:"serials"`
	IssueItemID uuid.UUID       `json:"issue_item_id"`
	IssueNo     string          `json:"issue_no"`
	WarehouseID uuid.UUID       `json:"warehouse_id"`
	ProductCode string          `json:"product_code"`
	ProductName string          `json:"product_name"`
	Issued      decimal.Decimal `json:"issued"`
	Returned    decimal.Decimal `json:"returned"`
	Remaining   decimal.Decimal `json:"remaining"`
	UnitCost    decimal.Decimal `json:"unit_cost"`
}

// Returnable — ردیف‌های حواله‌ی ثبت‌شده‌ی (غیرقدیمی) دستور با مانده‌ی قابل برگشت
func (f *CostFlow) Returnable(ctx context.Context, tenantID, orderID uuid.UUID) ([]ReturnableItem, error) {
	rows, err := f.db.Query(ctx, `SELECT ii.id, m.issue_no, COALESCE(t.warehouse_id, m.warehouse_id), COALESCE(p.code, ''), COALESCE(p.name, ''), ii.quantity,
	        COALESCE((SELECT SUM(ri.quantity) FROM material_return_items ri JOIN material_returns r ON r.id = ri.return_id
	                   WHERE ri.issue_item_id = ii.id AND r.status <> 'cancelled'), 0), ii.unit_cost,ARRAY(SELECT unnest(ii.serials)EXCEPT SELECT unnest(ri.serials)FROM material_return_items ri JOIN material_returns r ON r.id=ri.return_id WHERE ri.issue_item_id=ii.id AND r.status<>'cancelled')
	   FROM material_issue_items ii JOIN material_issues m ON m.id = ii.issue_id LEFT JOIN products p ON p.id = ii.product_id
	   LEFT JOIN inventory_transactions t ON t.id = m.inventory_transaction_id
	  WHERE m.tenant_id = $1 AND m.production_order_id = $2 AND m.status = 'posted' AND NOT m.is_legacy AND ii.inventory_line_id IS NOT NULL
	  ORDER BY m.created_at, ii.sort_order`, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ReturnableItem{}
	for rows.Next() {
		var it ReturnableItem
		if err := rows.Scan(&it.IssueItemID, &it.IssueNo, &it.WarehouseID, &it.ProductCode, &it.ProductName, &it.Issued, &it.Returned, &it.UnitCost, &it.Serials); err != nil {
			return nil, err
		}
		it.Remaining = it.Issued.Sub(it.Returned)
		if it.Remaining.IsPositive() {
			out = append(out, it)
		}
	}
	return out, rows.Err()
}

func (f *CostFlow) DeleteReturn(ctx context.Context, tenantID, returnID uuid.UUID) error {
	tag, err := f.db.Exec(ctx, `DELETE FROM material_returns WHERE tenant_id = $1 AND id = $2 AND status = 'draft'`, tenantID, returnID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return bad("INVALID_STATE", "فقط برگشت پیش‌نویس حذف می‌شود")
	}
	return nil
}

// CostTraceLine — ردیابی: ردیف مصرف/برگشت تولید ← سند و ردیف انبار ← بهای واقعی (Inventory)
type CostTraceLine struct {
	Kind        string          `json:"kind"` // issue | return
	DocumentNo  string          `json:"document_no"`
	DocDate     time.Time       `json:"date"`
	ProductCode string          `json:"product_code"`
	ProductName string          `json:"product_name"`
	Quantity    decimal.Decimal `json:"quantity"`
	UnitCost    decimal.Decimal `json:"unit_cost"`
	TotalCost   decimal.Decimal `json:"total_cost"`
	InventoryID *uuid.UUID      `json:"inventory_transaction_id"`
	InventoryNo *int64          `json:"inventory_number"`
	Legacy      bool            `json:"legacy"`
}
type CostTrace struct {
	CostStatus string          `json:"cost_status"`
	Material   decimal.Decimal `json:"material_cost"`
	Labor      decimal.Decimal `json:"labor_cost"`
	Overhead   decimal.Decimal `json:"overhead_cost"`
	Total      decimal.Decimal `json:"total_cost"`
	Allocated  decimal.Decimal `json:"allocated_cost"`
	InProcess  decimal.Decimal `json:"in_process_cost"`
	Lines      []CostTraceLine `json:"lines"`
}

func (f *CostFlow) Trace(ctx context.Context, tenantID, orderID uuid.UUID) (*CostTrace, error) {
	tx, err := f.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	t := &CostTrace{Lines: []CostTraceLine{}}
	if err := tx.QueryRow(ctx, `SELECT cost_status FROM production_orders WHERE tenant_id = $1 AND id = $2`, tenantID, orderID).Scan(&t.CostStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("NOT_FOUND", "دستور تولید یافت نشد", 404)
		}
		return nil, err
	}
	c, err := loadOrderCost(ctx, tx, orderID)
	if err != nil {
		return nil, err
	}
	t.Material, t.Labor, t.Overhead, t.Total, t.Allocated = c.Material, c.Labor, c.Overhead, c.Total(), c.Allocated
	t.InProcess = c.Total().Sub(c.Allocated)
	rows, err := tx.Query(ctx, `
	  SELECT 'issue', m.issue_no, m.issue_date, COALESCE(p.code, ''), COALESCE(p.name, ''), ii.quantity, ii.unit_cost, ii.total_cost, m.inventory_transaction_id, t.transaction_number, m.is_legacy
	    FROM material_issue_items ii JOIN material_issues m ON m.id = ii.issue_id LEFT JOIN products p ON p.id = ii.product_id
	    LEFT JOIN inventory_transactions t ON t.id = m.inventory_transaction_id
	   WHERE m.tenant_id = $1 AND m.production_order_id = $2 AND m.status = 'posted'
	  UNION ALL
	  SELECT 'return', r.return_no, r.return_date, COALESCE(p.code, ''), COALESCE(p.name, ''), ri.quantity, ri.unit_cost, ri.total_cost, r.inventory_transaction_id, t.transaction_number, FALSE
	    FROM material_return_items ri JOIN material_returns r ON r.id = ri.return_id JOIN material_issue_items ii ON ii.id = ri.issue_item_id
	    LEFT JOIN products p ON p.id = ii.product_id LEFT JOIN inventory_transactions t ON t.id = r.inventory_transaction_id
	   WHERE r.tenant_id = $1 AND r.production_order_id = $2 AND r.status = 'posted'
	  ORDER BY 3, 1`, tenantID, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var l CostTraceLine
		if err := rows.Scan(&l.Kind, &l.DocumentNo, &l.DocDate, &l.ProductCode, &l.ProductName, &l.Quantity, &l.UnitCost, &l.TotalCost, &l.InventoryID, &l.InventoryNo, &l.Legacy); err != nil {
			return nil, err
		}
		t.Lines = append(t.Lines, l)
	}
	return t, rows.Err()
}

// ── باقی‌مانده‌ی نیاز مواد (پرکردن فرم حواله) ────────────────────────────────

type RemainingMaterial struct {
	VariantID   uuid.UUID       `json:"variant_id"`
	ProductID   uuid.UUID       `json:"product_id"`
	ProductCode string          `json:"product_code"`
	ProductName string          `json:"product_name"`
	UnitID      *uuid.UUID      `json:"unit_id"`
	Unit        string          `json:"unit"`
	Required    decimal.Decimal `json:"required"`  // نیاز فرمول × مقدار سفارش (با ضایعات)، به واحد فرمول
	Issued      decimal.Decimal `json:"issued"`    // حواله‌شده (پیش‌نویس و ثبت‌شده، بی‌ابطال) منهای برگشتی، به واحد فرمول
	Remaining   decimal.Decimal `json:"remaining"` // باقی‌مانده (کمینه صفر)
}

// Remaining — نیاز فرمول برای مقدار برنامه‌ریزی‌شده منهای حواله‌شده به‌علاوه‌ی برگشتی؛ مقایسه به واحد اصلی کالا
func (f *CostFlow) Remaining(ctx context.Context, tenantID, orderID uuid.UUID) ([]RemainingMaterial, error) {
	out := []RemainingMaterial{}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := lockOrder(ctx, tx, tenantID, orderID); err != nil {
			return err
		}
		plan, _, _, err := materialPlanInTx(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		issued, err := issuedByVariant(ctx, tx, tenantID, orderID, true)
		if err != nil {
			return err
		}
		for i, p := range plan {
			base := decimal.Max(issued[p.VariantID], decimal.Zero)
			take := decimal.Min(base, p.Quantity.Mul(p.Factor))
			last := true
			for j := i + 1; j < len(plan); j++ {
				if plan[j].VariantID == p.VariantID {
					last = false
					break
				}
			}
			if last {
				take = base
			}
			used := take.Div(p.Factor).Round(4)
			issued[p.VariantID] = base.Sub(take)
			out = append(out, RemainingMaterial{ProductID: p.ProductID, VariantID: p.VariantID, ProductCode: p.Code, ProductName: p.Name, UnitID: p.UnitID, Unit: p.Unit, Required: p.Quantity.Round(4), Issued: used, Remaining: decimal.Max(p.Quantity.Sub(used).Round(4), decimal.Zero)})
		}
		return nil
	})
	return out, err
}

// ── تبدیل اسناد «قدیمی» (پیش از قواعد مالکیت بها) به اسناد انبار ──────────────

type LegacyConvertResult struct {
	Issues   int      `json:"issues"`
	Receipts int      `json:"receipts"`
	Skipped  []string `json:"skipped"` // اسناد دارای سند حسابداری پیشین (تبدیل = ثبت تکراری)
}

// ConvertLegacy — برای حواله/رسیدهای ثبت‌شده‌ی «قدیمی» این دستور که سند حسابداری ندارند، سند انبار با همان تاریخ
// ساخته می‌شود تا موجودی انبار با تولید هم‌خوان شود: حواله با بهای انبار، رسید با همان بهای ثبت‌شده‌اش.
// سندی که سند حسابداری پیشین دارد تبدیل نمی‌شود (ثبت دوباره‌ی اثر مالی) و در Skipped گزارش می‌شود.
func (f *CostFlow) ConvertLegacy(ctx context.Context, tenantID, userID, orderID uuid.UUID) (*LegacyConvertResult, error) {
	res := &LegacyConvertResult{Skipped: []string{}}
	err := f.inTx(ctx, func(tx pgx.Tx) error {
		o, err := lockOrder(ctx, tx, tenantID, orderID)
		if err != nil {
			return err
		}
		type doc struct {
			ID        uuid.UUID
			No        string
			Date      time.Time
			Warehouse *uuid.UUID
			Journal   *uuid.UUID
		}
		load := func(q string) ([]doc, error) {
			rows, err := tx.Query(ctx, q, orderID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var out []doc
			for rows.Next() {
				var d doc
				if err := rows.Scan(&d.ID, &d.No, &d.Date, &d.Warehouse, &d.Journal); err != nil {
					return nil, err
				}
				out = append(out, d)
			}
			return out, rows.Err()
		}
		issues, err := load(`SELECT id, issue_no, issue_date, warehouse_id, journal_entry_id FROM material_issues
		                      WHERE production_order_id = $1 AND status = 'posted' AND is_legacy AND inventory_transaction_id IS NULL ORDER BY issue_date, created_at`)
		if err != nil {
			return err
		}
		outType, err := f.inv.TypeIDInTx(ctx, tx, typeIssueToProd)
		if err != nil {
			return err
		}
		for _, d := range issues {
			if d.Journal != nil {
				res.Skipped = append(res.Skipped, "حواله "+d.No)
				continue
			}
			wh, err := warehouse(d.Warehouse, o.SourceWarehouse, "مبدأ مواد")
			if err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `SELECT i.id, COALESCE(i.variant_id, (SELECT v.id FROM product_variants v WHERE v.product_id = i.product_id ORDER BY v.is_default DESC, v.created_at LIMIT 1)),
			                                   i.unit_id, i.quantity FROM material_issue_items i WHERE i.issue_id = $1 ORDER BY i.sort_order, i.created_at`, d.ID)
			if err != nil {
				return err
			}
			type it struct {
				ID      uuid.UUID
				Variant *uuid.UUID
				Unit    *uuid.UUID
				Qty     decimal.Decimal
			}
			var items []it
			for rows.Next() {
				var x it
				if err := rows.Scan(&x.ID, &x.Variant, &x.Unit, &x.Qty); err != nil {
					rows.Close()
					return err
				}
				items = append(items, x)
			}
			rows.Close()
			in := &invdomain.SaveTransactionInput{TypeID: outType, WarehouseID: wh, DocumentDate: d.Date, FiscalYearID: o.fy(),
				Description: fmt.Sprintf("حواله‌ی مواد %s — دستور تولید %s (اثر انباری سند پیشین)", d.No, o.OrderNo)}
			for _, x := range items {
				if x.Variant == nil {
					return bad("NO_VARIANT", "کالای یکی از ردیف‌های حواله "+d.No+" گونه‌ی انبارپذیر ندارد")
				}
				in.Lines = append(in.Lines, invdomain.TransactionLineInput{VariantID: *x.Variant, UnitID: x.Unit, Quantity: x.Qty})
			}
			invID, r, err := f.inv.PostInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: mfgModule, DocumentID: d.ID, DocumentNumber: d.No}, false)
			if err != nil {
				return err
			}
			lines, err := inventoryLines(ctx, tx, invID)
			if err != nil {
				return err
			}
			for i, x := range items {
				if _, err := tx.Exec(ctx, `UPDATE material_issue_items SET variant_id = $2, unit_cost = $3, total_cost = $4, inventory_line_id = $5 WHERE id = $1`,
					x.ID, *x.Variant, lines[i].UnitCost, lines[i].Total, lines[i].ID); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE material_issues SET is_legacy = FALSE, total_cost = $2, inventory_transaction_id = $3, warehouse_id = $4, updated_at = now() WHERE id = $1`,
				d.ID, r.TotalCost, invID, wh); err != nil {
				return err
			}
			res.Issues++
		}
		receipts, err := load(`SELECT id, receipt_no, receipt_date, warehouse_id, journal_entry_id FROM production_receipts
		                        WHERE production_order_id = $1 AND status = 'posted' AND is_legacy AND inventory_transaction_id IS NULL ORDER BY receipt_date, created_at`)
		if err != nil {
			return err
		}
		inType, err := f.inv.TypeIDInTx(ctx, tx, typeProduction)
		if err != nil {
			return err
		}
		for _, d := range receipts {
			if d.Journal != nil {
				res.Skipped = append(res.Skipped, "رسید "+d.No)
				continue
			}
			wh, err := warehouse(d.Warehouse, o.DestWarehouse, "مقصد محصول")
			if err != nil {
				return err
			}
			var qty, total decimal.Decimal
			if err := tx.QueryRow(ctx, `SELECT quantity, total_cost FROM production_receipts WHERE id = $1`, d.ID).Scan(&qty, &total); err != nil {
				return err
			}
			if !qty.IsPositive() {
				continue
			}
			variant, err := defaultVariant(ctx, tx, o.ProductID)
			if err != nil {
				return err
			}
			in := &invdomain.SaveTransactionInput{TypeID: inType, WarehouseID: wh, DocumentDate: d.Date, FiscalYearID: o.fy(),
				Description: fmt.Sprintf("رسید محصول %s — دستور تولید %s (اثر انباری سند پیشین)", d.No, o.OrderNo),
				Lines:       []invdomain.TransactionLineInput{{VariantID: variant, Quantity: qty, UnitCost: total.Div(qty)}}}
			invID, _, err := f.inv.PostInTx(ctx, tx, tenantID, userID, in, &transactions.SourceRef{Module: mfgModule, DocumentID: d.ID, DocumentNumber: d.No}, false)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE production_receipts SET is_legacy = FALSE, inventory_transaction_id = $2, warehouse_id = $3, updated_at = now() WHERE id = $1`,
				d.ID, invID, wh); err != nil {
				return err
			}
			res.Receipts++
		}
		return refreshOrderCost(ctx, tx, o.ID)
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (f *CostFlow) TrackingInfo(ctx context.Context, tenantID, variantID uuid.UUID, warehouseID *uuid.UUID) (*transactions.TrackingInfo, error) {
	return f.inv.TrackingInfo(ctx, tenantID, variantID, warehouseID)
}

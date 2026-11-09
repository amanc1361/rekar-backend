package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// PurgeRepo — حذف قطعی (hard delete) داده‌های یک شرکت.
// دو حالت:
//   - حذف بر اساس سال مالی: فقط جدول‌های تراکنشیِ دارای fiscal_year_id
//     (سطرها/آیتم‌های فرزند از طریق ON DELETE CASCADE پاک می‌شوند). دیتای پایه
//     (کدینگ، کالا، طرف‌حساب) دست‌نخورده می‌ماند.
//   - reset کامل شرکت: همه‌ی دیتای کسب‌وکار (شامل دیتای پایه و سال‌های مالی)
//     حذف می‌شود ولی خودِ شرکت، مالک، کاربران، نقش‌ها و اشتراک باقی می‌مانند.
//
// همه‌چیز داخل یک تراکنش انجام می‌شود (atomic: یا کامل یا هیچ).
type PurgeRepo struct{ db *pgxpool.Pool }

func NewPurgeRepo(db *pgxpool.Pool) *PurgeRepo { return &PurgeRepo{db: db} }

// purgeTable — یک جدول در ترتیب حذف. fyCol یعنی این جدول ستون fiscal_year_id دارد.
type purgeTable struct {
	name  string
	fyCol bool
}

// domainOrder — ترتیب دامنه‌ها برای reset کامل: دامنه‌های وابسته اول،
// حسابداری (کدینگ) آخر — چون ارجاع‌های زیادی به ledger_accounts از نوع RESTRICT است.
var domainOrder = []string{
	"pos", "sales", "purchases", "moadian",
	"inventory", "manufacturing", "treasury",
	"payroll", "fixed_assets", "accounting", "system",
}

// domainTables — جدول‌های هر دامنه با ترتیب leaf→root (فقط جدول‌های دارای tenant_id).
// جدول‌های فرزند بدون tenant_id (سطرها، آیتم‌ها) عمداً اینجا نیستند: با CASCADE پاک می‌شوند.
var domainTables = map[string][]purgeTable{
	"pos": {
		{"pos_payments", false}, {"pos_sales", false}, {"pos_sessions", false},
		{"pos_cashiers", false}, {"pos_registers", false},
	},
	"sales": {
		{"print_templates", false},
		{"document_custom_values", false}, {"custom_field_defs", false},
		{"document_shares", false},
		{"pos_scale_settings", false},
		{"register_holds", false}, {"register_sales", false}, {"register_shifts", false}, {"cash_registers", false},
		{"store_credit_movements", false}, {"store_credits", false},
		{"coupon_usages", false}, {"sales_document_agents", false},
		{"commissions", false}, {"marketer_attributions", false}, {"visit_logs", false},
		{"sales_payments", true}, {"sales_payment_sequences", true},
		{"sales_document_sequences", true}, {"sales_documents", true},
		{"commission_rules", false}, {"sales_agents", false},
		{"price_list_items", false}, {"price_lists", false}, {"discount_coupons", false},
		{"product_storefront", false}, {"shop_orders", false}, {"customers", false},
		{"shipping_methods", false}, {"storefront_settings", false}, {"sales_settings", false},
	},
	"moadian": {
		{"tax_submissions", false}, {"tax_item_codes", false}, {"tax_unit_codes", false},
		{"tax_moadian_settings_audit", false}, {"tax_moadian_settings", false},
	},
	"inventory": {
		{"stock_count_lines", false}, {"stock_counts", false},
		{"stock_movements", false},
		{"inventory_serials", false}, {"inventory_batches", false},
		{"inventory_documents", true}, {"inv_document_sequences", true},
		{"stock_items", false}, {"product_units", false},
		{"products", false}, {"product_categories", false},
		{"warehouses", false}, {"inventory_settings", false},
	},
	"manufacturing": {
		{"production_receipts", false}, {"production_order_costs", false},
		{"material_issue_items", false}, {"material_issues", false},
		{"production_orders", true}, {"bom_items", false},
		{"bills_of_materials", false}, {"manufacturing_settings", false},
	},
	"treasury": {
		// خزانه‌داری (ترتیب FK): تطبیق ← قبض و چک ← انتقال ← حساب نقدی (پیش از تفصیلی‌ها در حسابداری)
		{"treasury_reconciliation_events", false}, {"treasury_statement_lines", false}, {"treasury_reconciliations", false},
		{"treasury_cheque_events", false}, {"treasury_voucher_lines", false}, {"treasury_cheques", false},
		{"treasury_vouchers", false}, {"treasury_transfers", false}, {"cash_accounts", false},
		// بایگانی ماژول حذف‌شده‌ی «صندوق و بانک» (migration 149) و درگاه‌های پرداخت
		{"legacy_treasury_transactions_archive", true}, {"legacy_bank_transactions_archive", false}, {"legacy_treasury_account_map", false},
		{"payment_transactions", false}, {"payment_gateways", false},
	},
	"payroll": {
		{"pay_slips", false}, {"pay_loans", false}, {"pay_periods", true},
		{"pay_contracts", false}, {"pay_employees", false},
		{"pay_positions", false}, {"pay_departments", false}, {"pay_settings", false},
	},
	"fixed_assets": {
		{"fa_attachments", false}, {"fa_physical_counts", false}, // ردیف‌های شمارش با حذف شمارش (cascade)
		{"fa_transfers", false}, {"fa_depreciation_lines", false}, {"fa_depreciation_runs", true},
		{"fa_asset_events", false}, {"fa_assets", false}, {"fa_custodians", false}, {"fa_locations", false},
		{"fa_categories", false},
	},
	"accounting": {
		{"recurring_entries", false}, {"entry_templates", false},
		{"accounting_audit_log", false},
		{"dimension_budgets", true}, {"account_budgets", true},
		{"account_balances", true}, {"period_locks", true},
		{"journal_sequences", true}, {"posting_rules", false},
		{"exchange_rates", false},
		{"journal_entries", true},
		{"floating_subs", false}, {"floating_sub_groups", false},
		{"dimension_types", false}, {"moen_tafsili_types", false}, {"cost_centers", false}, {"tafsili_accounts", false},
		{"ledger_accounts", false},
		// fiscal_years فقط در reset کامل و در انتها حذف می‌شود (پایین دستی)
	},
	// system — فقط در reset کامل: لاگ‌ها و تنظیمات غیرکسب‌وکاری وابسته به شرکت.
	// جدول‌های پوسته‌ی شرکت (کاربران، نقش‌ها، اشتراک، تنظیمات tenant) عمداً حذف نمی‌شوند.
	"system": {
		{"audit_logs", true}, {"activity_logs", false},
		{"notifications", false}, {"notification_preferences", false},
		{"alert_rules", false}, {"agent_sessions", false}, {"agent_credentials", false},
	},
}

// isKnownDomain — فقط دامنه‌های تعریف‌شده (نه system) از سمت کاربر قابل انتخاب‌اند.
func isKnownDomain(code string) bool {
	if code == "system" {
		return false
	}
	_, ok := domainTables[code]
	return ok
}

// ListFiscalYears — سال‌های مالی یک شرکت به‌همراه تعداد اسناد حسابداری هر سال.
func (r *PurgeRepo) ListFiscalYears(ctx context.Context, tenantID uuid.UUID) ([]domain.FiscalYearItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT fy.id, fy.name, fy.start_date, fy.end_date, fy.status,
		       (SELECT COUNT(*) FROM journal_entries je WHERE je.fiscal_year_id = fy.id) AS entry_count
		FROM fiscal_years fy
		WHERE fy.tenant_id = $1
		ORDER BY fy.start_date DESC`, tenantID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()

	out := []domain.FiscalYearItem{}
	for rows.Next() {
		var it domain.FiscalYearItem
		if err := rows.Scan(&it.ID, &it.Name, &it.StartDate, &it.EndDate, &it.Status, &it.EntryCount); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, it)
	}
	return out, nil
}

// Purge — حذف قطعی داده‌ها در یک تراکنش.
//   - اگر fiscalYearID != nil: فقط جدول‌های دارای fiscal_year_id در دامنه‌های انتخابی
//     برای آن سال حذف می‌شوند (دیتای پایه حفظ می‌شود).
//   - اگر fiscalYearID == nil و fullReset == true: reset کامل (همه‌ی دامنه‌ها + دیتای پایه
//   - سال‌های مالی). آرگومان domains نادیده گرفته می‌شود.
//   - اگر fiscalYearID == nil و fullReset == false: همه‌ی دیتای دامنه‌های انتخابی
//     (شامل دیتای پایه‌ی همان دامنه‌ها) برای همه‌ی سال‌ها.
func (r *PurgeRepo) Purge(
	ctx context.Context,
	tenantID uuid.UUID,
	fiscalYearID *uuid.UUID,
	domains []string,
	fullReset bool,
) (*domain.PurgeResult, error) {
	// تعیین دامنه‌های هدف
	var targets []string
	if fullReset {
		targets = append([]string{}, domainOrder...)
	} else {
		set := map[string]bool{}
		for _, d := range domains {
			if isKnownDomain(d) {
				set[d] = true
			}
		}
		if len(set) == 0 {
			return nil, apperror.New("NO_DOMAIN", "حداقل یک بخش برای حذف انتخاب کنید", 400)
		}
		// ترتیب سراسری را حفظ کن
		for _, d := range domainOrder {
			if set[d] {
				targets = append(targets, d)
			}
		}
	}

	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck — اگر Commit موفق شود بی‌اثر است

	result := &domain.PurgeResult{
		FullReset: fullReset,
		ByTable:   map[string]int64{},
		TotalRows: 0,
	}

	deletedInAccounting := false
	for _, dom := range targets {
		tables := domainTables[dom]
		for _, t := range tables {
			// در حالت سال‌مالی فقط جدول‌های دارای ستون fiscal_year_id
			if fiscalYearID != nil && !t.fyCol {
				continue
			}
			// قبل از حذف اسناد حسابداری، aggregationها را پاک کن (source_entry_id RESTRICT است)
			if t.name == "journal_entries" {
				if err := r.deleteJournalAggregations(ctx, tx, tenantID, fiscalYearID); err != nil {
					return nil, err
				}
			}
			n, derr := r.delTable(ctx, tx, t.name, tenantID, fiscalYearID)
			if derr != nil {
				return nil, apperror.New("PURGE_FAILED",
					fmt.Sprintf("خطا در حذف جدول %s: %v", t.name, derr), 500)
			}
			if n > 0 {
				result.ByTable[t.name] += n
				result.TotalRows += n
			}
			if dom == "accounting" {
				deletedInAccounting = true
			}
		}
	}

	// در reset کامل، سال‌های مالی هم در انتها حذف می‌شوند.
	if fullReset && fiscalYearID == nil && deletedInAccounting {
		n, derr := r.delTable(ctx, tx, "fiscal_years", tenantID, nil)
		if derr != nil {
			return nil, apperror.New("PURGE_FAILED",
				fmt.Sprintf("خطا در حذف سال‌های مالی: %v", derr), 500)
		}
		if n > 0 {
			result.ByTable["fiscal_years"] += n
			result.TotalRows += n
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return result, nil
}

// delTable — یک جدول را حذف می‌کند. اگر جدول وجود نداشته باشد (to_regclass NULL)
// بی‌سروصدا رد می‌شود. نام جدول از allowlist داخلی می‌آید، نه ورودی کاربر → امن.
func (r *PurgeRepo) delTable(
	ctx context.Context, tx pgx.Tx, table string, tenantID uuid.UUID, fyID *uuid.UUID,
) (int64, error) {
	// وجود جدول را چک کن تا حذفِ جدولِ ناموجود کل تراکنش را نشکند
	var reg *string
	if err := tx.QueryRow(ctx, `SELECT to_regclass($1)::text`, "public."+table).Scan(&reg); err != nil {
		return 0, err
	}
	if reg == nil {
		return 0, nil // جدول وجود ندارد — رد شو
	}

	if fyID != nil {
		q := fmt.Sprintf(`DELETE FROM %s WHERE tenant_id = $1 AND fiscal_year_id = $2`, table)
		tag, err := tx.Exec(ctx, q, tenantID, *fyID)
		if err != nil {
			return 0, err
		}
		return tag.RowsAffected(), nil
	}
	q := fmt.Sprintf(`DELETE FROM %s WHERE tenant_id = $1`, table)
	tag, err := tx.Exec(ctx, q, tenantID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// deleteJournalAggregations — ردیف‌های journal_aggregations مرتبط با اسناد این شرکت/سال را
// حذف می‌کند. این جدول tenant_id ندارد و source_entry_id آن ON DELETE RESTRICT است، پس
// باید پیش از حذف journal_entries به‌صورت دستی پاک شود.
func (r *PurgeRepo) deleteJournalAggregations(
	ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, fyID *uuid.UUID,
) error {
	var reg *string
	if err := tx.QueryRow(ctx, `SELECT to_regclass('public.journal_aggregations')::text`).Scan(&reg); err != nil {
		return err
	}
	if reg == nil {
		return nil
	}
	var err error
	if fyID != nil {
		_, err = tx.Exec(ctx, `
			DELETE FROM journal_aggregations
			WHERE aggregate_entry_id IN (SELECT id FROM journal_entries WHERE tenant_id=$1 AND fiscal_year_id=$2)
			   OR source_entry_id   IN (SELECT id FROM journal_entries WHERE tenant_id=$1 AND fiscal_year_id=$2)`,
			tenantID, *fyID)
	} else {
		_, err = tx.Exec(ctx, `
			DELETE FROM journal_aggregations
			WHERE aggregate_entry_id IN (SELECT id FROM journal_entries WHERE tenant_id=$1)
			   OR source_entry_id   IN (SELECT id FROM journal_entries WHERE tenant_id=$1)`,
			tenantID)
	}
	if err != nil {
		return apperror.New("PURGE_FAILED", "خطا در حذف تجمیع اسناد: "+err.Error(), 500)
	}
	return nil
}

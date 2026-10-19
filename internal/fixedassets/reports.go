package fixedassets

// گزارش‌های دارایی ثابت — قالب خروجی یکسان (ستون‌ها، ردیف‌ها، جمع‌ها، صفحه‌بندی سمت سرور) تا رابط با یک صفحه‌ی مشترک
// نمایش، چاپ و خروجی بگیرد. مبالغ «تا تاریخ» از جمع رویدادهای مالی تا آن تاریخ (تاریخچه منبع است، نه مقادیر جاری)؛
// یک پرس‌وجو برای هر گزارش (بدون N+1)، جمع‌ها با تابع پنجره‌ای در همان پرس‌وجو.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Column struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"` // text | money | number | date | status
}

type Report struct {
	Name     string           `json:"name"`
	Title    string           `json:"title"`
	Subtitle string           `json:"subtitle,omitempty"`
	Columns  []Column         `json:"columns"`
	Rows     []map[string]any `json:"rows"`
	Totals   map[string]any   `json:"totals,omitempty"`
	Total    int64            `json:"total"`
}

type ReportFilter struct {
	From, To, AsOf                                             *time.Time
	CategoryID, LocationID, CustodianID, CostCenterID, AssetID *uuid.UUID
	Status                                                     string
	Limit, Offset                                              int
}

type ReportInfo struct {
	Name    string   `json:"name"`
	Title   string   `json:"title"`
	Group   string   `json:"group"`
	Filters []string `json:"filters"` // as_of | range | category | location | custodian | cost_center | asset | status
}

// ReportCatalog — فهرست گزارش‌ها برای منوی «گزارش‌های دارایی ثابت»
var ReportCatalog = []ReportInfo{
	{"register", "فهرست و دفتر دارایی‌های ثابت (ارزش دفتری)", "دارایی‌ها", []string{"as_of", "category", "location", "custodian", "cost_center", "status"}},
	{"by_category", "دارایی‌ها به تفکیک گروه", "دارایی‌ها", []string{"as_of"}},
	{"by_location", "دارایی‌ها به تفکیک محل استقرار", "دارایی‌ها", []string{"as_of", "category"}},
	{"by_custodian", "دارایی‌ها به تفکیک تحویل‌گیرنده", "دارایی‌ها", []string{"as_of", "category"}},
	{"by_cost_center", "دارایی‌ها به تفکیک مرکز هزینه", "دارایی‌ها", []string{"as_of", "category"}},
	{"fully_depreciated", "دارایی‌های کاملاً مستهلک‌شده", "دارایی‌ها", []string{"category", "location"}},
	{"cip", "دارایی‌های در جریان تکمیل", "دارایی‌ها", []string{"category"}},
	{"acquisitions", "صورت خرید و تحصیل دارایی‌ها", "عملیات", []string{"range", "category"}},
	{"improvements", "افزایش بها و مخارج سرمایه‌ای", "عملیات", []string{"range", "category", "asset"}},
	{"transfers", "انتقال دارایی‌ها", "عملیات", []string{"range", "category", "asset"}},
	{"revaluations", "تجدید ارزیابی", "عملیات", []string{"range", "category"}},
	{"impairments", "کاهش ارزش", "عملیات", []string{"range", "category"}},
	{"sales", "فروش دارایی‌ها", "واگذاری", []string{"range", "category"}},
	{"disposals", "اسقاط و خروج دارایی‌ها", "واگذاری", []string{"range", "category"}},
	{"gain_loss", "سود و زیان فروش و واگذاری", "واگذاری", []string{"range", "category"}},
	{"depreciation_period", "استهلاک دوره", "استهلاک", []string{"range", "category", "location", "cost_center", "asset"}},
	{"asset_depreciation", "استهلاک هر دارایی", "استهلاک", []string{"asset"}},
	{"accumulated_depreciation", "استهلاک انباشته", "استهلاک", []string{"as_of", "category", "location", "cost_center"}},
	{"count_variances", "مغایرت شمارش فیزیکی اموال", "کنترل", []string{"range", "location"}},
	{"reconciliation", "تطبیق با حسابداری", "کنترل", []string{"as_of", "range"}},
}

func catalogEntry(name string) *ReportInfo {
	for i := range ReportCatalog {
		if ReportCatalog[i].Name == name {
			return &ReportCatalog[i]
		}
	}
	return nil
}

// ── اجرای عمومی ──

type sqlBuilder struct {
	args  []any
	where []string
}

func (b *sqlBuilder) arg(v any) string {
	b.args = append(b.args, v)
	return fmt.Sprintf("$%d", len(b.args))
}
func (b *sqlBuilder) and(cond string) { b.where = append(b.where, cond) }
func (b *sqlBuilder) cond() string {
	if len(b.where) == 0 {
		return ""
	}
	return " AND " + strings.Join(b.where, " AND ")
}

// assetFilters — فیلترهای مشترک روی fa_assets a
func (b *sqlBuilder) assetFilters(f ReportFilter) {
	if f.CategoryID != nil {
		b.and("a.category_id = " + b.arg(*f.CategoryID))
	}
	if f.LocationID != nil {
		b.and("a.location_id = " + b.arg(*f.LocationID))
	}
	if f.CustodianID != nil {
		b.and("a.custodian_id = " + b.arg(*f.CustodianID))
	}
	if f.CostCenterID != nil {
		b.and("a.cost_center_detail_id = " + b.arg(*f.CostCenterID))
	}
	if f.AssetID != nil {
		b.and("a.id = " + b.arg(*f.AssetID))
	}
}

// run — اجرای پرس‌وجو؛ ستون‌های _total و _sum_<key> (پنجره‌ای) به جمع‌ها می‌روند
func (s *Service) run(ctx context.Context, rep *Report, sql string, args []any) (*Report, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	rep.Rows = []map[string]any{}
	rep.Totals = map[string]any{}
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		row := map[string]any{}
		for i, fd := range fields {
			name := string(fd.Name)
			v := normalizeValue(vals[i])
			switch {
			case name == "_total":
				if n, ok := v.(int64); ok {
					rep.Total = n
				}
			case strings.HasPrefix(name, "_sum_"):
				rep.Totals[strings.TrimPrefix(name, "_sum_")] = v
			default:
				row[name] = v
			}
		}
		rep.Rows = append(rep.Rows, row)
	}
	if rep.Total == 0 {
		rep.Total = int64(len(rep.Rows))
	}
	return rep, rows.Err()
}

func normalizeValue(v any) any {
	switch x := v.(type) {
	case [16]byte:
		return uuid.UUID(x).String()
	case time.Time:
		return x.Format("2006-01-02")
	case pgtype.Numeric: // مبالغ دقیق (بدون اعشار شناور)
		if !x.Valid || x.Int == nil {
			return nil
		}
		return decimal.NewFromBigInt(x.Int, x.Exp)
	}
	return v
}

func pageSQL(b *sqlBuilder, f ReportFilter) string {
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 100
	}
	return fmt.Sprintf(" LIMIT %s OFFSET %s", b.arg(f.Limit), b.arg(f.Offset))
}

func defaultAsOf(f ReportFilter) time.Time {
	if f.AsOf != nil {
		return dateOnly(*f.AsOf)
	}
	return dateOnly(time.Now())
}

func rangeOf(f ReportFilter) (time.Time, time.Time, error) {
	if f.From == nil || f.To == nil || f.To.Before(*f.From) {
		return time.Time{}, time.Time{}, bad("INVALID_RANGE", "بازه‌ی تاریخ گزارش الزامی است")
	}
	return dateOnly(*f.From), dateOnly(*f.To), nil
}

// RunReport — گزارش نام‌دار
func (s *Service) RunReport(ctx context.Context, tenantID uuid.UUID, name string, f ReportFilter) (*Report, error) {
	info := catalogEntry(name)
	if info == nil {
		return nil, notFound("گزارش")
	}
	rep := &Report{Name: name, Title: info.Title}
	switch name {
	case "register", "accumulated_depreciation":
		return s.register(ctx, tenantID, rep, f)
	case "fully_depreciated":
		f.Status = string(StatusFullyDepreciated)
		return s.register(ctx, tenantID, rep, f)
	case "cip":
		f.Status = string(StatusCIP)
		return s.register(ctx, tenantID, rep, f)
	case "by_category":
		return s.grouped(ctx, tenantID, rep, f, "c.name", "گروه")
	case "by_location":
		return s.grouped(ctx, tenantID, rep, f, "COALESCE(l.name, 'بدون محل')", "محل استقرار")
	case "by_custodian":
		return s.grouped(ctx, tenantID, rep, f, "COALESCE(cu.name, 'بدون تحویل‌گیرنده')", "تحویل‌گیرنده")
	case "by_cost_center":
		return s.grouped(ctx, tenantID, rep, f, "COALESCE(cc.name, 'بدون مرکز هزینه')", "مرکز هزینه")
	case "acquisitions":
		return s.events(ctx, tenantID, rep, f, []string{"acquisition", "opening"})
	case "improvements":
		return s.events(ctx, tenantID, rep, f, []string{"improvement", "cip_cost", "capitalization"})
	case "revaluations":
		return s.events(ctx, tenantID, rep, f, []string{"revaluation"})
	case "impairments":
		return s.events(ctx, tenantID, rep, f, []string{"impairment"})
	case "sales":
		return s.disposals(ctx, tenantID, rep, f, []string{"sale"})
	case "disposals":
		return s.disposals(ctx, tenantID, rep, f, []string{"disposal"})
	case "gain_loss":
		return s.disposals(ctx, tenantID, rep, f, []string{"sale", "disposal"})
	case "transfers":
		return s.transfers(ctx, tenantID, rep, f)
	case "depreciation_period":
		return s.depreciationPeriod(ctx, tenantID, rep, f)
	case "asset_depreciation":
		return s.assetDepreciation(ctx, tenantID, rep, f)
	case "count_variances":
		return s.countVariances(ctx, tenantID, rep, f)
	case "reconciliation":
		return s.reconciliation(ctx, tenantID, rep, f)
	}
	return nil, notFound("گزارش")
}

const valueColumns = `ev.cost AS cost, ev.accdep AS accumulated_depreciation, ev.imp AS impairment, ev.cost - ev.accdep - ev.imp AS net_book_value`

// evAsOf — جمع رویدادهای هر دارایی تا تاریخ
func evAsOf(b *sqlBuilder, tenantID uuid.UUID, asOf time.Time) string {
	return `WITH ev AS (SELECT asset_id, SUM(cost_delta) AS cost, SUM(acc_dep_delta) AS accdep, SUM(impairment_delta) AS imp, SUM(surplus_delta) AS surplus
	          FROM fa_asset_events WHERE tenant_id = ` + b.arg(tenantID) + ` AND event_date <= ` + b.arg(asOf) + ` GROUP BY asset_id)`
}

const assetJoins = ` JOIN fa_categories c ON c.id = a.category_id
	LEFT JOIN fa_locations l ON l.id = a.location_id LEFT JOIN fa_custodians cu ON cu.id = a.custodian_id
	LEFT JOIN tafsili_accounts cc ON cc.id = a.cost_center_detail_id LEFT JOIN tafsili_accounts sp ON sp.id = a.supplier_detail_id`

func (s *Service) register(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter) (*Report, error) {
	b := &sqlBuilder{}
	asOf := defaultAsOf(f)
	rep.Subtitle = "تا تاریخ " + asOf.Format("2006-01-02")
	with := evAsOf(b, tenantID, asOf)
	b.and("a.tenant_id = $1")
	b.and("NOT (a.disposed_at IS NOT NULL AND a.disposed_at <= $2)")
	b.assetFilters(f)
	if f.Status != "" {
		b.and("a.status = " + b.arg(f.Status))
	}
	rep.Columns = []Column{{"asset_code", "کد", "text"}, {"asset_tag", "پلاک", "text"}, {"title", "عنوان", "text"}, {"category", "گروه", "text"},
		{"location", "محل", "text"}, {"custodian", "تحویل‌گیرنده", "text"}, {"status", "وضعیت", "status"}, {"acquisition_date", "تاریخ تحصیل", "date"},
		{"in_service_date", "تاریخ بهره‌برداری", "date"}, {"useful_life_months", "عمر (ماه)", "number"}, {"cost", "بهای دفتری", "money"},
		{"accumulated_depreciation", "استهلاک انباشته", "money"}, {"impairment", "کاهش ارزش", "money"}, {"net_book_value", "ارزش دفتری", "money"}}
	sql := with + ` SELECT a.id AS asset_id, a.asset_code, COALESCE(a.asset_tag, '') AS asset_tag, a.title, c.name AS category, COALESCE(l.name, '') AS location,
	        COALESCE(cu.name, '') AS custodian, a.status, a.acquisition_date, a.in_service_date, a.useful_life_months, ` + valueColumns + `,
	        count(*) OVER () AS _total, SUM(ev.cost) OVER () AS _sum_cost, SUM(ev.accdep) OVER () AS _sum_accumulated_depreciation,
	        SUM(ev.imp) OVER () AS _sum_impairment, SUM(ev.cost - ev.accdep - ev.imp) OVER () AS _sum_net_book_value
	   FROM fa_assets a JOIN ev ON ev.asset_id = a.id` + assetJoins + ` WHERE TRUE` + b.cond() + ` ORDER BY a.asset_code` + pageSQL(b, f)
	return s.run(ctx, rep, sql, b.args)
}

func (s *Service) grouped(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter, dim, title string) (*Report, error) {
	b := &sqlBuilder{}
	asOf := defaultAsOf(f)
	rep.Subtitle = "تا تاریخ " + asOf.Format("2006-01-02")
	with := evAsOf(b, tenantID, asOf)
	b.and("a.tenant_id = $1")
	b.and("NOT (a.disposed_at IS NOT NULL AND a.disposed_at <= $2)")
	b.assetFilters(f)
	rep.Columns = []Column{{"group_name", title, "text"}, {"asset_count", "تعداد", "number"}, {"cost", "بهای دفتری", "money"},
		{"accumulated_depreciation", "استهلاک انباشته", "money"}, {"impairment", "کاهش ارزش", "money"}, {"net_book_value", "ارزش دفتری", "money"}}
	sql := with + ` SELECT ` + dim + ` AS group_name, count(*) AS asset_count, SUM(ev.cost) AS cost, SUM(ev.accdep) AS accumulated_depreciation,
	        SUM(ev.imp) AS impairment, SUM(ev.cost - ev.accdep - ev.imp) AS net_book_value,
	        SUM(count(*)) OVER () AS _sum_asset_count, SUM(SUM(ev.cost)) OVER () AS _sum_cost, SUM(SUM(ev.accdep)) OVER () AS _sum_accumulated_depreciation,
	        SUM(SUM(ev.imp)) OVER () AS _sum_impairment, SUM(SUM(ev.cost - ev.accdep - ev.imp)) OVER () AS _sum_net_book_value
	   FROM fa_assets a JOIN ev ON ev.asset_id = a.id` + assetJoins + ` WHERE TRUE` + b.cond() + ` GROUP BY 1 ORDER BY 1`
	return s.run(ctx, rep, sql, b.args)
}

var eventTitles = `CASE e.event_type WHEN 'acquisition' THEN 'تحصیل' WHEN 'opening' THEN 'افتتاحیه' WHEN 'improvement' THEN 'افزایش بها'
	WHEN 'cip_cost' THEN 'مخارج در جریان تکمیل' WHEN 'capitalization' THEN 'سرمایه‌ای شدن' WHEN 'revaluation' THEN 'تجدید ارزیابی'
	WHEN 'impairment' THEN 'کاهش ارزش' WHEN 'sale' THEN 'فروش' WHEN 'disposal' THEN 'اسقاط/خروج' ELSE e.event_type END`

func (s *Service) events(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter, types []string) (*Report, error) {
	from, to, err := rangeOf(f)
	if err != nil {
		return nil, err
	}
	b := &sqlBuilder{}
	b.and("e.tenant_id = " + b.arg(tenantID))
	b.and("e.event_date BETWEEN " + b.arg(from) + " AND " + b.arg(to))
	b.and("e.event_type = ANY(" + b.arg(types) + ")")
	b.assetFilters(f)
	rep.Columns = []Column{{"event_date", "تاریخ", "date"}, {"event", "عملیات", "text"}, {"asset_code", "کد", "text"}, {"title", "دارایی", "text"},
		{"category", "گروه", "text"}, {"counterparty", "طرف حساب", "text"}, {"reference_no", "شماره مرجع", "text"}, {"amount", "مبلغ", "money"},
		{"vat_amount", "ارزش افزوده", "money"}, {"book_value_after", "ارزش دفتری پس از عملیات", "money"}, {"reason", "دلیل/شرح", "text"},
		{"document_number", "شماره سند", "number"}}
	sql := `SELECT e.event_date, ` + eventTitles + ` AS event, a.id AS asset_id, a.asset_code, a.title, c.name AS category, COALESCE(t.name, '') AS counterparty,
	        COALESCE(e.reference_no, '') AS reference_no, CASE WHEN e.event_type = 'impairment' THEN e.impairment_delta ELSE e.cost_delta END AS amount,
	        e.vat_amount, e.book_value_after, COALESCE(e.reason, e.description, '') AS reason, j.document_number,
	        count(*) OVER () AS _total, SUM(CASE WHEN e.event_type = 'impairment' THEN e.impairment_delta ELSE e.cost_delta END) OVER () AS _sum_amount,
	        SUM(e.vat_amount) OVER () AS _sum_vat_amount
	   FROM fa_asset_events e JOIN fa_assets a ON a.id = e.asset_id JOIN fa_categories c ON c.id = a.category_id
	   LEFT JOIN tafsili_accounts t ON t.id = e.counterparty_detail_id LEFT JOIN journal_entries j ON j.id = e.journal_entry_id
	  WHERE TRUE` + b.cond() + ` ORDER BY e.event_date, a.asset_code` + pageSQL(b, f)
	return s.run(ctx, rep, sql, b.args)
}

func (s *Service) disposals(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter, types []string) (*Report, error) {
	from, to, err := rangeOf(f)
	if err != nil {
		return nil, err
	}
	b := &sqlBuilder{}
	b.and("e.tenant_id = " + b.arg(tenantID))
	b.and("e.event_date BETWEEN " + b.arg(from) + " AND " + b.arg(to))
	b.and("e.event_type = ANY(" + b.arg(types) + ")")
	b.assetFilters(f)
	rep.Columns = []Column{{"event_date", "تاریخ واگذاری", "date"}, {"event", "نوع", "text"}, {"asset_code", "کد", "text"}, {"title", "دارایی", "text"},
		{"category", "گروه", "text"}, {"original_cost", "بهای دفتری", "money"}, {"accumulated_depreciation", "استهلاک انباشته", "money"},
		{"impairment", "کاهش ارزش", "money"}, {"net_book_value", "ارزش دفتری", "money"}, {"proceeds", "مبلغ واگذاری", "money"},
		{"gain_loss", "سود (زیان)", "money"}, {"counterparty", "خریدار/طرف حساب", "text"}, {"reason", "دلیل", "text"}, {"document_number", "شماره سند", "number"}}
	sql := `SELECT e.event_date, ` + eventTitles + ` AS event, a.id AS asset_id, a.asset_code, a.title, c.name AS category,
	        -e.cost_delta AS original_cost, -e.acc_dep_delta AS accumulated_depreciation, -e.impairment_delta AS impairment,
	        -(e.cost_delta - e.acc_dep_delta - e.impairment_delta) AS net_book_value, e.proceeds, e.gain_loss, COALESCE(t.name, '') AS counterparty,
	        COALESCE(e.reason, '') AS reason, j.document_number,
	        count(*) OVER () AS _total, SUM(-e.cost_delta) OVER () AS _sum_original_cost, SUM(-e.acc_dep_delta) OVER () AS _sum_accumulated_depreciation,
	        SUM(-e.impairment_delta) OVER () AS _sum_impairment, SUM(-(e.cost_delta - e.acc_dep_delta - e.impairment_delta)) OVER () AS _sum_net_book_value,
	        SUM(e.proceeds) OVER () AS _sum_proceeds, SUM(e.gain_loss) OVER () AS _sum_gain_loss
	   FROM fa_asset_events e JOIN fa_assets a ON a.id = e.asset_id JOIN fa_categories c ON c.id = a.category_id
	   LEFT JOIN tafsili_accounts t ON t.id = e.counterparty_detail_id LEFT JOIN journal_entries j ON j.id = e.journal_entry_id
	  WHERE TRUE` + b.cond() + ` ORDER BY e.event_date, a.asset_code` + pageSQL(b, f)
	return s.run(ctx, rep, sql, b.args)
}

func (s *Service) transfers(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter) (*Report, error) {
	from, to, err := rangeOf(f)
	if err != nil {
		return nil, err
	}
	b := &sqlBuilder{}
	b.and("t.tenant_id = " + b.arg(tenantID))
	b.and("t.transfer_date BETWEEN " + b.arg(from) + " AND " + b.arg(to))
	b.assetFilters(f)
	rep.Columns = []Column{{"transfer_date", "تاریخ", "date"}, {"asset_code", "کد", "text"}, {"title", "دارایی", "text"}, {"from_location", "از محل", "text"},
		{"to_location", "به محل", "text"}, {"from_custodian", "از تحویل‌گیرنده", "text"}, {"to_custodian", "به تحویل‌گیرنده", "text"},
		{"from_cost_center", "از مرکز هزینه", "text"}, {"to_cost_center", "به مرکز هزینه", "text"}, {"reason", "دلیل", "text"}}
	sql := `SELECT t.transfer_date, a.id AS asset_id, a.asset_code, a.title, COALESCE(fl.name, '') AS from_location, COALESCE(tl.name, '') AS to_location,
	        COALESCE(fc.name, '') AS from_custodian, COALESCE(tc.name, '') AS to_custodian, COALESCE(fcc.name, '') AS from_cost_center,
	        COALESCE(tcc.name, '') AS to_cost_center, COALESCE(t.reason, '') AS reason, count(*) OVER () AS _total
	   FROM fa_transfers t JOIN fa_assets a ON a.id = t.asset_id
	   LEFT JOIN fa_locations fl ON fl.id = t.from_location_id LEFT JOIN fa_locations tl ON tl.id = t.to_location_id
	   LEFT JOIN fa_custodians fc ON fc.id = t.from_custodian_id LEFT JOIN fa_custodians tc ON tc.id = t.to_custodian_id
	   LEFT JOIN tafsili_accounts fcc ON fcc.id = t.from_cost_center_detail_id LEFT JOIN tafsili_accounts tcc ON tcc.id = t.to_cost_center_detail_id
	  WHERE TRUE` + b.cond() + ` ORDER BY t.transfer_date, a.asset_code` + pageSQL(b, f)
	return s.run(ctx, rep, sql, b.args)
}

func (s *Service) depreciationPeriod(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter) (*Report, error) {
	from, to, err := rangeOf(f)
	if err != nil {
		return nil, err
	}
	b := &sqlBuilder{}
	tn, pf, pt := b.arg(tenantID), b.arg(from), b.arg(to)
	b.and("a.tenant_id = " + tn)
	b.assetFilters(f)
	rep.Subtitle = "از " + from.Format("2006-01-02") + " تا " + to.Format("2006-01-02")
	rep.Columns = []Column{{"asset_code", "کد", "text"}, {"title", "دارایی", "text"}, {"category", "گروه", "text"}, {"cost_center", "مرکز هزینه", "text"},
		{"opening_book_value", "ارزش ابتدای دوره", "money"}, {"period_depreciation", "استهلاک دوره", "money"},
		{"accumulated_depreciation", "استهلاک انباشته پایان دوره", "money"}, {"closing_book_value", "ارزش پایان دوره", "money"}}
	sql := `WITH dl AS (SELECT asset_id, SUM(amount) AS amount FROM fa_depreciation_lines WHERE tenant_id = ` + tn + ` AND is_active
	                     AND period_to BETWEEN ` + pf + ` AND ` + pt + ` GROUP BY asset_id),
	        op AS (SELECT asset_id, SUM(cost_delta - acc_dep_delta - impairment_delta) AS nbv FROM fa_asset_events
	                WHERE tenant_id = ` + tn + ` AND event_date < ` + pf + ` GROUP BY asset_id),
	        cl AS (SELECT asset_id, SUM(acc_dep_delta) AS accdep, SUM(cost_delta - acc_dep_delta - impairment_delta) AS nbv FROM fa_asset_events
	                WHERE tenant_id = ` + tn + ` AND event_date <= ` + pt + ` GROUP BY asset_id)
	 SELECT a.id AS asset_id, a.asset_code, a.title, c.name AS category, COALESCE(cc.name, '') AS cost_center, COALESCE(op.nbv, 0) AS opening_book_value,
	        dl.amount AS period_depreciation, COALESCE(cl.accdep, 0) AS accumulated_depreciation, COALESCE(cl.nbv, 0) AS closing_book_value,
	        count(*) OVER () AS _total, SUM(COALESCE(op.nbv, 0)) OVER () AS _sum_opening_book_value, SUM(dl.amount) OVER () AS _sum_period_depreciation,
	        SUM(COALESCE(cl.accdep, 0)) OVER () AS _sum_accumulated_depreciation, SUM(COALESCE(cl.nbv, 0)) OVER () AS _sum_closing_book_value
	   FROM fa_assets a JOIN dl ON dl.asset_id = a.id LEFT JOIN op ON op.asset_id = a.id LEFT JOIN cl ON cl.asset_id = a.id` + assetJoins +
		` WHERE TRUE` + b.cond() + ` ORDER BY a.asset_code` + pageSQL(b, f)
	return s.run(ctx, rep, sql, b.args)
}

func (s *Service) assetDepreciation(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter) (*Report, error) {
	if f.AssetID == nil {
		return nil, bad("ASSET_REQUIRED", "دارایی را انتخاب کنید")
	}
	b := &sqlBuilder{}
	rep.Columns = []Column{{"run_no", "شماره اجرا", "text"}, {"period_from", "از", "date"}, {"period_to", "تا", "date"},
		{"opening_book_value", "ارزش ابتدا", "money"}, {"amount", "استهلاک", "money"}, {"accumulated_after", "استهلاک انباشته", "money"},
		{"closing_book_value", "ارزش پایان", "money"}, {"document_number", "شماره سند", "number"}}
	sql := `SELECT r.run_no, l.period_from, l.period_to, l.opening_book_value, l.amount, l.accumulated_after, l.closing_book_value, j.document_number,
	        count(*) OVER () AS _total, SUM(l.amount) OVER () AS _sum_amount
	   FROM fa_depreciation_lines l JOIN fa_depreciation_runs r ON r.id = l.run_id LEFT JOIN journal_entries j ON j.id = r.journal_entry_id
	  WHERE l.tenant_id = ` + b.arg(tenantID) + ` AND l.asset_id = ` + b.arg(*f.AssetID) + ` AND l.is_active ORDER BY l.period_to` + pageSQL(b, f)
	return s.run(ctx, rep, sql, b.args)
}

func (s *Service) countVariances(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter) (*Report, error) {
	from, to, err := rangeOf(f)
	if err != nil {
		return nil, err
	}
	b := &sqlBuilder{}
	b.and("pc.tenant_id = " + b.arg(tenantID))
	b.and("pc.count_date BETWEEN " + b.arg(from) + " AND " + b.arg(to))
	b.and("x.result IN ('missing', 'moved', 'damaged')")
	if f.LocationID != nil {
		b.and("x.expected_location_id = " + b.arg(*f.LocationID))
	}
	rep.Columns = []Column{{"count_no", "شماره شمارش", "text"}, {"count_date", "تاریخ", "date"}, {"asset_code", "کد", "text"}, {"asset_tag", "پلاک", "text"},
		{"title", "دارایی", "text"}, {"expected_location", "محل مورد انتظار", "text"}, {"result", "نتیجه", "status"}, {"found_location", "محل یافت‌شده", "text"},
		{"note", "توضیح", "text"}}
	sql := `SELECT pc.count_no, pc.count_date, a.id AS asset_id, a.asset_code, COALESCE(a.asset_tag, '') AS asset_tag, a.title,
	        COALESCE(el.name, '') AS expected_location, x.result, COALESCE(fl.name, '') AS found_location, COALESCE(x.note, '') AS note, count(*) OVER () AS _total
	   FROM fa_physical_count_lines x JOIN fa_physical_counts pc ON pc.id = x.count_id JOIN fa_assets a ON a.id = x.asset_id
	   LEFT JOIN fa_locations el ON el.id = x.expected_location_id LEFT JOIN fa_locations fl ON fl.id = x.found_location_id
	  WHERE TRUE` + b.cond() + ` ORDER BY pc.count_date DESC, a.asset_code` + pageSQL(b, f)
	return s.run(ctx, rep, sql, b.args)
}

// reconciliation — گزارش کنترلی: مانده‌های این ماژول در برابر مانده‌ی معین‌های پیش‌فرض دارایی در حسابداری به تفکیک تفصیلی گروه
// (فقط مقایسه؛ منبع حقیقت هر دو طرف تغییر نمی‌کند). اگر شرکت سرفصل ردیف‌های قالب را تغییر داده باشد، اختلاف نشان داده می‌شود.
func (s *Service) reconciliation(ctx context.Context, tenantID uuid.UUID, rep *Report, f ReportFilter) (*Report, error) {
	asOf := defaultAsOf(f)
	rep.Subtitle = "تا تاریخ " + asOf.Format("2006-01-02") + " — معین‌های ۲۰۱۰۱ (بها)، ۲۰۱۰۳ (در جریان تکمیل)، ۲۰۱۰۲ (استهلاک انباشته)، ۲۰۱۰۴ (کاهش ارزش)"
	rep.Columns = []Column{{"category", "گروه", "text"}, {"fa_cost", "بها (دارایی)", "money"}, {"gl_cost", "بها (دفاتر)", "money"}, {"diff_cost", "اختلاف بها", "money"},
		{"fa_cip", "در جریان تکمیل (دارایی)", "money"}, {"gl_cip", "در جریان تکمیل (دفاتر)", "money"}, {"diff_cip", "اختلاف", "money"},
		{"fa_accdep", "استهلاک انباشته (دارایی)", "money"}, {"gl_accdep", "استهلاک انباشته (دفاتر)", "money"}, {"diff_accdep", "اختلاف", "money"},
		{"fa_imp", "کاهش ارزش (دارایی)", "money"}, {"gl_imp", "کاهش ارزش (دفاتر)", "money"}, {"diff_imp", "اختلاف", "money"}}
	sql := `WITH cipnow AS (
	          SELECT a.id FROM fa_assets a WHERE a.tenant_id = $1 AND a.status <> 'draft'
	             AND ((a.in_service_date IS NULL) OR EXISTS (SELECT 1 FROM fa_asset_events e WHERE e.asset_id = a.id AND e.event_type = 'capitalization' AND e.event_date > $2))),
	        fa AS (
	          SELECT a.category_id, SUM(e.cost_delta) FILTER (WHERE a.id NOT IN (SELECT id FROM cipnow)) AS cost,
	                 SUM(e.cost_delta) FILTER (WHERE a.id IN (SELECT id FROM cipnow)) AS cip, SUM(e.acc_dep_delta) AS accdep, SUM(e.impairment_delta) AS imp
	            FROM fa_asset_events e JOIN fa_assets a ON a.id = e.asset_id WHERE e.tenant_id = $1 AND e.event_date <= $2 GROUP BY a.category_id),
	        gl AS (
	          SELECT jt.tafsili_id, SUM(l.debit - l.credit) FILTER (WHERE la.code = '20101') AS cost, SUM(l.debit - l.credit) FILTER (WHERE la.code = '20103') AS cip,
	                 SUM(l.credit - l.debit) FILTER (WHERE la.code = '20102') AS accdep, SUM(l.credit - l.debit) FILTER (WHERE la.code = '20104') AS imp
	            FROM journal_lines l JOIN journal_entries j ON j.id = l.entry_id JOIN ledger_accounts la ON la.id = l.account_id
	            JOIN journal_line_tafsilis jt ON jt.line_id = l.id
	           WHERE j.tenant_id = $1 AND j.deleted_at IS NULL AND j.status <> 'voided' AND j.entry_date <= $2 AND la.code IN ('20101', '20102', '20103', '20104')
	           GROUP BY jt.tafsili_id)
	 SELECT c.name AS category, COALESCE(fa.cost, 0) AS fa_cost, COALESCE(gl.cost, 0) AS gl_cost, COALESCE(fa.cost, 0) - COALESCE(gl.cost, 0) AS diff_cost,
	        COALESCE(fa.cip, 0) AS fa_cip, COALESCE(gl.cip, 0) AS gl_cip, COALESCE(fa.cip, 0) - COALESCE(gl.cip, 0) AS diff_cip,
	        COALESCE(fa.accdep, 0) AS fa_accdep, COALESCE(gl.accdep, 0) AS gl_accdep, COALESCE(fa.accdep, 0) - COALESCE(gl.accdep, 0) AS diff_accdep,
	        COALESCE(fa.imp, 0) AS fa_imp, COALESCE(gl.imp, 0) AS gl_imp, COALESCE(fa.imp, 0) - COALESCE(gl.imp, 0) AS diff_imp,
	        SUM(COALESCE(fa.cost, 0)) OVER () AS _sum_fa_cost, SUM(COALESCE(gl.cost, 0)) OVER () AS _sum_gl_cost,
	        SUM(COALESCE(fa.cost, 0) - COALESCE(gl.cost, 0)) OVER () AS _sum_diff_cost, SUM(COALESCE(fa.accdep, 0)) OVER () AS _sum_fa_accdep,
	        SUM(COALESCE(gl.accdep, 0)) OVER () AS _sum_gl_accdep, SUM(COALESCE(fa.accdep, 0) - COALESCE(gl.accdep, 0)) OVER () AS _sum_diff_accdep
	   FROM fa_categories c LEFT JOIN fa ON fa.category_id = c.id LEFT JOIN gl ON gl.tafsili_id = c.accounting_detail_id
	  WHERE c.tenant_id = $1 AND (fa.category_id IS NOT NULL OR gl.tafsili_id IS NOT NULL) ORDER BY c.code`
	out, err := s.run(ctx, rep, sql, []any{tenantID, asOf})
	if err != nil || f.From == nil || f.To == nil {
		return out, err
	}
	// هزینه‌ی استهلاک بازه: اجراهای این ماژول در برابر سندهای استهلاک ثبت‌شده‌ی این ماژول در حسابداری
	var faExp, glExp decimal.Decimal
	err = s.db.QueryRow(ctx, `SELECT COALESCE((SELECT SUM(amount) FROM fa_depreciation_lines WHERE tenant_id = $1 AND is_active AND period_to BETWEEN $2 AND $3), 0),
	        COALESCE((SELECT SUM(l.debit - l.credit) FROM journal_lines l JOIN journal_entries j ON j.id = l.entry_id
	                   WHERE j.tenant_id = $1 AND j.deleted_at IS NULL AND j.status <> 'voided' AND j.source_module = $4 AND j.source_document_type = 'DEPRECIATION_RUN'
	                     AND j.entry_date BETWEEN $2 AND $3 AND l.debit > 0), 0)`, tenantID, dateOnly(*f.From), dateOnly(*f.To), moduleCode).Scan(&faExp, &glExp)
	if err != nil && err != pgx.ErrNoRows {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	out.Totals["depreciation_expense_fa"] = faExp
	out.Totals["depreciation_expense_gl"] = glExp
	out.Totals["depreciation_expense_diff"] = faExp.Sub(glExp)
	return out, nil
}

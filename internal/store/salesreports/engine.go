package salesreports

import (
	"context"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

// ColKind — نوع ستون برای فیلتر/مرتب‌سازی و خروجی
type ColKind int

const (
	Text ColKind = iota
	Number
	Date
	Enum
)

// Col — ستون گزارش؛ Key همان نام ستون منبع (x.key)
type Col struct {
	Key, Header string
	Kind        ColKind
	Total       bool // جمع روی کل نتیجه (فقط مقدار و مبلغ؛ هرگز فی)
	NoFilter    bool
	NoSort      bool
	Options     []Option
	Hidden      bool // فقط برای جمع (نه نمایش و خروجی)
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Filter — فیلترهای غیرستونی که پیش از گروه‌بندی روی منبع اعمال می‌شوند (s.<ستون>)
type Filter string

const (
	FParty     Filter = "party_id"
	FPartyType Filter = "party_type"
	FVariant   Filter = "variant_id"
	FCategory  Filter = "category_id"
	FWarehouse Filter = "warehouse_id"
	FService   Filter = "service_id"
	FEmployee  Filter = "employee_id"
)

// Report — تعریف یک گزارش: منبع (با پیش‌شرط فیلتر pred روی نام مستعار s)، ستون‌ها، فیلترها و دسترسی
type Report struct {
	Key, Title, Perm string
	Group            string // sales | purchases | services | profit
	Base             func(pred string) string
	Cols             []Col
	Filters          []Filter
	Required         []Filter
	DefaultSort      string
	Desc             bool
}

type Engine struct{ db *pgxpool.Pool }

func NewEngine(db *pgxpool.Pool) *Engine { return &Engine{db: db} }

func bad(msg string) error { return apperror.New("REPORT_PARAM_INVALID", msg, 400) }

var filterLabel = map[Filter]string{FParty: "طرف حساب", FVariant: "کالا", FService: "خدمت", FEmployee: "کارکن", FCategory: "دسته‌بندی", FWarehouse: "انبار", FPartyType: "نوع طرف حساب"}

// Params — بازه و فیلترهای منبع از درخواست
type Params struct {
	From, To time.Time
	Values   map[Filter]string
}

func ParseParams(r *Report, v url.Values) (*Params, error) {
	from, err1 := time.Parse("2006-01-02", strings.TrimSpace(v.Get("from")))
	to, err2 := time.Parse("2006-01-02", strings.TrimSpace(v.Get("to")))
	if err1 != nil || err2 != nil {
		return nil, bad("بازه‌ی تاریخ گزارش را وارد کنید")
	}
	if to.Before(from) {
		return nil, bad("تاریخ پایان پیش از تاریخ شروع است")
	}
	p := &Params{From: from, To: to, Values: map[Filter]string{}}
	for _, f := range r.Filters {
		s := strings.TrimSpace(v.Get(string(f)))
		if s == "" {
			continue
		}
		if f != FPartyType {
			if _, err := uuid.Parse(s); err != nil {
				return nil, bad("پارامتر نامعتبر است: " + filterLabel[f])
			}
		}
		p.Values[f] = s
	}
	for _, f := range r.Required {
		if p.Values[f] == "" {
			return nil, bad(filterLabel[f] + " را انتخاب کنید")
		}
	}
	return p, nil
}

// predicate — شرط فیلترهای منبع (پارامترها از $4)
func predicate(p *Params) (string, []any) {
	conds := []string{"TRUE"}
	var args []any
	add := func(sql string, v any) {
		args = append(args, v)
		conds = append(conds, strings.ReplaceAll(sql, "$?", fmt.Sprintf("$%d", 3+len(args))))
	}
	for _, f := range []Filter{FParty, FPartyType, FVariant, FWarehouse, FService, FEmployee} {
		if v, ok := p.Values[f]; ok {
			if f == FPartyType {
				add("s.party_type::text = $?", v)
			} else {
				add("s."+string(f)+" = $?::uuid", v)
			}
		}
	}
	if v, ok := p.Values[FCategory]; ok {
		add("s.category_id IN (SELECT c.id FROM product_categories c JOIN product_categories root ON root.id = $?::uuid AND root.tenant_id = $1 "+
			"WHERE c.tenant_id = $1 AND (c.id = root.id OR c.path LIKE root.path || '%'))", v)
	}
	return strings.Join(conds, " AND "), args
}

func (r *Report) spec() listquery.Spec {
	cols := map[string]listquery.Column{}
	for _, c := range r.Cols {
		k := listquery.Text
		switch c.Kind {
		case Number:
			k = listquery.Number
		case Date:
			k = listquery.Date
		case Enum:
			k = listquery.Enum
		}
		cols[c.Key] = listquery.Column{SQL: "x." + c.Key, Kind: k, NoSort: c.NoSort, NoFilter: c.NoFilter}
	}
	return listquery.Spec{Columns: cols, DefaultSort: r.DefaultSort, TieBreaker: "1"}
}

// Result — ردیف‌ها (نام ستون ← مقدار) و جمع‌ها
type Result struct {
	Rows   []map[string]any
	Totals map[string]decimal.Decimal
	Total  int64
	Query  *listquery.Query
}

// Run — اجرای گزارش: فیلتر/مرتب‌سازی/صفحه‌بندی سمت سرور، جمع‌ها روی کل نتیجه، یک Query برای ردیف‌ها و یک Query برای جمع
func (e *Engine) Run(ctx context.Context, tenantID uuid.UUID, r *Report, p *Params, v url.Values) (*Result, error) {
	if v.Get("sort") == "" && r.DefaultSort != "" {
		v = cloneValues(v)
		v.Set("sort", r.DefaultSort)
		if r.Desc {
			v.Set("dir", "desc")
		}
	}
	q, err := listquery.Parse(v, r.spec())
	if err != nil {
		return nil, err
	}
	pred, pargs := predicate(p)
	args := append([]any{tenantID, p.From, p.To}, pargs...)
	conds, cargs := q.Where(len(args) + 1)
	args = append(args, cargs...)
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}
	from := " FROM (" + r.Base(pred) + ") x" + where
	sel := []string{"count(*)"}
	var totalKeys []string
	for _, c := range r.Cols {
		if c.Total {
			sel = append(sel, "COALESCE(SUM(x."+c.Key+"), 0)")
			totalKeys = append(totalKeys, c.Key)
		}
	}
	res := &Result{Totals: map[string]decimal.Decimal{}, Query: q}
	dest := make([]any, len(sel))
	dest[0] = &res.Total
	tv := make([]decimal.Decimal, len(totalKeys))
	for i := range tv {
		dest[i+1] = &tv[i]
	}
	if err := e.db.QueryRow(ctx, "SELECT "+strings.Join(sel, ", ")+from, args...).Scan(dest...); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	for i, k := range totalKeys {
		res.Totals[k] = tv[i]
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := e.db.Query(ctx, "SELECT x.*"+from+q.OrderBy()+limit, append(args, largs...)...)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		m := make(map[string]any, len(vals))
		for i, f := range fields {
			m[f.Name] = norm(vals[i])
		}
		res.Rows = append(res.Rows, m)
	}
	if err := rows.Err(); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if res.Rows == nil {
		res.Rows = []map[string]any{}
	}
	return res, nil
}

func cloneValues(v url.Values) url.Values {
	out := url.Values{}
	for k, x := range v {
		out[k] = append([]string(nil), x...)
	}
	return out
}

// norm — مقدار ستون برای JSON و Excel: numeric ← decimal، uuid ← رشته، تاریخ ← time
func norm(v any) any {
	switch x := v.(type) {
	case pgtype.Numeric:
		if !x.Valid || x.Int == nil {
			return nil
		}
		return decimal.NewFromBigInt(new(big.Int).Set(x.Int), x.Exp)
	case [16]byte:
		return uuid.UUID(x).String()
	case int64:
		return x
	case int32:
		return int64(x)
	}
	return v
}

// Package listquery — صفحه‌بندی، مرتب‌سازی و فیلتر ستون‌ها برای لیست‌های
// سمت سرور، یکسان در همه‌ی ماژول‌ها.
//
// هر لیست فقط ستون‌های مجازش را تعریف می‌کند (کلید، عبارت SQL، نوع). نام
// ستون و عملگر از درخواست فقط از میان همین تعریف انتخاب می‌شوند و مقدارها
// همیشه پارامتر SQL‌اند — هیچ ورودی کاربر مستقیم وارد متن SQL نمی‌شود.
//
// پارامترهای درخواست:
//
//	page, page_size         صفحه (پیش‌فرض ۱ و ۵۰)
//	sort, dir               کلید ستون و asc|desc (پیش‌فرض: DefaultSort)
//	f.<key>=متن             متن: «شامل» (بدون حساسیت به حروف)
//	f.<key>.min / .max      عدد و تاریخ: از/تا
//	f.<key>.in=a,b          مقدار ثابت: یکی از
//	export=1                خروجی کامل (چاپ/اکسل): بدون صفحه‌بندی، تا MaxExport ردیف
package listquery

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Kind int

const (
	Text Kind = iota
	Number
	Date
	Enum
)

// Column — ستون مجاز یک لیست
type Column struct {
	SQL      string // عبارت SQL ستون (در سطح کوئری بیرونی)
	SortSQL  string // Optional sort expression, independent of text filters.
	Kind     Kind
	NoSort   bool
	NoFilter bool
}

// Spec — تعریف لیست
type Spec struct {
	Columns     map[string]Column
	DefaultSort string
	DefaultDesc bool
	// TieBreaker — عبارت SQL برای ترتیب پایدار بین ردیف‌های هم‌مقدار
	TieBreaker string
}

const (
	DefaultPageSize = 50
	MaxPageSize     = 200
	MaxExport       = 20000
)

type filter struct {
	col  Column
	op   string // contains | min | max | in
	vals []string
}

// Query — درخواست تجزیه‌شده و معتبر
type Query struct {
	Page     int
	PageSize int
	Export   bool
	sortCol  Column
	sortDesc bool
	spec     Spec
	filters  []filter
}

// Parse — تجزیه و اعتبارسنجی پارامترها بر اساس تعریف لیست
func Parse(v url.Values, spec Spec) (*Query, error) {
	q := &Query{Page: 1, PageSize: DefaultPageSize, spec: spec}
	if p, err := strconv.Atoi(v.Get("page")); err == nil && p > 0 {
		q.Page = p
	}
	if s, err := strconv.Atoi(v.Get("page_size")); err == nil && s > 0 {
		q.PageSize = min(s, MaxPageSize)
	}
	if v.Get("export") == "1" {
		q.Export, q.Page, q.PageSize = true, 1, MaxExport
	}

	sortKey := v.Get("sort")
	if sortKey == "" {
		sortKey = spec.DefaultSort
	}
	col, ok := spec.Columns[sortKey]
	if !ok || col.NoSort {
		return nil, apperror.New("INVALID_SORT", "ستون مرتب‌سازی نامعتبر است", 400)
	}
	q.sortCol, q.sortDesc = col, v.Get("dir") == "desc" || (v.Get("dir") == "" && sortKey == spec.DefaultSort && spec.DefaultDesc)

	for raw, vals := range v {
		if !strings.HasPrefix(raw, "f.") || len(vals) == 0 || strings.TrimSpace(vals[0]) == "" {
			continue
		}
		key, op := strings.TrimPrefix(raw, "f."), "contains"
		if i := strings.LastIndex(key, "."); i > 0 {
			key, op = key[:i], key[i+1:]
		}
		col, ok := spec.Columns[key]
		if !ok || col.NoFilter {
			return nil, apperror.New("INVALID_FILTER", "فیلتر ستون «"+key+"» مجاز نیست", 400)
		}
		val := strings.TrimSpace(vals[0])
		switch {
		case op == "contains" && col.Kind == Text:
		case (op == "min" || op == "max") && (col.Kind == Number || col.Kind == Date):
			if col.Kind == Number {
				if _, err := strconv.ParseFloat(val, 64); err != nil {
					return nil, apperror.New("INVALID_FILTER", "مقدار فیلتر «"+key+"» عدد نیست", 400)
				}
			}
		case op == "in" && col.Kind == Enum:
		default:
			return nil, apperror.New("INVALID_FILTER", "عملگر فیلتر «"+key+"» مجاز نیست", 400)
		}
		f := filter{col: col, op: op, vals: []string{val}}
		if op == "in" {
			f.vals = strings.Split(val, ",")
		}
		q.filters = append(q.filters, f)
	}
	return q, nil
}

// Where — شرط‌های فیلتر ستون‌ها با پارامترهای شماره‌دار از next
func (q *Query) Where(next int) ([]string, []any) {
	conds, args := []string{}, []any{}
	for _, f := range q.filters {
		switch f.op {
		case "contains":
			conds = append(conds, fmt.Sprintf("(%s)::text ILIKE '%%' || $%d || '%%'", f.col.SQL, next))
			args = append(args, f.vals[0])
		case "min", "max":
			cmp, cast := ">=", "::numeric"
			if f.op == "max" {
				cmp = "<="
			}
			if f.col.Kind == Date {
				cast = "::date"
			}
			conds = append(conds, fmt.Sprintf("(%s) %s $%d%s", f.col.SQL, cmp, next, cast))
			args = append(args, f.vals[0])
		case "in":
			conds = append(conds, fmt.Sprintf("(%s)::text = ANY($%d)", f.col.SQL, next))
			args = append(args, f.vals)
		}
		next++
	}
	return conds, args
}

// OrderBy — ترتیب با NULL در انتها و tie-breaker پایدار
func (q *Query) OrderBy() string {
	dir := "ASC"
	if q.sortDesc {
		dir = "DESC"
	}
	expr := q.sortCol.SortSQL
	if expr == "" {
		expr = q.sortCol.SQL
	}
	o := fmt.Sprintf(" ORDER BY %s %s NULLS LAST", expr, dir)
	if q.spec.TieBreaker != "" {
		o += ", " + q.spec.TieBreaker
	}
	return o
}

// LimitOffset — با پارامترهای شماره‌دار از next
func (q *Query) LimitOffset(next int) (string, []any) {
	return fmt.Sprintf(" LIMIT $%d OFFSET $%d", next, next+1), []any{q.PageSize, (q.Page - 1) * q.PageSize}
}

// TotalPages — برای meta پاسخ
func (q *Query) TotalPages(total int64) int {
	if q.PageSize <= 0 {
		return 0
	}
	return int((total + int64(q.PageSize) - 1) / int64(q.PageSize))
}

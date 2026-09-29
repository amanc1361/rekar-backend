package listquery

import (
	"net/url"
	"strings"
	"testing"
)

var spec = Spec{
	Columns: map[string]Column{
		"code":  {SQL: "p.code", Kind: Text},
		"stock": {SQL: "qty", Kind: Number},
		"type":  {SQL: "p.product_type", Kind: Enum},
		"img":   {SQL: "p.image", Kind: Text, NoSort: true, NoFilter: true},
	},
	DefaultSort: "code",
	TieBreaker:  "p.id",
}

func parse(t *testing.T, raw string) (*Query, error) {
	t.Helper()
	v, _ := url.ParseQuery(raw)
	return Parse(v, spec)
}

func TestDefaultsAndPaging(t *testing.T) {
	q, err := parse(t, "")
	if err != nil || q.Page != 1 || q.PageSize != 50 || q.OrderBy() != " ORDER BY p.code ASC NULLS LAST, p.id" {
		t.Fatalf("پیش‌فرض: %v %+v %q", err, q, q.OrderBy())
	}
	q, _ = parse(t, "page=3&page_size=5000&sort=stock&dir=desc")
	if q.PageSize != MaxPageSize || q.Page != 3 || !strings.Contains(q.OrderBy(), "qty DESC") {
		t.Errorf("سقف اندازه‌ی صفحه و مرتب‌سازی: %+v", q)
	}
	lo, args := q.LimitOffset(4)
	if lo != " LIMIT $4 OFFSET $5" || args[1] != 400 {
		t.Errorf("limit/offset: %q %v", lo, args)
	}
	q, _ = parse(t, "export=1&page=9")
	if !q.Export || q.PageSize != MaxExport || q.Page != 1 {
		t.Errorf("خروجی کامل: %+v", q)
	}
}

func TestRejectsUnknownOrInjectedKeys(t *testing.T) {
	for _, raw := range []string{
		"sort=p.code%3BDROP%20TABLE%20products", // ; کدگذاری‌شده تا به پارسر برسد
		"sort=img",
		"f.img=x",
		"f.nope=x",
		"f.code.min=1",     // عملگر نامجاز برای متن
		"f.stock=12",       // «شامل» برای عدد مجاز نیست
		"f.stock.min=1)--", // عدد نامعتبر
		"f.type=goods",     // مقدار ثابت فقط با in
	} {
		if _, err := parse(t, raw); err == nil {
			t.Errorf("باید رد شود: %s", raw)
		}
	}
}

func TestValuesAreParameters(t *testing.T) {
	v := url.Values{}
	v.Set("f.code", "'; DROP TABLE x;--")
	v.Set("f.stock.min", "10")
	v.Set("f.stock.max", "20")
	v.Set("f.type.in", "goods,raw_material")
	q, err := Parse(v, spec)
	if err != nil {
		t.Fatal(err)
	}
	conds, args := q.Where(2)
	sql := strings.Join(conds, " AND ")
	if strings.Contains(sql, "DROP") || strings.Contains(sql, "goods") {
		t.Errorf("مقدار کاربر نباید در متن SQL باشد: %s", sql)
	}
	if len(conds) != 4 || len(args) != 4 {
		t.Fatalf("۴ شرط و ۴ پارامتر انتظار می‌رفت: %d %d", len(conds), len(args))
	}
	for i := 0; i < 4; i++ {
		if !strings.Contains(sql, "$"+string(rune('2'+i))) {
			t.Errorf("پارامتر $%d در شرط‌ها نیست: %s", i+2, sql)
		}
	}
}

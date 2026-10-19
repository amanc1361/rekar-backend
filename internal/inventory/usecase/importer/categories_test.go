package importer

import (
	"bytes"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"testing"
)

func TestCategoryTemplateAndMapping(t *testing.T) {
	data, err := x.Template(ProductsSpec)
	if err != nil {
		t.Fatal(err)
	}
	sheets, err := x.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	mapping := x.AutoMap(ProductsSpec, sheets[0].Headers)
	if _, ok := mapping["category"]; !ok {
		t.Fatal("group missing from template")
	}
	if _, ok := mapping["subcategory"]; !ok {
		t.Fatal("subgroup missing from template")
	}
	for _, header := range []string{"زیرگروه", "زیر گروه", "زیر‌گروه", "نام زيرگروه", "subcategory", "sub_category"} {
		m := x.AutoMap(ProductsSpec, []string{"گروه کالا", header})
		if m["category"] != 0 || m["subcategory"] != 1 {
			t.Fatalf("%s: %+v", header, m)
		}
	}
	m := x.AutoMap(ProductsSpec, []string{"کد کالا", "گروه اصلی", "زیرگروه"})
	if err := x.CheckMapping(ProductsSpec, m, []string{"کد کالا", "گروه اصلی", "زیرگروه"}); err != nil {
		t.Fatal("category-only update mapping:", err)
	}
}
func TestProductCategoryNames(t *testing.T) {
	cases := []struct {
		name          string
		data          [][]string
		valid         bool
		category, sub string
	}{
		{"legacy", [][]string{{"", ""}}, true, "", ""},
		{"missing parent", [][]string{{"", "پیچ"}}, false, "", "پیچ"},
		{"normalized", [][]string{{"ابزار", "پيچ"}, {"ابزار", "پیچ"}}, true, "ابزار", "پیچ"},
		{"continuation", [][]string{{"ابزار", "پیچ"}, {"", ""}}, true, "ابزار", "پیچ"},
		{"conflicting variants", [][]string{{"ابزار", "پیچ"}, {"ابزار", "مهره"}}, false, "ابزار", "پیچ"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rows := x.Rows(&x.Sheet{Rows: tc.data}, x.Mapping{"category": 0, "subcategory": 1})
			var errs x.Errs
			c, s, valid := productCategoryNames(rows, &errs)
			if valid != tc.valid || c != tc.category || s != tc.sub || errs.Any() == tc.valid {
				t.Fatalf("%q %q %v %+v", c, s, valid, errs)
			}
		})
	}
}

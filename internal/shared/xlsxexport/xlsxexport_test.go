package xlsxexport

import (
	"bytes"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

func TestWrite(t *testing.T) {
	var buf bytes.Buffer
	due := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC) // ۱۴۰۵/۰۴/۱۰
	err := Write(&buf, &Report{Company: "شرکت نمونه", Title: "صورت چک‌های وارده", Lines: []string{"از 1405/04/01 تا 1405/04/31"},
		Columns: []Column{{Header: "شماره چک"}, {Header: "سررسید", Kind: Date}, {Header: "مبلغ", Kind: Number}},
		Rows: func(emit func([]any) error) error {
			for i := 0; i < 3; i++ {
				if err := emit([]any{"100" + string(rune('0'+i)), due, decimal.NewFromInt(1500)}); err != nil {
					return err
				}
			}
			return nil
		},
		Totals: []any{"جمع", nil, decimal.NewFromInt(4500)}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(&buf)
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows("Sheet1")
	flat := map[string]bool{}
	for _, r := range rows {
		for _, c := range r {
			flat[c] = true
		}
	}
	for _, want := range []string{"شرکت نمونه", "صورت چک‌های وارده", "شماره چک", "1002", "1405/04/10", "جمع"} {
		if !flat[want] {
			t.Errorf("در خروجی نیست: %q (%v)", want, rows)
		}
	}
	last := rows[len(rows)-1]
	if len(last) < 3 || last[0] != "جمع" || last[2] != "4,500" {
		t.Errorf("ردیف جمع: %v", last)
	}
}

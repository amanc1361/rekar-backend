package xlsxreport

import "testing"

func TestWithoutMoney(t *testing.T) {
	tb := Table{
		Columns: []Column{{Header: "کد", Kind: KindText}, {Header: "مقدار", Kind: KindQty}, {Header: "ارزش", Kind: KindMoney}, {Header: "بها", Kind: KindMoney}},
		Rows:    [][]any{{"100", 5, 5000, 1000}},
		Totals:  []any{"جمع", 5, 5000, nil},
	}
	out := tb.WithoutMoney()
	if len(out.Columns) != 2 || out.Columns[1].Header != "مقدار" || len(out.Rows[0]) != 2 || out.Rows[0][1] != 5 || len(out.Totals) != 2 {
		t.Fatalf("%+v", out)
	}
	if len(tb.Columns) != 4 {
		t.Error("جدول اصلی نباید تغییر کند")
	}
}

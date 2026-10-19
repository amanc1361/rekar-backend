// Package xlsxexport — خروجی Excel گزارش‌های جدولی: برگه‌ی راست‌به‌چپ، سرآمد گزارش (شرکت، عنوان، بازه،
// زمان تهیه)، ستون‌های متن/عدد/تاریخ و ردیف جمع. با StreamWriter نوشته می‌شود تا دیتاست بزرگ در حافظه نماند.
package xlsxexport

import (
	"fmt"
	"io"
	"time"

	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

type Kind int

const (
	Text Kind = iota
	Number
	Date
)

type Column struct {
	Header string
	Kind   Kind
	Width  float64
}

// Report — تعریف خروجی؛ Rows ردیف‌ها را یکی‌یکی می‌دهد (مقادیر: string، decimal.Decimal، int/int64، time.Time، *time.Time)
type Report struct {
	Company string
	Title   string
	Lines   []string // سطرهای اطلاعات (بازه، طرف حساب، …)
	Columns []Column
	Rows    func(emit func([]any) error) error
	Totals  []any // ردیف جمع (هم‌طول ستون‌ها؛ nil = خالی)
}

func cell(col, row int) string {
	name, _ := excelize.CoordinatesToCellName(col, row)
	return name
}

// Write — نوشتن کتاب کار در w
func Write(w io.Writer, rep *Report) error {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Sheet1"
	rtl := true
	if err := f.SetSheetView(sheet, 0, &excelize.ViewOptions{RightToLeft: &rtl}); err != nil {
		return err
	}
	sw, err := f.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	for i, c := range rep.Columns {
		width := c.Width
		if width == 0 {
			width = 16
		}
		if err := sw.SetColWidth(i+1, i+1, width); err != nil {
			return err
		}
	}
	bold, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E5E7EB"}, Pattern: 1},
		Border: []excelize.Border{{Type: "bottom", Color: "#9CA3AF", Style: 1}}})
	num, _ := f.NewStyle(&excelize.Style{NumFmt: 3})
	numBold, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Font: &excelize.Font{Bold: true}})
	row := 1
	info := append([]string{rep.Company, rep.Title}, rep.Lines...)
	info = append(info, "تاریخ و ساعت تهیه: "+jalali.Format(time.Now())+" "+time.Now().Format("15:04"))
	for i, l := range info {
		if l == "" {
			continue
		}
		style := 0
		if i < 2 {
			style = bold
		}
		if err := sw.SetRow(cell(1, row), []any{excelize.Cell{Value: l, StyleID: style}}); err != nil {
			return err
		}
		row++
	}
	row++
	hdr := make([]any, len(rep.Columns))
	for i, c := range rep.Columns {
		hdr[i] = excelize.Cell{Value: c.Header, StyleID: head}
	}
	if err := sw.SetRow(cell(1, row), hdr); err != nil {
		return err
	}
	row++
	conv := func(vals []any, style int, numStyle int) []any {
		out := make([]any, len(vals))
		for i, v := range vals {
			switch t := v.(type) {
			case decimal.Decimal:
				fv, _ := t.Float64()
				out[i] = excelize.Cell{Value: fv, StyleID: numStyle}
			case *decimal.Decimal:
				if t != nil {
					fv, _ := t.Float64()
					out[i] = excelize.Cell{Value: fv, StyleID: numStyle}
				}
			case time.Time:
				out[i] = excelize.Cell{Value: jalali.Format(t), StyleID: style}
			case *time.Time:
				if t != nil {
					out[i] = excelize.Cell{Value: jalali.Format(*t), StyleID: style}
				}
			case int, int64:
				out[i] = excelize.Cell{Value: t, StyleID: style}
			case nil:
				out[i] = nil
			default:
				out[i] = excelize.Cell{Value: fmt.Sprint(t), StyleID: style}
			}
		}
		return out
	}
	if err := rep.Rows(func(vals []any) error {
		if err := sw.SetRow(cell(1, row), conv(vals, 0, num)); err != nil {
			return err
		}
		row++
		return nil
	}); err != nil {
		return err
	}
	if rep.Totals != nil {
		if err := sw.SetRow(cell(1, row), conv(rep.Totals, bold, numBold)); err != nil {
			return err
		}
	}
	if err := sw.Flush(); err != nil {
		return err
	}
	return f.Write(w)
}

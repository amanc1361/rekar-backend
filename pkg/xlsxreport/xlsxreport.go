// Package xlsxreport — تولید خروجی Excel برای گزارش‌های جدولی.
//
// گزارش‌های حسابداری هر کدام exporter اختصاصی دارند (ساختار درختی و چندبخشی).
// اما گزارش‌های انبار، فروش و تولید همه «جدول ساده با جمع» هستند؛ این بسته
// همان قالب بصری را یک‌بار پیاده می‌کند تا در هر سه ماژول تکرار نشود:
//
//	عنوان + زیرعنوان (بازه، انبار، ...) → سطر هدر تیره → داده‌ها → سطر جمع
//
// اعداد با فرمت #,##0 و راست‌چین؛ متن‌ها راست‌چین؛ عرض ستون‌ها قابل تنظیم.
package xlsxreport

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

// ColKind — نوع ستون برای تعیین قالب و ترازبندی
type ColKind int

const (
	KindText    ColKind = iota // متن (راست‌چین)
	KindNumber                 // عدد با جداکننده‌ی هزارگان
	KindMoney                  // مبلغ (مثل عدد، ولی ستون پهن‌تر)
	KindQty                    // مقدار — تا ۳ رقم اعشار
	KindDate                   // تاریخ (متن جلالی آماده)
	KindCenter                 // متن وسط‌چین (وضعیت، نوع)
)

// Column — تعریف یک ستون گزارش
type Column struct {
	Header string
	Kind   ColKind
	Width  float64 // 0 = خودکار بر اساس Kind
}

// Table — یک گزارش جدولی آماده‌ی خروجی
type Table struct {
	SheetName string
	Title     string   // عنوان بالای برگه
	Subtitle  []string // خطوط توضیحی: بازه‌ی تاریخ، انبار، فیلترها
	Columns   []Column
	Rows      [][]any // هر سلول: string | decimal.Decimal | int | nil
	// Totals — سطر جمع (اختیاری). طولش باید برابر Columns باشد؛
	// سلول‌های nil خالی می‌مانند.
	Totals []any
	// GroupBreaks — ایندکس ردیف‌هایی که قبلشان یک خط جداکننده بیاید (اختیاری)
	GroupBreaks map[int]string
}

func defaultWidth(k ColKind) float64 {
	switch k {
	case KindMoney:
		return 18
	case KindNumber, KindQty:
		return 14
	case KindDate:
		return 12
	case KindCenter:
		return 14
	default:
		return 22
	}
}

// Build — ساخت فایل Excel از جدول
func Build(t Table) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()

	sheet := t.SheetName
	if sheet == "" {
		sheet = "گزارش"
	}
	f.SetSheetName("Sheet1", sheet)
	// راست‌به‌چپ — مهم برای گزارش فارسی
	_ = f.SetSheetView(sheet, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})

	titleStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Size: 14},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	subStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Size: 10, Color: "6B7280"},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
		Border:    thinBorder(),
	})
	numStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt:    3, // #,##0
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})
	qtyStyle, _ := f.NewStyle(&excelize.Style{
		CustomNumFmt: strPtr("#,##0.###"),
		Alignment:    &excelize.Alignment{Horizontal: "right"},
	})
	textStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Horizontal: "right", Vertical: "center"},
	})
	centerStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "right"},
		Border:    thinBorder(),
	})
	totalTextStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
		Alignment: &excelize.Alignment{Horizontal: "right"},
		Border:    thinBorder(),
	})
	groupStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E5E7EB"}},
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})

	nCols := len(t.Columns)
	lastCol := colLetter(nCols)

	row := 1
	if t.Title != "" {
		_ = f.MergeCell(sheet, "A1", lastCol+"1")
		_ = f.SetCellValue(sheet, "A1", t.Title)
		_ = f.SetCellStyle(sheet, "A1", lastCol+"1", titleStyle)
		_ = f.SetRowHeight(sheet, 1, 24)
		row++
	}
	for _, s := range t.Subtitle {
		cell := fmt.Sprintf("A%d", row)
		_ = f.MergeCell(sheet, cell, fmt.Sprintf("%s%d", lastCol, row))
		_ = f.SetCellValue(sheet, cell, s)
		_ = f.SetCellStyle(sheet, cell, fmt.Sprintf("%s%d", lastCol, row), subStyle)
		row++
	}
	if t.Title != "" || len(t.Subtitle) > 0 {
		row++ // یک سطر فاصله
	}

	// هدر
	headerRow := row
	for i, c := range t.Columns {
		cell := fmt.Sprintf("%s%d", colLetter(i+1), headerRow)
		_ = f.SetCellValue(sheet, cell, c.Header)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
		w := c.Width
		if w == 0 {
			w = defaultWidth(c.Kind)
		}
		_ = f.SetColWidth(sheet, colLetter(i+1), colLetter(i+1), w)
	}
	_ = f.SetRowHeight(sheet, headerRow, 28)
	row++

	// داده‌ها
	for ri, r := range t.Rows {
		if label, ok := t.GroupBreaks[ri]; ok {
			cell := fmt.Sprintf("A%d", row)
			_ = f.MergeCell(sheet, cell, fmt.Sprintf("%s%d", lastCol, row))
			_ = f.SetCellValue(sheet, cell, label)
			_ = f.SetCellStyle(sheet, cell, fmt.Sprintf("%s%d", lastCol, row), groupStyle)
			row++
		}
		for ci := 0; ci < nCols; ci++ {
			cell := fmt.Sprintf("%s%d", colLetter(ci+1), row)
			var v any
			if ci < len(r) {
				v = r[ci]
			}
			kind := t.Columns[ci].Kind
			setCell(f, sheet, cell, v, kind)
			switch kind {
			case KindNumber, KindMoney:
				_ = f.SetCellStyle(sheet, cell, cell, numStyle)
			case KindQty:
				_ = f.SetCellStyle(sheet, cell, cell, qtyStyle)
			case KindCenter, KindDate:
				_ = f.SetCellStyle(sheet, cell, cell, centerStyle)
			default:
				_ = f.SetCellStyle(sheet, cell, cell, textStyle)
			}
		}
		row++
	}

	// جمع
	if len(t.Totals) > 0 {
		for ci := 0; ci < nCols; ci++ {
			cell := fmt.Sprintf("%s%d", colLetter(ci+1), row)
			var v any
			if ci < len(t.Totals) {
				v = t.Totals[ci]
			}
			kind := t.Columns[ci].Kind
			setCell(f, sheet, cell, v, kind)
			if kind == KindText || kind == KindCenter || kind == KindDate {
				_ = f.SetCellStyle(sheet, cell, cell, totalTextStyle)
			} else {
				_ = f.SetCellStyle(sheet, cell, cell, totalStyle)
			}
		}
		row++
	}

	// فریز کردن هدر تا اسکرول در گزارش بلند راحت باشد
	_ = f.SetPanes(sheet, &excelize.Panes{
		Freeze: true, Split: false,
		XSplit: 0, YSplit: headerRow,
		TopLeftCell: fmt.Sprintf("A%d", headerRow+1),
		ActivePane:  "bottomLeft",
	})

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf, nil
}

func setCell(f *excelize.File, sheet, cell string, v any, kind ColKind) {
	if v == nil {
		return
	}
	switch val := v.(type) {
	case decimal.Decimal:
		fl, _ := val.Float64()
		_ = f.SetCellFloat(sheet, cell, fl, -1, 64)
	case *decimal.Decimal:
		if val != nil {
			fl, _ := val.Float64()
			_ = f.SetCellFloat(sheet, cell, fl, -1, 64)
		}
	case int:
		_ = f.SetCellInt(sheet, cell, val)
	case int64:
		_ = f.SetCellInt(sheet, cell, int(val))
	case float64:
		_ = f.SetCellFloat(sheet, cell, val, -1, 64)
	case string:
		if kind == KindNumber || kind == KindMoney || kind == KindQty {
			if d, err := decimal.NewFromString(val); err == nil {
				fl, _ := d.Float64()
				_ = f.SetCellFloat(sheet, cell, fl, -1, 64)
				return
			}
		}
		_ = f.SetCellValue(sheet, cell, val)
	default:
		_ = f.SetCellValue(sheet, cell, fmt.Sprint(val))
	}
}

func thinBorder() []excelize.Border {
	return []excelize.Border{
		{Type: "left", Color: "D1D5DB", Style: 1},
		{Type: "right", Color: "D1D5DB", Style: 1},
		{Type: "top", Color: "D1D5DB", Style: 1},
		{Type: "bottom", Color: "D1D5DB", Style: 1},
	}
}

func colLetter(n int) string {
	s := ""
	for n > 0 {
		n--
		s = string(rune('A'+n%26)) + s
		n /= 26
	}
	return s
}

func boolPtr(b bool) *bool  { return &b }
func strPtr(s string) *string { return &s }

// WriteHTTP — ارسال فایل Excel به‌عنوان پاسخ HTTP با نام مشخص.
// نام فایل هم ASCII و هم UTF-8 ست می‌شود تا در همه‌ی مرورگرها درست دانلود شود.
func WriteHTTP(w http.ResponseWriter, filename string, buf *bytes.Buffer) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`,
		filename, url.PathEscape(filename)))
	w.Header().Set("Content-Length", fmt.Sprint(buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

// WithoutMoney — همان جدول بدون ستون‌های مبلغی (سلول‌ها و جمع‌هایشان هم
// حذف می‌شوند). برای خروجی کاربرانی که مجاز به دیدن ارزش ریالی نیستند.
func (t Table) WithoutMoney() Table {
	keep := make([]int, 0, len(t.Columns))
	cols := make([]Column, 0, len(t.Columns))
	for i, c := range t.Columns {
		if c.Kind != KindMoney {
			keep = append(keep, i)
			cols = append(cols, c)
		}
	}
	pick := func(row []any) []any {
		if row == nil {
			return nil
		}
		out := make([]any, 0, len(keep))
		for _, i := range keep {
			if i < len(row) {
				out = append(out, row[i])
			}
		}
		return out
	}
	rows := make([][]any, 0, len(t.Rows))
	for _, r := range t.Rows {
		rows = append(rows, pick(r))
	}
	t.Columns, t.Rows, t.Totals = cols, rows, pick(t.Totals)
	return t
}

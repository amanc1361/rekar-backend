// Package excelimport — چارچوب مشترک ورود از اکسل برای همه‌ی ماژول‌ها:
// خواندن فایل، نگاشت خودکار ستون‌ها (عنوان و مترادف، با یکسان‌سازی نویسه‌های
// فارسی)، دسترسی تایپ‌شده به خانه‌ها (ارقام فارسی، تاریخ جلالی)، خطای ردیف‌به‌ردیف
// و فایل نمونه. هر ورود (importer) فقط اعتبارسنجی و ثبت خودش را می‌نویسد.
package excelimport

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

// Field — یک ستون قابل نگاشت
type Field struct {
	Key      string   `json:"key"`
	Title    string   `json:"title"`
	Required bool     `json:"required"`
	Aliases  []string `json:"-"` // عنوان‌های دیگر (مثلاً سرستون خروجی سپیدار)
	Help     string   `json:"help,omitempty"`
	Example  string   `json:"example,omitempty"`
}

// Spec — تعریف یک نوع ورود
type Spec struct {
	Key         string  `json:"key"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Fields      []Field `json:"fields"`
}

// ── خواندن فایل ─────────────────────────────────────────────────────────

type Sheet struct {
	Name    string     `json:"name"`
	Headers []string   `json:"headers"`
	Rows    [][]string `json:"-"`
	Total   int        `json:"total_rows"`
	Preview [][]string `json:"preview"`
}

const MaxRows = 50000

// Read — همه‌ی برگه‌ها؛ ردیف اول هر برگه سرستون است. ردیف‌های کاملاً خالی حذف.
func Read(r io.Reader) ([]Sheet, error) {
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("فایل اکسل خوانده نشد (فقط xlsx): %w", err)
	}
	defer f.Close()
	var out []Sheet
	for _, name := range f.GetSheetList() {
		rows, err := f.GetRows(name)
		if err != nil {
			return nil, err
		}
		sh := Sheet{Name: name}
		for i, row := range rows {
			clean := make([]string, len(row))
			empty := true
			for j, c := range row {
				clean[j] = strings.TrimSpace(c)
				if clean[j] != "" {
					empty = false
				}
			}
			if i == 0 {
				sh.Headers = clean
				continue
			}
			if empty {
				continue
			}
			sh.Rows = append(sh.Rows, clean)
		}
		if len(sh.Rows) > MaxRows {
			return nil, fmt.Errorf("برگه‌ی «%s» بیش از %d ردیف دارد؛ آن را تقسیم کنید", name, MaxRows)
		}
		sh.Total = len(sh.Rows)
		sh.Preview = sh.Rows[:min(len(sh.Rows), 5)]
		out = append(out, sh)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("فایل هیچ برگه‌ای ندارد")
	}
	return out, nil
}

// PickSheet — برگه‌ی نام‌برده، یا نخستین برگه‌ی دارای داده
func PickSheet(sheets []Sheet, name string) (*Sheet, error) {
	for i := range sheets {
		if name != "" && sheets[i].Name == name {
			return &sheets[i], nil
		}
	}
	if name != "" {
		return nil, fmt.Errorf("برگه‌ی «%s» در فایل نیست", name)
	}
	for i := range sheets {
		if len(sheets[i].Rows) > 0 {
			return &sheets[i], nil
		}
	}
	return &sheets[0], nil
}

// ── یکسان‌سازی و نگاشت ──────────────────────────────────────────────────

var faDigits = strings.NewReplacer("۰", "0", "۱", "1", "۲", "2", "۳", "3", "۴", "4", "۵", "5", "۶", "6", "۷", "7", "۸", "8", "۹", "9",
	"٠", "0", "١", "1", "٢", "2", "٣", "3", "٤", "4", "٥", "5", "٦", "6", "٧", "7", "٨", "8", "٩", "9")

var faLetters = strings.NewReplacer("ي", "ی", "ى", "ی", "ك", "ک", "ة", "ه", "ۀ", "ه", "أ", "ا", "إ", "ا", "\u200c", " ", "\u200f", "", "\u200e", "")

// Normalize — متن فارسی یکسان (ی/ک عربی، نیم‌فاصله، ارقام)، بدون فاصله‌ی اضافه
func Normalize(s string) string {
	s = faLetters.Replace(faDigits.Replace(s))
	return strings.Join(strings.Fields(s), " ")
}

// headerKey — برای مقایسه‌ی سرستون: بدون فاصله، نشانه و حروف بزرگ
func headerKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(Normalize(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Mapping — کلید فیلد ← شماره‌ی ستون
type Mapping map[string]int

// AutoMap — نگاشت خودکار با عنوان و مترادف‌ها
func AutoMap(spec Spec, headers []string) Mapping {
	idx := map[string]int{}
	for i, h := range headers {
		if k := headerKey(h); k != "" {
			if _, dup := idx[k]; !dup {
				idx[k] = i
			}
		}
	}
	m := Mapping{}
	for _, f := range spec.Fields {
		for _, name := range append([]string{f.Title, f.Key}, f.Aliases...) {
			if i, ok := idx[headerKey(name)]; ok {
				m[f.Key] = i
				break
			}
		}
	}
	return m
}

// CheckMapping — ستون‌های الزامی نگاشت شده‌اند و شماره‌ها معتبرند
func CheckMapping(spec Spec, m Mapping, headers []string) error {
	var missing []string
	for _, f := range spec.Fields {
		i, ok := m[f.Key]
		if ok && (i < 0 || i >= len(headers)) {
			return fmt.Errorf("ستون «%s» در فایل نیست", f.Title)
		}
		if f.Required && !ok {
			missing = append(missing, f.Title)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("ستون‌های الزامی نگاشت نشده‌اند: %s", strings.Join(missing, "، "))
	}
	return nil
}

// ── ردیف تایپ‌شده ───────────────────────────────────────────────────────

// Row — یک ردیف داده (No = شماره‌ی ردیف در اکسل، با احتساب سرستون)
type Row struct {
	No   int
	cell map[string]string
}

func Rows(sh *Sheet, m Mapping) []Row {
	out := make([]Row, 0, len(sh.Rows))
	for i, r := range sh.Rows {
		c := map[string]string{}
		for k, col := range m {
			if col < len(r) {
				c[k] = Normalize(r[col])
			}
		}
		out = append(out, Row{No: i + 2, cell: c})
	}
	return out
}

func (r Row) Str(key string) string { return r.cell[key] }
func (r Row) Has(key string) bool   { return r.cell[key] != "" }

// Decimal — عدد (ارقام فارسی، جداکننده‌ی هزارگان، منفی پرانتزی)؛ خالی = ok=false
func (r Row) Decimal(key string) (decimal.Decimal, bool, error) {
	s := strings.NewReplacer(",", "", "٬", "", "،", "", " ", "", "ریال", "", "تومان", "").Replace(r.cell[key])
	if s == "" {
		return decimal.Zero, false, nil
	}
	neg := strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")")
	s = strings.Trim(s, "()")
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, false, fmt.Errorf("عدد نامعتبر: %s", r.cell[key])
	}
	if neg {
		d = d.Neg()
	}
	return d, true, nil
}

// Date — تاریخ جلالی (۱۴۰۵/۰۱/۱۵) یا میلادی (2026-04-04) یا عدد سریال اکسل
func (r Row) Date(key string) (*time.Time, error) {
	s := r.cell[key]
	if s == "" {
		return nil, nil
	}
	t, err := ParseDate(s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// Bool — بله/خیر، فعال/غیرفعال، 1/0، true/false؛ خالی = def
func (r Row) Bool(key string, def bool) (bool, error) {
	switch strings.ToLower(r.cell[key]) {
	case "":
		return def, nil
	case "بله", "آری", "دارد", "فعال", "1", "true", "yes", "y", "✓":
		return true, nil
	case "خیر", "نه", "ندارد", "غیرفعال", "0", "false", "no", "n":
		return false, nil
	}
	return def, fmt.Errorf("مقدار بله/خیر نامعتبر: %s", r.cell[key])
}

// List — مقدار چندگانه (جداشده با ، ; | یا خط تازه)
func (r Row) List(key string) []string {
	f := strings.FieldsFunc(r.cell[key], func(c rune) bool { return c == ',' || c == '،' || c == ';' || c == '؛' || c == '|' || c == '\n' })
	out := make([]string, 0, len(f))
	for _, x := range f {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func ParseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(faDigits.Replace(s))
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 20000 && n < 80000 {
		return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, int(n)), nil // سریال اکسل
	}
	if len(s) >= 10 {
		s = s[:10]
	}
	parts := strings.FieldsFunc(s, func(c rune) bool { return c == '/' || c == '-' || c == '.' })
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("تاریخ نامعتبر: %s", s)
	}
	y, e1 := strconv.Atoi(parts[0])
	m, e2 := strconv.Atoi(parts[1])
	d, e3 := strconv.Atoi(parts[2])
	if e1 != nil || e2 != nil || e3 != nil || m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, fmt.Errorf("تاریخ نامعتبر: %s", s)
	}
	if y < 1700 {
		if m > 6 && d > 30 {
			return time.Time{}, fmt.Errorf("تاریخ جلالی نامعتبر: %s", s)
		}
		gy, gm, gd := JalaliToGregorian(y, m, d)
		return time.Date(gy, time.Month(gm), gd, 0, 0, 0, 0, time.UTC), nil
	}
	t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
	if t.Day() != d {
		return time.Time{}, fmt.Errorf("تاریخ نامعتبر: %s", s)
	}
	return t, nil
}

// JalaliToGregorian — الگوریتم استاندارد (جدول ۳۳ساله)
func JalaliToGregorian(jy, jm, jd int) (int, int, int) {
	jy += 1595
	days := -355668 + 365*jy + (jy/33)*8 + ((jy%33)+3)/4 + jd
	if jm < 7 {
		days += (jm - 1) * 31
	} else {
		days += (jm-7)*30 + 186
	}
	gy := 400 * (days / 146097)
	days %= 146097
	if days > 36524 {
		days--
		gy += 100 * (days / 36524)
		days %= 36524
		if days >= 365 {
			days++
		}
	}
	gy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		gy += (days - 1) / 365
		days = (days - 1) % 365
	}
	gd := days + 1
	leap := (gy%4 == 0 && gy%100 != 0) || gy%400 == 0
	months := []int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if leap {
		months[2] = 29
	}
	gm := 1
	for gm <= 12 && gd > months[gm] {
		gd -= months[gm]
		gm++
	}
	return gy, gm, gd
}

// ── نتیجه و خطا ──────────────────────────────────────────────────────────

type RowError struct {
	Row     int    `json:"row"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

type Result struct {
	DryRun    bool       `json:"dry_run"`
	TotalRows int        `json:"total_rows"`
	Created   int        `json:"created"`
	Updated   int        `json:"updated"`
	Skipped   int        `json:"skipped"`
	Errors    []RowError `json:"errors"`
	// خلاصه‌ی ویژه‌ی هر ورود (مثلاً تعداد سند، شناسه‌ی دسته)
	Info map[string]any `json:"info,omitempty"`
}

// Errs — جمع‌کننده‌ی خطا با سقف (فایل بزرگ پر از خطا پاسخ را منفجر نکند)
type Errs struct{ List []RowError }

const maxErrors = 500

func (e *Errs) Add(row int, field, format string, a ...any) {
	if len(e.List) < maxErrors {
		e.List = append(e.List, RowError{Row: row, Field: field, Message: fmt.Sprintf(format, a...)})
	}
}
func (e *Errs) Any() bool { return len(e.List) > 0 }

// ── فایل نمونه ──────────────────────────────────────────────────────────

// Template — سرستون‌ها، یک ردیف نمونه، و برگه‌ی راهنما
func Template(spec Spec) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const data = "داده"
	_ = f.SetSheetName("Sheet1", data)
	_ = f.SetSheetView(data, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E8EEF7"}, Pattern: 1}})
	req, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "#B42318"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#FDECEC"}, Pattern: 1}})
	for i, fl := range spec.Fields {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(data, cell, fl.Title)
		st := head
		if fl.Required {
			st = req
		}
		_ = f.SetCellStyle(data, cell, cell, st)
		ex, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = f.SetCellValue(data, ex, fl.Example)
		col, _ := excelize.ColumnNumberToName(i + 1)
		_ = f.SetColWidth(data, col, col, float64(max(14, len([]rune(fl.Title))+4)))
	}
	const guide = "راهنما"
	_, _ = f.NewSheet(guide)
	_ = f.SetSheetView(guide, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})
	_ = f.SetCellValue(guide, "A1", spec.Title)
	_ = f.SetCellValue(guide, "A2", spec.Description)
	_ = f.SetCellValue(guide, "A4", "ستون")
	_ = f.SetCellValue(guide, "B4", "الزامی")
	_ = f.SetCellValue(guide, "C4", "توضیح")
	for i, fl := range spec.Fields {
		r := i + 5
		_ = f.SetCellValue(guide, fmt.Sprintf("A%d", r), fl.Title)
		if fl.Required {
			_ = f.SetCellValue(guide, fmt.Sprintf("B%d", r), "بله")
		}
		_ = f.SetCellValue(guide, fmt.Sprintf("C%d", r), fl.Help)
	}
	_ = f.SetColWidth(guide, "A", "A", 26)
	_ = f.SetColWidth(guide, "C", "C", 90)
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func boolPtr(b bool) *bool { return &b }

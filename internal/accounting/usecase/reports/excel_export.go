package reports

import (
	"bytes"
	"fmt"
	"github.com/shopspring/decimal"
	"time"

	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/xuri/excelize/v2"
)

// ExcelExporter — تولید فایل Excel برای هر گزارش
//
// همه exports یک *bytes.Buffer برمی‌گردانند که در HTTP response stream می‌شود
// نکته: نگران RTL خاص فارسی نیستیم — مقادیر شمارشی به ‌صورت LTR نمایش داده می‌شوند
type ExcelExporter struct{}

func NewExcelExporter() *ExcelExporter {
	return &ExcelExporter{}
}

// ── Trial Balance ────────────────────────────────────────────────

func (ex *ExcelExporter) ExportTrialBalance(report *domain.TrialBalanceReport) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "تراز آزمایشی"
	f.SetSheetName("Sheet1", sheet)

	// header style
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{
		NumFmt:    3, // #,##0
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})

	// header row
	// قالب استاندارد ۶ ستونی: مانده اول دوره (خالص) | گردش دوره | مانده پایان دوره (خالص)
	headers := []string{
		"کد", "نام حساب", "نوع",
		"مانده بدهکار اول دوره", "مانده بستانکار اول دوره",
		"گردش بدهکار", "گردش بستانکار",
		"مانده بدهکار پایان دوره", "مانده بستانکار پایان دوره",
	}
	for i, h := range headers {
		cell := fmt.Sprintf("%s1", colLetter(i+1))
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	// data rows
	for i, row := range report.Rows {
		r := i + 2
		f.SetCellValue(sheet, fmt.Sprintf("A%d", r), row.AccountCode)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", r), row.AccountName)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", r), accountTypeLabel(row.AccountType))
		setDecimal(f, sheet, fmt.Sprintf("D%d", r), row.OpeningBalanceDebit)
		setDecimal(f, sheet, fmt.Sprintf("E%d", r), row.OpeningBalanceCredit)
		setDecimal(f, sheet, fmt.Sprintf("F%d", r), row.PeriodDebit)
		setDecimal(f, sheet, fmt.Sprintf("G%d", r), row.PeriodCredit)
		setDecimal(f, sheet, fmt.Sprintf("H%d", r), row.ClosingBalanceDebit)
		setDecimal(f, sheet, fmt.Sprintf("I%d", r), row.ClosingBalanceCredit)
		for col := 'D'; col <= 'I'; col++ {
			f.SetCellStyle(sheet, fmt.Sprintf("%c%d", col, r), fmt.Sprintf("%c%d", col, r), numberStyle)
		}
	}

	// total row
	totalRow := len(report.Rows) + 2
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
		NumFmt:    3,
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})
	f.SetCellValue(sheet, fmt.Sprintf("A%d", totalRow), "")
	f.SetCellValue(sheet, fmt.Sprintf("B%d", totalRow), "جمع کل")
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", totalRow), fmt.Sprintf("B%d", totalRow), totalStyle)
	setDecimal(f, sheet, fmt.Sprintf("D%d", totalRow), report.TotalOpeningBalanceDebit)
	setDecimal(f, sheet, fmt.Sprintf("E%d", totalRow), report.TotalOpeningBalanceCredit)
	setDecimal(f, sheet, fmt.Sprintf("F%d", totalRow), report.TotalPeriodDebit)
	setDecimal(f, sheet, fmt.Sprintf("G%d", totalRow), report.TotalPeriodCredit)
	setDecimal(f, sheet, fmt.Sprintf("H%d", totalRow), report.TotalClosingBalanceDebit)
	setDecimal(f, sheet, fmt.Sprintf("I%d", totalRow), report.TotalClosingBalanceCredit)
	for col := 'D'; col <= 'I'; col++ {
		f.SetCellStyle(sheet, fmt.Sprintf("%c%d", col, totalRow), fmt.Sprintf("%c%d", col, totalRow), totalStyle)
	}

	// column widths
	widths := []float64{12, 35, 12, 18, 18, 18, 18, 18, 18}
	for i, w := range widths {
		f.SetColWidth(sheet, colLetter(i+1), colLetter(i+1), w)
	}

	// freeze header
	f.SetPanes(sheet, &excelize.Panes{Freeze: true, Split: false, YSplit: 1, ActivePane: "bottomLeft", Selection: []excelize.Selection{{SQRef: "A2", ActiveCell: "A2", Pane: "bottomLeft"}}})

	// RTL view
	f.SetSheetView(sheet, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return &buf, nil
}

// ── General Ledger ───────────────────────────────────────────────

func (ex *ExcelExporter) ExportGeneralLedger(report *domain.GeneralLedgerReport) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "دفتر کل"
	f.SetSheetName("Sheet1", sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Alignment: &excelize.Alignment{Horizontal: "right"}})

	// title
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})
	f.SetCellValue(sheet, "A1", fmt.Sprintf("دفتر کل — %s %s", report.AccountCode, report.AccountName))
	f.MergeCell(sheet, "A1", "F1")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	// opening balance
	f.SetCellValue(sheet, "A2", "مانده افتتاحیه:")
	setDecimal(f, sheet, "B2", report.OpeningBalance)
	f.SetCellStyle(sheet, "B2", "B2", numberStyle)

	// headers (row 4)
	headers := []string{"تاریخ", "شماره سند", "شماره روزنامه", "شرح", "بدهکار", "بستانکار", "مانده"}
	for i, h := range headers {
		cell := fmt.Sprintf("%s4", colLetter(i+1))
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	// data
	for i, row := range report.Rows {
		r := i + 5
		f.SetCellValue(sheet, fmt.Sprintf("A%d", r), row.EntryDate.Format("2006-01-02"))
		f.SetCellValue(sheet, fmt.Sprintf("B%d", r), row.DocumentNumber)
		if row.JournalNumber != nil {
			f.SetCellValue(sheet, fmt.Sprintf("C%d", r), *row.JournalNumber)
		}
		desc := row.EntryDescription
		if row.LineDescription != "" {
			desc += " — " + row.LineDescription
		}
		f.SetCellValue(sheet, fmt.Sprintf("D%d", r), desc)
		setDecimal(f, sheet, fmt.Sprintf("E%d", r), row.Debit)
		setDecimal(f, sheet, fmt.Sprintf("F%d", r), row.Credit)
		setDecimal(f, sheet, fmt.Sprintf("G%d", r), row.RunningBalance)
		for col := 'E'; col <= 'G'; col++ {
			f.SetCellStyle(sheet, fmt.Sprintf("%c%d", col, r), fmt.Sprintf("%c%d", col, r), numberStyle)
		}
	}

	// total row
	totalRow := len(report.Rows) + 5
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true}, NumFmt: 3,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})
	f.SetCellValue(sheet, fmt.Sprintf("D%d", totalRow), "جمع")
	setDecimal(f, sheet, fmt.Sprintf("E%d", totalRow), report.TotalDebit)
	setDecimal(f, sheet, fmt.Sprintf("F%d", totalRow), report.TotalCredit)
	setDecimal(f, sheet, fmt.Sprintf("G%d", totalRow), report.ClosingBalance)
	for col := 'D'; col <= 'G'; col++ {
		f.SetCellStyle(sheet, fmt.Sprintf("%c%d", col, totalRow), fmt.Sprintf("%c%d", col, totalRow), totalStyle)
	}

	widths := []float64{14, 14, 16, 40, 16, 16, 18}
	for i, w := range widths {
		f.SetColWidth(sheet, colLetter(i+1), colLetter(i+1), w)
	}
	f.SetSheetView(sheet, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return &buf, nil
}

// ── Balance Sheet ────────────────────────────────────────────────

func (ex *ExcelExporter) ExportBalanceSheet(report *domain.BalanceSheetReport) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "ترازنامه"
	f.SetSheetName("Sheet1", sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Alignment: &excelize.Alignment{Horizontal: "right"}})
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})
	sectionStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 12}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E5E7EB"}}})
	totalStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 3, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}}})

	// title
	f.SetCellValue(sheet, "A1", fmt.Sprintf("ترازنامه به تاریخ %s", report.AsOfDate.Format("2006-01-02")))
	f.MergeCell(sheet, "A1", "C1")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	// header (ستون‌های مقایسه فقط وقتی فعال باشد)
	comparative := report.CompareDate != nil
	f.SetCellValue(sheet, "A3", "کد")
	f.SetCellValue(sheet, "B3", "شرح")
	f.SetCellValue(sheet, "C3", "مبلغ")
	hdrCells := []string{"A3", "B3", "C3"}
	if comparative {
		f.SetCellValue(sheet, "D3", report.CompareLabel)
		f.SetCellValue(sheet, "E3", "تغییر")
		f.SetCellValue(sheet, "F3", "درصد تغییر")
		hdrCells = append(hdrCells, "D3", "E3", "F3")
	}
	for _, c := range hdrCells {
		f.SetCellStyle(sheet, c, c, headerStyle)
	}

	// helpers
	row := 4
	writeTree := func(items []*domain.BalanceSheetItem) {
		for _, item := range items {
			writeBalanceItem(f, sheet, &row, item, numberStyle)
		}
	}

	// Assets
	f.SetCellValue(sheet, fmt.Sprintf("A%d", row), "")
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "دارایی‌ها")
	f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row))
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row), sectionStyle)
	row++
	writeTree(report.Assets)
	// total assets
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "جمع کل دارایی‌ها")
	setDecimal(f, sheet, fmt.Sprintf("C%d", row), report.TotalAssets)
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("C%d", row), totalStyle)
	row += 2

	// Liabilities
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "بدهی‌ها")
	f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row))
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row), sectionStyle)
	row++
	writeTree(report.Liabilities)
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "جمع کل بدهی‌ها")
	setDecimal(f, sheet, fmt.Sprintf("C%d", row), report.TotalLiabilities)
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("C%d", row), totalStyle)
	row += 2

	// Equity
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "حقوق صاحبان سهام")
	f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row))
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row), sectionStyle)
	row++
	writeTree(report.Equity)
	if !report.NetIncomeOfPeriod.IsZero() {
		f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "سود (زیان) دوره جاری")
		setDecimal(f, sheet, fmt.Sprintf("C%d", row), report.NetIncomeOfPeriod)
		f.SetCellStyle(sheet, fmt.Sprintf("C%d", row), fmt.Sprintf("C%d", row), numberStyle)
		row++
	}
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "جمع کل حقوق صاحبان")
	setDecimal(f, sheet, fmt.Sprintf("C%d", row), report.TotalEquity.Add(report.NetIncomeOfPeriod))
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("C%d", row), totalStyle)

	// widths
	f.SetColWidth(sheet, "A", "A", 14)
	f.SetColWidth(sheet, "B", "B", 45)
	f.SetColWidth(sheet, "C", "C", 22)
	f.SetSheetView(sheet, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return &buf, nil
}

func writeBalanceItem(f *excelize.File, sheet string, rowPtr *int, item *domain.BalanceSheetItem, numberStyle int) {
	indent := ""
	for i := 0; i < item.Level; i++ {
		indent += "    "
	}
	f.SetCellValue(sheet, fmt.Sprintf("A%d", *rowPtr), item.AccountCode)
	f.SetCellValue(sheet, fmt.Sprintf("B%d", *rowPtr), indent+item.AccountName)
	setDecimal(f, sheet, fmt.Sprintf("C%d", *rowPtr), item.Balance)
	f.SetCellStyle(sheet, fmt.Sprintf("C%d", *rowPtr), fmt.Sprintf("C%d", *rowPtr), numberStyle)
	if item.CompareBalance != nil {
		setDecimal(f, sheet, fmt.Sprintf("D%d", *rowPtr), *item.CompareBalance)
		if item.Variance != nil {
			setDecimal(f, sheet, fmt.Sprintf("E%d", *rowPtr), *item.Variance)
		}
		if item.VariancePercent != nil {
			f.SetCellValue(sheet, fmt.Sprintf("F%d", *rowPtr), item.VariancePercent.String()+"%")
		}
		f.SetCellStyle(sheet, fmt.Sprintf("D%d", *rowPtr), fmt.Sprintf("E%d", *rowPtr), numberStyle)
	}
	*rowPtr++
	for _, c := range item.Children {
		writeBalanceItem(f, sheet, rowPtr, c, numberStyle)
	}
}

// ── Profit & Loss ────────────────────────────────────────────────

func (ex *ExcelExporter) ExportPnL(report *domain.PnLReport) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "سود و زیان"
	f.SetSheetName("Sheet1", sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Alignment: &excelize.Alignment{Horizontal: "right"}})
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})
	sectionStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 12}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E5E7EB"}}})
	totalStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 3, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}}})

	f.SetCellValue(sheet, "A1", fmt.Sprintf("صورت سود و زیان — از %s تا %s",
		report.FromDate.Format("2006-01-02"), report.ToDate.Format("2006-01-02")))
	f.MergeCell(sheet, "A1", "C1")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	f.SetCellValue(sheet, "A3", "کد")
	f.SetCellValue(sheet, "B3", "شرح")
	f.SetCellValue(sheet, "C3", "مبلغ")
	for _, c := range []string{"A3", "B3", "C3"} {
		f.SetCellStyle(sheet, c, c, headerStyle)
	}

	row := 4
	writeTree := func(items []*domain.PnLItem) {
		for _, item := range items {
			writePnLItem(f, sheet, &row, item, numberStyle)
		}
	}

	// Revenues
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "درآمدها")
	f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row))
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row), sectionStyle)
	row++
	writeTree(report.Revenues)
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "جمع درآمدها")
	setDecimal(f, sheet, fmt.Sprintf("C%d", row), report.TotalRevenue)
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("C%d", row), totalStyle)
	row += 2

	// Expenses
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "هزینه‌ها")
	f.MergeCell(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row))
	f.SetCellStyle(sheet, fmt.Sprintf("A%d", row), fmt.Sprintf("C%d", row), sectionStyle)
	row++
	writeTree(report.Expenses)
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), "جمع هزینه‌ها")
	setDecimal(f, sheet, fmt.Sprintf("C%d", row), report.TotalExpense)
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("C%d", row), totalStyle)
	row += 2

	// Net Income
	netLabel := "سود خالص"
	if report.NetIncome.IsNegative() {
		netLabel = "زیان خالص"
	}
	f.SetCellValue(sheet, fmt.Sprintf("B%d", row), netLabel)
	setDecimal(f, sheet, fmt.Sprintf("C%d", row), report.NetIncome)
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", row), fmt.Sprintf("C%d", row), totalStyle)

	f.SetColWidth(sheet, "A", "A", 14)
	f.SetColWidth(sheet, "B", "B", 45)
	f.SetColWidth(sheet, "C", "C", 22)
	f.SetSheetView(sheet, 0, &excelize.ViewOptions{RightToLeft: boolPtr(true)})

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return &buf, nil
}

func writePnLItem(f *excelize.File, sheet string, rowPtr *int, item *domain.PnLItem, numberStyle int) {
	indent := ""
	for i := 0; i < item.Level; i++ {
		indent += "    "
	}
	f.SetCellValue(sheet, fmt.Sprintf("A%d", *rowPtr), item.AccountCode)
	f.SetCellValue(sheet, fmt.Sprintf("B%d", *rowPtr), indent+item.AccountName)
	setDecimal(f, sheet, fmt.Sprintf("C%d", *rowPtr), item.Amount)
	f.SetCellStyle(sheet, fmt.Sprintf("C%d", *rowPtr), fmt.Sprintf("C%d", *rowPtr), numberStyle)
	*rowPtr++
	for _, c := range item.Children {
		writePnLItem(f, sheet, rowPtr, c, numberStyle)
	}
}

// ── Helpers ──────────────────────────────────────────────────────

func colLetter(n int) string {
	// 1=A, 2=B, ..., 26=Z, 27=AA
	if n <= 26 {
		return string(rune('A' + n - 1))
	}
	first := (n - 1) / 26
	second := (n - 1) % 26
	return string(rune('A'+first-1)) + string(rune('A'+second))
}

func setDecimal(f *excelize.File, sheet, cell string, v interface{}) {
	type stringer interface {
		String() string
	}
	if s, ok := v.(stringer); ok {
		// تبدیل به float برای استایل عددی
		strVal := s.String()
		var floatVal float64
		fmt.Sscanf(strVal, "%f", &floatVal)
		f.SetCellValue(sheet, cell, floatVal)
	} else {
		f.SetCellValue(sheet, cell, v)
	}
}

func boolPtr(b bool) *bool { return &b }

func accountTypeLabel(t domain.AccountType) string {
	switch t {
	case domain.AccountTypeAsset:
		return "دارایی"
	case domain.AccountTypeLiability:
		return "بدهی"
	case domain.AccountTypeEquity:
		return "حقوق صاحبان"
	case domain.AccountTypeRevenue:
		return "درآمد"
	case domain.AccountTypeExpense:
		return "هزینه"
	case domain.AccountTypeContraAsset:
		return "کاهنده دارایی"
	case domain.AccountTypeContraRevenue:
		return "کاهنده درآمد"
	}
	return string(t)
}

// silence unused import
var _ = time.Now

// ── دفتر روزنامه ──────────────────────────────────────────────────

// ExportJournalLedger — خروجی Excel دفتر روزنامه (هر سند با خطوطش)
func (ex *ExcelExporter) ExportJournalLedger(rows []*domain.JournalLedgerRow) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "دفتر روزنامه"
	f.SetSheetName("Sheet1", sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Alignment: &excelize.Alignment{Horizontal: "right"}})
	docStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true}, NumFmt: 3,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"E5E7EB"}},
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})

	headers := []string{"تاریخ", "شماره سند", "ردیف", "کد حساب", "نام حساب", "تفصیلی", "شرح", "بدهکار", "بستانکار"}
	for i, h := range headers {
		cell := fmt.Sprintf("%s1", colLetter(i+1))
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	r := 2
	var grandDebit, grandCredit = decimal.Zero, decimal.Zero
	for _, doc := range rows {
		// ردیف سرگروه سند
		f.SetCellValue(sheet, fmt.Sprintf("A%d", r), doc.EntryDate.Format("2006-01-02"))
		f.SetCellValue(sheet, fmt.Sprintf("B%d", r), doc.DocumentNumber)
		f.SetCellValue(sheet, fmt.Sprintf("G%d", r), doc.Description)
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("I%d", r), docStyle)
		r++
		for _, ln := range doc.Lines {
			f.SetCellValue(sheet, fmt.Sprintf("C%d", r), ln.LineNo)
			f.SetCellValue(sheet, fmt.Sprintf("D%d", r), ln.AccountCode)
			f.SetCellValue(sheet, fmt.Sprintf("E%d", r), ln.AccountName)
			f.SetCellValue(sheet, fmt.Sprintf("F%d", r), ln.DimensionsLabel)
			f.SetCellValue(sheet, fmt.Sprintf("G%d", r), ln.Description)
			if ln.Debit.IsPositive() {
				setDecimal(f, sheet, fmt.Sprintf("H%d", r), ln.Debit)
			}
			if ln.Credit.IsPositive() {
				setDecimal(f, sheet, fmt.Sprintf("I%d", r), ln.Credit)
			}
			f.SetCellStyle(sheet, fmt.Sprintf("H%d", r), fmt.Sprintf("I%d", r), numberStyle)
			r++
		}
		grandDebit = grandDebit.Add(doc.TotalDebit)
		grandCredit = grandCredit.Add(doc.TotalCredit)
	}

	// جمع کل
	f.SetCellValue(sheet, fmt.Sprintf("G%d", r), "جمع کل")
	setDecimal(f, sheet, fmt.Sprintf("H%d", r), grandDebit)
	setDecimal(f, sheet, fmt.Sprintf("I%d", r), grandCredit)
	f.SetCellStyle(sheet, fmt.Sprintf("G%d", r), fmt.Sprintf("I%d", r), totalStyle)

	f.SetColWidth(sheet, "A", "A", 12)
	f.SetColWidth(sheet, "B", "C", 9)
	f.SetColWidth(sheet, "D", "D", 10)
	f.SetColWidth(sheet, "E", "E", 30)
	f.SetColWidth(sheet, "F", "G", 32)
	f.SetColWidth(sheet, "H", "I", 18)
	f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write excel: %w", err)
	}
	return buf, nil
}

// ── دفتر معین ─────────────────────────────────────────────────────

// ExportSubsidiaryLedger — خروجی Excel دفتر معین (گروه‌بندی بر اساس تفصیلی)
// مانده به‌صورت دو ستون «مانده بدهکار | مانده بستانکار» (نه عدد منفی).
func (ex *ExcelExporter) ExportSubsidiaryLedger(report *domain.SubsidiaryLedgerReport) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "دفتر معین"
	f.SetSheetName("Sheet1", sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Alignment: &excelize.Alignment{Horizontal: "right"}})
	groupStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DBEAFE"}},
	})
	totalStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true}, NumFmt: 3,
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}},
		Alignment: &excelize.Alignment{Horizontal: "right"},
	})
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})

	f.SetCellValue(sheet, "A1", fmt.Sprintf("دفتر معین — %s %s", report.AccountCode, report.AccountName))
	f.MergeCell(sheet, "A1", "H1")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	headers := []string{"تاریخ", "شماره سند", "شرح", "بدهکار", "بستانکار", "مانده بدهکار", "مانده بستانکار"}
	for i, h := range headers {
		cell := fmt.Sprintf("%s3", colLetter(i+1))
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	// تقسیم مانده‌ی علامت‌دار به دو ستون
	splitBal := func(v decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
		if v.IsNegative() {
			return decimal.Zero, v.Neg()
		}
		return v, decimal.Zero
	}

	r := 4
	for _, g := range report.Groups {
		// سرگروه تفصیلی + مانده اول دوره
		f.SetCellValue(sheet, fmt.Sprintf("A%d", r), g.GroupLabel)
		f.MergeCell(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("C%d", r))
		od, oc := splitBal(g.OpeningBalance)
		f.SetCellValue(sheet, fmt.Sprintf("C%d", r), "مانده اول دوره")
		setDecimal(f, sheet, fmt.Sprintf("F%d", r), od)
		setDecimal(f, sheet, fmt.Sprintf("G%d", r), oc)
		f.SetCellStyle(sheet, fmt.Sprintf("A%d", r), fmt.Sprintf("G%d", r), groupStyle)
		r++
		for _, row := range g.Rows {
			f.SetCellValue(sheet, fmt.Sprintf("A%d", r), row.EntryDate.Format("2006-01-02"))
			f.SetCellValue(sheet, fmt.Sprintf("B%d", r), row.DocumentNumber)
			desc := row.LineDescription
			if desc == "" {
				desc = row.EntryDescription
			}
			f.SetCellValue(sheet, fmt.Sprintf("C%d", r), desc)
			if row.Debit.IsPositive() {
				setDecimal(f, sheet, fmt.Sprintf("D%d", r), row.Debit)
			}
			if row.Credit.IsPositive() {
				setDecimal(f, sheet, fmt.Sprintf("E%d", r), row.Credit)
			}
			bd, bc := splitBal(row.RunningBalance)
			setDecimal(f, sheet, fmt.Sprintf("F%d", r), bd)
			setDecimal(f, sheet, fmt.Sprintf("G%d", r), bc)
			f.SetCellStyle(sheet, fmt.Sprintf("D%d", r), fmt.Sprintf("G%d", r), numberStyle)
			r++
		}
		// جمع گروه
		f.SetCellValue(sheet, fmt.Sprintf("C%d", r), "جمع "+g.GroupLabel)
		setDecimal(f, sheet, fmt.Sprintf("D%d", r), g.TotalDebit)
		setDecimal(f, sheet, fmt.Sprintf("E%d", r), g.TotalCredit)
		cd, cc := splitBal(g.ClosingBalance)
		setDecimal(f, sheet, fmt.Sprintf("F%d", r), cd)
		setDecimal(f, sheet, fmt.Sprintf("G%d", r), cc)
		f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("G%d", r), totalStyle)
		r += 2
	}

	f.SetColWidth(sheet, "A", "A", 12)
	f.SetColWidth(sheet, "B", "B", 10)
	f.SetColWidth(sheet, "C", "C", 40)
	f.SetColWidth(sheet, "D", "G", 18)
	f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 3, TopLeftCell: "A4", ActivePane: "bottomLeft"})

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write excel: %w", err)
	}
	return buf, nil
}

// ── تراز تفصیلی شناور ───────────────────────────────────────────

func (ex *ExcelExporter) ExportFloatingTrialBalance(report *domain.FloatingTrialBalanceReport) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "تراز تفصیلی"
	f.SetSheetName("Sheet1", sheet)
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Alignment: &excelize.Alignment{Horizontal: "right"}})
	totalStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 3,
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}}, Alignment: &excelize.Alignment{Horizontal: "right"}})
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})

	title := "تراز تفصیلی — " + report.TafsiliTypeName
	if report.AccountCode != "" {
		title += " — " + report.AccountCode + " " + report.AccountName
	}
	f.SetCellValue(sheet, "A1", title)
	f.MergeCell(sheet, "A1", "H1")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	headers := []string{"کد", "تفصیلی", "مانده بدهکار اول دوره", "مانده بستانکار اول دوره", "گردش بدهکار", "گردش بستانکار", "مانده بدهکار پایان دوره", "مانده بستانکار پایان دوره"}
	for i, h := range headers {
		cell := fmt.Sprintf("%s3", colLetter(i+1))
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}
	r := 4
	for _, row := range report.Rows {
		f.SetCellValue(sheet, fmt.Sprintf("A%d", r), row.FloatingSubCode)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", r), row.FloatingSubName)
		setDecimal(f, sheet, fmt.Sprintf("C%d", r), row.OpeningBalanceDebit)
		setDecimal(f, sheet, fmt.Sprintf("D%d", r), row.OpeningBalanceCredit)
		setDecimal(f, sheet, fmt.Sprintf("E%d", r), row.PeriodDebit)
		setDecimal(f, sheet, fmt.Sprintf("F%d", r), row.PeriodCredit)
		setDecimal(f, sheet, fmt.Sprintf("G%d", r), row.ClosingBalanceDebit)
		setDecimal(f, sheet, fmt.Sprintf("H%d", r), row.ClosingBalanceCredit)
		f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("H%d", r), numberStyle)
		r++
	}
	f.SetCellValue(sheet, fmt.Sprintf("B%d", r), "جمع کل")
	setDecimal(f, sheet, fmt.Sprintf("C%d", r), report.TotalOpeningBalanceDebit)
	setDecimal(f, sheet, fmt.Sprintf("D%d", r), report.TotalOpeningBalanceCredit)
	setDecimal(f, sheet, fmt.Sprintf("E%d", r), report.TotalPeriodDebit)
	setDecimal(f, sheet, fmt.Sprintf("F%d", r), report.TotalPeriodCredit)
	setDecimal(f, sheet, fmt.Sprintf("G%d", r), report.TotalClosingBalanceDebit)
	setDecimal(f, sheet, fmt.Sprintf("H%d", r), report.TotalClosingBalanceCredit)
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("H%d", r), totalStyle)
	f.SetColWidth(sheet, "A", "A", 12)
	f.SetColWidth(sheet, "B", "B", 34)
	f.SetColWidth(sheet, "C", "H", 20)
	f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 3, TopLeftCell: "A4", ActivePane: "bottomLeft"})
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write excel: %w", err)
	}
	return buf, nil
}

// ── سن مطالبات / بدهی‌ها ─────────────────────────────────────────

func (ex *ExcelExporter) ExportAging(report *domain.AgingReport) (*bytes.Buffer, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "سن مطالبات"
	if report.Direction == "payable" {
		sheet = "سن بدهی‌ها"
	}
	f.SetSheetName("Sheet1", sheet)
	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2937"}},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	numberStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3, Alignment: &excelize.Alignment{Horizontal: "right"}})
	totalStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, NumFmt: 3,
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"F3F4F6"}}, Alignment: &excelize.Alignment{Horizontal: "right"}})
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14}})

	f.SetCellValue(sheet, "A1", fmt.Sprintf("%s — %s %s — به تاریخ %s", sheet, report.AccountCode, report.AccountName, report.AsOfDate.Format("2006-01-02")))
	f.MergeCell(sheet, "A1", "H1")
	f.SetCellStyle(sheet, "A1", "A1", titleStyle)

	headers := append([]string{"کد", report.DimensionType, "مانده"}, report.BucketLabels...)
	headers = append(headers, "قدیمی‌ترین (روز)")
	for i, h := range headers {
		cell := fmt.Sprintf("%s3", colLetter(i+1))
		f.SetCellValue(sheet, cell, h)
		f.SetCellStyle(sheet, cell, cell, headerStyle)
	}
	r := 4
	nb := len(report.BucketLabels)
	for _, row := range report.Rows {
		f.SetCellValue(sheet, fmt.Sprintf("A%d", r), row.FloatingSubCode)
		f.SetCellValue(sheet, fmt.Sprintf("B%d", r), row.FloatingSubName)
		setDecimal(f, sheet, fmt.Sprintf("C%d", r), row.Balance)
		for i, v := range row.Buckets {
			setDecimal(f, sheet, fmt.Sprintf("%s%d", colLetter(4+i), r), v)
		}
		f.SetCellValue(sheet, fmt.Sprintf("%s%d", colLetter(4+nb), r), row.OldestDays)
		f.SetCellStyle(sheet, fmt.Sprintf("C%d", r), fmt.Sprintf("%s%d", colLetter(3+nb), r), numberStyle)
		r++
	}
	f.SetCellValue(sheet, fmt.Sprintf("B%d", r), "جمع کل")
	setDecimal(f, sheet, fmt.Sprintf("C%d", r), report.Total)
	for i, v := range report.BucketTotals {
		setDecimal(f, sheet, fmt.Sprintf("%s%d", colLetter(4+i), r), v)
	}
	f.SetCellStyle(sheet, fmt.Sprintf("B%d", r), fmt.Sprintf("%s%d", colLetter(3+nb), r), totalStyle)
	f.SetColWidth(sheet, "A", "A", 12)
	f.SetColWidth(sheet, "B", "B", 34)
	f.SetColWidth(sheet, "C", colLetter(4+nb), 18)
	f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 3, TopLeftCell: "A4", ActivePane: "bottomLeft"})
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("write excel: %w", err)
	}
	return buf, nil
}

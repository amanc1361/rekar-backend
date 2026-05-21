package reports

import (
	"bytes"
	"fmt"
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
	headers := []string{
		"کد", "نام حساب", "نوع",
		"بدهکار افتتاحیه", "بستانکار افتتاحیه",
		"بدهکار دوره", "بستانکار دوره",
		"بدهکار اختتامیه", "بستانکار اختتامیه",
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
		setDecimal(f, sheet, fmt.Sprintf("D%d", r), row.OpeningDebit)
		setDecimal(f, sheet, fmt.Sprintf("E%d", r), row.OpeningCredit)
		setDecimal(f, sheet, fmt.Sprintf("F%d", r), row.PeriodDebit)
		setDecimal(f, sheet, fmt.Sprintf("G%d", r), row.PeriodCredit)
		setDecimal(f, sheet, fmt.Sprintf("H%d", r), row.ClosingDebit)
		setDecimal(f, sheet, fmt.Sprintf("I%d", r), row.ClosingCredit)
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
	setDecimal(f, sheet, fmt.Sprintf("D%d", totalRow), report.TotalOpeningDebit)
	setDecimal(f, sheet, fmt.Sprintf("E%d", totalRow), report.TotalOpeningCredit)
	setDecimal(f, sheet, fmt.Sprintf("F%d", totalRow), report.TotalPeriodDebit)
	setDecimal(f, sheet, fmt.Sprintf("G%d", totalRow), report.TotalPeriodCredit)
	setDecimal(f, sheet, fmt.Sprintf("H%d", totalRow), report.TotalClosingDebit)
	setDecimal(f, sheet, fmt.Sprintf("I%d", totalRow), report.TotalClosingCredit)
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

	// header
	f.SetCellValue(sheet, "A3", "کد")
	f.SetCellValue(sheet, "B3", "شرح")
	f.SetCellValue(sheet, "C3", "مبلغ")
	for _, c := range []string{"A3", "B3", "C3"} {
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

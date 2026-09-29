package reports

import (
	"bytes"
	"fmt"

	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/pkg/xlsxreport"
	"github.com/shopspring/decimal"
)

// ── خروجی Excel گزارش‌های انبار ───────────────────────────────────
//
// همه با قالب مشترک pkg/xlsxreport ساخته می‌شوند تا ظاهر و رفتار
// (راست‌به‌چپ، فریز هدر، فرمت عدد، سطر جمع) در کل سیستم یکسان باشد.

// movementLabel — برچسب فارسی نوع حرکت
func movementLabel(t domain.StockMovementType) string {
	switch t {
	case domain.MoveIn:
		return "ورود"
	case domain.MoveOut:
		return "خروج"
	case domain.MoveTransferIn:
		return "انتقال ورودی"
	case domain.MoveTransferOut:
		return "انتقال خروجی"
	case domain.MoveAdjustmentIn:
		return "اصلاح (افزایش)"
	case domain.MoveAdjustmentOut:
		return "اصلاح (کاهش)"
	case domain.MoveOpening:
		return "موجودی اولیه"
	}
	return string(t)
}


// KardexExcelInput — ورودی خروجی کاردکس
type KardexExcelInput struct {
	ProductCode   string
	ProductName   string
	BaseUnit      string
	WarehouseName string // خالی = همه‌ی انبارها
	PeriodLabel   string // «۱۴۰۴/۰۱/۰۱ تا ۱۴۰۴/۰۳/۳۱»
	OpeningQty    decimal.Decimal
	OpeningValue  decimal.Decimal
	Movements     []*domain.StockMovement
	// DateLabels — تاریخ جلالی هر حرکت (هم‌ترتیب با Movements)
	// HideMoney — بدون ستون‌های مبلغی (کاربر بدون مجوز حسابداری)
	HideMoney bool
	DateLabels []string
}

// ExportKardex — کارت انبار یک کالا با مانده‌ی ابتدای دوره و گردش
func ExportKardex(in KardexExcelInput) (*bytes.Buffer, error) {
	sub := []string{fmt.Sprintf("کالا: %s — %s", in.ProductCode, in.ProductName)}
	if in.WarehouseName != "" {
		sub = append(sub, "انبار: "+in.WarehouseName)
	} else {
		sub = append(sub, "همه‌ی انبارها")
	}
	if in.PeriodLabel != "" {
		sub = append(sub, "دوره: "+in.PeriodLabel)
	}

	t := xlsxreport.Table{
		SheetName: "کاردکس",
		Title:     "کارت انبار (کاردکس)",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "تاریخ", Kind: xlsxreport.KindDate},
			{Header: "نوع حرکت", Kind: xlsxreport.KindCenter},
			{Header: "مقدار ورود", Kind: xlsxreport.KindQty},
			{Header: "مقدار خروج", Kind: xlsxreport.KindQty},
			{Header: "بهای واحد", Kind: xlsxreport.KindMoney},
			{Header: "مبلغ", Kind: xlsxreport.KindMoney},
			{Header: "مانده مقدار", Kind: xlsxreport.KindQty},
			{Header: "مانده ارزش", Kind: xlsxreport.KindMoney},
		},
	}

	// سطر مانده‌ی ابتدای دوره — بدون این، کاردکس بازه‌ای گمراه‌کننده است
	t.Rows = append(t.Rows, []any{
		"", "مانده ابتدای دوره", nil, nil, nil, nil, in.OpeningQty, in.OpeningValue,
	})

	totalIn, totalOut := decimal.Zero, decimal.Zero
	totalInVal, totalOutVal := decimal.Zero, decimal.Zero
	for i, m := range in.Movements {
		date := ""
		if i < len(in.DateLabels) {
			date = in.DateLabels[i]
		}
		// quantity علامت‌دار است: مثبت = افزایش موجودی، منفی = کاهش.
		// ستون ورود/خروج را از روی علامت تفکیک می‌کنیم (نه از نوع حرکت)،
		// تا حرکات معکوسِ ابطال در ستون درست بنشینند.
		var inQty, outQty any
		if m.Quantity.IsNegative() {
			abs := m.Quantity.Abs()
			outQty = abs
			totalOut = totalOut.Add(abs)
			totalOutVal = totalOutVal.Add(m.TotalCost.Abs())
		} else {
			inQty = m.Quantity
			totalIn = totalIn.Add(m.Quantity)
			totalInVal = totalInVal.Add(m.TotalCost)
		}
		t.Rows = append(t.Rows, []any{
			date, movementLabel(m.MovementType), inQty, outQty,
			m.UnitCost, m.TotalCost, m.BalanceAfterQty, m.BalanceAfterValue,
		})
	}

	closingQty, closingVal := in.OpeningQty, in.OpeningValue
	if n := len(in.Movements); n > 0 {
		closingQty = in.Movements[n-1].BalanceAfterQty
		closingVal = in.Movements[n-1].BalanceAfterValue
	}
	t.Totals = []any{
		"", "جمع دوره", totalIn, totalOut, nil,
		totalInVal.Sub(totalOutVal), closingQty, closingVal,
	}
	return buildReport(t, in.HideMoney)
}

// need — مقدار کسری تا نقطه‌ی سفارش
func need(r *domain.StockBalanceRow) decimal.Decimal {
	target := decimal.Zero
	if r.ReorderPoint != nil {
		target = *r.ReorderPoint
	}
	if d := target.Sub(r.Quantity); d.IsPositive() {
		return d
	}
	return decimal.Zero
}

// ExportLowStock — کالاهای زیر نقطه‌ی سفارش
func ExportLowStock(rows []*domain.StockBalanceRow, warehouseName string, hideMoney bool) (*bytes.Buffer, error) {
	sub := []string{}
	if warehouseName != "" {
		sub = append(sub, "انبار: "+warehouseName)
	}
	sub = append(sub, fmt.Sprintf("%d قلم نیازمند سفارش", len(rows)))

	t := xlsxreport.Table{
		SheetName: "کمبود موجودی",
		Title:     "کالاهای نیازمند سفارش",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "کد کالا", Kind: xlsxreport.KindCenter},
			{Header: "نام کالا", Kind: xlsxreport.KindText, Width: 30},
			{Header: "انبار", Kind: xlsxreport.KindText},
			{Header: "واحد", Kind: xlsxreport.KindCenter, Width: 10},
			{Header: "موجودی فعلی", Kind: xlsxreport.KindQty},
			{Header: "نقطه سفارش", Kind: xlsxreport.KindQty},
			{Header: "مقدار مورد نیاز", Kind: xlsxreport.KindQty},
		},
	}
	totalNeed := decimal.Zero
	for _, r := range rows {
		var reorder any
		if r.ReorderPoint != nil {
			reorder = *r.ReorderPoint
		}
		t.Rows = append(t.Rows, []any{
			r.ProductCode, r.ProductName, r.WarehouseName, r.BaseUnit,
			r.Quantity, reorder, need(r),
		})
		totalNeed = totalNeed.Add(need(r))
	}
	t.Totals = []any{"جمع", "", "", "", nil, nil, totalNeed}
	return buildReport(t, hideMoney)
}

// ExportValuation — ارزش ریالی موجودی به تفکیک کالا و انبار
func ExportValuation(rows []*domain.StockBalanceRow, asOfLabel string, hideMoney bool) (*bytes.Buffer, error) {
	sub := []string{}
	if asOfLabel != "" {
		sub = append(sub, "تاریخ: "+asOfLabel)
	}
	t := xlsxreport.Table{
		SheetName: "ارزش موجودی",
		Title:     "ارزش ریالی موجودی انبار",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "کد کالا", Kind: xlsxreport.KindCenter},
			{Header: "نام کالا", Kind: xlsxreport.KindText, Width: 30},
			{Header: "انبار", Kind: xlsxreport.KindText},
			{Header: "واحد", Kind: xlsxreport.KindCenter, Width: 10},
			{Header: "موجودی", Kind: xlsxreport.KindQty},
			{Header: "بهای میانگین", Kind: xlsxreport.KindMoney},
			{Header: "ارزش کل", Kind: xlsxreport.KindMoney},
		},
	}
	totalValue := decimal.Zero
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.ProductCode, r.ProductName, r.WarehouseName, r.BaseUnit,
			r.Quantity, r.AvgCost, r.TotalValue,
		})
		totalValue = totalValue.Add(r.TotalValue)
	}
	t.Totals = []any{"جمع کل", "", "", "", nil, nil, totalValue}
	return buildReport(t, hideMoney)
}

// ExportValuationSummary — خلاصه‌ی ارزش موجودی به تفکیک انبار
func ExportValuationSummary(rows []*InventoryValuationRow, hideMoney bool) (*bytes.Buffer, error) {
	t := xlsxreport.Table{
		SheetName: "خلاصه ارزش",
		Title:     "خلاصه ارزش موجودی به تفکیک انبار",
		Columns: []xlsxreport.Column{
			{Header: "انبار", Kind: xlsxreport.KindText, Width: 28},
			{Header: "تعداد اقلام", Kind: xlsxreport.KindNumber},
			{Header: "جمع مقدار", Kind: xlsxreport.KindQty},
			{Header: "ارزش کل", Kind: xlsxreport.KindMoney},
		},
	}
	totalCount := 0
	totalQty, totalValue := decimal.Zero, decimal.Zero
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{r.WarehouseName, r.ItemCount, r.TotalQuantity, r.TotalValue})
		totalCount += r.ItemCount
		totalQty = totalQty.Add(r.TotalQuantity)
		totalValue = totalValue.Add(r.TotalValue)
	}
	t.Totals = []any{"جمع کل", totalCount, totalQty, totalValue}
	return buildReport(t, hideMoney)
}

// ExportGoodsMovement — گردش کالا در یک بازه
func ExportGoodsMovement(rows []*domain.GoodsMovementRow, periodLabel, warehouseName string, hideMoney bool) (*bytes.Buffer, error) {
	sub := []string{}
	if warehouseName != "" {
		sub = append(sub, "انبار: "+warehouseName)
	}
	if periodLabel != "" {
		sub = append(sub, "دوره: "+periodLabel)
	}
	t := xlsxreport.Table{
		SheetName: "گردش کالا",
		Title:     "گردش کالا",
		Subtitle:  sub,
		Columns: []xlsxreport.Column{
			{Header: "کد کالا", Kind: xlsxreport.KindCenter},
			{Header: "نام کالا", Kind: xlsxreport.KindText, Width: 30},
			{Header: "واحد", Kind: xlsxreport.KindCenter, Width: 10},
			{Header: "مقدار اول دوره", Kind: xlsxreport.KindQty},
			{Header: "ارزش اول دوره", Kind: xlsxreport.KindMoney},
			{Header: "مقدار ورود", Kind: xlsxreport.KindQty},
			{Header: "ارزش ورود", Kind: xlsxreport.KindMoney},
			{Header: "مقدار خروج", Kind: xlsxreport.KindQty},
			{Header: "ارزش خروج", Kind: xlsxreport.KindMoney},
			{Header: "مقدار پایان دوره", Kind: xlsxreport.KindQty},
			{Header: "ارزش پایان دوره", Kind: xlsxreport.KindMoney},
		},
	}
	var tOQ, tOV, tIQ, tIV, tUQ, tUV, tCQ, tCV decimal.Decimal
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.ProductCode, r.ProductName, r.BaseUnit,
			r.OpeningQty, r.OpeningValue, r.InQty, r.InValue,
			r.OutQty, r.OutValue, r.ClosingQty, r.ClosingValue,
		})
		tOQ, tOV = tOQ.Add(r.OpeningQty), tOV.Add(r.OpeningValue)
		tIQ, tIV = tIQ.Add(r.InQty), tIV.Add(r.InValue)
		tUQ, tUV = tUQ.Add(r.OutQty), tUV.Add(r.OutValue)
		tCQ, tCV = tCQ.Add(r.ClosingQty), tCV.Add(r.ClosingValue)
	}
	t.Totals = []any{"جمع کل", "", "", tOQ, tOV, tIQ, tIV, tUQ, tUV, tCQ, tCV}
	return buildReport(t, hideMoney)
}


// ExportReorderSuggestions — پیشنهاد سفارش خرید
func ExportReorderSuggestions(rows []*domain.ReorderRow, lookbackDays, coverageDays int, hideMoney bool) (*bytes.Buffer, error) {
	t := xlsxreport.Table{
		SheetName: "پیشنهاد سفارش",
		Title:     "پیشنهاد سفارش خرید",
		Subtitle: []string{
			fmt.Sprintf("سرعت فروش بر اساس %d روز اخیر — افق پوشش %d روز", lookbackDays, coverageDays),
			fmt.Sprintf("%d قلم نیازمند سفارش", len(rows)),
		},
		Columns: []xlsxreport.Column{
			{Header: "کد کالا", Kind: xlsxreport.KindCenter},
			{Header: "نام کالا", Kind: xlsxreport.KindText, Width: 30},
			{Header: "واحد", Kind: xlsxreport.KindCenter, Width: 10},
			{Header: "موجودی", Kind: xlsxreport.KindQty},
			{Header: "فروش دوره", Kind: xlsxreport.KindQty},
			{Header: "فروش روزانه", Kind: xlsxreport.KindQty},
			{Header: "روز باقی‌مانده", Kind: xlsxreport.KindQty},
			{Header: "مقدار پیشنهادی", Kind: xlsxreport.KindQty},
			{Header: "تأمین‌کننده اخیر", Kind: xlsxreport.KindText},
			{Header: "آخرین قیمت", Kind: xlsxreport.KindMoney},
			{Header: "مبلغ تقریبی", Kind: xlsxreport.KindMoney},
		},
	}
	totalAmount := decimal.Zero
	for _, r := range rows {
		daysLeft := any(r.DaysLeft)
		if r.DaysLeft.GreaterThanOrEqual(decimal.NewFromInt(9999)) {
			daysLeft = "—"
		}
		t.Rows = append(t.Rows, []any{
			r.ProductCode, r.ProductName, r.BaseUnit,
			r.OnHand, r.SoldQty, r.DailyRate.Round(2), daysLeft,
			r.SuggestedQty, r.SupplierName, r.LastPrice, r.EstimatedAmount,
		})
		totalAmount = totalAmount.Add(r.EstimatedAmount)
	}
	t.Totals = []any{"جمع", "", "", nil, nil, nil, nil, nil, "", nil, totalAmount}
	return buildReport(t, hideMoney)
}

// buildReport — ساخت فایل؛ برای کاربر بدون مجوز حسابداری بدون ستون‌های مبلغی
func buildReport(t xlsxreport.Table, hideMoney bool) (*bytes.Buffer, error) {
	if hideMoney {
		t = t.WithoutMoney()
	}
	return xlsxreport.Build(t)
}

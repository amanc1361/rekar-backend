package usecase

import (
	"github.com/saas-accounting/backend/internal/manufacturing/domain"
	"fmt"
	"bytes"

	"github.com/saas-accounting/backend/internal/manufacturing/repository"
	"github.com/saas-accounting/backend/pkg/xlsxreport"
)

// ── خروجی Excel گزارش‌های تولید ───────────────────────────────────

// ExportProductionCost — بهای تمام‌شده‌ی تولید به تفکیک محصول
func ExportProductionCost(rows []*repository.ProductionCostRow, periodLabel string) (*bytes.Buffer, error) {
	t := xlsxreport.Table{
		SheetName: "بهای تولید",
		Title:     "بهای تمام‌شده تولید",
		Subtitle:  subtitleOf(periodLabel),
		Columns: []xlsxreport.Column{
			{Header: "کد محصول", Kind: xlsxreport.KindCenter},
			{Header: "نام محصول", Kind: xlsxreport.KindText, Width: 30},
			{Header: "تعداد سفارش", Kind: xlsxreport.KindNumber},
			{Header: "مقدار تولید", Kind: xlsxreport.KindQty},
			{Header: "ضایعات", Kind: xlsxreport.KindQty},
			{Header: "بهای کل", Kind: xlsxreport.KindMoney},
			{Header: "بهای هر واحد", Kind: xlsxreport.KindMoney},
		},
	}
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.ProductCode, r.ProductName, r.OrderCount,
			r.TotalProduced, r.TotalWasted, r.TotalCost, r.AvgUnitCost,
		})
	}
	return xlsxreport.Build(t)
}

// ExportWastage — تحلیل ضایعات (برنامه در برابر تولید واقعی)
func ExportWastage(rows []*repository.WastageRow, periodLabel string) (*bytes.Buffer, error) {
	t := xlsxreport.Table{
		SheetName: "ضایعات",
		Title:     "تحلیل ضایعات تولید",
		Subtitle:  subtitleOf(periodLabel),
		Columns: []xlsxreport.Column{
			{Header: "کد محصول", Kind: xlsxreport.KindCenter},
			{Header: "نام محصول", Kind: xlsxreport.KindText, Width: 30},
			{Header: "مقدار برنامه‌ریزی", Kind: xlsxreport.KindQty},
			{Header: "مقدار تولید", Kind: xlsxreport.KindQty},
			{Header: "ضایعات", Kind: xlsxreport.KindQty},
			{Header: "درصد ضایعات", Kind: xlsxreport.KindCenter},
		},
	}
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.ProductCode, r.ProductName, r.TotalPlanned, r.TotalProduced, r.TotalWasted, r.WastagePct + "٪",
		})
	}
	return xlsxreport.Build(t)
}

// ExportMaterialConsumption — مصرف مواد اولیه
func ExportMaterialConsumption(rows []*repository.MaterialConsumptionRow, periodLabel string) (*bytes.Buffer, error) {
	t := xlsxreport.Table{
		SheetName: "مصرف مواد",
		Title:     "مصرف مواد اولیه",
		Subtitle:  subtitleOf(periodLabel),
		Columns: []xlsxreport.Column{
			{Header: "کد ماده", Kind: xlsxreport.KindCenter},
			{Header: "نام ماده", Kind: xlsxreport.KindText, Width: 30},
			{Header: "واحد", Kind: xlsxreport.KindCenter, Width: 10},
			{Header: "مقدار مصرف", Kind: xlsxreport.KindQty},
			{Header: "بهای کل", Kind: xlsxreport.KindMoney},
			{Header: "تعداد حواله", Kind: xlsxreport.KindNumber},
		},
	}
	for _, r := range rows {
		t.Rows = append(t.Rows, []any{
			r.ProductCode, r.ProductName, r.Unit, r.TotalQty, r.TotalCost, r.IssueCount,
		})
	}
	return xlsxreport.Build(t)
}

// ExportInProgress — سفارش‌های تولید در جریان
func ExportInProgress(rows []*repository.InProgressRow) (*bytes.Buffer, error) {
	t := xlsxreport.Table{
		SheetName: "کار در جریان",
		Title:     "سفارش‌های تولید در جریان",
		Columns: []xlsxreport.Column{
			{Header: "شماره سفارش", Kind: xlsxreport.KindCenter},
			{Header: "کد محصول", Kind: xlsxreport.KindCenter},
			{Header: "نام محصول", Kind: xlsxreport.KindText, Width: 28},
			{Header: "مقدار برنامه", Kind: xlsxreport.KindQty},
			{Header: "تولیدشده", Kind: xlsxreport.KindQty},
			{Header: "ضایعات", Kind: xlsxreport.KindQty},
			{Header: "پیشرفت", Kind: xlsxreport.KindCenter, Width: 12},
			{Header: "شروع برنامه‌ای", Kind: xlsxreport.KindDate},
			{Header: "پایان برنامه‌ای", Kind: xlsxreport.KindDate},
			{Header: "روز در جریان", Kind: xlsxreport.KindNumber},
		},
	}
	for _, r := range rows {
		ps, pe := "", ""
		if r.PlannedStart != nil {
			ps = *r.PlannedStart
		}
		if r.PlannedEnd != nil {
			pe = *r.PlannedEnd
		}
		t.Rows = append(t.Rows, []any{
			r.OrderNo, r.ProductCode, r.ProductName,
			r.PlannedQty, r.ProducedQty, r.WastedQty, r.ProgressPct + "٪",
			ps, pe, r.DaysInProgress,
		})
	}
	return xlsxreport.Build(t)
}

func subtitleOf(periodLabel string) []string {
	if periodLabel == "" {
		return nil
	}
	return []string{periodLabel}
}

// ExportOrderVariance — انحراف سفارش تولید (برنامه در برابر واقعی)
func ExportOrderVariance(v *domain.ProductionVariance) (*bytes.Buffer, error) {
	t := xlsxreport.Table{
		SheetName: "انحراف تولید",
		Title:     "انحراف سفارش تولید " + v.OrderNo,
		Subtitle: []string{
			"محصول: " + v.ProductName,
			fmt.Sprintf("برنامه %s — تولید %s — ضایعات %s",
				v.PlannedQuantity.String(), v.ProducedQuantity.String(), v.WastedQuantity.String()),
			"مبنای استاندارد: مصرف موردانتظار برای تولید واقعی",
		},
		Columns: []xlsxreport.Column{
			{Header: "کد ماده", Kind: xlsxreport.KindCenter},
			{Header: "نام ماده", Kind: xlsxreport.KindText, Width: 30},
			{Header: "واحد", Kind: xlsxreport.KindCenter, Width: 10},
			{Header: "مقدار استاندارد", Kind: xlsxreport.KindQty},
			{Header: "مصرف واقعی", Kind: xlsxreport.KindQty},
			{Header: "انحراف مقدار", Kind: xlsxreport.KindQty},
			{Header: "بهای استاندارد", Kind: xlsxreport.KindMoney},
			{Header: "بهای واقعی", Kind: xlsxreport.KindMoney},
			{Header: "انحراف بها", Kind: xlsxreport.KindMoney},
		},
	}
	for _, m := range v.Materials {
		t.Rows = append(t.Rows, []any{
			m.ProductCode, m.ProductName, m.Unit,
			m.StandardQty, m.ActualQty, m.QtyVariance,
			m.StandardCost, m.ActualCost, m.CostVariance,
		})
	}
	t.Totals = []any{
		"جمع مواد", "", "", nil, nil, nil,
		v.StandardMaterialCost, v.ActualMaterialCost, v.MaterialCostVariance,
	}
	return xlsxreport.Build(t)
}

// Package reports — exporters
//
// خروجی‌های قانونی و بانکی استاندارد:
//
//   ۱) DSK Insurance CSV — لیست بیمه ماهانه برای ارسال به سامانه تامین اجتماعی
//   ۲) Tax CSV (فرم ۸۶) — لیست مالیات حقوق ماهانه برای سامانه TAX.GOV.IR
//   ۳) Bank Payment CSV — فایل واریز دسته‌جمعی برای آپلود در بانک
package reports

import (
	"bytes"
	"encoding/csv"
	"fmt"

	"github.com/shopspring/decimal"
)

// ── ۱) DSK Insurance CSV ─────────────────────────────────────────
//
// فرمت استاندارد (مبتنی بر سامانه DSK تامین اجتماعی):
//   ردیف، کد ملی، نام، نام خانوادگی، شماره بیمه، روزهای کار، حقوق روزانه،
//   جمع کل، سهم کارمند (۷٪)، سهم کارفرما (۲۰٪)، بیمه بیکاری (۳٪)، جمع
//
// توجه: این فرمت ساده‌شده است؛ نسخه رسمی سامانه DSK ممکن است نیاز به ستون‌های
// اضافی داشته باشد (مثل وضعیت تأهل، نوع استخدام) که در نسخه‌های آینده اضافه می‌شود.

func ExportDSKInsuranceCSV(periodNo string, rows []*InsuranceRow) ([]byte, error) {
	var buf bytes.Buffer
	// BOM برای UTF-8 (تا اکسل فارسی به‌درستی نمایش دهد)
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)

	// سرتیتر
	header := []string{
		"ردیف", "کد ملی", "نام و نام خانوادگی", "کد پرسنلی", "شماره بیمه",
		"روزهای کار", "جمع کل دستمزد",
		"سهم بیمه کارمند (۷٪)", "سهم بیمه کارفرما (۲۰٪)", "بیمه بیکاری (۳٪)",
		"جمع کل بیمه",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}

	for i, r := range rows {
		if err := w.Write([]string{
			fmt.Sprintf("%d", i+1),
			r.NationalID,
			r.EmployeeName,
			r.PersonnelCode,
			r.InsuranceNo,
			decToStr(r.WorkingDays),
			decToStr(r.TotalEarnings),
			decToStr(r.EmployeeShare),
			decToStr(r.EmployerShare),
			decToStr(r.UnemploymentInsurance),
			decToStr(r.TotalDue),
		}); err != nil {
			return nil, err
		}
	}

	// سطر جمع‌بست
	totalEarn := decimal.Zero
	totalEmp := decimal.Zero
	totalEmpr := decimal.Zero
	totalUnemp := decimal.Zero
	totalDue := decimal.Zero
	totalDays := decimal.Zero
	for _, r := range rows {
		totalDays = totalDays.Add(r.WorkingDays)
		totalEarn = totalEarn.Add(r.TotalEarnings)
		totalEmp = totalEmp.Add(r.EmployeeShare)
		totalEmpr = totalEmpr.Add(r.EmployerShare)
		totalUnemp = totalUnemp.Add(r.UnemploymentInsurance)
		totalDue = totalDue.Add(r.TotalDue)
	}
	if err := w.Write([]string{
		"جمع",
		"",
		fmt.Sprintf("دوره %s — %d نفر", periodNo, len(rows)),
		"",
		"",
		decToStr(totalDays),
		decToStr(totalEarn),
		decToStr(totalEmp),
		decToStr(totalEmpr),
		decToStr(totalUnemp),
		decToStr(totalDue),
	}); err != nil {
		return nil, err
	}

	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ── ۲) Tax CSV (فرم ۸۶) ────────────────────────────────────────────
//
// فرمت لیست مالیات ماهانه برای سامانه TAX.GOV.IR (فرم ۸۶):
//   ردیف، کد ملی، نام، نام خانوادگی، کد پرسنلی، روزهای کار،
//   جمع دستمزد، درآمد مشمول مالیات، مالیات

func ExportTaxCSV(periodNo string, rows []*TaxRow) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)

	header := []string{
		"ردیف", "کد ملی", "نام و نام خانوادگی", "کد پرسنلی",
		"روزهای کار", "جمع دستمزد", "درآمد مشمول مالیات", "مالیات کسر شده",
	}
	if err := w.Write(header); err != nil {
		return nil, err
	}

	for i, r := range rows {
		if err := w.Write([]string{
			fmt.Sprintf("%d", i+1),
			r.NationalID,
			r.EmployeeName,
			r.PersonnelCode,
			decToStr(r.WorkingDays),
			decToStr(r.TotalEarnings),
			decToStr(r.TaxableIncome),
			decToStr(r.Tax),
		}); err != nil {
			return nil, err
		}
	}

	// جمع
	totalEarn := decimal.Zero
	totalTaxable := decimal.Zero
	totalTax := decimal.Zero
	for _, r := range rows {
		totalEarn = totalEarn.Add(r.TotalEarnings)
		totalTaxable = totalTaxable.Add(r.TaxableIncome)
		totalTax = totalTax.Add(r.Tax)
	}
	if err := w.Write([]string{
		"جمع",
		"",
		fmt.Sprintf("دوره %s — %d نفر", periodNo, len(rows)),
		"",
		"",
		decToStr(totalEarn),
		decToStr(totalTaxable),
		decToStr(totalTax),
	}); err != nil {
		return nil, err
	}

	w.Flush()
	return buf.Bytes(), w.Error()
}

// ── ۳) Bank Payment CSV ───────────────────────────────────────────
//
// فایل واریز دسته‌جمعی — فرمت عمومی (ساده).
// بانک‌های مختلف (ملت، تجارت، صادرات، پارسیان) فرمت‌های متفاوتی دارند که
// در صورت نیاز در آینده اضافه می‌شود. این نسخه فرمت عمومی است.
//
// ستون‌ها: ردیف، نام، نام خانوادگی، کد ملی، شماره شبا، مبلغ، شرح

type BankFormat string

const (
	BankFormatGeneric BankFormat = "generic"
	BankFormatMellat  BankFormat = "mellat"
	BankFormatTejarat BankFormat = "tejarat"
)

func ExportBankPaymentCSV(periodNo string, rows []*BankPaymentRow, format BankFormat) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)

	desc := fmt.Sprintf("حقوق دوره %s", periodNo)

	switch format {
	case BankFormatMellat:
		// فرمت ملت: شماره شبا، مبلغ (به ریال)، شناسه واریز، شرح
		_ = w.Write([]string{"شماره شبا", "مبلغ (ریال)", "شناسه واریز", "شرح"})
		for _, r := range rows {
			_ = w.Write([]string{r.BankSheba, decToStr(r.NetPayable), r.NationalID, desc})
		}
	case BankFormatTejarat:
		// فرمت تجارت: شماره حساب مقصد، مبلغ، شرح
		_ = w.Write([]string{"شماره حساب", "مبلغ (ریال)", "شرح"})
		for _, r := range rows {
			acc := r.BankAccountNo
			if acc == "" {
				acc = r.BankSheba
			}
			_ = w.Write([]string{acc, decToStr(r.NetPayable), desc})
		}
	default:
		// generic
		_ = w.Write([]string{
			"ردیف", "نام و نام خانوادگی", "کد ملی", "کد پرسنلی",
			"شماره شبا", "شماره حساب", "مبلغ (ریال)", "شرح",
		})
		for i, r := range rows {
			_ = w.Write([]string{
				fmt.Sprintf("%d", i+1),
				r.EmployeeName,
				r.NationalID,
				r.PersonnelCode,
				r.BankSheba,
				r.BankAccountNo,
				decToStr(r.NetPayable),
				desc,
			})
		}
	}

	// جمع
	total := decimal.Zero
	for _, r := range rows {
		total = total.Add(r.NetPayable)
	}
	switch format {
	case BankFormatMellat:
		_ = w.Write([]string{"", decToStr(total), "", fmt.Sprintf("جمع %d نفر", len(rows))})
	case BankFormatTejarat:
		_ = w.Write([]string{"", decToStr(total), fmt.Sprintf("جمع %d نفر", len(rows))})
	default:
		_ = w.Write([]string{
			"جمع", fmt.Sprintf("%d نفر", len(rows)), "", "",
			"", "", decToStr(total), "",
		})
	}

	w.Flush()
	return buf.Bytes(), w.Error()
}

func decToStr(d decimal.Decimal) string {
	// حذف صفرهای انتهایی برای CSV تمیز
	return d.StringFixed(0)
}

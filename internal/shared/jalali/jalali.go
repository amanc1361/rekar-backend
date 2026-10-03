// Package jalali — تبدیل تاریخ میلادی به شمسی (الگوریتم استاندارد) و قالب نمایش؛ مشترک ماژول‌ها.
package jalali

import (
	"fmt"
	"time"
)

// FromGregorian — سال، ماه و روز شمسی تاریخ میلادی
func FromGregorian(t time.Time) (int, int, int) {
	gy, gm, gd := t.Year(), int(t.Month()), t.Day()
	gdm := []int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy
	if gm > 2 {
		gy2 = gy + 1
	}
	days := 355666 + 365*gy + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400 + gd + gdm[gm-1]
	jy := -1595 + 33*(days/12053)
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	var jm, jd int
	if days < 186 {
		jm, jd = 1+days/31, 1+days%31
	} else {
		jm, jd = 7+(days-186)/30, 1+(days-186)%30
	}
	return jy, jm, jd
}

// Format — «۱۴۰۵/۰۴/۱۰» با رقم لاتین (برای Excel و مرتب‌سازی): 1405/04/10
func Format(t time.Time) string {
	y, m, d := FromGregorian(t)
	return fmt.Sprintf("%04d/%02d/%02d", y, m, d)
}

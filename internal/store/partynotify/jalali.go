package partynotify

import (
	"fmt"
	"strings"
	"time"

	x "github.com/saas-accounting/backend/internal/shared/excelimport"
)

// toJalali — تاریخ میلادی ← جلالی (الگوریتم استاندارد)
func toJalali(t time.Time) (int, int, int) {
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

// fromJalali — جلالی ← تاریخ میلادی (نیمه‌شب UTC)
func fromJalali(jy, jm, jd int) time.Time {
	y, m, d := x.JalaliToGregorian(jy, jm, jd)
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
}

var faDigits = strings.NewReplacer("0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴", "5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹")

func jdate(t time.Time) string {
	y, m, d := toJalali(t)
	return faDigits.Replace(fmt.Sprintf("%04d/%02d/%02d", y, m, d))
}

var jMonths = []string{"", "فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور", "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"}

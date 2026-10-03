package partynotify

import (
	"fmt"
	"strings"
	"time"

	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"github.com/saas-accounting/backend/internal/shared/jalali"
)

// toJalali — تاریخ میلادی ← جلالی (زیرساخت مشترک)
func toJalali(t time.Time) (int, int, int) { return jalali.FromGregorian(t) }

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

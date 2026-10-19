package partynotify

import (
	"testing"
	"time"
)

func TestJalaliRoundTrip(t *testing.T) {
	for _, c := range []struct {
		g          string
		jy, jm, jd int
	}{
		{"2024-03-20", 1403, 1, 1}, {"2025-03-20", 1403, 12, 30}, {"2025-03-21", 1404, 1, 1},
		{"2026-03-21", 1405, 1, 1}, {"2026-09-22", 1405, 6, 31}, {"2026-09-23", 1405, 7, 1}, {"2026-10-02", 1405, 7, 10},
		{"2021-03-20", 1399, 12, 30}, {"2027-03-20", 1405, 12, 29},
	} {
		g, _ := time.Parse("2006-01-02", c.g)
		jy, jm, jd := toJalali(g)
		if jy != c.jy || jm != c.jm || jd != c.jd {
			t.Errorf("%s ← %d/%d/%d، انتظار %d/%d/%d", c.g, jy, jm, jd, c.jy, c.jm, c.jd)
		}
		if back := fromJalali(c.jy, c.jm, c.jd); !back.Equal(g) {
			t.Errorf("رفت‌وبرگشت %s ← %s", c.g, back.Format("2006-01-02"))
		}
	}
	// پیوستگی: هر روز سال‌های ۲۰۲۰ تا ۲۰۳۰ دقیقاً یک روز جلالی جلو می‌رود
	d := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	py, pm, pd := toJalali(d)
	for i := 0; i < 3700; i++ {
		d = d.AddDate(0, 0, 1)
		y, m, dd := toJalali(d)
		ok := (y == py && m == pm && dd == pd+1) || (y == py && m == pm+1 && dd == 1) || (y == py+1 && m == 1 && dd == 1 && pm == 12)
		if !ok || !fromJalali(y, m, dd).Equal(d) {
			t.Fatalf("گسست در %s: %d/%d/%d پس از %d/%d/%d", d.Format("2006-01-02"), y, m, dd, py, pm, pd)
		}
		py, pm, pd = y, m, dd
	}
}

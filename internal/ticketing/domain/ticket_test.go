package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		name string
		from Status
		to   Status
		want bool
	}{
		{"تیکت جدید باز می‌شود", StatusNew, StatusOpen, true},
		{"باز به پاسخ‌داده‌شده", StatusOpen, StatusAnswered, true},
		{"حل‌شده بسته می‌شود", StatusResolved, StatusClosed, true},
		{"بسته بازگشایی می‌شود", StatusClosed, StatusOpen, true},
		{"بسته مستقیم به حل‌شده نمی‌رود", StatusClosed, StatusResolved, false},
		{"بسته به منتظر پاسخ نمی‌رود", StatusClosed, StatusPendingRequester, false},
		{"حل‌شده به منتظر پاسخ نمی‌رود", StatusResolved, StatusPendingRequester, false},
		{"گذار به همان وضعیت مجاز نیست", StatusOpen, StatusOpen, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CanTransition(c.from, c.to); got != c.want {
				t.Errorf("CanTransition(%s→%s) = %v، انتظار %v", c.from, c.to, got, c.want)
			}
		})
	}
}

func TestIsReopen(t *testing.T) {
	if !IsReopen(StatusClosed, StatusOpen) {
		t.Error("بسته → باز باید بازگشایی باشد")
	}
	if !IsReopen(StatusResolved, StatusOpen) {
		t.Error("حل‌شده → باز باید بازگشایی باشد")
	}
	if IsReopen(StatusNew, StatusOpen) {
		t.Error("جدید → باز بازگشایی نیست")
	}
}

func TestMatchSLA(t *testing.T) {
	catA := uuid.New()
	catB := uuid.New()
	high := PriorityHigh
	normal := PriorityNormal

	general := SLAPolicy{Name: "عمومی", IsActive: true, FirstResponseMins: 480, ResolutionMins: 2880}
	byPrio := SLAPolicy{Name: "فوری", IsActive: true, Priority: &high, FirstResponseMins: 60, ResolutionMins: 240}
	byCat := SLAPolicy{Name: "دسته", IsActive: true, CategoryID: &catA, FirstResponseMins: 120, ResolutionMins: 600}
	byBoth := SLAPolicy{Name: "دسته+فوری", IsActive: true, CategoryID: &catA, Priority: &high, FirstResponseMins: 30, ResolutionMins: 120}
	inactive := SLAPolicy{Name: "غیرفعال", IsActive: false, CategoryID: &catA, Priority: &high, FirstResponseMins: 5, ResolutionMins: 5}

	all := []SLAPolicy{general, byPrio, byCat, byBoth, inactive}

	t.Run("دقیق‌ترین تطابق برنده است", func(t *testing.T) {
		got := MatchSLA(all, &catA, PriorityHigh)
		if got == nil || got.Name != "دسته+فوری" {
			t.Fatalf("انتظار «دسته+فوری»، دریافت %v", got)
		}
	})

	t.Run("وقتی دسته می‌خورد ولی اولویت نه", func(t *testing.T) {
		got := MatchSLA(all, &catA, PriorityNormal)
		if got == nil || got.Name != "دسته" {
			t.Fatalf("انتظار «دسته»، دریافت %v", got)
		}
	})

	t.Run("وقتی فقط اولویت می‌خورد", func(t *testing.T) {
		got := MatchSLA(all, &catB, PriorityHigh)
		if got == nil || got.Name != "فوری" {
			t.Fatalf("انتظار «فوری»، دریافت %v", got)
		}
	})

	t.Run("بازگشت به سیاست عمومی", func(t *testing.T) {
		got := MatchSLA(all, &catB, PriorityLow)
		if got == nil || got.Name != "عمومی" {
			t.Fatalf("انتظار «عمومی»، دریافت %v", got)
		}
	})

	t.Run("سیاست غیرفعال انتخاب نمی‌شود", func(t *testing.T) {
		got := MatchSLA([]SLAPolicy{inactive}, &catA, PriorityHigh)
		if got != nil {
			t.Fatalf("سیاست غیرفعال نباید انتخاب شود: %v", got)
		}
	})

	t.Run("بدون سیاست، nil", func(t *testing.T) {
		if got := MatchSLA(nil, &catA, normal); got != nil {
			t.Fatalf("انتظار nil، دریافت %v", got)
		}
	})
}

func TestSLADue(t *testing.T) {
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	p := &SLAPolicy{FirstResponseMins: 60, ResolutionMins: 180}

	fr, rs := SLADue(p, base)
	if fr == nil || !fr.Equal(base.Add(time.Hour)) {
		t.Errorf("سررسید پاسخ اول اشتباه: %v", fr)
	}
	if rs == nil || !rs.Equal(base.Add(3*time.Hour)) {
		t.Errorf("سررسید حل اشتباه: %v", rs)
	}

	if fr, rs = SLADue(nil, base); fr != nil || rs != nil {
		t.Error("بدون سیاست نباید سررسید ساخته شود")
	}
}

func TestOverdue(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	future := now.Add(time.Hour)
	answered := now.Add(-30 * time.Minute)

	t.Run("پاسخ نداده و سررسید گذشته", func(t *testing.T) {
		tk := &Ticket{Status: StatusOpen, FirstResponseDue: &past}
		if !tk.IsResponseOverdue(now) {
			t.Error("باید نقض SLA باشد")
		}
	})

	t.Run("پاسخ داده شده", func(t *testing.T) {
		tk := &Ticket{Status: StatusOpen, FirstResponseDue: &past, FirstResponseAt: &answered}
		if tk.IsResponseOverdue(now) {
			t.Error("پاسخ داده شده، نقض نیست")
		}
	})

	t.Run("سررسید نگذشته", func(t *testing.T) {
		tk := &Ticket{Status: StatusOpen, FirstResponseDue: &future}
		if tk.IsResponseOverdue(now) {
			t.Error("هنوز وقت هست")
		}
	})

	t.Run("تیکت بسته نقض ندارد", func(t *testing.T) {
		tk := &Ticket{Status: StatusClosed, FirstResponseDue: &past, ResolutionDue: &past}
		if tk.IsResponseOverdue(now) || tk.IsResolutionOverdue(now) {
			t.Error("تیکت پایان‌یافته نباید نقض SLA بدهد")
		}
	})
}

func TestCanUserView(t *testing.T) {
	requester := uuid.New()
	assignee := uuid.New()
	recipient := uuid.New()
	watcher := uuid.New()
	manager := uuid.New()
	stranger := uuid.New()

	tk := &Ticket{
		RequesterID: requester,
		CreatedBy:   requester,
		AssigneeID:  &assignee,
		RecipientID: &recipient,
	}
	participants := []uuid.UUID{watcher}

	t.Run("افراد درگیر می‌بینند", func(t *testing.T) {
		for _, u := range []uuid.UUID{requester, assignee, recipient, watcher} {
			if !tk.CanUserView(u, false, participants) {
				t.Errorf("کاربر درگیر %s باید ببیند", u)
			}
		}
	})

	t.Run("مدیر تیکت عمومی را می‌بیند", func(t *testing.T) {
		if !tk.CanUserView(manager, true, participants) {
			t.Error("دارنده‌ی مجوز مدیریتی باید ببیند")
		}
	})

	t.Run("غریبه نمی‌بیند", func(t *testing.T) {
		if tk.CanUserView(stranger, false, participants) {
			t.Error("کاربر بی‌ارتباط نباید ببیند")
		}
	})

	t.Run("تیکت خصوصی حتی برای مدیر بسته است", func(t *testing.T) {
		priv := *tk
		priv.IsPrivate = true
		if priv.CanUserView(manager, true, participants) {
			t.Error("تیکت خصوصی فقط برای شرکت‌کنندگان است")
		}
		if !priv.CanUserView(requester, false, participants) {
			t.Error("درخواست‌دهنده تیکت خصوصی خودش را می‌بیند")
		}
	})
}

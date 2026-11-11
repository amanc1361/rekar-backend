package moadian

import (
	"testing"
	"time"
)

func TestIssuedAtUsesRegistrationTimeForSameSourceDay(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	registered := time.Date(2026, 11, 11, 8, 15, 0, 0, loc)
	source := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	if got := issuedAt(source, registered); !got.Equal(registered) {
		t.Fatalf("issued=%s registered=%s", got, registered)
	}

	backdated := time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC)
	got := issuedAt(backdated, registered)
	if y, m, d := got.In(loc).Date(); y != 2026 || m != time.October || d != 24 || got.In(loc).Hour() != 12 {
		t.Fatalf("backdated issued=%s", got)
	}
}

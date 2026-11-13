package moadian

import (
	"testing"
	"time"
)

func TestPastOrdinarySubmissionWindowBoundary(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		t.Fatal(err)
	}
	issued := time.Date(2026, 11, 1, 12, 0, 0, 0, loc)
	source := time.Date(2026, 11, 1, 0, 0, 0, 0, loc)
	if pastOrdinarySubmissionWindow(source, issued.Add(ordinarySubmissionWindow)) {
		t.Fatal("exactly at the ordinary deadline must remain ordinary")
	}
	if !pastOrdinarySubmissionWindow(source, issued.Add(ordinarySubmissionWindow+time.Millisecond)) {
		t.Fatal("after the ordinary deadline must require article 9")
	}
}

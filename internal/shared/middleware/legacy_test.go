package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLegacyWriteClosed(t *testing.T) {
	w := httptest.NewRecorder()
	LegacyWriteClosed(w, httptest.NewRequest(http.MethodPost, "/sales/documents", nil))
	if w.Code != http.StatusGone {
		t.Fatalf("کد وضعیت %d، انتظار 410", w.Code)
	}
	if !strings.Contains(w.Body.String(), "LEGACY_CLOSED") {
		t.Fatalf("بدنه کد LEGACY_CLOSED ندارد: %s", w.Body.String())
	}
}

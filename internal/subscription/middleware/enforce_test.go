package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

type fakeChecker struct {
	active bool
	err    error
}

func (f fakeChecker) HasActiveModule(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	return f.active, f.err
}

func enforceReq() *http.Request {
	ctx := contextkey.WithTenantID(context.Background(), uuid.New())
	return httptest.NewRequest("GET", "/api/v1/accounting/journal", nil).WithContext(ctx)
}

func serveEnforce(checker ActiveChecker) (int, bool) {
	called := false
	h := EnforceSubscription(checker)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, enforceReq())
	return w.Code, called
}

// فاز ۲ فقط‌لاگ: خطای بررسی اشتراک مثل قبل fail-open است و درخواست عبور
// می‌کند؛ اشتراک فعال عبور و اشتراک تمام‌شده ۴۰۲ می‌گیرد (رفتار بدون تغییر).
func TestEnforceSubscriptionBehaviorUnchanged(t *testing.T) {
	if code, called := serveEnforce(fakeChecker{err: errors.New("db down")}); code != http.StatusNoContent || !called {
		t.Fatalf("check error: status %d called %v, want fail-open 204", code, called)
	}
	if code, called := serveEnforce(fakeChecker{active: true}); code != http.StatusNoContent || !called {
		t.Fatalf("active: status %d called %v, want 204", code, called)
	}
	if code, called := serveEnforce(fakeChecker{active: false}); code != http.StatusPaymentRequired || called {
		t.Fatalf("expired: status %d called %v, want 402 blocked", code, called)
	}
}

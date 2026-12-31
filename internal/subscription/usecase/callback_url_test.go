package usecase

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestZibalCallbackURLTargetsPublicBackend(t *testing.T) {
	uc := NewPaymentUseCase(nil, nil, nil, nil, nil, "https://rekar.ir/")
	tenant, payment := uuid.New(), uuid.New()
	for _, modules := range []bool{false, true} {
		got := uc.callbackURL(tenant, payment, modules, "zibal")
		kind := "plan"
		if modules {
			kind = "modules"
		}
		want := "https://rekar.ir/api/v1/public/subscription/zibal/callback/" + kind + "/" + payment.String()
		if got != want {
			t.Fatalf("callback URL = %q, want %q", got, want)
		}
	}
	if got := uc.callbackURL(tenant, payment, true, "zarinpal"); !strings.Contains(got, "kind=modules") {
		t.Fatalf("other gateway callback changed: %q", got)
	}
}

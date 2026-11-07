package http

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestCallbackProviderAndAuthorityLegacyCallbacks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, query, provider, authority string
	}{
		{name: "zarinpal", query: "Authority=A0001&Status=OK", provider: "zarinpal", authority: "A0001"},
		{name: "zibal", query: "trackId=987&success=1", provider: "zibal", authority: "987"},
		{name: "payping", query: "code=pay-code&refid=123", provider: "payping", authority: "pay-code"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest("GET", "/callback?"+tt.query, nil)
			params, err := paymentCallbackParams(r)
			if err != nil {
				t.Fatalf("paymentCallbackParams() error = %v", err)
			}
			provider, authority, err := callbackProviderAndAuthority(r, params)
			if err != nil {
				t.Fatalf("callbackProviderAndAuthority() error = %v", err)
			}
			if provider != tt.provider || authority != tt.authority {
				t.Fatalf("got (%q, %q), want (%q, %q)", provider, authority, tt.provider, tt.authority)
			}
		})
	}
}

func TestCallbackProviderAndAuthorityExplicitRoute(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequest("GET", "/callback?trackId=42&success=1", nil)
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("provider", "zibal")
	r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))

	params, err := paymentCallbackParams(r)
	if err != nil {
		t.Fatalf("paymentCallbackParams() error = %v", err)
	}
	provider, authority, err := callbackProviderAndAuthority(r, params)
	if err != nil {
		t.Fatalf("callbackProviderAndAuthority() error = %v", err)
	}
	if provider != "zibal" || authority != "42" {
		t.Fatalf("got (%q, %q), want (zibal, 42)", provider, authority)
	}
}

func TestPayPingV3PostCallback(t *testing.T) {
	t.Parallel()

	form := url.Values{
		"status": {"1"},
		"data":   {`{"clientRefId":"501","paymentCode":"PAY-CODE","paymentRefId":12345,"amount":25000}`},
	}
	r := httptest.NewRequest("POST", "/callback", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	params, err := paymentCallbackParams(r)
	if err != nil {
		t.Fatalf("paymentCallbackParams() error = %v", err)
	}
	provider, authority, err := callbackProviderAndAuthority(r, params)
	if err != nil {
		t.Fatalf("callbackProviderAndAuthority() error = %v", err)
	}
	if provider != "payping" || authority != "PAY-CODE" {
		t.Fatalf("got (%q, %q), want (payping, PAY-CODE)", provider, authority)
	}
	if params["paymentRefId"] != "12345" || params["amount"] != "25000" {
		t.Fatalf("nested callback data was not flattened: %#v", params)
	}
}

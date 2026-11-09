package moadian

import (
	"testing"

	"github.com/google/uuid"
)

func TestTokenCacheKeyIsTenantAndCredentialScoped(t *testing.T) {
	tenantA, tenantB := uuid.New(), uuid.New()
	a := tokenKey(&Credentials{TenantID: tenantA, MemoryID: "A1B2C3", KeyFingerprint: "key-a"})
	for _, c := range []*Credentials{
		{TenantID: tenantB, MemoryID: "A1B2C3", KeyFingerprint: "key-a"},
		{TenantID: tenantA, MemoryID: "A1B2C3", KeyFingerprint: "key-b"},
	} {
		if a == tokenKey(c) {
			t.Fatalf("token cache key collision: %s", a)
		}
	}
}

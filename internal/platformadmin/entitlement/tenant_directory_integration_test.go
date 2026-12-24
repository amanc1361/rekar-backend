package entitlement_test

import (
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	repo "github.com/saas-accounting/backend/internal/platformadmin/repository"
)

func TestTenantDirectoryIncludesEveryPageAndSuspendedCompanies(t *testing.T) {
	ctx, db, _, _, _, _ := setup(t)
	prefix := "directory-" + uuid.NewString()[:8]
	var owner uuid.UUID
	phone := "09" + fmt.Sprintf("%09d", uint64(uuid.New().ID()))
	if err := db.QueryRow(ctx, `INSERT INTO users(phone, password_hash, full_name) VALUES($1,'test-only',$2) RETURNING id`, phone, prefix+" مالک").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, `INSERT INTO tenants(name,subdomain,owner_id,is_active,created_at)
 SELECT $1 || '-' || lpad(n::text,2,'0'), $1 || '-' || n, $2, n % 2 = 1, '2026-12-01'::timestamptz
 FROM generate_series(1,45) n`, prefix, owner); err != nil {
		t.Fatal(err)
	}
	stats := repo.NewStatsRepo(db)
	seen := map[uuid.UUID]bool{}
	for page := 1; page <= 3; page++ {
		rows, total, err := stats.ListTenants(ctx, domain.TenantListFilter{Search: prefix, Page: page, PerPage: 20})
		if err != nil || total != 45 {
			t.Fatalf("page %d: total=%d err=%v", page, total, err)
		}
		want := 20
		if page == 3 {
			want = 5
		}
		if len(rows) != want {
			t.Fatalf("page %d has %d companies, want %d", page, len(rows), want)
		}
		for _, row := range rows {
			if seen[row.ID] {
				t.Fatalf("duplicate company across pages: %s", row.ID)
			}
			seen[row.ID] = true
		}
	}
	if len(seen) != 45 {
		t.Fatalf("lost companies: %d", len(seen))
	}
	for status, want := range map[string]int64{"active": 23, "suspended": 22} {
		rows, total, err := stats.ListTenants(ctx, domain.TenantListFilter{Search: prefix, Status: status, PerPage: 100, Sort: "name"})
		if err != nil || total != want || int64(len(rows)) != want {
			t.Fatalf("%s: rows=%d total=%d err=%v", status, len(rows), total, err)
		}
		for i, row := range rows {
			if row.IsActive != (status == "active") {
				t.Fatalf("wrong status: %+v", row)
			}
			if i > 0 && rows[i-1].Name >= row.Name {
				t.Fatal("name ordering not respected")
			}
		}
	}
	rows, total, err := stats.ListTenants(ctx, domain.TenantListFilter{Search: phone, PerPage: 100})
	if err != nil || total != 45 || len(rows) != 45 {
		t.Fatalf("owner phone search: %d %d %v", len(rows), total, err)
	}
	id := rows[0].ID
	if _, err := db.Exec(ctx, `DELETE FROM tenant_subscriptions WHERE tenant_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	rows, total, err = stats.ListTenants(ctx, domain.TenantListFilter{Search: id.String()})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].PlanName != "بدون اشتراک" {
		t.Fatalf("company without subscription missing: %+v %d %v", rows, total, err)
	}
	rows, total, err = stats.ListTenants(ctx, domain.TenantListFilter{Search: prefix, Page: 99, PerPage: 20})
	if err != nil || total != 45 || rows == nil || len(rows) != 0 {
		t.Fatalf("out of range page: %+v %d %v", rows, total, err)
	}
}

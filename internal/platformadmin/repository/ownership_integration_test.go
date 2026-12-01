package repository_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/migrate"
	adminhttp "github.com/saas-accounting/backend/internal/platformadmin/delivery/http"
	"github.com/saas-accounting/backend/internal/platformadmin/repository"
	"github.com/saas-accounting/backend/internal/platformadmin/usecase"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	tenantrepo "github.com/saas-accounting/backend/internal/tenant/repository"
	"github.com/saas-accounting/backend/pkg/config"
	"github.com/saas-accounting/backend/pkg/jwt"
	"github.com/saas-accounting/backend/pkg/utils"
)

// Every run creates and drops its own database; never use an application DB.
func TestAdminOwnershipTransfer(t *testing.T) {
	dsn := os.Getenv("OWNERSHIP_TEST_ADMIN")
	if dsn == "" {
		t.Skip("OWNERSHIP_TEST_ADMIN is not configured")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := "ownership_" + uuid.NewString()[:8]
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close(); _, _ = admin.Exec(ctx, `DROP DATABASE `+name+` WITH (FORCE)`) }()
	if err := migrate.New(db, os.DirFS("../../../migrations/sql")).Up(ctx); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REKAR_ENCRYPTION_KEY", "ownership-test-key")
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	newUser := func() uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO users(id,phone,full_name,password_hash) VALUES($1,$2,'test','x')`, id, "09"+id.String()[:9])
		return id
	}
	newTenant := func(owner uuid.UUID) uuid.UUID {
		id := uuid.New()
		exec(`INSERT INTO tenants(id,owner_id,name,subdomain) VALUES($1,$2,'ownership test',$3)`, id, owner, "ot"+id.String()[:8])
		exec(`INSERT INTO tenant_users(tenant_id,user_id,is_owner) VALUES($1,$2,true)`, id, owner)
		exec(`INSERT INTO user_roles(tenant_user_id,role_id) SELECT id,'00000000-0000-0000-0000-000000000001' FROM tenant_users WHERE tenant_id=$1`, id)
		exec(`INSERT INTO tenant_limits(tenant_id,max_users) VALUES($1,10) ON CONFLICT(tenant_id) DO UPDATE SET max_users=10`, id)
		return id
	}
	code := func(err error) string {
		var app *apperror.AppError
		if errors.As(err, &app) {
			return app.Code
		}
		if err != nil {
			return err.Error()
		}
		return ""
	}
	repo := repository.NewStatsRepo(db)
	actor := uuid.New()
	t.Run("HTTP route accepts only platform admins and validates input", func(t *testing.T) {
		old, target := newUser(), newUser()
		tenant := newTenant(old)
		exec(`INSERT INTO platform_admins(id,username,password_hash,full_name) VALUES($1,$2,'x','test admin')`, actor, actor.String())
		jwtSvc := jwt.NewService(config.JWTConfig{Secret: "ownership-test-jwt", AccessExpiry: time.Hour})
		uc := usecase.NewAdminUseCase(repository.NewAdminRepo(db), nil, repo, jwtSvc)
		uc.SetOwnershipManager(repo)
		router := chi.NewRouter()
		adminhttp.NewHandler(uc, nil, jwtSvc).RegisterRoutes(router)
		adminToken, err := jwtSvc.GenerateAccess(actor.String())
		if err != nil {
			t.Fatal(err)
		}
		userToken, err := jwtSvc.GenerateAccess(old.String())
		if err != nil {
			t.Fatal(err)
		}
		body := fmt.Sprintf(`{"user_id":%q,"expected_owner_id":%q}`, target, old)
		path := "/platform-admin/tenants/" + tenant.String() + "/transfer-ownership"
		for _, tc := range []struct {
			token, path, body string
			status            int
		}{
			{"", path, body, http.StatusUnauthorized},
			{userToken, path, body, http.StatusForbidden},
			{adminToken, "/platform-admin/tenants/invalid/transfer-ownership", body, http.StatusBadRequest},
			{adminToken, path, `{}`, http.StatusBadRequest},
			{adminToken, path, body, http.StatusOK},
		} {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.status, rec.Body.String())
			}
		}
	})
	t.Run("multiple companies retain tax credentials and history", func(t *testing.T) {
		target := newUser()
		for i := 0; i < 2; i++ {
			old := newUser()
			tenant := newTenant(old)
			enc, err := utils.Encrypt("private-key-fixture-" + tenant.String())
			if err != nil {
				t.Fatal(err)
			}
			exec(`INSERT INTO tax_moadian_settings(tenant_id,memory_id,economic_code,private_key_enc,updated_by) VALUES($1,'ABCDEF','12345678901',$2,$3)`, tenant, enc, old)
			if i == 1 { // Reactivate an existing membership without replacing its ID.
				exec(`INSERT INTO tenant_users(tenant_id,user_id,is_active) VALUES($1,$2,false)`, tenant, target)
			}
			var before, subsBefore string
			if err := db.QueryRow(ctx, `SELECT row_to_json(s)::text FROM tax_moadian_settings s WHERE tenant_id=$1`, tenant).Scan(&before); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(s) ORDER BY s.id),'[]'::jsonb)::text FROM tenant_subscriptions s WHERE tenant_id=$1`, tenant).Scan(&subsBefore); err != nil {
				t.Fatal(err)
			}
			if err := repo.TransferTenantOwnership(ctx, tenant, old, target, actor); err != nil {
				t.Fatal(err)
			}
			var after, subsAfter, stored, auditActor string
			if err := db.QueryRow(ctx, `SELECT row_to_json(s)::text,private_key_enc FROM tax_moadian_settings s WHERE tenant_id=$1`, tenant).Scan(&after, &stored); err != nil {
				t.Fatal(err)
			}
			if before != after || stored != enc {
				t.Fatal("tax credentials/history changed")
			}
			plain, err := utils.Decrypt(stored)
			if err != nil || plain != "private-key-fixture-"+tenant.String() {
				t.Fatal("credential decryption changed")
			}
			if err := db.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(s) ORDER BY s.id),'[]'::jsonb)::text FROM tenant_subscriptions s WHERE tenant_id=$1`, tenant).Scan(&subsAfter); err != nil {
				t.Fatal(err)
			}
			if subsBefore != subsAfter {
				t.Fatal("subscriptions changed")
			}
			if err := db.QueryRow(ctx, `SELECT new_data->>'platform_admin_id' FROM audit_logs WHERE tenant_id=$1 AND action='platform_admin.transfer_ownership'`, tenant).Scan(&auditActor); err != nil || auditActor != actor.String() {
				t.Fatalf("missing actor: %v", err)
			}
			members := tenantrepo.NewMemberRepo(db)
			owner, err := members.LoadContextData(ctx, tenant, target)
			if err != nil || !owner.IsOwner || !owner.IsActive {
				t.Fatalf("new owner has no access: %v", err)
			}
			former, err := members.LoadContextData(ctx, tenant, old)
			if err != nil || former.IsOwner || !former.IsActive {
				t.Fatalf("former owner lost history/access: %v", err)
			}
			detail, err := repo.GetTenantDetail(ctx, tenant)
			if err != nil || detail.OwnerID != target {
				t.Fatalf("detail owner mismatch: %v", err)
			}
		}
		companies, err := tenantrepo.NewTenantRepo(db).ListByUserID(ctx, target)
		if err != nil || len(companies) != 2 {
			t.Fatalf("expected two companies: %v, %v", companies, err)
		}
	})
	t.Run("invalid targets and seat limits leave ownership unchanged", func(t *testing.T) {
		old, target := newUser(), newUser()
		tenant := newTenant(old)
		if got := code(repo.TransferTenantOwnership(ctx, tenant, uuid.New(), target, actor)); got != "OWNER_CHANGED" {
			t.Fatal(got)
		}
		if got := code(repo.TransferTenantOwnership(ctx, tenant, old, old, actor)); got != "ALREADY_OWNER" {
			t.Fatal(got)
		}
		if got := code(repo.TransferTenantOwnership(ctx, tenant, old, uuid.New(), actor)); got != "USER_NOT_FOUND" {
			t.Fatal(got)
		}
		exec(`UPDATE users SET is_active=false WHERE id=$1`, target)
		if got := code(repo.TransferTenantOwnership(ctx, tenant, old, target, actor)); got != "USER_INACTIVE" {
			t.Fatal(got)
		}
		exec(`UPDATE users SET is_active=true WHERE id=$1`, target)
		exec(`UPDATE tenant_limits SET max_users=1 WHERE tenant_id=$1`, tenant)
		if err := repo.TransferTenantOwnership(ctx, tenant, old, target, actor); !errors.Is(err, apperror.ErrSeatLimitReached) {
			t.Fatalf("seat limit: %v", err)
		}
		var owner uuid.UUID
		if err := db.QueryRow(ctx, `SELECT owner_id FROM tenants WHERE id=$1`, tenant).Scan(&owner); err != nil || owner != old {
			t.Fatalf("owner changed: %v", err)
		}
	})
	t.Run("audit failure rolls back memberships and owner", func(t *testing.T) {
		old, target := newUser(), newUser()
		tenant := newTenant(old)
		exec(`ALTER TABLE audit_logs ADD CONSTRAINT ownership_test_fail CHECK(action <> 'platform_admin.transfer_ownership') NOT VALID`)
		defer exec(`ALTER TABLE audit_logs DROP CONSTRAINT ownership_test_fail`)
		if err := repo.TransferTenantOwnership(ctx, tenant, old, target, actor); err == nil {
			t.Fatal("expected audit failure")
		}
		var unchanged bool
		if err := db.QueryRow(ctx, `SELECT t.owner_id=$2 AND (SELECT is_owner FROM tenant_users WHERE tenant_id=t.id AND user_id=$2) AND NOT EXISTS(SELECT 1 FROM tenant_users WHERE tenant_id=t.id AND user_id=$3) FROM tenants t WHERE id=$1`, tenant, old, target).Scan(&unchanged); err != nil || !unchanged {
			t.Fatalf("partial transfer: %v", err)
		}
	})
	t.Run("concurrent requests cannot overwrite a completed transfer", func(t *testing.T) {
		old := newUser()
		tenant := newTenant(old)
		a, b := newUser(), newUser()
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for _, target := range []uuid.UUID{a, b} {
			wg.Add(1)
			go func(target uuid.UUID) {
				defer wg.Done()
				results <- repo.TransferTenantOwnership(ctx, tenant, old, target, actor)
			}(target)
		}
		wg.Wait()
		close(results)
		success, conflict := 0, 0
		for err := range results {
			if err == nil {
				success++
			} else if code(err) == "OWNER_CHANGED" {
				conflict++
			} else {
				t.Fatal(err)
			}
		}
		if success != 1 || conflict != 1 {
			t.Fatalf("success=%d conflict=%d", success, conflict)
		}
	})
}

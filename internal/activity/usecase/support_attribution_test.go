package usecase

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/activity/domain"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

type fakeActivityRepo struct{ in *domain.RecordInput }

func (f *fakeActivityRepo) Record(_ context.Context, in *domain.RecordInput) error {
	f.in = in
	return nil
}
func (f *fakeActivityRepo) List(context.Context, domain.ListFilter) ([]*domain.ActivityLog, int64, error) {
	return nil, 0, nil
}
func (f *fakeActivityRepo) ListActiveUsers(context.Context, uuid.UUID) ([]domain.ActivityUser, error) {
	return nil, nil
}

func TestActivityLogNamesSupportNotCustomer(t *testing.T) {
	repo := &fakeActivityRepo{}
	uc := NewActivityUseCase(repo)
	tenant, customer, admin, session := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ctx := contextkey.WithTenantID(context.Background(), tenant)
	ctx = contextkey.WithUserID(ctx, customer)
	ctx = contextkey.WithSupport(ctx, admin, session, "write")
	uc.RecordFromContext(ctx, "update", "invoice", "فاکتور فروش", "ویرایش فاکتور فروش", nil, nil)
	if repo.in.UserID != nil {
		t.Fatalf("support action must not be logged as customer, user_id=%v", repo.in.UserID)
	}
	if repo.in.UserNameOverride != "پشتیبانی ریکار" {
		t.Fatalf("user_name override: %q", repo.in.UserNameOverride)
	}
	if repo.in.Metadata["support_admin_id"] != admin.String() ||
		repo.in.Metadata["on_behalf_of_user_id"] != customer.String() {
		t.Fatalf("metadata: %v", repo.in.Metadata)
	}

	// کاربر عادی همچنان با هویت خودش ثبت می‌شود
	repo2 := &fakeActivityRepo{}
	ctx2 := contextkey.WithUserID(contextkey.WithTenantID(context.Background(), tenant), customer)
	NewActivityUseCase(repo2).RecordFromContext(ctx2, "update", "invoice", "فاکتور", "ویرایش", nil, nil)
	if repo2.in.UserID == nil || *repo2.in.UserID != customer || repo2.in.UserNameOverride != "" {
		t.Fatalf("normal user attribution changed: %+v", repo2.in)
	}
}

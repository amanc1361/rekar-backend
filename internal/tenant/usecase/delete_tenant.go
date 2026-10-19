package usecase

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/dataerase"
	"github.com/saas-accounting/backend/internal/tenant/domain"
)

// DeleteTenantUseCase — حذف کامل شرکت با همه‌ی داده‌هایش، فقط به دست مالک.
//
// همه‌ی جدول‌های دارای tenant_id از کاتالوگ دیتابیس پیدا و پاک می‌شوند (نه
// فهرست دستی)، و همه در یک تراکنش: یا کل شرکت می‌رود، یا هیچ.
type DeleteTenantUseCase struct {
	db      *pgxpool.Pool
	tenants domain.TenantRepository
	members domain.MemberRepository
}

func NewDeleteTenantUseCase(db *pgxpool.Pool, t domain.TenantRepository, m domain.MemberRepository) *DeleteTenantUseCase {
	return &DeleteTenantUseCase{db: db, tenants: t, members: m}
}

// Execute — confirmName باید دقیقاً نام شرکت باشد (محافظ سرور در برابر حذف اشتباه)
func (uc *DeleteTenantUseCase) Execute(ctx context.Context, actorID, tenantID uuid.UUID, confirmName string) error {
	member, err := uc.members.GetMember(ctx, tenantID, actorID)
	if err != nil {
		return err
	}
	if !member.IsOwner {
		return apperror.New("FORBIDDEN", "فقط صاحب شرکت می‌تواند آن را حذف کند", 403)
	}
	t, err := uc.tenants.GetByID(ctx, tenantID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirmName) != strings.TrimSpace(t.Name) {
		return apperror.New("CONFIRM_NAME_MISMATCH", "برای حذف، نام شرکت را دقیقاً وارد کنید", 400)
	}
	return pgx.BeginFunc(ctx, uc.db, func(tx pgx.Tx) error { return EraseTenantTx(ctx, tx, tenantID) })
}

// ExecuteAsPlatform — حذف شرکت از پنل ادمین پلتفرم (بدون شرط مالکیت؛ تأیید با نام)
func (uc *DeleteTenantUseCase) ExecuteAsPlatform(ctx context.Context, tenantID uuid.UUID, confirmName string) error {
	t, err := uc.tenants.GetByID(ctx, tenantID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirmName) != strings.TrimSpace(t.Name) {
		return apperror.New("CONFIRM_NAME_MISMATCH", "برای حذف، نام شرکت را دقیقاً وارد کنید", 400)
	}
	return pgx.BeginFunc(ctx, uc.db, func(tx pgx.Tx) error { return EraseTenantTx(ctx, tx, tenantID) })
}

// EraseTenantTx — حذف کامل شرکت و همه‌ی داده‌هایش در تراکنش فراخوان (مسیر واحد
// برای حذف توسط مالک، ادمین پلتفرم، و حذف کاربر همراه شرکت‌هایش)
func EraseTenantTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) error {
	if _, err := dataerase.ByColumn(ctx, tx, "tenant_id", tenantID, "tenants"); err != nil {
		return apperror.New("TENANT_DELETE_FAILED", "حذف داده‌های شرکت ممکن نشد: "+err.Error(), 409)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

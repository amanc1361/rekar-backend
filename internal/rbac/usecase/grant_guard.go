package usecase

// GrantGuard — قواعد ضد افزایش دسترسی برای هر نوع اعطای نقش/مجوز:
//   - کسی جز مالک نقش یا مجوز «خودش» را تغییر نمی‌دهد؛
//   - کسی جز مالک به نقش‌ها و مجوزهای «مالک» دست نمی‌زند و نقش «مالک» را به کسی نمی‌دهد؛
//   - مجوزهایی که داده می‌شود (مستقیم یا از راه نقش) باید زیرمجموعه‌ی مجوزهای مؤثر خود اعطاکننده باشد.
// مالک شرکت از قاعده‌ی سوم معاف است (همه‌ی مجوزها را دارد).

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
)

type GrantGuard struct{ db *pgxpool.Pool }

func NewGrantGuard(db *pgxpool.Pool) *GrantGuard { return &GrantGuard{db: db} }

// CheckTarget — عضو هدف: خود اعطاکننده یا مالک شرکت نباشد (برای غیرمالک)
func (g *GrantGuard) CheckTarget(ctx context.Context, tenantID, targetMemberID uuid.UUID) error {
	if contextkey.IsOwner(ctx) {
		return nil
	}
	var userID uuid.UUID
	var isOwner bool
	if err := g.db.QueryRow(ctx, `SELECT user_id, is_owner FROM tenant_users WHERE id = $1 AND tenant_id = $2`, targetMemberID, tenantID).Scan(&userID, &isOwner); err != nil {
		return apperror.New("MEMBER_NOT_FOUND", "عضو یافت نشد", 404)
	}
	if userID == contextkey.UserID(ctx) {
		return apperror.New("CANNOT_CHANGE_SELF", "نقش یا دسترسی خودتان را نمی‌توانید تغییر دهید؛ این کار با مالک شرکت است", 403)
	}
	if isOwner {
		return apperror.New("OWNER_PROTECTED", "نقش و دسترسی مالک شرکت قابل تغییر نیست", 403)
	}
	return nil
}

// CheckCodes — مجوزهای اعطایی زیرمجموعه‌ی مجوزهای مؤثر اعطاکننده
func (g *GrantGuard) CheckCodes(ctx context.Context, codes []string) error {
	// مجوزهای پنل مدیریت پلتفرم در هیچ شرکتی اعطاشدنی نیستند (حتی توسط مالک)
	for _, c := range codes {
		if strings.HasPrefix(c, "admin:") {
			return apperror.New("PLATFORM_PERMISSION", "مجوزهای پنل مدیریت پلتفرم در شرکت قابل اعطا نیستند", 403)
		}
	}
	if contextkey.IsOwner(ctx) || len(codes) == 0 {
		return nil
	}
	have := map[string]bool{}
	for _, c := range contextkey.Permissions(ctx) {
		have[c] = true
	}
	var missing []string
	for _, c := range codes {
		if !have[c] {
			missing = append(missing, c)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		if len(missing) > 5 {
			missing = append(missing[:5], "…")
		}
		return apperror.New("GRANT_EXCEEDS_OWN", "نمی‌توانید دسترسی‌ای فراتر از دسترسی‌های خودتان بدهید: "+strings.Join(missing, "، "), 403)
	}
	return nil
}

// CheckRoles — نقش‌ها متعلق به همین شرکت یا سیستمی باشند، «مالک» نباشند، و مجوزهایشان زیرمجموعه‌ی مجوزهای اعطاکننده
func (g *GrantGuard) CheckRoles(ctx context.Context, tenantID uuid.UUID, roleIDs []uuid.UUID) error {
	if len(roleIDs) == 0 {
		return nil
	}
	var n int
	var ownerRole bool
	if err := g.db.QueryRow(ctx, `SELECT COUNT(*), COALESCE(bool_or(is_system AND name = 'owner'), FALSE) FROM roles
	                               WHERE id = ANY($1) AND (tenant_id = $2 OR tenant_id IS NULL)`, roleIDs, tenantID).Scan(&n, &ownerRole); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if n != len(uniqueIDs(roleIDs)) {
		return apperror.New("INVALID_ROLE", "یکی از نقش‌ها یافت نشد", 400)
	}
	if ownerRole {
		return apperror.New("OWNER_ROLE", "نقش «مالک» قابل اختصاص نیست", 403)
	}
	rows, err := g.db.Query(ctx, `SELECT DISTINCT p.code FROM role_permissions rp JOIN permissions p ON p.id = rp.permission_id WHERE rp.role_id = ANY($1)`, roleIDs)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		codes = append(codes, c)
	}
	return g.CheckCodes(ctx, codes)
}

func uniqueIDs(ids []uuid.UUID) map[uuid.UUID]bool {
	m := map[uuid.UUID]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

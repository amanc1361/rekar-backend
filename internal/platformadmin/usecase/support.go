package usecase

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/jwt"
)

// حالت‌های جلسه‌ی پشتیبانی. پیش‌فرض همیشه فقط‌خواندنی است؛ نوشتنی
// فقط صریح، جدا و با دلیل مستقل از دلیل شروع جلسه.
const (
	SupportModeReadOnly = jwt.SupportModeReadOnly
	SupportModeWrite    = jwt.SupportModeWrite
)

const (
	supportReadOnlyTTL = 30 * time.Minute
	supportWriteTTL    = 15 * time.Minute
)

type SupportSession struct {
	ID          uuid.UUID `json:"id"`
	AdminID     uuid.UUID `json:"admin_id"`
	UserID      uuid.UUID `json:"user_id"`
	Reason      string    `json:"reason"`
	Mode        string    `json:"mode"`
	WriteReason string    `json:"write_reason,omitempty"`
	ExpiresAt   time.Time `json:"expires_at"`
}
type SupportStore interface {
	StartSupport(context.Context, *SupportSession) error
	EndSupport(context.Context, uuid.UUID, uuid.UUID) error
}

func (uc *AdminUseCase) SetSupportStore(s SupportStore) { uc.support = s }

func validReason(s string) bool {
	n := utf8.RuneCountInString(s)
	return n >= 5 && n <= 500
}

// StartSupport — mode خالی یعنی فقط‌خواندنی (سازگار با فرانت فعلی).
// mode=write بدون write_reason معتبر رد می‌شود.
func (uc *AdminUseCase) StartSupport(ctx context.Context, admin, user uuid.UUID, reason, mode, writeReason string) (string, *SupportSession, error) {
	reason = strings.TrimSpace(reason)
	writeReason = strings.TrimSpace(writeReason)
	if mode == "" {
		mode = SupportModeReadOnly
	}
	if user == uuid.Nil || !validReason(reason) {
		return "", nil, apperror.New("INVALID_REASON", "دلیل پشتیبانی را بین ۵ تا ۵۰۰ حرف وارد کنید", 400)
	}
	ttl := supportReadOnlyTTL
	switch mode {
	case SupportModeReadOnly:
		writeReason = ""
	case SupportModeWrite:
		if !validReason(writeReason) {
			return "", nil, apperror.New("INVALID_WRITE_REASON", "برای جلسه‌ی نوشتنی، دلیل تغییر داده را جدا و بین ۵ تا ۵۰۰ حرف وارد کنید", 400)
		}
		ttl = supportWriteTTL
	default:
		return "", nil, apperror.New("INVALID_MODE", "حالت جلسه نامعتبر است", 400)
	}
	if uc.support == nil {
		return "", nil, apperror.ErrInternal
	}
	session := &SupportSession{ID: uuid.New(), AdminID: admin, UserID: user, Reason: reason,
		Mode: mode, WriteReason: writeReason, ExpiresAt: time.Now().Add(ttl)}
	token, err := uc.jwtSvc.GenerateSupportMode(user, admin, session.ID, mode, session.ExpiresAt)
	if err != nil {
		return "", nil, err
	}
	if err = uc.support.StartSupport(ctx, session); err != nil {
		return "", nil, err
	}
	return token, session, nil
}
func (uc *AdminUseCase) EndSupport(ctx context.Context, admin, id uuid.UUID) error {
	if uc.support == nil {
		return apperror.ErrInternal
	}
	return uc.support.EndSupport(ctx, admin, id)
}

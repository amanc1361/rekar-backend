package usecase

import (
	"context"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"strings"
	"time"
	"unicode/utf8"
)

type SupportSession struct {
	ID        uuid.UUID `json:"id"`
	AdminID   uuid.UUID `json:"admin_id"`
	UserID    uuid.UUID `json:"user_id"`
	Reason    string    `json:"reason"`
	ExpiresAt time.Time `json:"expires_at"`
}
type SupportStore interface {
	StartSupport(context.Context, *SupportSession) error
	EndSupport(context.Context, uuid.UUID, uuid.UUID) error
}

func (uc *AdminUseCase) SetSupportStore(s SupportStore) { uc.support = s }
func (uc *AdminUseCase) StartSupport(ctx context.Context, admin, user uuid.UUID, reason string) (string, *SupportSession, error) {
	reason = strings.TrimSpace(reason)
	if user == uuid.Nil || utf8.RuneCountInString(reason) < 5 || utf8.RuneCountInString(reason) > 500 {
		return "", nil, apperror.New("INVALID_REASON", "دلیل پشتیبانی را بین ۵ تا ۵۰۰ حرف وارد کنید", 400)
	}
	if uc.support == nil {
		return "", nil, apperror.ErrInternal
	}
	session := &SupportSession{ID: uuid.New(), AdminID: admin, UserID: user, Reason: reason, ExpiresAt: time.Now().Add(30 * time.Minute)}
	token, err := uc.jwtSvc.GenerateSupport(user, admin, session.ID, session.ExpiresAt)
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

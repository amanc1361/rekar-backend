package usecase

import (
	"context"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/jwt"
)

// AdminUseCase — لاگین، داشبورد و عملیات ادمین پلتفرم
type AdminUseCase struct {
	admins   domain.AdminRepository
	contacts domain.ContactRepository
	stats    domain.StatsRepository
	jwtSvc   *jwt.Service
}

func NewAdminUseCase(
	admins domain.AdminRepository,
	contacts domain.ContactRepository,
	stats domain.StatsRepository,
	jwtSvc *jwt.Service,
) *AdminUseCase {
	return &AdminUseCase{admins: admins, contacts: contacts, stats: stats, jwtSvc: jwtSvc}
}

type LoginResult struct {
	Token    string
	Admin    *domain.PlatformAdmin
}

// Login — احراز هویت با username/password
func (uc *AdminUseCase) Login(ctx context.Context, username, password string) (*LoginResult, error) {
	admin, err := uc.admins.GetByUsername(ctx, username)
	if err != nil {
		return nil, err
	}
	if !admin.IsActive {
		return nil, apperror.New("ADMIN_DISABLED", "این حساب غیرفعال است", 403)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)); err != nil {
		return nil, apperror.New("INVALID_CREDENTIALS", "نام کاربری یا رمز عبور نادرست است", 401)
	}

	// صدور JWT — از همان سرویس با admin.ID استفاده می‌کنیم
	token, err := uc.jwtSvc.GenerateAccess(admin.ID.String())
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}

	_ = uc.admins.UpdateLastLogin(ctx, admin.ID)
	return &LoginResult{Token: token, Admin: admin}, nil
}

func (uc *AdminUseCase) GetByID(ctx context.Context, id uuid.UUID) (*domain.PlatformAdmin, error) {
	return uc.admins.GetByID(ctx, id)
}

func (uc *AdminUseCase) ChangePassword(ctx context.Context, id uuid.UUID, oldPw, newPw string) error {
	admin, err := uc.admins.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(oldPw)); err != nil {
		return apperror.New("WRONG_PASSWORD", "رمز عبور فعلی نادرست است", 400)
	}
	if len(newPw) < 8 {
		return apperror.New("WEAK_PASSWORD", "رمز جدید باید حداقل ۸ کاراکتر باشد", 400)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPw), bcrypt.DefaultCost)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return uc.admins.UpdatePassword(ctx, id, string(hash))
}

// ── Dashboard & Lists ──

func (uc *AdminUseCase) Dashboard(ctx context.Context) (*domain.DashboardStats, error) {
	return uc.stats.Dashboard(ctx)
}

func (uc *AdminUseCase) ListUsers(ctx context.Context, search string, page, perPage int) ([]*domain.UserListItem, int64, error) {
	return uc.stats.ListUsers(ctx, search, page, perPage)
}

func (uc *AdminUseCase) ListSubscriptions(ctx context.Context, status string, page, perPage int) ([]*domain.SubscriptionListItem, int64, error) {
	return uc.stats.ListSubscriptions(ctx, status, page, perPage)
}

// ── Contact Messages ──

func (uc *AdminUseCase) ListContacts(ctx context.Context, status string, page, perPage int) ([]*domain.ContactMessage, int64, error) {
	return uc.contacts.List(ctx, status, page, perPage)
}

func (uc *AdminUseCase) GetContact(ctx context.Context, id uuid.UUID) (*domain.ContactMessage, error) {
	return uc.contacts.GetByID(ctx, id)
}

func (uc *AdminUseCase) UpdateContactStatus(ctx context.Context, id uuid.UUID, status domain.ContactStatus, note string) error {
	return uc.contacts.UpdateStatus(ctx, id, status, note)
}

func (uc *AdminUseCase) DeleteContact(ctx context.Context, id uuid.UUID) error {
	return uc.contacts.Delete(ctx, id)
}

// ── Public: submit contact form ──

type SubmitContactInput struct {
	Name      string
	Email     string
	Phone     string
	Subject   string
	Message   string
	IPAddress string
	UserAgent string
}

func (uc *AdminUseCase) SubmitContact(ctx context.Context, in SubmitContactInput) error {
	if in.Name == "" || in.Message == "" {
		return apperror.New("INVALID_INPUT", "نام و متن پیام الزامی است", 400)
	}
	if in.Email == "" && in.Phone == "" {
		return apperror.New("CONTACT_REQUIRED", "ایمیل یا شماره تماس الزامی است", 400)
	}
	return uc.contacts.Create(ctx, &domain.ContactMessage{
		Name:      in.Name,
		Email:     in.Email,
		Phone:     in.Phone,
		Subject:   in.Subject,
		Message:   in.Message,
		IPAddress: in.IPAddress,
		UserAgent: in.UserAgent,
	})
}

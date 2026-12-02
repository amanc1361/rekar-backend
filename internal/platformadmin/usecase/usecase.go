package usecase

import (
	"context"
	"time"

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
	// مدیریت دستی اشتراک (با setter تزریق می‌شود)
	subMgr SubscriptionManager
	// حذف قطعی داده‌های شرکت (با setter تزریق می‌شود)
	purge     domain.PurgeRepository
	ownership OwnershipManager
	support   SupportStore
}

type OwnershipManager interface {
	TransferTenantOwnership(ctx context.Context, tenantID, expectedOwnerID, userID, adminID uuid.UUID) error
}

func (uc *AdminUseCase) SetOwnershipManager(m OwnershipManager) { uc.ownership = m }

func (uc *AdminUseCase) TransferTenantOwnership(ctx context.Context, tenantID, expectedOwnerID, userID, adminID uuid.UUID) error {
	if tenantID == uuid.Nil || expectedOwnerID == uuid.Nil || userID == uuid.Nil || adminID == uuid.Nil {
		return apperror.ErrInvalidID
	}
	if uc.ownership == nil {
		return apperror.New("NOT_AVAILABLE", "انتقال مالکیت در دسترس نیست", 500)
	}
	return uc.ownership.TransferTenantOwnership(ctx, tenantID, expectedOwnerID, userID, adminID)
}

// SubscriptionManager — عملیات اشتراکی که ادمین به‌صورت دستی انجام می‌دهد.
// با subscription usecase پیاده‌سازی می‌شود.
type SubscriptionManager interface {
	ListModuleSubscriptions(ctx context.Context, tenantID uuid.UUID) ([]domain.ModuleSubscription, error)
	SetModuleExpiry(ctx context.Context, tenantID uuid.UUID, codes []string, expiresAt time.Time) error
	CancelModuleSubscriptions(ctx context.Context, tenantID uuid.UUID, codes []string, reason string) error
}

// SetSubscriptionManager — تزریق اختیاری مدیریت اشتراک
func (uc *AdminUseCase) SetSubscriptionManager(m SubscriptionManager) {
	uc.subMgr = m
}

// SetPurgeRepo — تزریق اختیاری repo حذف قطعی داده‌ها
func (uc *AdminUseCase) SetPurgeRepo(p domain.PurgeRepository) {
	uc.purge = p
}

// ListTenantFiscalYears — سال‌های مالی یک شرکت (برای انتخاب در حذف بر اساس سال مالی)
func (uc *AdminUseCase) ListTenantFiscalYears(ctx context.Context, tenantID uuid.UUID) ([]domain.FiscalYearItem, error) {
	if uc.purge == nil {
		return nil, apperror.New("NOT_AVAILABLE", "سرویس حذف داده در دسترس نیست", 500)
	}
	return uc.purge.ListFiscalYears(ctx, tenantID)
}

// PurgeTenantData — حذف قطعی داده‌های یک شرکت.
//   - fiscalYearID != nil → حذف فقط تراکنش‌های آن سال مالی در بخش‌های انتخابی.
//   - fullReset == true   → reset کامل شرکت (همه‌ی داده‌ها + دیتای پایه + سال‌های مالی).
//   - در غیر این صورت      → حذف کامل بخش‌های انتخابی (همه‌ی سال‌ها + دیتای پایه‌ی همان بخش‌ها).
func (uc *AdminUseCase) PurgeTenantData(
	ctx context.Context, tenantID uuid.UUID, fiscalYearID *uuid.UUID, domains []string, fullReset bool,
) (*domain.PurgeResult, error) {
	if uc.purge == nil {
		return nil, apperror.New("NOT_AVAILABLE", "سرویس حذف داده در دسترس نیست", 500)
	}
	if !fullReset && len(domains) == 0 {
		return nil, apperror.New("NO_DOMAIN", "حداقل یک بخش برای حذف انتخاب کنید", 400)
	}
	return uc.purge.Purge(ctx, tenantID, fiscalYearID, domains, fullReset)
}

// ListModuleSubscriptions — authoritative modular subscription state for the admin panel.
func (uc *AdminUseCase) ListModuleSubscriptions(ctx context.Context, tenantID uuid.UUID) ([]domain.ModuleSubscription, error) {
	if uc.subMgr == nil {
		return nil, apperror.New("NOT_AVAILABLE", "مدیریت اشتراک در دسترس نیست", 500)
	}
	return uc.subMgr.ListModuleSubscriptions(ctx, tenantID)
}

// ManualSubscription sets an inclusive Tehran calendar end date, preserving modules and overrides.
func (uc *AdminUseCase) ManualSubscription(ctx context.Context, tenantID uuid.UUID, codes []string, expiresOn string) error {
	if uc.subMgr == nil {
		return apperror.New("NOT_AVAILABLE", "مدیریت اشتراک در دسترس نیست", 500)
	}
	end, err := SubscriptionEndDate(expiresOn)
	if err != nil {
		return err
	}
	return uc.subMgr.SetModuleExpiry(ctx, tenantID, codes, end)
}

// SubscriptionEndDate returns the exclusive boundary after the chosen day in Tehran.
func SubscriptionEndDate(value string) (time.Time, error) {
	zone, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return time.Time{}, apperror.ErrInternal.Wrap(err)
	}
	day, err := time.ParseInLocation("2006-01-02", value, zone)
	if err != nil || day.Year() < 1900 || day.Year() > 9998 {
		return time.Time{}, apperror.New("INVALID_EXPIRY_DATE", "تاریخ پایان اشتراک معتبر نیست", 400)
	}
	return day.AddDate(0, 0, 1).UTC(), nil
}

func (uc *AdminUseCase) CancelSubscription(ctx context.Context, tenantID uuid.UUID, codes []string, reason string) error {
	if uc.subMgr == nil {
		return apperror.New("NOT_AVAILABLE", "مدیریت اشتراک در دسترس نیست", 500)
	}
	return uc.subMgr.CancelModuleSubscriptions(ctx, tenantID, codes, reason)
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
	Token string
	Admin *domain.PlatformAdmin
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

func (uc *AdminUseCase) ListTenants(ctx context.Context, search string, page, perPage int) ([]*domain.TenantListItem, int64, error) {
	return uc.stats.ListTenants(ctx, search, page, perPage)
}

func (uc *AdminUseCase) GetTenantDetail(ctx context.Context, tenantID uuid.UUID) (*domain.TenantDetail, error) {
	return uc.stats.GetTenantDetail(ctx, tenantID)
}

func (uc *AdminUseCase) SetTenantActive(ctx context.Context, tenantID uuid.UUID, active bool) error {
	return uc.stats.SetTenantActive(ctx, tenantID, active)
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

package http

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/saas-accounting/backend/internal/onboarding"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/tenant/delivery/dto"
	"github.com/saas-accounting/backend/internal/tenant/domain"
	tenantrepo "github.com/saas-accounting/backend/internal/tenant/repository"
	"github.com/saas-accounting/backend/internal/tenant/usecase"
	"github.com/saas-accounting/backend/pkg/validator"
)

type Handler struct {
	createTenant     *usecase.CreateTenantUseCase
	getTenant        *usecase.GetTenantUseCase
	listTenants      *usecase.ListTenantsUseCase
	updateTenant     *usecase.UpdateTenantUseCase
	deleteTenant     *usecase.DeleteTenantUseCase
	updateSettings   *usecase.UpdateSettingsUseCase
	createFiscalYear *usecase.CreateFiscalYearUseCase
	listFiscalYears  *usecase.ListFiscalYearsUseCase
	closeFiscalYear  *usecase.CloseFiscalYearUseCase
	inviteUser       *usecase.InviteUserUseCase  // legacy: فقط برای کاربر موجود
	smartInvite      *usecase.SmartInviteUseCase // جدید: کاربر موجود یا جدید
	membership       *usecase.MembershipUseCase  // خروج از شرکت و انتقال مالکیت
	listMembers      *usecase.ListMembersUseCase
	removeMember     *usecase.RemoveMemberUseCase
	onboarding       *onboarding.UseCase // تزریق با SetOnboardingUseCase
	invitations      domain.InvitationRepository

	// ── حفظ‌شده از مخزن ──
	createMember *usecase.CreateMemberUseCase // ساخت مستقیم کاربر با رمز عبور
	roleGuard    RoleGuard

	// ── حفظ‌شده از مخزن ──
	memberRepo    domain.MemberRepository // برای گزارش سقف کاربران (seats)
	companyAccess *tenantrepo.CompanyAccessRepository
}

func (h *Handler) SetCompanyAccess(repo *tenantrepo.CompanyAccessRepository) { h.companyAccess = repo }

func (h *Handler) MemberCompanyAccess(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}
	items, err := h.companyAccess.List(r.Context(), contextkey.UserID(r.Context()), tenantID, memberID)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, items)
}

func (h *Handler) UpdateMemberCompanyAccess(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		TenantIDs []uuid.UUID `json:"tenant_ids"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	if in.TenantIDs == nil {
		response.Error(w, apperror.New("INVALID_INPUT", "فهرست شرکت‌های انتخاب‌شده لازم است", 400))
		return
	}
	items, err := h.companyAccess.Update(r.Context(), contextkey.UserID(r.Context()), tenantID, memberID, in.TenantIDs)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, items)
}

func NewHandler(
	create *usecase.CreateTenantUseCase,
	get *usecase.GetTenantUseCase,
	list *usecase.ListTenantsUseCase,
	updateTenant *usecase.UpdateTenantUseCase,
	updateSettings *usecase.UpdateSettingsUseCase,
	createFY *usecase.CreateFiscalYearUseCase,
	listFY *usecase.ListFiscalYearsUseCase,
	closeFY *usecase.CloseFiscalYearUseCase,
	invite *usecase.InviteUserUseCase,
	smartInv *usecase.SmartInviteUseCase,
	listMem *usecase.ListMembersUseCase,
	removeMem *usecase.RemoveMemberUseCase,
	invitations domain.InvitationRepository,
) *Handler {
	return &Handler{
		createTenant: create, getTenant: get, listTenants: list,
		updateTenant:   updateTenant,
		updateSettings: updateSettings, createFiscalYear: createFY,
		listFiscalYears: listFY, closeFiscalYear: closeFY,
		inviteUser:  invite,
		smartInvite: smartInv,
		listMembers: listMem, removeMember: removeMem,
		invitations: invitations,
	}
}

// Create POST /api/v1/tenants
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req dto.CreateTenantRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.createTenant.Execute(r.Context(), contextkey.UserID(r.Context()), usecase.CreateTenantInput{
		Name: req.Name, LegalName: req.LegalName, NationalID: req.NationalID,
		TaxID: req.TaxID, BaseCurrencyCode: req.BaseCurrencyCode,
		FiscalYearStart: req.FiscalYearStart, DateFormat: req.DateFormat,
		Language: req.Language, Timezone: req.Timezone,
	})
	if err != nil {
		response.Error(w, err)
		return
	}

	// پاسخ nested مشابه Get
	res := &dto.TenantDetailResponse{
		Tenant:        dto.ToTenantResponse(out.Tenant),
		Settings:      dto.ToSettingsResponse(out.Settings),
		ActiveModules: []string{},
		IsOwner:       true, // سازنده، مالک است
	}
	response.Created(w, res)
}

// List GET /api/v1/tenants
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.listTenants.Execute(r.Context(), contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}

	res := make([]*dto.TenantListItemResponse, len(items))
	for i, item := range items {
		res[i] = dto.ToListItemResponse(item)
	}
	response.OK(w, res)
}

// Get GET /api/v1/tenants/{tenantID}
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}

	out, err := h.getTenant.Execute(r.Context(), tenantID, contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToDetailResponse(out))
}

// UpdateSettings PUT /api/v1/tenants/{tenantID}/settings
func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}

	var req dto.UpdateSettingsRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	out, err := h.updateSettings.Execute(r.Context(), tenantID, contextkey.UserID(r.Context()),
		usecase.UpdateSettingsInput{
			BaseCurrencyCode: req.BaseCurrencyCode, FiscalYearStart: req.FiscalYearStart,
			DateFormat: req.DateFormat, Language: req.Language,
			Timezone: req.Timezone, DecimalPlaces: req.DecimalPlaces,
		})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToSettingsResponse(out))
}

// CreateFiscalYear POST /api/v1/tenants/{tenantID}/fiscal-years
func (h *Handler) CreateFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}

	var req dto.CreateFiscalYearRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	fy, err := h.createFiscalYear.Execute(r.Context(), tenantID, contextkey.UserID(r.Context()),
		usecase.CreateFiscalYearInput{Name: req.Name, StartDate: req.StartDate, EndDate: req.EndDate})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToFiscalYearResponse(fy))
}

// ListFiscalYears GET /api/v1/tenants/{tenantID}/fiscal-years
func (h *Handler) ListFiscalYears(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}

	list, err := h.listFiscalYears.Execute(r.Context(), tenantID, contextkey.UserID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}

	res := make([]*dto.FiscalYearResponse, len(list))
	for i, fy := range list {
		res[i] = dto.ToFiscalYearResponse(fy)
	}
	response.OK(w, res)
}

// CloseFiscalYear POST /api/v1/tenants/{tenantID}/fiscal-years/{fyID}/close
func (h *Handler) CloseFiscalYear(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	fyID, err := uuidParam(r, "fyID")
	if err != nil {
		response.Error(w, err)
		return
	}

	if err := h.closeFiscalYear.Execute(r.Context(), fyID, tenantID, contextkey.UserID(r.Context())); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// InviteUser POST /api/v1/tenants/{tenantID}/members/invite
// رفتار هوشمند:
//   - اگر کاربر با phone/email موجود است → فوراً اضافه می‌شود (response: "added")
//   - اگر نه → دعوت‌نامه با token ساخته و SMS/Email ارسال می‌شود (response: "invited")
func (h *Handler) InviteUser(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}

	var req dto.InviteUserRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	if strings.TrimSpace(req.Phone) == "" && strings.TrimSpace(req.Email) == "" {
		response.Error(w, apperror.New("INVALID_INVITE",
			"لطفاً شماره موبایل یا ایمیل را وارد کنید", 400))
		return
	}

	inviterID := contextkey.UserID(r.Context())
	if inviterID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED",
			"دسترسی غیرمجاز — لطفاً مجدداً وارد شوید", 401))
		return
	}

	// تشخیص channel از body (sms/email)
	channel := domain.InvitationChannel(strings.ToLower(strings.TrimSpace(req.Channel)))
	if channel != domain.InvitationChannelSMS && channel != domain.InvitationChannelEmail {
		channel = "" // smart-invite خودش حدس می‌زند
	}

	if err := h.checkRoles(r.Context(), tenantID, req.RoleIDs); err != nil {
		response.Error(w, err)
		return
	}
	result, err := h.smartInvite.Execute(r.Context(), tenantID, inviterID,
		usecase.SmartInviteInput{
			Phone:    validator.NormalizePhone(strings.TrimSpace(req.Phone)),
			Email:    strings.TrimSpace(req.Email),
			FullName: strings.TrimSpace(req.FullName),
			RoleIDs:  req.RoleIDs,
			Channel:  channel,
		})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.SmartInviteResponseFrom(result))
}

// ListMembers GET /api/v1/tenants/{tenantID}/members
func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}

	page := queryInt(r, "page", 1)
	limit := queryInt(r, "limit", 20)

	members, total, err := h.listMembers.Execute(r.Context(), tenantID, page, limit)
	if err != nil {
		response.Error(w, err)
		return
	}

	res := make([]*dto.MemberWithUserResponse, len(members))
	for i, m := range members {
		res[i] = dto.ToMemberWithUserResponse(m)
	}
	response.OKWithMeta(w, res, response.NewMeta(page, limit, total))
}

// RemoveMember DELETE /api/v1/tenants/{tenantID}/members/{memberID}
func (h *Handler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}

	if err := h.removeMember.Execute(r.Context(), tenantID, contextkey.UserID(r.Context()), memberID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ── helpers ───────────────────────────────────────────────────────

func decode(r *http.Request, dst interface{}) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperror.ErrInvalidJSON.Wrap(err)
	}
	return nil
}

func uuidParam(r *http.Request, key string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, key))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func queryInt(r *http.Request, key string, def int) int {
	v := r.URL.Query().Get(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return def
	}
	return n
}

// UpdateTenant PATCH /api/v1/tenants/{tenantID}
func (h *Handler) UpdateTenant(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	actorID := contextkey.UserID(r.Context())

	var req dto.UpdateTenantRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	t, err := h.updateTenant.Execute(r.Context(), actorID, tenantID, usecase.UpdateTenantInput{
		Name:       req.Name,
		LegalName:  req.LegalName,
		NationalID: req.NationalID,
		TaxID:      req.TaxID,
		LogoURL:    req.LogoURL,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTenantResponse(t))
}

// UploadLogo POST /api/v1/tenants/{tenantID}/logo
// Multipart/form-data — field: logo
// Stores as base64 data URL in tenants.logo_url (suitable for small logos)
func (h *Handler) UploadLogo(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	actorID := contextkey.UserID(r.Context())

	// Limit upload to 2MB
	const maxLogoBytes = 2 << 20
	if err := r.ParseMultipartForm(maxLogoBytes); err != nil {
		response.Error(w, apperror.New("INVALID_FORM", "خطا در پردازش فرم", 400))
		return
	}

	file, header, err := r.FormFile("logo")
	if err != nil {
		response.Error(w, apperror.New("LOGO_REQUIRED", "فایل لوگو الزامی است", 400))
		return
	}
	defer file.Close()

	if header.Size > maxLogoBytes {
		response.Error(w, apperror.New("LOGO_TOO_LARGE", "حجم لوگو نباید بیشتر از ۲ مگابایت باشد", 400))
		return
	}

	// Detect mime type by extension
	ext := strings.ToLower(filepath.Ext(header.Filename))
	var mime string
	switch ext {
	case ".png":
		mime = "image/png"
	case ".jpg", ".jpeg":
		mime = "image/jpeg"
	case ".gif":
		mime = "image/gif"
	case ".webp":
		mime = "image/webp"
	case ".svg":
		mime = "image/svg+xml"
	default:
		response.Error(w, apperror.New("UNSUPPORTED_FORMAT", "فرمت تصویر پشتیبانی نمی‌شود (png, jpg, gif, webp, svg)", 400))
		return
	}

	buf := make([]byte, header.Size)
	if _, err := io.ReadFull(file, buf); err != nil {
		response.Error(w, apperror.New("READ_FAILED", "خطا در خواندن فایل", 500))
		return
	}

	dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(buf)

	t, err := h.updateTenant.Execute(r.Context(), actorID, tenantID, usecase.UpdateTenantInput{
		LogoURL: &dataURL,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, dto.ToTenantResponse(t))
}

// ── Invitation management ──────────────────────────────────────────

// ListInvitations GET /api/v1/tenants/{tenantID}/invitations
func (h *Handler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	includeAccepted := r.URL.Query().Get("include_accepted") == "true"

	invs, err := h.invitations.List(r.Context(), tenantID, includeAccepted)
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]*dto.InvitationResponse, 0, len(invs))
	for _, i := range invs {
		out = append(out, dto.ToInvitationResponse(i))
	}
	response.OK(w, out)
}

// RevokeInvitation DELETE /api/v1/tenants/{tenantID}/invitations/{invitationID}
func (h *Handler) RevokeInvitation(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	invID, err := uuidParam(r, "invitationID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.invitations.Revoke(r.Context(), invID, tenantID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

var errNotConfigured = apperror.New("NOT_CONFIGURED", "راه‌اندازی خودکار پیکربندی نشده است", 500)

// ── حفظ‌شده از مخزن در merge ─────────────────────────────────

// CreateMember POST /api/v1/tenants/{tenantID}/members
// ساخت مستقیم کاربر با رمز عبور توسط مالک (بدون نیاز به دعوت‌نامه).
func (h *Handler) CreateMember(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if h.createMember == nil {
		response.Error(w, apperror.New("NOT_AVAILABLE", "این قابلیت در دسترس نیست", 501))
		return
	}

	var req dto.CreateMemberRequest
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if errs := validator.Validate(&req); errs != nil {
		response.ValidationError(w, errs)
		return
	}

	ownerID := contextkey.UserID(r.Context())
	if ownerID == uuid.Nil {
		response.Error(w, apperror.New("UNAUTHORIZED", "دسترسی غیرمجاز — لطفاً مجدداً وارد شوید", 401))
		return
	}

	if err := h.checkRoles(r.Context(), tenantID, req.RoleIDs); err != nil {
		response.Error(w, err)
		return
	}
	member, err := h.createMember.Execute(r.Context(), tenantID, ownerID, usecase.CreateMemberInput{
		Phone:    validator.NormalizePhone(strings.TrimSpace(req.Phone)),
		Email:    strings.TrimSpace(req.Email),
		FullName: strings.TrimSpace(req.FullName),
		RoleIDs:  req.RoleIDs,
		Password: req.Password,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, dto.ToMemberResponse(member))
}

// Seats GET /api/v1/tenants/{tenantID}/members/seats
// تعداد کاربران فعال و سقف مجاز اشتراک را برمی‌گرداند (limit<=0 یعنی نامحدود).
func (h *Handler) Seats(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	used, limit, err := h.memberRepo.SeatUsage(r.Context(), tenantID)
	if err != nil {
		response.Error(w, err)
		return
	}
	unlimited := limit <= 0
	response.OK(w, map[string]any{
		"used":      used,
		"limit":     limit,
		"unlimited": unlimited,
		"available": unlimited || used < limit,
	})
}

// SetDeleteTenant — تزریق حذف شرکت
func (h *Handler) SetDeleteTenant(uc *usecase.DeleteTenantUseCase) { h.deleteTenant = uc }

// RoleGuard — اعتبار نقش‌های انتخابی هنگام ساخت/دعوت کاربر و ضد افزایش دسترسی (rbac.GrantGuard)
type RoleGuard interface {
	CheckRoles(ctx context.Context, tenantID uuid.UUID, roleIDs []uuid.UUID) error
}

// SetRoleGuard — نگهبان نقش‌ها برای ساخت/دعوت کاربر
func (h *Handler) SetRoleGuard(g RoleGuard) { h.roleGuard = g }

func (h *Handler) checkRoles(ctx context.Context, tenantID uuid.UUID, roleIDs []uuid.UUID) error {
	if len(roleIDs) == 0 {
		return apperror.New("ROLE_REQUIRED", "نقش کاربر را انتخاب کنید", 400)
	}
	if h.roleGuard == nil {
		return nil
	}
	return h.roleGuard.CheckRoles(ctx, tenantID, roleIDs)
}

// SetCreateMember — ساخت مستقیم کاربر با رمز عبور توسط مالک (بدون آن POST /members ۵۰۱ می‌دهد)
func (h *Handler) SetCreateMember(uc *usecase.CreateMemberUseCase) { h.createMember = uc }

// SetMemberRepo — برای گزارش ظرفیت کاربران (GET /members/seats)
func (h *Handler) SetMemberRepo(r domain.MemberRepository) { h.memberRepo = r }

// DeleteTenant DELETE /api/v1/tenants/{tenantID} — حذف کامل، فقط مالک.
// بدنه: {"confirm_name": "<نام دقیق شرکت>"}
func (h *Handler) DeleteTenant(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantID"))
	if err != nil {
		response.Error(w, apperror.ErrInvalidJSON)
		return
	}
	var req struct {
		ConfirmName string `json:"confirm_name"`
	}
	if err := decode(r, &req); err != nil {
		response.Error(w, err)
		return
	}
	if h.deleteTenant == nil {
		response.Error(w, apperror.New("NOT_CONFIGURED", "حذف شرکت پیکربندی نشده", 503))
		return
	}
	if err := h.deleteTenant.Execute(r.Context(), contextkey.UserID(r.Context()), tenantID, req.ConfirmName); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// SetMemberStatus PUT /tenants/{tenantID}/members/{memberID}/status — {"active": bool}
func (h *Handler) SetMemberStatus(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	memberID, err := uuidParam(r, "memberID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var body struct {
		Active bool `json:"active"`
	}
	if err := decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.removeMember.SetActive(r.Context(), tenantID, contextkey.UserID(r.Context()), memberID, body.Active); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// ResendInvitation POST /tenants/{tenantID}/invitations/{invitationID}/resend — توکن و مهلت ۷ روزه‌ی تازه و ارسال دوباره
func (h *Handler) ResendInvitation(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	invID, err := uuidParam(r, "invitationID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if h.smartInvite == nil {
		response.Error(w, errNotConfigured)
		return
	}
	if _, err := h.smartInvite.Resend(r.Context(), tenantID, contextkey.UserID(r.Context()), invID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// LeaveTenant POST /tenants/{tenantID}/leave — خروج عضو از شرکت (بدون نیاز به مجوز؛ مالک نمی‌تواند)
func (h *Handler) LeaveTenant(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.membership.Leave(r.Context(), tenantID, contextkey.UserID(r.Context())); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// TransferOwnership POST /tenants/{tenantID}/transfer-ownership — {"member_id": "..."}؛ فقط مالک
func (h *Handler) TransferOwnership(w http.ResponseWriter, r *http.Request) {
	tenantID, err := uuidParam(r, "tenantID")
	if err != nil {
		response.Error(w, err)
		return
	}
	var body struct {
		MemberID uuid.UUID `json:"member_id"`
	}
	if err := decode(r, &body); err != nil {
		response.Error(w, err)
		return
	}
	if err := h.membership.TransferOwnership(r.Context(), tenantID, contextkey.UserID(r.Context()), body.MemberID); err != nil {
		response.Error(w, err)
		return
	}
	response.NoContent(w)
}

// SetMembership — تزریق usecase خروج/انتقال مالکیت
func (h *Handler) SetMembership(uc *usecase.MembershipUseCase) { h.membership = uc }

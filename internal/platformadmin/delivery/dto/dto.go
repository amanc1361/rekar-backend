package dto

import (
	"time"

	"github.com/saas-accounting/backend/internal/platformadmin/domain"
)

// ── Auth ──
type LoginRequest struct {
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

type LoginResponse struct {
	Token string        `json:"token"`
	Admin AdminResponse `json:"admin"`
}

type AdminResponse struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
}

func ToAdminResponse(a *domain.PlatformAdmin) AdminResponse {
	return AdminResponse{ID: a.ID.String(), Username: a.Username, FullName: a.FullName}
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

// ── Contact ──
type SubmitContactRequest struct {
	Name    string `json:"name"    validate:"required,min=2,max=150"`
	Email   string `json:"email"   validate:"omitempty,email"`
	Phone   string `json:"phone"   validate:"omitempty,max=20"`
	Subject string `json:"subject" validate:"omitempty,max=255"`
	Message string `json:"message" validate:"required,min=5,max=5000"`
}

type ContactResponse struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Email     string `json:"email"`
	Phone     string `json:"phone"`
	Subject   string `json:"subject"`
	Message   string `json:"message"`
	Status    string `json:"status"`
	AdminNote string `json:"admin_note"`
	CreatedAt string `json:"created_at"`
}

func ToContactResponse(m *domain.ContactMessage) ContactResponse {
	return ContactResponse{
		ID: m.ID.String(), Name: m.Name, Email: m.Email, Phone: m.Phone,
		Subject: m.Subject, Message: m.Message, Status: string(m.Status),
		AdminNote: m.AdminNote, CreatedAt: m.CreatedAt.Format(time.RFC3339),
	}
}

type UpdateContactStatusRequest struct {
	Status string `json:"status" validate:"required,oneof=new read replied archived"`
	Note   string `json:"note"`
}

// ── Plan management ──────────────────────────────────────────────

type PlanRequest struct {
	Code            string   `json:"code"` // فقط هنگام ساخت
	Name            string   `json:"name"             validate:"required,min=1,max=100"`
	Description     string   `json:"description"`
	DurationDays    int      `json:"duration_days"    validate:"required,min=1"`
	PriceIRR        int64    `json:"price_irr"        validate:"min=0"`
	DiscountPercent float64  `json:"discount_percent" validate:"min=0,max=100"`
	IsActive        bool     `json:"is_active"`
	Modules         []string `json:"modules"`
	Features        []string `json:"features"`
	MaxUsers        int      `json:"max_users"`
	DisplayOrder    int      `json:"display_order"`
}

type SetUserActiveRequest struct {
	IsActive bool `json:"is_active"`
}

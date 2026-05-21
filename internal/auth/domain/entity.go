package domain

import (
	"time"

	"github.com/google/uuid"
)

// User موجودیت اصلی — هیچ وابستگی خارجی ندارد
type User struct {
	ID              uuid.UUID
	Phone           string  // اجباری و یکتا
	Email           *string // اختیاری
	PasswordHash    string
	FullName        string
	AvatarURL       *string
	IsActive        bool
	IsVerified      bool       // مساوی phone_verified_at != nil
	PhoneVerifiedAt *time.Time // زمان تایید موبایل
	LastLoginAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// CanLogin آیا کاربر می‌تواند وارد شود
func (u *User) CanLogin() bool { return u.IsActive }

// IsPhoneVerified آیا موبایل کاربر تایید شده است
func (u *User) IsPhoneVerified() bool { return u.IsVerified && u.PhoneVerifiedAt != nil }

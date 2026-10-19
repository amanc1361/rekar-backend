package middleware

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
)

// TenantLoader interface — tenant middleware به این نیاز دارد
type TenantLoader interface {
	LoadTenantContext(ctx context.Context, tenantID, userID uuid.UUID) (*TenantCtxData, error)
}

// TenantCtxData داده‌هایی که از دیتابیس لود می‌شوند
type TenantCtxData struct {
	TenantUserID  uuid.UUID
	IsOwner       bool
	IsActive      bool
	ActiveModules []string
	// DisabledFeatures — زیرمجموعه‌های خاموش (nil = بدون محدودیت)
	DisabledFeatures []string
	FiscalYearID     *uuid.UUID
	Permissions      []string // کدهای دسترسی محاسبه‌شده
}

// TenantContext بارگذاری tenant context از header X-Tenant-ID
func TenantContext(loader TenantLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tidStr := r.Header.Get("X-Tenant-ID")
			if tidStr == "" {
				response.Error(w, apperror.New("MISSING_TENANT_HEADER", "هدر X-Tenant-ID ارسال نشده است", http.StatusBadRequest))
				return
			}
			tenantID, err := uuid.Parse(tidStr)
			if err != nil {
				response.Error(w, apperror.ErrInvalidID)
				return
			}

			userID := contextkey.UserID(r.Context())
			if userID == uuid.Nil {
				response.Error(w, apperror.ErrInvalidToken)
				return
			}

			data, err := loader.LoadTenantContext(r.Context(), tenantID, userID)
			if err != nil {
				response.Error(w, err)
				return
			}
			if !data.IsActive {
				response.Error(w, apperror.ErrMemberInactive)
				return
			}

			ctx := r.Context()
			ctx = contextkey.WithTenantID(ctx, tenantID)
			ctx = contextkey.WithTenantUserID(ctx, data.TenantUserID)
			ctx = contextkey.WithIsOwner(ctx, data.IsOwner)
			ctx = contextkey.WithActiveModules(ctx, data.ActiveModules)
			ctx = contextkey.WithDisabledFeatures(ctx, data.DisabledFeatures)
			ctx = contextkey.WithFiscalYearID(ctx, data.FiscalYearID)
			ctx = contextkey.WithPermissions(ctx, data.Permissions)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

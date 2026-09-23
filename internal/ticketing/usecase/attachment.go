package usecase

import (
	"context"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/ticketing/domain"
)

// SetAttachments مخزن پیوست را تزریق می‌کند. مثل ماژول فروش، پیوست یک
// قابلیت اختیاری است: اگر فضای ذخیره‌سازی پیکربندی نشده باشد، بقیه‌ی
// ماژول باید کار کند.
func (uc *TicketUseCase) SetAttachments(repo domain.AttachmentRepository) {
	uc.attachments = repo
}

// Attachments فهرست پیوست‌های یک تیکت.
func (uc *TicketUseCase) Attachments(ctx context.Context, tenantID, ticketID uuid.UUID) ([]domain.Attachment, error) {
	if uc.attachments == nil {
		return nil, nil
	}
	return uc.attachments.ListByTicket(ctx, tenantID, ticketID)
}

// AddAttachment پیوست را ثبت می‌کند (فایل قبلاً در storage ذخیره شده).
func (uc *TicketUseCase) AddAttachment(ctx context.Context, a *domain.Attachment, actor Actor) error {
	if uc.attachments == nil {
		return apperror.New("STORAGE_NOT_CONFIGURED", "فضای ذخیره‌سازی پیکربندی نشده است", 503)
	}
	t, err := uc.tickets.GetByID(ctx, a.TenantID, a.TicketID)
	if err != nil {
		return err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return err
	}
	return uc.attachments.Add(ctx, a)
}

// GetAttachment برای حذف فایل از storage لازم است.
func (uc *TicketUseCase) GetAttachment(ctx context.Context, tenantID, id uuid.UUID) (*domain.Attachment, error) {
	if uc.attachments == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "فضای ذخیره‌سازی پیکربندی نشده است", 503)
	}
	return uc.attachments.GetByID(ctx, tenantID, id)
}

func (uc *TicketUseCase) DeleteAttachment(ctx context.Context, tenantID, id uuid.UUID, actor Actor) error {
	if uc.attachments == nil {
		return apperror.New("STORAGE_NOT_CONFIGURED", "فضای ذخیره‌سازی پیکربندی نشده است", 503)
	}
	a, err := uc.attachments.GetByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	t, err := uc.tickets.GetByID(ctx, tenantID, a.TicketID)
	if err != nil {
		return err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return err
	}
	return uc.attachments.Delete(ctx, tenantID, id)
}

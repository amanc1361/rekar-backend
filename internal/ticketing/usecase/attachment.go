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

// AttachmentForDownload — پیوست برای دانلود احرازشده: ردیف باید مال همین
// شرکت و همین تیکت باشد و actor اجازه‌ی دیدن تیکت را داشته باشد. پیوست
// تیکت دیگر (حتی همان شرکت) ۴۰۴ است تا وجودش لو نرود.
func (uc *TicketUseCase) AttachmentForDownload(ctx context.Context, tenantID, ticketID, id uuid.UUID, actor Actor) (*domain.Attachment, error) {
	if uc.attachments == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "فضای ذخیره‌سازی پیکربندی نشده است", 503)
	}
	a, err := uc.attachments.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if a.TicketID != ticketID {
		return nil, apperror.New("ATTACHMENT_NOT_FOUND", "پیوست یافت نشد", 404)
	}
	t, err := uc.tickets.GetByID(ctx, tenantID, ticketID)
	if err != nil {
		return nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, err
	}
	return a, nil
}

// AttachmentForDelete — همان بررسی دسترسی حذف، بدون حذف ردیف؛ هندلر اول
// شیء storage را حذف می‌کند و بعد DeleteAttachment ردیف را برمی‌دارد تا
// اگر حذف فایل نشد، ردیف برای تلاش دوباره بماند و فایل یتیم نشود.
func (uc *TicketUseCase) AttachmentForDelete(ctx context.Context, tenantID, id uuid.UUID, actor Actor) (*domain.Attachment, error) {
	if uc.attachments == nil {
		return nil, apperror.New("STORAGE_NOT_CONFIGURED", "فضای ذخیره‌سازی پیکربندی نشده است", 503)
	}
	a, err := uc.attachments.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	t, err := uc.tickets.GetByID(ctx, tenantID, a.TicketID)
	if err != nil {
		return nil, err
	}
	if err := uc.assertCanView(ctx, t, actor); err != nil {
		return nil, err
	}
	return a, nil
}

func (uc *TicketUseCase) DeleteAttachment(ctx context.Context, tenantID, id uuid.UUID, actor Actor) error {
	if _, err := uc.AttachmentForDelete(ctx, tenantID, id, actor); err != nil {
		return err
	}
	return uc.attachments.Delete(ctx, tenantID, id)
}

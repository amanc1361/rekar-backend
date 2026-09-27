package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// MaxJournalAttachmentsBytes — سقف مجموع حجم پیوست‌های یک سند (۵۰۰ کیلوبایت)
const MaxJournalAttachmentsBytes = 500 * 1024

// JournalAttachment — فایل پیوست سند حسابداری
type JournalAttachment struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	EntryID     uuid.UUID
	FileName    string
	ContentType string
	SizeBytes   int
	StorageKey  string // فقط سمت سرور؛ لینک عمومی ساخته نمی‌شود
	UploadedBy  *uuid.UUID
	CreatedAt   time.Time
}

type JournalAttachmentRepository interface {
	Create(ctx context.Context, a *JournalAttachment) (*JournalAttachment, error)
	ListByEntry(ctx context.Context, tenantID, entryID uuid.UUID) ([]*JournalAttachment, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*JournalAttachment, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	// TotalSize — مجموع حجم پیوست‌های فعلی سند
	TotalSize(ctx context.Context, tenantID, entryID uuid.UUID) (int, error)
}

package fixedassets

// پیوست‌های کارت دارایی — با زیرساخت ذخیره‌سازی مشترک پروژه (pkg/storage)؛ ذخیره‌سازی موازی نمی‌سازیم
//
// پوشه‌ی fixed-assets خصوصی است و روی /static/uploads سرو نمی‌شود؛ فایل
// فقط از endpoint دانلود احرازشده‌ی خودش (مجوز fa:asset:read + مالکیت
// شرکت) استریم می‌شود و هیچ URL عمومی ساخته نمی‌شود.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/upload"
	"github.com/saas-accounting/backend/pkg/storage"
)

var attachmentKinds = map[string]bool{"invoice": true, "warranty": true, "image": true, "ownership": true, "insurance": true, "other": true}

type Attachment struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	// AssetID فقط برای ساختن مسیر دانلود است و در JSON نمی‌آید.
	AssetID  uuid.UUID `json:"-"`
	FileName string    `json:"file_name"`
	// URL و DownloadURL هر دو مسیر endpoint دانلود احرازشده‌اند (از ریشه‌ی
	// دامنه، شامل /api/v1)؛ هدر احراز + تنانت می‌خواهد.
	URL         string    `json:"url"`
	DownloadURL string    `json:"download_url"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`

	fileKey string // کلید شیء storage — به کاربر داده نمی‌شود
}

func (a *Attachment) fillDownloadURL() {
	dl := fmt.Sprintf("/api/v1/fixed-assets/assets/%s/attachments/%s/download", a.AssetID, a.ID)
	a.URL, a.DownloadURL = dl, dl
}

// attachmentStore — دسترسی ردیف‌های fa_attachments؛ همه‌ی کوئری‌ها با
// tenant_id و asset_id محدودند. جدا از Service است تا تست واحد بدون
// دیتابیس واقعی ممکن باشد.
type attachmentStore interface {
	list(ctx context.Context, tenantID, assetID uuid.UUID) ([]*Attachment, error)
	get(ctx context.Context, tenantID, assetID, id uuid.UUID) (*Attachment, error)
	insert(ctx context.Context, tenantID, assetID, userID uuid.UUID, a *Attachment) error
	deleteRow(ctx context.Context, tenantID, assetID, id uuid.UUID) error
}

type pgAttachmentStore struct{ db *pgxpool.Pool }

const attachmentCols = `id, kind, file_name, file_key, COALESCE(content_type, ''), size_bytes, created_at`

func scanAttachment(row pgx.Row, assetID uuid.UUID) (*Attachment, error) {
	a := &Attachment{AssetID: assetID}
	if err := row.Scan(&a.ID, &a.Kind, &a.FileName, &a.fileKey, &a.ContentType, &a.SizeBytes, &a.CreatedAt); err != nil {
		return nil, err
	}
	a.fillDownloadURL()
	return a, nil
}

func (s pgAttachmentStore) list(ctx context.Context, tenantID, assetID uuid.UUID) ([]*Attachment, error) {
	rows, err := s.db.Query(ctx, `SELECT `+attachmentCols+` FROM fa_attachments
	                               WHERE tenant_id = $1 AND asset_id = $2 ORDER BY created_at`, tenantID, assetID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows, assetID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s pgAttachmentStore) get(ctx context.Context, tenantID, assetID, id uuid.UUID) (*Attachment, error) {
	a, err := scanAttachment(s.db.QueryRow(ctx, `SELECT `+attachmentCols+` FROM fa_attachments
		WHERE tenant_id = $1 AND asset_id = $2 AND id = $3`, tenantID, assetID, id), assetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("پیوست")
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (s pgAttachmentStore) insert(ctx context.Context, tenantID, assetID, userID uuid.UUID, a *Attachment) error {
	return s.db.QueryRow(ctx, `INSERT INTO fa_attachments (tenant_id, asset_id, kind, file_key, file_name, content_type, size_bytes, uploaded_by)
	                               VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, created_at`,
		tenantID, assetID, a.Kind, a.fileKey, a.FileName, a.ContentType, a.SizeBytes, userID).Scan(&a.ID, &a.CreatedAt)
}

func (s pgAttachmentStore) deleteRow(ctx context.Context, tenantID, assetID, id uuid.UUID) error {
	ct, err := s.db.Exec(ctx, `DELETE FROM fa_attachments WHERE tenant_id = $1 AND asset_id = $2 AND id = $3`, tenantID, assetID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if ct.RowsAffected() == 0 {
		return notFound("پیوست")
	}
	return nil
}

func (s *Service) attachmentStore() attachmentStore {
	if s.atts != nil {
		return s.atts
	}
	return pgAttachmentStore{db: s.db}
}

func (s *Service) ListAttachments(ctx context.Context, st storage.Storage, tenantID, assetID uuid.UUID) ([]*Attachment, error) {
	return s.attachmentStore().list(ctx, tenantID, assetID)
}

func (s *Service) AddAttachment(ctx context.Context, st storage.Storage, tenantID, userID, assetID uuid.UUID, kind, name, contentType string, size int64, r io.Reader) (*Attachment, error) {
	if st == nil {
		return nil, apperror.New("STORAGE_UNAVAILABLE", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	if !attachmentKinds[kind] {
		kind = "other"
	}
	if _, err := s.GetAsset(ctx, tenantID, assetID); err != nil {
		return nil, err
	}
	key, err := st.Save(ctx, fmt.Sprintf("fixed-assets/%s/%s", tenantID, assetID), name, contentType, r)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	a := &Attachment{Kind: kind, AssetID: assetID, FileName: name, ContentType: contentType, SizeBytes: size, fileKey: key}
	if err := s.attachmentStore().insert(ctx, tenantID, assetID, userID, a); err != nil {
		_ = st.Delete(ctx, key)
		return nil, apperror.ErrInternal.Wrap(err)
	}
	a.fillDownloadURL()
	return a, nil
}

// OpenAttachment — فایل پیوست را برای استریم در پاسخ احرازشده باز می‌کند.
// ردیف باید مال همین شرکت و همین دارایی باشد و کلیدش هم زیر پوشه‌ی همان
// شرکت/دارایی؛ بستن rc با صدا زننده است.
func (s *Service) OpenAttachment(ctx context.Context, st storage.Storage, tenantID, assetID, id uuid.UUID) (io.ReadCloser, *Attachment, error) {
	if st == nil {
		return nil, nil, apperror.New("STORAGE_UNAVAILABLE", "ذخیره‌سازی فایل پیکربندی نشده است", 503)
	}
	a, err := s.attachmentStore().get(ctx, tenantID, assetID, id)
	if err != nil {
		return nil, nil, err
	}
	if !upload.KeyBelongsTo(a.fileKey, "fixed-assets", tenantID.String(), assetID.String()) {
		return nil, nil, apperror.New("FILE_GONE", "فایل پیوست یافت نشد", 404)
	}
	rc, err := st.Open(ctx, a.fileKey)
	if err != nil {
		return nil, nil, apperror.New("FILE_GONE", "فایل پیوست یافت نشد", 404)
	}
	return rc, a, nil
}

// DeleteAttachment — اول شیء storage، بعد ردیف؛ اگر حذف فایل نشد ردیف
// می‌ماند تا تلاش دوباره ممکن باشد و فایل یتیم روی storage نماند.
func (s *Service) DeleteAttachment(ctx context.Context, st storage.Storage, tenantID, assetID, id uuid.UUID) error {
	store := s.attachmentStore()
	a, err := store.get(ctx, tenantID, assetID, id)
	if err != nil {
		return err
	}
	if st != nil && a.fileKey != "" {
		if err := st.Delete(ctx, a.fileKey); err != nil {
			return apperror.New("ATTACHMENT_DELETE_FAILED", "حذف فایل پیوست ناموفق بود", 500)
		}
	}
	return store.deleteRow(ctx, tenantID, assetID, id)
}

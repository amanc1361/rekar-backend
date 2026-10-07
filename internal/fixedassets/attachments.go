package fixedassets

// پیوست‌های کارت دارایی — با زیرساخت ذخیره‌سازی مشترک پروژه (pkg/storage)؛ ذخیره‌سازی موازی نمی‌سازیم

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/pkg/storage"
)

var attachmentKinds = map[string]bool{"invoice": true, "warranty": true, "image": true, "ownership": true, "insurance": true, "other": true}

type Attachment struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	FileName    string    `json:"file_name"`
	URL         string    `json:"url"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

func (s *Service) ListAttachments(ctx context.Context, st storage.Storage, tenantID, assetID uuid.UUID) ([]*Attachment, error) {
	rows, err := s.db.Query(ctx, `SELECT id, kind, file_name, file_key, COALESCE(content_type, ''), size_bytes, created_at FROM fa_attachments
	                               WHERE tenant_id = $1 AND asset_id = $2 ORDER BY created_at`, tenantID, assetID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Attachment{}
	for rows.Next() {
		a := &Attachment{}
		var key string
		if err := rows.Scan(&a.ID, &a.Kind, &a.FileName, &key, &a.ContentType, &a.SizeBytes, &a.CreatedAt); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if st != nil {
			a.URL = st.URL(key)
		}
		out = append(out, a)
	}
	return out, rows.Err()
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
	a := &Attachment{Kind: kind, FileName: name, ContentType: contentType, SizeBytes: size, URL: st.URL(key)}
	if err := s.db.QueryRow(ctx, `INSERT INTO fa_attachments (tenant_id, asset_id, kind, file_key, file_name, content_type, size_bytes, uploaded_by)
	                               VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id, created_at`,
		tenantID, assetID, kind, key, name, contentType, size, userID).Scan(&a.ID, &a.CreatedAt); err != nil {
		_ = st.Delete(ctx, key)
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

func (s *Service) DeleteAttachment(ctx context.Context, st storage.Storage, tenantID, assetID, id uuid.UUID) error {
	var key string
	if err := s.db.QueryRow(ctx, `DELETE FROM fa_attachments WHERE tenant_id = $1 AND asset_id = $2 AND id = $3 RETURNING file_key`, tenantID, assetID, id).Scan(&key); err != nil {
		return notFound("پیوست")
	}
	if st != nil {
		_ = st.Delete(ctx, key)
	}
	return nil
}

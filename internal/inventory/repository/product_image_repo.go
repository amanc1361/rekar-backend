package repository

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type productImageRepo struct{ db *pgxpool.Pool }

func NewProductImageRepo(db *pgxpool.Pool) domain.ProductImageRepository {
	return &productImageRepo{db: db}
}

const imageCols = `id, tenant_id, product_id, variant_id, thumb_url, card_url, large_url, storage_keys::text, width, height, alt_text, sort_order, is_primary, created_at`

func scanImage(row interface{ Scan(dest ...any) error }) (*domain.ProductImage, error) {
	img := &domain.ProductImage{}
	var keysRaw string
	if err := row.Scan(&img.ID, &img.TenantID, &img.ProductID, &img.VariantID, &img.ThumbURL, &img.CardURL, &img.LargeURL, &keysRaw,
		&img.Width, &img.Height, &img.AltText, &img.SortOrder, &img.IsPrimary, &img.CreatedAt); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(keysRaw), &img.StorageKeys)
	return img, nil
}

func (r *productImageRepo) ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*domain.ProductImage, error) {
	rows, err := r.db.Query(ctx, `SELECT `+imageCols+` FROM product_images WHERE tenant_id=$1 AND product_id=$2 ORDER BY is_primary DESC, sort_order, created_at`, tenantID, productID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*domain.ProductImage{}
	for rows.Next() {
		img, err := scanImage(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, img)
	}
	return out, nil
}

func (r *productImageRepo) Create(ctx context.Context, img *domain.ProductImage) (*domain.ProductImage, error) {
	keys, _ := json.Marshal(img.StorageKeys)
	// اولین عکس محصول خودکار primary می‌شود
	row := r.db.QueryRow(ctx, `
		INSERT INTO product_images (tenant_id, product_id, thumb_url, card_url, large_url, storage_keys, width, height, alt_text, sort_order, is_primary)
		VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,
		        COALESCE((SELECT MAX(sort_order)+1 FROM product_images WHERE product_id=$2), 0),
		        NOT EXISTS (SELECT 1 FROM product_images WHERE product_id=$2 AND is_primary=TRUE))
		RETURNING `+imageCols,
		img.TenantID, img.ProductID, img.ThumbURL, img.CardURL, img.LargeURL, string(keys), img.Width, img.Height, img.AltText)
	out, err := scanImage(row)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return out, nil
}

func (r *productImageRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) (*domain.ProductImage, error) {
	row := r.db.QueryRow(ctx, `DELETE FROM product_images WHERE tenant_id=$1 AND id=$2 RETURNING `+imageCols, tenantID, id)
	img, err := scanImage(row)
	if err != nil {
		return nil, apperror.ErrNotFound
	}
	// اگر primary حذف شد، اولین باقی‌مانده primary شود
	if img.IsPrimary {
		_, _ = r.db.Exec(ctx, `UPDATE product_images SET is_primary=TRUE WHERE id=(SELECT id FROM product_images WHERE product_id=$1 ORDER BY sort_order, created_at LIMIT 1)`, img.ProductID)
	}
	return img, nil
}

func (r *productImageRepo) SetPrimary(ctx context.Context, tenantID, productID, id uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE product_images SET is_primary=FALSE WHERE tenant_id=$1 AND product_id=$2`, tenantID, productID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE product_images SET is_primary=TRUE WHERE tenant_id=$1 AND id=$2 AND product_id=$3`, tenantID, id, productID); err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return tx.Commit(ctx)
}

func (r *productImageRepo) Reorder(ctx context.Context, tenantID, productID uuid.UUID, ids []uuid.UUID) error {
	for i, id := range ids {
		if _, err := r.db.Exec(ctx, `UPDATE product_images SET sort_order=$1 WHERE tenant_id=$2 AND product_id=$3 AND id=$4`, i, tenantID, productID, id); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
	}
	return nil
}

func (r *productImageRepo) UpdateAlt(ctx context.Context, tenantID, id uuid.UUID, alt string) error {
	_, err := r.db.Exec(ctx, `UPDATE product_images SET alt_text=$1 WHERE tenant_id=$2 AND id=$3`, alt, tenantID, id)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

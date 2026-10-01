package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ProductImage — یک عکس در گالری محصول با سه سایز بهینه
type ProductImage struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	ProductID   uuid.UUID
	VariantID   *uuid.UUID // nil = تصویر سطح کالا
	ThumbURL    string     // 200px
	CardURL     string     // 600px
	LargeURL    string     // 1600px
	StorageKeys []string
	Width       int
	Height      int
	AltText     string
	SortOrder   int
	IsPrimary   bool
	CreatedAt   time.Time
}

type ProductImageRepository interface {
	ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*ProductImage, error)
	Create(ctx context.Context, img *ProductImage) (*ProductImage, error)
	Delete(ctx context.Context, tenantID, id uuid.UUID) (*ProductImage, error)
	SetPrimary(ctx context.Context, tenantID, productID, id uuid.UUID) error
	Reorder(ctx context.Context, tenantID, productID uuid.UUID, orderedIDs []uuid.UUID) error
	UpdateAlt(ctx context.Context, tenantID, id uuid.UUID, alt string) error
}

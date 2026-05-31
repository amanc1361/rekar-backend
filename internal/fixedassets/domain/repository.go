package domain

import (
	"context"

	"github.com/google/uuid"
)

type CategoryRepository interface {
	Create(ctx context.Context, c *AssetCategory) error
	Update(ctx context.Context, c *AssetCategory) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*AssetCategory, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*AssetCategory, error)
	List(ctx context.Context, tenantID uuid.UUID, filter CategoryListFilter) ([]*AssetCategory, error)
	CountAssetsInCategory(ctx context.Context, tenantID, categoryID uuid.UUID) (int64, error)
}

type AssetRepository interface {
	Create(ctx context.Context, a *Asset) error
	Update(ctx context.Context, a *Asset) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Asset, error)
	GetByAssetNo(ctx context.Context, tenantID uuid.UUID, assetNo string) (*Asset, error)
	List(ctx context.Context, tenantID uuid.UUID, filter AssetListFilter) ([]*Asset, int64, error)
	ListActiveForDepreciation(ctx context.Context, tenantID uuid.UUID) ([]*Asset, error)
	UpdateAccumulatedDep(ctx context.Context, tenantID, assetID uuid.UUID, amount, lastDate string) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status AssetStatus) error
	UpdateAcquisitionCost(ctx context.Context, tenantID, id uuid.UUID, addAmount string) error
	MarkDisposed(ctx context.Context, tenantID, id uuid.UUID, status AssetStatus, disposalDate string, disposalAmount string) error
	NextAssetNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}

type DepPeriodRepository interface {
	Create(ctx context.Context, p *DepreciationPeriod) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*DepreciationPeriod, error)
	GetByYearMonth(ctx context.Context, tenantID uuid.UUID, year, month int) (*DepreciationPeriod, error)
	List(ctx context.Context, tenantID uuid.UUID, filter DepPeriodListFilter) ([]*DepreciationPeriod, int64, error)
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status DepreciationPeriodStatus) error
	SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error
}

type DepLineRepository interface {
	Create(ctx context.Context, l *DepreciationLine) error
	DeleteByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) error
	ListByPeriod(ctx context.Context, tenantID, periodID uuid.UUID) ([]*DepreciationLine, error)
	ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*DepreciationLine, error)
	GetByPeriodAsset(ctx context.Context, tenantID, periodID, assetID uuid.UUID) (*DepreciationLine, error)
}

type DisposalRepository interface {
	Create(ctx context.Context, d *Disposal) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Disposal, error)
	List(ctx context.Context, tenantID uuid.UUID, filter DisposalListFilter) ([]*Disposal, int64, error)
	ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*Disposal, error)
	SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error
	NextDisposalNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}

type MaintenanceRepository interface {
	Create(ctx context.Context, m *Maintenance) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*Maintenance, error)
	List(ctx context.Context, tenantID uuid.UUID, filter MaintenanceListFilter) ([]*Maintenance, int64, error)
	ListByAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]*Maintenance, error)
	SetJournalEntry(ctx context.Context, tenantID, id uuid.UUID, journalEntryID *uuid.UUID) error
	NextMaintenanceNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}

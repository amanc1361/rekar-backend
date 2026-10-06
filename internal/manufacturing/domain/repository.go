package domain

import (
	"context"

	"github.com/google/uuid"
)

type BOMRepository interface {
	Create(ctx context.Context, b *BillOfMaterials, items []*BOMItem) error
	Update(ctx context.Context, b *BillOfMaterials, items []*BOMItem) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*BillOfMaterials, error)
	GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*BillOfMaterials, error)
	List(ctx context.Context, tenantID uuid.UUID, filter BOMListFilter) ([]*BillOfMaterials, int64, error)
	ListByProduct(ctx context.Context, tenantID, productID uuid.UUID) ([]*BillOfMaterials, error)
	GetDefaultForProduct(ctx context.Context, tenantID, productID uuid.UUID) (*BillOfMaterials, error)
}

type ProductionOrderRepository interface {
	Create(ctx context.Context, o *ProductionOrder) error
	// DefaultWarehouse — انبار پیش‌فرض شرکت (برای سفارشی که انبار نگرفته؛ مثل تولید برای سفارش فروش)
	DefaultWarehouse(ctx context.Context, tenantID uuid.UUID) (*uuid.UUID, error)
	// ValidateProductionCostCenter — مرکز هزینه باید تولیدیِ فعال همین شرکت و دارای تفصیلی باشد
	ValidateProductionCostCenter(ctx context.Context, tenantID, id uuid.UUID) error
	Update(ctx context.Context, o *ProductionOrder) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status ProductionOrderStatus) error
	UpdateProgress(ctx context.Context, tenantID, id uuid.UUID, producedQty, wastedQty, totalCost, unitCost string) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*ProductionOrder, error)
	GetByOrderNo(ctx context.Context, tenantID uuid.UUID, orderNo string) (*ProductionOrder, error)
	List(ctx context.Context, tenantID uuid.UUID, filter ProductionOrderListFilter) ([]*ProductionOrder, int64, error)
	NextOrderNo(ctx context.Context, tenantID uuid.UUID) (string, error)
	// ListBySalesDocument — سفارش‌های تولید ساخته‌شده از یک فاکتور (MTO)
	ListBySalesDocument(ctx context.Context, tenantID, documentID uuid.UUID) ([]*ProductionOrder, error)
}

type MaterialIssueRepository interface {
	Create(ctx context.Context, m *MaterialIssue, items []*MaterialIssueItem) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status MaterialIssueStatus, journalEntryID *uuid.UUID) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*MaterialIssue, error)
	ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*MaterialIssue, error)
	List(ctx context.Context, tenantID uuid.UUID, filter MaterialIssueListFilter) ([]*MaterialIssue, int64, error)
	NextIssueNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}

type ProductionReceiptRepository interface {
	Create(ctx context.Context, r *ProductionReceipt) error
	UpdateStatus(ctx context.Context, tenantID, id uuid.UUID, status ProductionReceiptStatus, journalEntryID *uuid.UUID) error
	Delete(ctx context.Context, tenantID, id uuid.UUID) error
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*ProductionReceipt, error)
	ListByOrder(ctx context.Context, tenantID, orderID uuid.UUID) ([]*ProductionReceipt, error)
	List(ctx context.Context, tenantID uuid.UUID, filter ProductionReceiptListFilter) ([]*ProductionReceipt, int64, error)
	NextReceiptNo(ctx context.Context, tenantID uuid.UUID) (string, error)
}

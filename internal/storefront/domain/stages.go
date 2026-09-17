package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// ── مراحل کار قابل‌تعریف (چاپ/خدمات/تولیدی) ────────────────────

type OrderStage struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Name      string
	Color     string // gray | blue | amber | green | red | purple
	SortOrder int
	IsFinal   bool
	NotifySMS bool
	SMSText   string // قالب با {order} {stage} {name} {shop}
	IsActive  bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

type OrderStageInput struct {
	Name      string
	Color     string
	IsFinal   bool
	NotifySMS bool
	SMSText   string
	IsActive  bool
}

// StageRefType — مرجعی که مرحله رویش اعمال می‌شود
type StageRefType string

const (
	StageRefCustomerOrder StageRefType = "customer_order"
	StageRefSalesDocument StageRefType = "sales_document"
)

type StageHistoryEntry struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	RefType   StageRefType
	RefID     uuid.UUID
	StageID   *uuid.UUID
	StageName string
	Note      string
	SMSSent   bool
	ChangedBy *uuid.UUID
	ChangedAt time.Time
}

type OrderStageRepository interface {
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*OrderStage, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*OrderStage, error)
	Replace(ctx context.Context, tenantID uuid.UUID, stages []OrderStageInput) ([]*OrderStage, error)
	// مرحله‌ی فعلی
	SetRefStage(ctx context.Context, tenantID uuid.UUID, ref StageRefType, refID uuid.UUID, stageID *uuid.UUID) error
	// تاریخچه
	AddHistory(ctx context.Context, e *StageHistoryEntry) error
	History(ctx context.Context, tenantID uuid.UUID, ref StageRefType, refID uuid.UUID) ([]*StageHistoryEntry, error)
	// اطلاعات مشتری برای پیامک (تلفن + شماره سفارش/فاکتور)
	RefContact(ctx context.Context, tenantID uuid.UUID, ref StageRefType, refID uuid.UUID) (phone, number, customerName string, err error)
	// شمارش سفارش‌های فعال در هر مرحله (برد کاری)
	CountByStage(ctx context.Context, tenantID uuid.UUID) (map[uuid.UUID]int, error)
}

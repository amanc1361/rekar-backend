package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Cashier
// ════════════════════════════════════════════════════════════════════

// Cashier صندوقدار فروشگاه
type Cashier struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	FullName    string
	DisplayCode string     // کد عددی کوتاه برای login (مثلاً 01)
	UserID      *uuid.UUID // اختیاری: اتصال به user ریکار
	PINHash     string     // bcrypt
	IsActive    bool
	LastLoginAt *time.Time
	CreatedAt   time.Time
	CreatedBy   *uuid.UUID
	UpdatedAt   time.Time
}

type CreateCashierInput struct {
	TenantID    uuid.UUID
	FullName    string
	DisplayCode string
	UserID      *uuid.UUID
	PIN         string // plain — توسط usecase hash می‌شود
	CreatedBy   uuid.UUID
}

type UpdateCashierInput struct {
	FullName    string
	DisplayCode string
	UserID      *uuid.UUID
	IsActive    *bool
}

// ════════════════════════════════════════════════════════════════════
// Register
// ════════════════════════════════════════════════════════════════════

// Register صندوق فیزیکی فروشگاه
type Register struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	Name               string
	Code               string
	CashAccountID      *uuid.UUID
	CardAccountID      *uuid.UUID
	RevenueAccountID   *uuid.UUID
	VATAccountID       *uuid.UUID
	CashBoxID          *uuid.UUID
	BankAccountID      *uuid.UUID
	BranchID           *uuid.UUID
	IsActive           bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type CreateRegisterInput struct {
	TenantID         uuid.UUID
	Name             string
	Code             string
	CashAccountID    *uuid.UUID
	CardAccountID    *uuid.UUID
	RevenueAccountID *uuid.UUID
	VATAccountID     *uuid.UUID
	CashBoxID        *uuid.UUID
	BankAccountID    *uuid.UUID
}

// ════════════════════════════════════════════════════════════════════
// Session
// ════════════════════════════════════════════════════════════════════

// Session شیفت کاری صندوقدار
type Session struct {
	ID                  uuid.UUID
	TenantID            uuid.UUID
	RegisterID          uuid.UUID
	CashierID           uuid.UUID
	OpenedAt            time.Time
	ClosedAt            *time.Time
	OpeningCash         decimal.Decimal
	ClosingCashCounted  *decimal.Decimal
	ClosingCashExpected *decimal.Decimal
	CashVariance        *decimal.Decimal
	TotalSales          decimal.Decimal
	TotalCash           decimal.Decimal
	TotalCard           decimal.Decimal
	TotalCheque         decimal.Decimal
	TotalOther          decimal.Decimal
	SalesCount          int
	Notes               string
	CreatedAt           time.Time
	UpdatedAt           time.Time

	// computed
	CashierName    string
	RegisterName   string
	IsOpen         bool
}

type OpenSessionInput struct {
	TenantID    uuid.UUID
	RegisterID  uuid.UUID
	CashierID   uuid.UUID
	OpeningCash decimal.Decimal
}

type CloseSessionInput struct {
	SessionID          uuid.UUID
	TenantID           uuid.UUID
	ClosingCashCounted decimal.Decimal
	Notes              string
}

// ════════════════════════════════════════════════════════════════════
// Repository interfaces
// ════════════════════════════════════════════════════════════════════

type CashierRepository interface {
	Create(ctx context.Context, in *CreateCashierInput, pinHash string) (*Cashier, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*Cashier, error)
	GetByDisplayCode(ctx context.Context, tenantID uuid.UUID, code string) (*Cashier, error)
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*Cashier, error)
	Update(ctx context.Context, id, tenantID uuid.UUID, in *UpdateCashierInput) (*Cashier, error)
	UpdatePIN(ctx context.Context, id, tenantID uuid.UUID, newPINHash string) error
	UpdateLastLogin(ctx context.Context, id uuid.UUID) error
	Delete(ctx context.Context, id, tenantID uuid.UUID) error
}

type RegisterRepository interface {
	Create(ctx context.Context, in *CreateRegisterInput) (*Register, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*Register, error)
	List(ctx context.Context, tenantID uuid.UUID, activeOnly bool) ([]*Register, error)
	// GetOrCreateDefault — برای tenant های جدید register پیش‌فرض می‌سازد
	GetOrCreateDefault(ctx context.Context, tenantID uuid.UUID) (*Register, error)
	Update(ctx context.Context, id, tenantID uuid.UUID, name string,
		cashAccID, cardAccID, revenueAccID, vatAccID, cashBoxID, bankAccountID *uuid.UUID, isActive bool) (*Register, error)
}

type SessionRepository interface {
	Open(ctx context.Context, in *OpenSessionInput) (*Session, error)
	GetByID(ctx context.Context, id, tenantID uuid.UUID) (*Session, error)
	// GetOpenForCashier — session باز فعلی صندوقدار (در هر register)
	GetOpenForCashier(ctx context.Context, cashierID uuid.UUID) (*Session, error)
	// GetOpenForRegister — session باز فعلی روی register
	GetOpenForRegister(ctx context.Context, registerID uuid.UUID) (*Session, error)
	Close(ctx context.Context, in *CloseSessionInput,
		expectedCash decimal.Decimal,
		totals SessionTotals) (*Session, error)
	List(ctx context.Context, tenantID uuid.UUID, openOnly bool, limit int) ([]*Session, error)
}

// SessionTotals مجموع‌های شیفت — هنگام بستن از sales table محاسبه می‌شود
type SessionTotals struct {
	TotalSales  decimal.Decimal
	TotalCash   decimal.Decimal
	TotalCard   decimal.Decimal
	TotalCheque decimal.Decimal
	TotalOther  decimal.Decimal
	SalesCount  int
}

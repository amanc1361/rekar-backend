package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// Currency ارز
type Currency struct {
	Code          string
	Name          string
	Symbol        string
	DecimalPlaces int
	IsActive      bool
}

// ExchangeRate نرخ ارز در تاریخ مشخص
type ExchangeRate struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	FromCurrency string
	ToCurrency   string
	Rate         decimal.Decimal
	RateDate     time.Time
	CreatedAt    time.Time
}

package domain

import (
	"context"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"time"
)

// LaborCostSource is an optional future adapter boundary. Manufacturing has no
// runtime dependency on payroll and keeps no parallel employee/payroll ledger.
// A source event ID is stable across retries. AlreadyPosted costs reference a
// valid central accounting WIP allocation; they must never create a new expense.
type LaborCostSource interface {
	ReadLaborCosts(context.Context, uuid.UUID, time.Time, time.Time) ([]LaborCostContribution, error)
}
type LaborCostContribution struct {
	SourceEventID       string
	OrderID             uuid.UUID
	OperationID         *uuid.UUID
	Hours               decimal.Decimal
	Amount              decimal.Decimal
	SourceJournalLineID *uuid.UUID
}

package domain

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"time"
)

type WorkCenter struct {
	ID           uuid.UUID       `json:"id"`
	Code         string          `json:"code"`
	Name         string          `json:"name"`
	CostCenterID *uuid.UUID      `json:"cost_center_id"`
	DailyMinutes decimal.Decimal `json:"daily_minutes"`
	IsActive     bool            `json:"is_active"`
}
type ProductionResource struct {
	ID           uuid.UUID  `json:"id"`
	WorkCenterID *uuid.UUID `json:"work_center_id"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	ResourceType string     `json:"resource_type"`
	IsActive     bool       `json:"is_active"`
}
type RoutingStep struct {
	QualityTemplateID *uuid.UUID       `json:"quality_template_id"`
	QualityTemplate   *QualityTemplate `json:"quality_template"`
	Key               string           `json:"key"`
	Name              string           `json:"name"`
	DependsOn         []string         `json:"depends_on"`
	WorkCenterID      *uuid.UUID       `json:"work_center_id"`
	WorkCenterName    string           `json:"work_center_name"`
	ResourceID        *uuid.UUID       `json:"resource_id"`
	ResourceName      string           `json:"resource_name"`
	StandardMinutes   decimal.Decimal  `json:"standard_minutes"`
	ConsumptionScope  string           `json:"consumption_scope"`
}
type Routing struct {
	ProductName  string        `json:"product_name"`
	ProductCode  string        `json:"product_code"`
	ID           uuid.UUID     `json:"id"`
	ProductID    uuid.UUID     `json:"product_id"`
	Code         string        `json:"code"`
	Name         string        `json:"name"`
	Version      string        `json:"version"`
	RevisionOfID *uuid.UUID    `json:"revision_of_id"`
	Steps        []RoutingStep `json:"steps"`
	ValidFrom    *string       `json:"valid_from"`
	ValidTo      *string       `json:"valid_to"`
	PublishedAt  *time.Time    `json:"published_at"`
	IsActive     bool          `json:"is_active"`
}
type ProductionOperation struct {
	ID                uuid.UUID       `json:"id"`
	OrderID           uuid.UUID       `json:"production_order_id"`
	Sequence          int             `json:"sequence"`
	Step              RoutingStep     `json:"step"`
	Status            string          `json:"status"`
	GoodQuantity      decimal.Decimal `json:"good_quantity"`
	DefectiveQuantity decimal.Decimal `json:"defective_quantity"`
	ScrapQuantity     decimal.Decimal `json:"scrap_quantity"`
	LaborMinutes      decimal.Decimal `json:"labor_minutes"`
	MachineMinutes    decimal.Decimal `json:"machine_minutes"`
	StartedAt         *time.Time      `json:"started_at"`
	EndedAt           *time.Time      `json:"ended_at"`
}
type OperationInput struct {
	RequestKey        string          `json:"request_key"`
	Action            string          `json:"action"`
	Reason            string          `json:"reason"`
	GoodQuantity      decimal.Decimal `json:"good_quantity"`
	DefectiveQuantity decimal.Decimal `json:"defective_quantity"`
	ScrapQuantity     decimal.Decimal `json:"scrap_quantity"`
	LaborMinutes      decimal.Decimal `json:"labor_minutes"`
	MachineMinutes    decimal.Decimal `json:"machine_minutes"`
}

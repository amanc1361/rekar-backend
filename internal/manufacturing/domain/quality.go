package domain

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"time"
)

type QualityCriterion struct {
	Key            string           `json:"key"`
	Name           string           `json:"name"`
	Type           string           `json:"type"` // number, text, choice, boolean
	Minimum        *decimal.Decimal `json:"minimum"`
	Maximum        *decimal.Decimal `json:"maximum"`
	Options        []string         `json:"options"`
	AcceptedValues []string         `json:"accepted_values"`
}
type QualityTemplate struct {
	ID       uuid.UUID          `json:"id"`
	Code     string             `json:"code"`
	Name     string             `json:"name"`
	Version  string             `json:"version"`
	Criteria []QualityCriterion `json:"criteria"`
}
type QualityMeasurement struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Accepted *bool  `json:"accepted"` // required only for text; other results calculated on server
}
type QualityInput struct {
	RequestKey   string               `json:"request_key"`
	TemplateID   uuid.UUID            `json:"template_id"`
	TargetType   string               `json:"target_type"`
	TargetID     uuid.UUID            `json:"target_id"`
	Measurements []QualityMeasurement `json:"measurements"`
	Disposition  string               `json:"disposition"`
	Notes        string               `json:"notes"`
	SupersedesID *uuid.UUID           `json:"supersedes_id"`
}
type QualityInspection struct {
	ID             uuid.UUID            `json:"id"`
	OrderID        uuid.UUID            `json:"production_order_id"`
	Template       QualityTemplate      `json:"template_snapshot"`
	TargetType     string               `json:"target_type"`
	TargetID       uuid.UUID            `json:"target_id"`
	TargetSnapshot json.RawMessage      `json:"target_snapshot"`
	Measurements   []QualityMeasurement `json:"measurements"`
	Result         string               `json:"result"`
	Disposition    string               `json:"disposition"`
	Notes          string               `json:"notes"`
	InspectorID    uuid.UUID            `json:"inspector_id"`
	InspectedAt    time.Time            `json:"inspected_at"`
	ApprovedBy     *uuid.UUID           `json:"approved_by"`
	ApprovedAt     *time.Time           `json:"approved_at"`
	SupersedesID   *uuid.UUID           `json:"supersedes_id"`
	Superseded     bool                 `json:"superseded"`
}

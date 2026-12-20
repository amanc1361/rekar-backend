package domain

import (
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"time"
)

type StandardCost struct {
	ID              uuid.UUID       `json:"id"`
	ProductID       uuid.UUID       `json:"product_id"`
	BOMID           uuid.UUID       `json:"bom_id"`
	ProductName     string          `json:"product_name"`
	BOMName         string          `json:"bom_name"`
	Code            string          `json:"code"`
	Name            string          `json:"name"`
	Version         string          `json:"version"`
	MaterialPerUnit decimal.Decimal `json:"material_per_unit"`
	LaborPerUnit    decimal.Decimal `json:"labor_per_unit"`
	OverheadPerUnit decimal.Decimal `json:"overhead_per_unit"`
	ValidFrom       string          `json:"valid_from"`
	ValidTo         *string         `json:"valid_to"`
	PublishedAt     *time.Time      `json:"published_at"`
}

func (s StandardCost) UnitTotal() decimal.Decimal {
	return s.MaterialPerUnit.Add(s.LaborPerUnit).Add(s.OverheadPerUnit)
}

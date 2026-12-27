package dto

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/manufacturing/domain"
)

// ── Requests ─────────────────────────────────────────────────────

type BOMItemRequest struct {
	ComponentVariantID *uuid.UUID      `json:"component_variant_id"`
	ComponentProductID uuid.UUID       `json:"component_product_id" validate:"required"`
	Quantity           decimal.Decimal `json:"quantity"             validate:"required"`
	Unit               string          `json:"unit"                 validate:"max=20"`
	UnitID             *uuid.UUID      `json:"unit_id"`
	WastagePercent     decimal.Decimal `json:"wastage_percent"`
	SortOrder          int             `json:"sort_order"`
	Notes              string          `json:"notes"`
}

type CreateBOMRequest struct {
	MinutesPerUnit  decimal.Decimal  `json:"minutes_per_unit"`
	Purpose         string           `json:"purpose"`
	OutputVariantID *uuid.UUID       `json:"output_variant_id"`
	ProductID       uuid.UUID        `json:"product_id"      validate:"required"`
	Code            string           `json:"code"            validate:"required,min=1,max=50"`
	Name            string           `json:"name"            validate:"required,min=1,max=200"`
	Description     string           `json:"description"`
	Version         string           `json:"version"`
	OutputQuantity  decimal.Decimal  `json:"output_quantity" validate:"required"`
	OutputUnit      string           `json:"output_unit"     validate:"required,max=20"`
	IsDefault       bool             `json:"is_default"`
	IsActive        bool             `json:"is_active"`
	Notes           string           `json:"notes"`
	Items           []BOMItemRequest `json:"items"           validate:"required,min=1"`
}

type UpdateBOMRequest struct {
	MinutesPerUnit  decimal.Decimal  `json:"minutes_per_unit"`
	Purpose         string           `json:"purpose"`
	OutputVariantID *uuid.UUID       `json:"output_variant_id"`
	Name            string           `json:"name"            validate:"required,min=1,max=200"`
	Description     string           `json:"description"`
	Version         string           `json:"version"`
	OutputQuantity  decimal.Decimal  `json:"output_quantity" validate:"required"`
	OutputUnit      string           `json:"output_unit"     validate:"required,max=20"`
	IsDefault       bool             `json:"is_default"`
	IsActive        bool             `json:"is_active"`
	Notes           string           `json:"notes"`
	Items           []BOMItemRequest `json:"items"           validate:"required,min=1"`
}

type CreateOrderRequest struct {
	OrderNo                string          `json:"order_no"`
	ProductID              uuid.UUID       `json:"product_id"        validate:"required"`
	BOMID                  uuid.UUID       `json:"bom_id"            validate:"required"`
	PlannedQuantity        decimal.Decimal `json:"planned_quantity"  validate:"required"`
	SourceWarehouseID      *uuid.UUID      `json:"source_warehouse_id"`
	DestinationWarehouseID *uuid.UUID      `json:"destination_warehouse_id"`
	CostCenterID           *uuid.UUID      `json:"cost_center_id"`
	PlannedStartDate       *Date           `json:"planned_start_date"`
	PlannedEndDate         *Date           `json:"planned_end_date"`
	FiscalYearID           *uuid.UUID      `json:"fiscal_year_id"`
	CostAllocMethod        string          `json:"cost_alloc_method"`
	ScrapMethod            string          `json:"scrap_method"`
	Notes                  string          `json:"notes"`
}

type UpdateOrderRequest struct {
	PlannedQuantity        decimal.Decimal `json:"planned_quantity"  validate:"required"`
	SourceWarehouseID      *uuid.UUID      `json:"source_warehouse_id"`
	DestinationWarehouseID *uuid.UUID      `json:"destination_warehouse_id"`
	CostCenterID           *uuid.UUID      `json:"cost_center_id"`
	PlannedStartDate       *Date           `json:"planned_start_date"`
	PlannedEndDate         *Date           `json:"planned_end_date"`
	CostAllocMethod        string          `json:"cost_alloc_method"`
	ScrapMethod            string          `json:"scrap_method"`
	Notes                  string          `json:"notes"`
}

// ── Responses ────────────────────────────────────────────────────

type BOMItemResponse struct {
	ComponentVariantID *uuid.UUID      `json:"component_variant_id"`
	ID                 string          `json:"id"`
	ComponentProductID string          `json:"component_product_id"`
	ComponentCode      string          `json:"component_code"`
	ComponentName      string          `json:"component_name"`
	Quantity           decimal.Decimal `json:"quantity"`
	Unit               string          `json:"unit"`
	UnitID             *string         `json:"unit_id"`
	Factor             decimal.Decimal `json:"factor"`
	BaseUnit           string          `json:"base_unit"`
	WastagePercent     decimal.Decimal `json:"wastage_percent"`
	SortOrder          int             `json:"sort_order"`
	Notes              string          `json:"notes"`
}

type BOMResponse struct {
	MinutesPerUnit  decimal.Decimal   `json:"minutes_per_unit"`
	Purpose         string            `json:"purpose"`
	OutputVariantID *uuid.UUID        `json:"output_variant_id"`
	PublishedAt     *time.Time        `json:"published_at"`
	RevisionOfID    *string           `json:"revision_of_id"`
	ID              string            `json:"id"`
	ProductID       string            `json:"product_id"`
	ProductCode     string            `json:"product_code"`
	ProductName     string            `json:"product_name"`
	Code            string            `json:"code"`
	Name            string            `json:"name"`
	Description     string            `json:"description"`
	Version         string            `json:"version"`
	OutputQuantity  decimal.Decimal   `json:"output_quantity"`
	OutputUnit      string            `json:"output_unit"`
	IsDefault       bool              `json:"is_default"`
	IsActive        bool              `json:"is_active"`
	Notes           string            `json:"notes"`
	Items           []BOMItemResponse `json:"items"`
	CreatedAt       string            `json:"created_at"`
}

func ToBOMResponse(b *domain.BillOfMaterials) BOMResponse {
	items := make([]BOMItemResponse, 0, len(b.Items))
	for _, it := range b.Items {
		items = append(items, BOMItemResponse{
			ComponentVariantID: it.ComponentVariantID,
			ID:                 it.ID.String(),
			ComponentProductID: it.ComponentProductID.String(),
			ComponentCode:      it.ComponentCode,
			ComponentName:      it.ComponentName,
			Quantity:           it.Quantity,
			Unit:               it.Unit,
			UnitID:             uuidPtrStr(it.UnitID),
			Factor:             it.Factor,
			BaseUnit:           it.BaseUnit,
			WastagePercent:     it.WastagePercent,
			SortOrder:          it.SortOrder,
			Notes:              it.Notes,
		})
	}
	return BOMResponse{
		MinutesPerUnit:  b.MinutesPerUnit,
		OutputVariantID: b.OutputVariantID, Purpose: b.Purpose,
		PublishedAt: b.PublishedAt, RevisionOfID: uuidPtrStr(b.RevisionOfID),
		ID:             b.ID.String(),
		ProductID:      b.ProductID.String(),
		ProductCode:    b.ProductCode,
		ProductName:    b.ProductName,
		Code:           b.Code,
		Name:           b.Name,
		Description:    b.Description,
		Version:        b.Version,
		OutputQuantity: b.OutputQuantity,
		OutputUnit:     b.OutputUnit,
		IsDefault:      b.IsDefault,
		IsActive:       b.IsActive,
		Notes:          b.Notes,
		Items:          items,
		CreatedAt:      b.CreatedAt.Format(time.RFC3339),
	}
}

type OrderResponse struct {
	EstimatedMinutes       decimal.Decimal `json:"estimated_minutes"`
	RoutingID              *string         `json:"routing_id"`
	RoutingFrozen          bool            `json:"routing_frozen"`
	BOMFrozen              bool            `json:"bom_frozen"`
	SnapshotOrigin         string          `json:"snapshot_origin"`
	CostStatus             string          `json:"cost_status"`
	ID                     string          `json:"id"`
	OrderNo                string          `json:"order_no"`
	ProductID              string          `json:"product_id"`
	ProductCode            string          `json:"product_code"`
	ProductName            string          `json:"product_name"`
	BOMID                  string          `json:"bom_id"`
	BOMCode                string          `json:"bom_code"`
	PlannedQuantity        decimal.Decimal `json:"planned_quantity"`
	ProducedQuantity       decimal.Decimal `json:"produced_quantity"`
	WastedQuantity         decimal.Decimal `json:"wasted_quantity"`
	SourceWarehouseID      *string         `json:"source_warehouse_id"`
	DestinationWarehouseID *string         `json:"destination_warehouse_id"`
	CostCenterID           *string         `json:"cost_center_id"`
	SourceWarehouseName    string          `json:"source_warehouse_name"`
	DestWarehouseName      string          `json:"dest_warehouse_name"`
	Status                 string          `json:"status"`
	PlannedStartDate       *string         `json:"planned_start_date"`
	PlannedEndDate         *string         `json:"planned_end_date"`
	ActualStartDate        *string         `json:"actual_start_date"`
	ActualEndDate          *string         `json:"actual_end_date"`
	TotalMaterialCost      decimal.Decimal `json:"total_material_cost"`
	OverheadCost           decimal.Decimal `json:"overhead_cost"`
	LaborCost              decimal.Decimal `json:"labor_cost"`
	TotalCost              decimal.Decimal `json:"total_cost"`
	CostAllocMethod        string          `json:"cost_alloc_method"`
	ScrapMethod            string          `json:"scrap_method"`
	UnitCost               decimal.Decimal `json:"unit_cost"`
	Notes                  string          `json:"notes"`
	CreatedAt              string          `json:"created_at"`
}

func uuidPtrStr(p *uuid.UUID) *string {
	if p == nil {
		return nil
	}
	s := p.String()
	return &s
}

func datePtrStr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

func ToOrderResponse(o *domain.ProductionOrder) OrderResponse {
	estimated := decimal.Zero
	if o.BOMSnapshot != nil {
		estimated = o.BOMSnapshot.MinutesPerUnit.Mul(o.PlannedQuantity)
	}
	return OrderResponse{
		EstimatedMinutes: estimated,
		RoutingID:        uuidPtrStr(o.RoutingID), RoutingFrozen: o.RoutingSnapshot != nil,
		BOMFrozen: o.BOMSnapshot != nil, SnapshotOrigin: o.SnapshotOrigin, CostStatus: o.CostStatus,
		ID:                     o.ID.String(),
		OrderNo:                o.OrderNo,
		ProductID:              o.ProductID.String(),
		ProductCode:            o.ProductCode,
		ProductName:            o.ProductName,
		BOMID:                  o.BOMID.String(),
		BOMCode:                o.BOMCode,
		PlannedQuantity:        o.PlannedQuantity,
		ProducedQuantity:       o.ProducedQuantity,
		WastedQuantity:         o.WastedQuantity,
		SourceWarehouseID:      uuidPtrStr(o.SourceWarehouseID),
		DestinationWarehouseID: uuidPtrStr(o.DestinationWarehouseID),
		CostCenterID:           uuidPtrStr(o.CostCenterID),
		SourceWarehouseName:    o.SourceWarehouseName,
		DestWarehouseName:      o.DestWarehouseName,
		Status:                 string(o.Status),
		PlannedStartDate:       datePtrStr(o.PlannedStartDate),
		PlannedEndDate:         datePtrStr(o.PlannedEndDate),
		ActualStartDate:        datePtrStr(o.ActualStartDate),
		ActualEndDate:          datePtrStr(o.ActualEndDate),
		TotalMaterialCost:      o.TotalMaterialCost,
		OverheadCost:           o.OverheadCost,
		LaborCost:              o.LaborCost,
		TotalCost:              o.TotalCost,
		CostAllocMethod:        string(o.CostAllocMethod),
		ScrapMethod:            string(o.ScrapMethod),
		UnitCost:               o.UnitCost,
		Notes:                  o.Notes,
		CreatedAt:              o.CreatedAt.Format(time.RFC3339),
	}
}

// ── Material Issue DTOs ──────────────────────────────────────────

type IssueItemRequest struct {
	VariantID *uuid.UUID      `json:"variant_id"`
	BatchID   *uuid.UUID      `json:"batch_id"`
	Serials   []string        `json:"serials"`
	ProductID uuid.UUID       `json:"product_id" validate:"required"`
	Quantity  decimal.Decimal `json:"quantity"   validate:"required"`
	Unit      string          `json:"unit"       validate:"max=20"`
	UnitID    *uuid.UUID      `json:"unit_id"`
	UnitCost  decimal.Decimal `json:"unit_cost"`
	SortOrder int             `json:"sort_order"`
	Notes     string          `json:"notes"`
}

type CreateIssueRequest struct {
	OperationID       *uuid.UUID         `json:"operation_id"`
	ProductionOrderID uuid.UUID          `json:"production_order_id" validate:"required"`
	IssueNo           string             `json:"issue_no"`
	IssueDate         *time.Time         `json:"issue_date"`
	WarehouseID       *uuid.UUID         `json:"warehouse_id"`
	Notes             string             `json:"notes"`
	Items             []IssueItemRequest `json:"items" validate:"required,min=1"`
}

type IssueItemResponse struct {
	VariantID   *uuid.UUID      `json:"variant_id"`
	BatchID     *uuid.UUID      `json:"batch_id"`
	Serials     []string        `json:"serials"`
	ID          string          `json:"id"`
	ProductID   string          `json:"product_id"`
	ProductCode string          `json:"product_code"`
	ProductName string          `json:"product_name"`
	Quantity    decimal.Decimal `json:"quantity"`
	Unit        string          `json:"unit"`
	UnitCost    decimal.Decimal `json:"unit_cost"`
	TotalCost   decimal.Decimal `json:"total_cost"`
	SortOrder   int             `json:"sort_order"`
	Notes       string          `json:"notes"`
}

type IssueResponse struct {
	OperationID            *string             `json:"operation_id"`
	ID                     string              `json:"id"`
	ProductionOrderID      string              `json:"production_order_id"`
	OrderNo                string              `json:"order_no"`
	IssueNo                string              `json:"issue_no"`
	IssueDate              string              `json:"issue_date"`
	WarehouseID            *string             `json:"warehouse_id"`
	WarehouseName          string              `json:"warehouse_name"`
	Status                 string              `json:"status"`
	TotalCost              decimal.Decimal     `json:"total_cost"`
	JournalEntryID         *string             `json:"journal_entry_id"`
	IsLegacy               bool                `json:"is_legacy"`
	InventoryTransactionID *string             `json:"inventory_transaction_id"`
	Notes                  string              `json:"notes"`
	PostedAt               *string             `json:"posted_at"`
	CreatedAt              string              `json:"created_at"`
	Items                  []IssueItemResponse `json:"items"`
}

func timePtrISO(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}

func ToIssueResponse(m *domain.MaterialIssue) IssueResponse {
	items := make([]IssueItemResponse, 0, len(m.Items))
	for _, it := range m.Items {
		items = append(items, IssueItemResponse{
			VariantID: it.VariantID, BatchID: it.BatchID, Serials: it.Serials,
			ID:          it.ID.String(),
			ProductID:   it.ProductID.String(),
			ProductCode: it.ProductCode,
			ProductName: it.ProductName,
			Quantity:    it.Quantity,
			Unit:        it.Unit,
			UnitCost:    it.UnitCost,
			TotalCost:   it.TotalCost,
			SortOrder:   it.SortOrder,
			Notes:       it.Notes,
		})
	}
	return IssueResponse{
		OperationID:            uuidPtrStr(m.OperationID),
		ID:                     m.ID.String(),
		ProductionOrderID:      m.ProductionOrderID.String(),
		OrderNo:                m.OrderNo,
		IssueNo:                m.IssueNo,
		IssueDate:              m.IssueDate.Format("2006-01-02"),
		WarehouseID:            uuidPtrStr(m.WarehouseID),
		WarehouseName:          m.WarehouseName,
		Status:                 string(m.Status),
		TotalCost:              m.TotalCost,
		JournalEntryID:         uuidPtrStr(m.JournalEntryID),
		IsLegacy:               m.IsLegacy,
		InventoryTransactionID: uuidPtrStr(m.InventoryTransactionID),
		Notes:                  m.Notes,
		PostedAt:               timePtrISO(m.PostedAt),
		CreatedAt:              m.CreatedAt.Format(time.RFC3339),
		Items:                  items,
	}
}

// ── Production Receipt DTOs ───────────────────────────────────────

type CreateReceiptRequest struct {
	DefectiveBatchNumber    string           `json:"defective_batch_number"`
	DefectiveSerials        []string         `json:"defective_serials"`
	DefectiveProductionDate *Date            `json:"defective_production_date"`
	DefectiveExpirationDate *Date            `json:"defective_expiration_date"`
	DefectiveQuantity       decimal.Decimal  `json:"defective_quantity"`
	DefectiveWarehouseID    *uuid.UUID       `json:"defective_warehouse_id"`
	ActualMinutes           *decimal.Decimal `json:"actual_minutes"`
	DefectRecoveryValue     *decimal.Decimal `json:"defect_recovery_value"`
	ScrapValuationMethod    string           `json:"scrap_valuation_method"`
	ScrapVariantID          *uuid.UUID       `json:"scrap_variant_id"`
	ScrapWarehouseID        *uuid.UUID       `json:"scrap_warehouse_id"`
	ScrapRecoveryValue      decimal.Decimal  `json:"scrap_recovery_value"`
	OrderOutputID           *uuid.UUID       `json:"order_output_id"`
	OutputKind              string           `json:"output_kind"`
	DefectType              string           `json:"defect_type"`
	DefectReason            string           `json:"defect_reason"`

	VariantID            *uuid.UUID      `json:"variant_id"`
	BatchNumber          string          `json:"batch_number"`
	Serials              []string        `json:"serials"`
	ProductionDate       *Date           `json:"production_date"`
	ExpirationDate       *Date           `json:"expiration_date"`
	OverproductionReason string          `json:"overproduction_reason"`
	ProductionOrderID    uuid.UUID       `json:"production_order_id" validate:"required"`
	ReceiptNo            string          `json:"receipt_no"`
	ReceiptDate          *time.Time      `json:"receipt_date"`
	WarehouseID          *uuid.UUID      `json:"warehouse_id"`
	Quantity             decimal.Decimal `json:"quantity"        validate:"required"`
	WastedQuantity       decimal.Decimal `json:"wasted_quantity"`
	Notes                string          `json:"notes"`
}

type ReceiptResponse struct {
	DefectiveBatchNumber            string           `json:"defective_batch_number"`
	DefectiveSerials                []string         `json:"defective_serials"`
	DefectiveProductionDate         *Date            `json:"defective_production_date"`
	DefectiveExpirationDate         *Date            `json:"defective_expiration_date"`
	DefectiveQuantity               decimal.Decimal  `json:"defective_quantity"`
	DefectiveWarehouseID            *uuid.UUID       `json:"defective_warehouse_id"`
	DefectiveInventoryTransactionID *uuid.UUID       `json:"defective_inventory_transaction_id"`
	DefectiveInventoryValue         decimal.Decimal  `json:"defective_inventory_value"`
	ActualMinutes                   *decimal.Decimal `json:"actual_minutes"`
	DefectRecoveryValue             *decimal.Decimal `json:"defect_recovery_value"`
	DefectLoss                      decimal.Decimal  `json:"defect_loss"`
	PricingMode                     string           `json:"pricing_mode"`
	ScrapValuationMethod            string           `json:"scrap_valuation_method"`
	ScrapVariantID                  *uuid.UUID       `json:"scrap_variant_id"`
	ScrapWarehouseID                *uuid.UUID       `json:"scrap_warehouse_id"`
	ScrapRecoveryValue              decimal.Decimal  `json:"scrap_recovery_value"`
	ScrapInventoryTransactionID     *uuid.UUID       `json:"scrap_inventory_transaction_id"`
	OrderOutputID                   *uuid.UUID       `json:"order_output_id"`
	AllocationSnapshot              json.RawMessage  `json:"cost_allocation_snapshot,omitempty"`
	OutputKind                      string           `json:"output_kind"`
	DefectType                      string           `json:"defect_type"`
	DefectReason                    string           `json:"defect_reason"`

	VariantID              *uuid.UUID      `json:"variant_id"`
	BatchNumber            string          `json:"batch_number"`
	Serials                []string        `json:"serials"`
	ProductionDate         *Date           `json:"production_date"`
	ExpirationDate         *Date           `json:"expiration_date"`
	OverproductionReason   string          `json:"overproduction_reason"`
	ID                     string          `json:"id"`
	ProductionOrderID      string          `json:"production_order_id"`
	OrderNo                string          `json:"order_no"`
	ProductCode            string          `json:"product_code"`
	ProductName            string          `json:"product_name"`
	ReceiptNo              string          `json:"receipt_no"`
	ReceiptDate            string          `json:"receipt_date"`
	WarehouseID            *string         `json:"warehouse_id"`
	WarehouseName          string          `json:"warehouse_name"`
	Quantity               decimal.Decimal `json:"quantity"`
	WastedQuantity         decimal.Decimal `json:"wasted_quantity"`
	UnitCost               decimal.Decimal `json:"unit_cost"`
	TotalCost              decimal.Decimal `json:"total_cost"`
	Status                 string          `json:"status"`
	JournalEntryID         *string         `json:"journal_entry_id"`
	IsLegacy               bool            `json:"is_legacy"`
	InventoryTransactionID *string         `json:"inventory_transaction_id"`
	Notes                  string          `json:"notes"`
	PostedAt               *string         `json:"posted_at"`
	CreatedAt              string          `json:"created_at"`
}

func ToReceiptResponse(r *domain.ProductionReceipt) ReceiptResponse {
	return ReceiptResponse{
		DefectiveBatchNumber: r.DefectiveBatchNumber, DefectiveSerials: r.DefectiveSerials, DefectiveProductionDate: dateValue(r.DefectiveProductionDate), DefectiveExpirationDate: dateValue(r.DefectiveExpirationDate),
		DefectiveQuantity: r.DefectiveQuantity, DefectiveWarehouseID: r.DefectiveWarehouseID, DefectiveInventoryTransactionID: r.DefectiveInventoryTransactionID, DefectiveInventoryValue: r.DefectiveInventoryValue, ActualMinutes: r.ActualMinutes,
		DefectRecoveryValue: r.DefectRecoveryValue, DefectLoss: r.DefectLoss,
		PricingMode:          r.PricingMode,
		ScrapValuationMethod: r.ScrapValuationMethod, ScrapVariantID: r.ScrapVariantID, ScrapWarehouseID: r.ScrapWarehouseID, ScrapRecoveryValue: r.ScrapRecoveryValue, ScrapInventoryTransactionID: r.ScrapInventoryTransactionID,
		VariantID: r.VariantID, BatchNumber: r.BatchNumber, Serials: r.Serials, ProductionDate: dateValue(r.ProductionDate), ExpirationDate: dateValue(r.ExpirationDate),
		OverproductionReason: r.OverproductionReason,
		OrderOutputID:        r.OrderOutputID, AllocationSnapshot: r.AllocationSnapshot,
		OutputKind: r.OutputKind, DefectType: r.DefectType, DefectReason: r.DefectReason,
		ID:                     r.ID.String(),
		ProductionOrderID:      r.ProductionOrderID.String(),
		OrderNo:                r.OrderNo,
		ProductCode:            r.ProductCode,
		ProductName:            r.ProductName,
		ReceiptNo:              r.ReceiptNo,
		ReceiptDate:            r.ReceiptDate.Format("2006-01-02"),
		WarehouseID:            uuidPtrStr(r.WarehouseID),
		WarehouseName:          r.WarehouseName,
		Quantity:               r.Quantity,
		WastedQuantity:         r.WastedQuantity,
		UnitCost:               r.UnitCost,
		TotalCost:              r.TotalCost,
		Status:                 string(r.Status),
		JournalEntryID:         uuidPtrStr(r.JournalEntryID),
		IsLegacy:               r.IsLegacy,
		InventoryTransactionID: uuidPtrStr(r.InventoryTransactionID),
		Notes:                  r.Notes,
		PostedAt:               timePtrISO(r.PostedAt),
		CreatedAt:              r.CreatedAt.Format(time.RFC3339),
	}
}

// Date — تاریخ ورودی: «2026-10-06» (فرم‌ها) یا تاریخ‌وساعت کامل RFC3339؛ رشته‌ی خالی یا null = نامشخص
type Date struct{ time.Time }

func (d *Date) UnmarshalJSON(b []byte) error {
	v := strings.Trim(string(b), `"`)
	if v == "" || v == "null" {
		d.Time = time.Time{}
		return nil
	}
	for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, v); err == nil {
			d.Time = t
			return nil
		}
	}
	return fmt.Errorf("تاریخ نامعتبر: %s", v)
}

// Ptr — برای لایه‌ی usecase (تاریخ نامشخص = nil)
func (d *Date) Ptr() *time.Time {
	if d == nil || d.Time.IsZero() {
		return nil
	}
	t := d.Time
	return &t
}

func dateValue(t *time.Time) *Date {
	if t == nil {
		return nil
	}
	return &Date{Time: *t}
}

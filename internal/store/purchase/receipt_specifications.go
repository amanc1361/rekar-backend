package purchase

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/store/invoicing"
)

type receiptSpecification struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Kind     string   `json:"kind"`
	Scope    string   `json:"scope"`
	Unit     string   `json:"unit"`
	Required bool     `json:"required"`
	Options  []string `json:"options"`
}

func resolveReceiptSpecifications(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, resolved *invoicing.Resolved) error {
	for i := range resolved.Lines {
		line := &resolved.Lines[i]
		if line.In.LineType != invoicing.LineGoods || line.In.VariantID == nil {
			continue
		}

		var rawDefinitions []byte
		if err := tx.QueryRow(ctx, `SELECT p.specification_definitions
			FROM product_variants v JOIN products p ON p.id = v.product_id
			WHERE v.id = $1 AND v.tenant_id = $2`, *line.In.VariantID, tenantID).Scan(&rawDefinitions); err != nil {
			return err
		}
		var all []receiptSpecification
		if err := json.Unmarshal(rawDefinitions, &all); err != nil {
			return err
		}
		definitions := make([]receiptSpecification, 0, len(all))
		for _, definition := range all {
			if definition.Scope == "receipt" {
				definitions = append(definitions, definition)
			}
		}

		values := map[string]string{}
		if len(line.In.ReceiptSpecificationValues) > 0 {
			if err := json.Unmarshal(line.In.ReceiptSpecificationValues, &values); err != nil {
				return invoicing.LineErr(i, "مقادیر مشخصات هنگام ورود انبار نامعتبر است")
			}
		}
		cleanValues := make(map[string]string, len(definitions))
		for _, definition := range definitions {
			value := strings.TrimSpace(values[definition.ID])
			if definition.Required && value == "" {
				return invoicing.LineErr(i, "مقدار «"+definition.Label+"» الزامی است")
			}
			if value != "" && definition.Kind == "date" {
				if _, err := time.Parse("2006-01-02", value); err != nil {
					return invoicing.LineErr(i, "مقدار «"+definition.Label+"» باید تاریخ معتبر باشد")
				}
			}
			if value != "" {
				cleanValues[definition.ID] = value
			}
		}
		line.In.ReceiptSpecificationDefinitions, _ = json.Marshal(definitions)
		line.In.ReceiptSpecificationValues, _ = json.Marshal(cleanValues)
	}
	return nil
}

func saveReceiptSpecifications(ctx context.Context, tx pgx.Tx, invoiceID uuid.UUID, resolved *invoicing.Resolved) error {
	batch := &pgx.Batch{}
	for i, line := range resolved.Lines {
		batch.Queue(`UPDATE purchase_invoice_lines
			SET receipt_specification_values = COALESCE($3, '{}'::jsonb), receipt_specification_definitions = COALESCE($4, '[]'::jsonb)
			WHERE invoice_id = $1 AND line_no = $2`, invoiceID, i+1, line.In.ReceiptSpecificationValues, line.In.ReceiptSpecificationDefinitions)
	}
	results := tx.SendBatch(ctx, batch)
	defer results.Close()
	for range resolved.Lines {
		if _, err := results.Exec(); err != nil {
			return err
		}
	}
	return nil
}

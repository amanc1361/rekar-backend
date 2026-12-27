-- A receipt can own its actual material issues. Existing documents keep NULL.
ALTER TABLE material_issues ADD COLUMN receipt_id uuid;
ALTER TABLE material_issues ADD CONSTRAINT material_issues_receipt_same_order_fk
  FOREIGN KEY (tenant_id, production_order_id, receipt_id)
  REFERENCES production_receipts (tenant_id, production_order_id, id);
CREATE INDEX material_issues_receipt_idx ON material_issues (tenant_id, receipt_id) WHERE receipt_id IS NOT NULL;

ALTER TABLE production_order_costs ADD COLUMN receipt_id uuid;
ALTER TABLE production_order_costs ADD CONSTRAINT production_costs_receipt_same_order_fk
  FOREIGN KEY (tenant_id, production_order_id, receipt_id)
  REFERENCES production_receipts (tenant_id, production_order_id, id);
CREATE INDEX production_costs_receipt_idx ON production_order_costs (tenant_id, receipt_id) WHERE receipt_id IS NOT NULL;

ALTER TABLE production_receipts ADD COLUMN pricing_mode text NOT NULL DEFAULT 'order'
  CHECK (pricing_mode IN ('order', 'receipt'));
ALTER TABLE production_receipts
  ADD COLUMN scrap_valuation_method text NOT NULL DEFAULT 'absorb' CHECK (scrap_valuation_method IN ('absorb','recoverable')),
  ADD COLUMN scrap_variant_id uuid REFERENCES product_variants(id),
  ADD COLUMN scrap_warehouse_id uuid REFERENCES warehouses(id),
  ADD COLUMN scrap_recovery_value numeric(20,2) NOT NULL DEFAULT 0 CHECK (scrap_recovery_value >= 0),
  ADD COLUMN scrap_inventory_transaction_id uuid REFERENCES inventory_transactions(id);

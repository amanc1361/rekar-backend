DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM material_issues WHERE receipt_id IS NOT NULL)
     OR EXISTS (SELECT 1 FROM production_order_costs WHERE receipt_id IS NOT NULL)
     OR EXISTS (SELECT 1 FROM production_receipts WHERE pricing_mode <> 'order' OR scrap_valuation_method <> 'absorb' OR scrap_recovery_value <> 0) THEN
    RAISE EXCEPTION 'Receipt material links exist; retain schema';
  END IF;
END $$;
DROP INDEX material_issues_receipt_idx;
ALTER TABLE material_issues DROP CONSTRAINT material_issues_receipt_same_order_fk, DROP COLUMN receipt_id;
DROP INDEX production_costs_receipt_idx;
ALTER TABLE production_order_costs DROP CONSTRAINT production_costs_receipt_same_order_fk, DROP COLUMN receipt_id;
ALTER TABLE production_receipts DROP COLUMN pricing_mode, DROP COLUMN scrap_valuation_method, DROP COLUMN scrap_variant_id, DROP COLUMN scrap_warehouse_id, DROP COLUMN scrap_recovery_value, DROP COLUMN scrap_inventory_transaction_id;

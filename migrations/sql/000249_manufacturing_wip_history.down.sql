DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_cost_events WHERE NOT reconstructed)THEN RAISE EXCEPTION 'Recorded WIP history exists; retain schema';END IF;END $$;
DROP TRIGGER production_issue_cost_history ON material_issues;
DROP TRIGGER production_return_cost_history ON material_returns;
DROP TRIGGER production_receipt_cost_history ON production_receipts;
DROP TRIGGER production_additional_cost_history ON production_order_costs;
DROP FUNCTION production_capture_cost_event();
DROP TABLE production_cost_events;
ALTER TABLE production_order_costs DROP COLUMN cost_date;

DROP TABLE production_cost_history_metadata;

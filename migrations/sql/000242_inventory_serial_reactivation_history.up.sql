-- Inventory records whether an inbound serial already existed. Cancellation must
-- restore its issued state rather than erase its identity.
ALTER TABLE inventory_transaction_line_serials ADD COLUMN reactivated boolean NOT NULL DEFAULT false;
UPDATE inventory_transaction_line_serials s SET reactivated=true
 FROM inventory_transaction_lines l JOIN inventory_transactions t ON t.id=l.transaction_id
 WHERE s.line_id=l.id AND t.direction='receipt'AND l.cost_source_line_id IS NOT NULL
 AND EXISTS(SELECT 1 FROM inventory_transaction_line_serials origin WHERE origin.line_id=l.cost_source_line_id AND origin.serial_number=s.serial_number);

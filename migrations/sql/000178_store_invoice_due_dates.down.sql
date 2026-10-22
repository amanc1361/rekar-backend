DROP INDEX IF EXISTS purchase_invoices_due_open_idx;
DROP INDEX IF EXISTS sale_invoices_due_open_idx;
ALTER TABLE purchase_invoices DROP CONSTRAINT IF EXISTS purchase_invoices_due_date_valid, DROP COLUMN IF EXISTS due_date;
ALTER TABLE sale_invoices DROP CONSTRAINT IF EXISTS sale_invoices_due_date_valid, DROP COLUMN IF EXISTS due_date;

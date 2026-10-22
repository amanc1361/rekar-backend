ALTER TABLE sale_invoices ADD COLUMN due_date DATE;
ALTER TABLE purchase_invoices ADD COLUMN due_date DATE;

ALTER TABLE sale_invoices ADD CONSTRAINT sale_invoices_due_date_valid CHECK (due_date IS NULL OR due_date >= invoice_date);
ALTER TABLE purchase_invoices ADD CONSTRAINT purchase_invoices_due_date_valid CHECK (due_date IS NULL OR due_date >= invoice_date);

CREATE INDEX sale_invoices_due_open_idx ON sale_invoices (tenant_id, due_date) WHERE due_date IS NOT NULL;
CREATE INDEX purchase_invoices_due_open_idx ON purchase_invoices (tenant_id, due_date) WHERE due_date IS NOT NULL;

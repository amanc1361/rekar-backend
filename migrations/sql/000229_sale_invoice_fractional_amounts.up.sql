-- Preserve fractional rial totals on sale invoices so the stored values match
-- the amounts sent to the taxpayer system.
ALTER TABLE sale_invoices
    ALTER COLUMN gross_total TYPE NUMERIC(20,4),
    ALTER COLUMN line_discount_total TYPE NUMERIC(20,4),
    ALTER COLUMN lines_net_total TYPE NUMERIC(20,4),
    ALTER COLUMN additions_total TYPE NUMERIC(20,4),
    ALTER COLUMN deductions_total TYPE NUMERIC(20,4),
    ALTER COLUMN vat_total TYPE NUMERIC(20,4),
    ALTER COLUMN final_amount TYPE NUMERIC(20,4);

ALTER TABLE sale_invoice_lines
    ALTER COLUMN unit_price TYPE NUMERIC(20,8),
    ALTER COLUMN discount_amount TYPE NUMERIC(20,4),
    ALTER COLUMN gross_amount TYPE NUMERIC(20,4),
    ALTER COLUMN net_amount TYPE NUMERIC(20,4),
    ALTER COLUMN allocated_charges TYPE NUMERIC(20,4),
    ALTER COLUMN vat_amount TYPE NUMERIC(20,4);

ALTER TABLE sale_invoice_charges
    ALTER COLUMN amount TYPE NUMERIC(20,4);

-- Proformas share the sale calculation and must retain the same precision
-- before they are converted into sale invoices.
ALTER TABLE proforma_invoices
    ALTER COLUMN gross_total TYPE NUMERIC(20,4),
    ALTER COLUMN line_discount_total TYPE NUMERIC(20,4),
    ALTER COLUMN lines_net_total TYPE NUMERIC(20,4),
    ALTER COLUMN additions_total TYPE NUMERIC(20,4),
    ALTER COLUMN deductions_total TYPE NUMERIC(20,4),
    ALTER COLUMN vat_total TYPE NUMERIC(20,4),
    ALTER COLUMN final_amount TYPE NUMERIC(20,4);

ALTER TABLE proforma_invoice_lines
    ALTER COLUMN unit_price TYPE NUMERIC(20,8),
    ALTER COLUMN discount_amount TYPE NUMERIC(20,4),
    ALTER COLUMN gross_amount TYPE NUMERIC(20,4),
    ALTER COLUMN net_amount TYPE NUMERIC(20,4),
    ALTER COLUMN allocated_charges TYPE NUMERIC(20,4),
    ALTER COLUMN vat_amount TYPE NUMERIC(20,4);

ALTER TABLE proforma_invoice_charges
    ALTER COLUMN amount TYPE NUMERIC(20,4);

ALTER TABLE sale_invoice_charges
    ALTER COLUMN amount TYPE NUMERIC(20,2);

ALTER TABLE sale_invoice_lines
    ALTER COLUMN unit_price TYPE NUMERIC(20,2),
    ALTER COLUMN discount_amount TYPE NUMERIC(20,2),
    ALTER COLUMN gross_amount TYPE NUMERIC(20,2),
    ALTER COLUMN net_amount TYPE NUMERIC(20,2),
    ALTER COLUMN allocated_charges TYPE NUMERIC(20,2),
    ALTER COLUMN vat_amount TYPE NUMERIC(20,2);

ALTER TABLE sale_invoices
    ALTER COLUMN gross_total TYPE NUMERIC(20,2),
    ALTER COLUMN line_discount_total TYPE NUMERIC(20,2),
    ALTER COLUMN lines_net_total TYPE NUMERIC(20,2),
    ALTER COLUMN additions_total TYPE NUMERIC(20,2),
    ALTER COLUMN deductions_total TYPE NUMERIC(20,2),
    ALTER COLUMN vat_total TYPE NUMERIC(20,2),
    ALTER COLUMN final_amount TYPE NUMERIC(20,2);

ALTER TABLE proforma_invoice_charges
    ALTER COLUMN amount TYPE NUMERIC(20,2);

ALTER TABLE proforma_invoice_lines
    ALTER COLUMN unit_price TYPE NUMERIC(20,2),
    ALTER COLUMN discount_amount TYPE NUMERIC(20,2),
    ALTER COLUMN gross_amount TYPE NUMERIC(20,2),
    ALTER COLUMN net_amount TYPE NUMERIC(20,2),
    ALTER COLUMN allocated_charges TYPE NUMERIC(20,2),
    ALTER COLUMN vat_amount TYPE NUMERIC(20,2);

ALTER TABLE proforma_invoices
    ALTER COLUMN gross_total TYPE NUMERIC(20,2),
    ALTER COLUMN line_discount_total TYPE NUMERIC(20,2),
    ALTER COLUMN lines_net_total TYPE NUMERIC(20,2),
    ALTER COLUMN additions_total TYPE NUMERIC(20,2),
    ALTER COLUMN deductions_total TYPE NUMERIC(20,2),
    ALTER COLUMN vat_total TYPE NUMERIC(20,2),
    ALTER COLUMN final_amount TYPE NUMERIC(20,2);

-- 000067_sales_line_units (down)
ALTER TABLE sales_document_lines
    DROP COLUMN IF EXISTS unit_name,
    DROP COLUMN IF EXISTS unit_quantity,
    DROP COLUMN IF EXISTS conversion_factor;

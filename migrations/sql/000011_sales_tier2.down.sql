DROP TABLE IF EXISTS sales_payment_allocations;
ALTER TABLE sales_documents DROP COLUMN IF EXISTS overall_discount;
ALTER TABLE sales_documents DROP COLUMN IF EXISTS overall_discount_pct;

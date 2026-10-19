-- 000133_proforma_no_warehouse
-- پیش‌فاکتور انبار ندارد و کنترل موجودی نمی‌خواهد: انبار پیش‌فرض سرفاکتور و انبار ردیف‌ها حذف می‌شود.
-- (تبدیل به فاکتور فروش: انبار ردیف‌ها در فاکتور فروش و با انبار پیش‌فرض همان فاکتور تعیین می‌شود.)
ALTER TABLE proforma_invoices DROP COLUMN default_warehouse_id;
ALTER TABLE proforma_invoice_lines DROP CONSTRAINT purchase_lines_type;
ALTER TABLE proforma_invoice_lines DROP COLUMN warehouse_id;
ALTER TABLE proforma_invoice_lines ADD CONSTRAINT proforma_lines_type CHECK (
    (line_type = 'goods' AND variant_id IS NOT NULL AND unit_id IS NOT NULL AND service_id IS NULL)
 OR (line_type = 'service' AND service_id IS NOT NULL AND variant_id IS NULL AND unit_id IS NULL));

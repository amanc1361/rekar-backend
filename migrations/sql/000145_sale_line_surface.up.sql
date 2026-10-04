-- 000145_sale_line_surface
--
-- ابعاد ردیف کالای فاکتور فروش با واحد سطحی (گروه واحد area): مقدار = طول × عرض (محاسبه‌ی Store/Sale).
-- Quantity همچنان مقدار اصلی تراکنش است؛ Inventory و Accounting از طول و عرض خبر ندارند.
-- دقت هم‌اندازه‌ی مقدار ردیف (numeric(20,4)).
ALTER TABLE sale_invoice_lines
    ADD COLUMN IF NOT EXISTS length NUMERIC(20, 4),
    ADD COLUMN IF NOT EXISTS width NUMERIC(20, 4);
ALTER TABLE sale_invoice_lines
    ADD CONSTRAINT sale_line_dimensions_chk CHECK (
        (length IS NULL AND width IS NULL)
        OR (length > 0 AND width > 0 AND line_type = 'goods'));

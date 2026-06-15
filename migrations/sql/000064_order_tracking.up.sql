-- 000064_order_tracking
-- کد رهگیری پستی برای سفارش‌های آنلاین.
-- هنگام تغییر وضعیت به «ارسال‌شده»، مالک می‌تواند کد رهگیری مرسوله را ثبت کند
-- تا مشتری بتواند بسته را در سایت شرکت پستی پیگیری کند.

ALTER TABLE customer_orders
    ADD COLUMN IF NOT EXISTS tracking_code   VARCHAR(120) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS tracking_carrier VARCHAR(120) NOT NULL DEFAULT '';

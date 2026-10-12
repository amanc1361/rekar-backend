-- 000168_shop_order_request_id
-- شناسه‌ی درخواست کلاینت برای ثبت سفارش تکرارپذیر (دوبار زدن یا قطع شبکه ← همان سفارش)
ALTER TABLE shop_orders ADD COLUMN IF NOT EXISTS client_request_id UUID;
CREATE UNIQUE INDEX IF NOT EXISTS shop_orders_request_uq ON shop_orders (tenant_id, client_request_id) WHERE client_request_id IS NOT NULL;

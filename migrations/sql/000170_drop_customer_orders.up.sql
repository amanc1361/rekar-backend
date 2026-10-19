-- 000170_drop_customer_orders
-- سفارش‌های فروشگاه آنلاین قدیمی (بر پایه‌ی کالا و ماژول فروش قدیمی) — جایگزین: shop_orders (migration 167).
-- تراکنش‌های پرداخت از migration 169 به shop_orders ارجاع دارند. داده‌ی واقعی نیست.
DROP TABLE IF EXISTS customer_order_lines, customer_orders CASCADE;

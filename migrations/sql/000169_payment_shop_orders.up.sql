-- 000169_payment_shop_orders
-- تراکنش‌های پرداخت آنلاین به سفارش‌های فروشگاه جدید (shop_orders) ارجاع دارند، نه سفارش‌های قدیمی (customer_orders).
-- NOT VALID: ردیف‌های قدیمی بررسی نمی‌شوند؛ هر ردیف جدید باید به shop_orders اشاره کند.
DO $$
DECLARE c text;
BEGIN
    FOR c IN SELECT conname FROM pg_constraint WHERE conrelid = 'payment_transactions'::regclass AND contype = 'f'
              AND confrelid = 'customer_orders'::regclass LOOP
        EXECUTE format('ALTER TABLE payment_transactions DROP CONSTRAINT %I', c);
    END LOOP;
END $$;
ALTER TABLE payment_transactions DROP CONSTRAINT IF EXISTS payment_transactions_shop_order_fk;
ALTER TABLE payment_transactions ADD CONSTRAINT payment_transactions_shop_order_fk
    FOREIGN KEY (order_id) REFERENCES shop_orders (id) NOT VALID;

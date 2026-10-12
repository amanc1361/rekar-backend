-- 000164_register_price_list
-- فهرست قیمت اختیاری صندوق (خالی = فهرست قیمت پیش‌فرض شرکت) برای قیمت کالا در صفحه‌ی فروش صندوق
ALTER TABLE cash_registers ADD COLUMN IF NOT EXISTS price_list_id UUID REFERENCES price_lists (id);

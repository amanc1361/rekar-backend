-- 000065_inventory_allow_negative_stock
-- کنترل اجازه‌ی منفی شدن موجودی انبار.
-- پیش‌فرض FALSE = رفتار فعلی حفظ می‌شود (جلوگیری از خروج بیش از موجودی).
-- اگر TRUE شود، کاربر می‌تواند کالایی را خارج کند که موجودی کافی ندارد
-- (موجودی منفی می‌شود) — مشابه تنظیم مشابه در سپیدار/هلو/محک.

ALTER TABLE inventory_settings
    ADD COLUMN IF NOT EXISTS allow_negative_stock BOOLEAN NOT NULL DEFAULT FALSE;

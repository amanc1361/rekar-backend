-- 000066_product_units
-- واحدهای فرعی کالا (واحد چندگانه).
-- هر کالا یک واحد پایه دارد (products.base_unit) که موجودی و قیمت تمام‌شده بر اساس آن نگه‌داری می‌شود.
-- این جدول واحدهای فرعی را تعریف می‌کند، هرکدام با یک ضریب تبدیل به واحد پایه.
-- مثال: کالا با واحد پایه «عدد»، واحد فرعی «کارتن» با ضریب ۱۲ → یک کارتن = ۱۲ عدد.
--
-- در اسناد (فروش/خرید/انبار)، کاربر می‌تواند واحد را انتخاب کند؛ مقدار همیشه قبل از
-- اعمال روی موجودی به واحد پایه تبدیل می‌شود (quantity_base = quantity_input × conversion_to_base).
-- جداسازی مستأجر (tenant) مثل بقیه‌ی جدول‌ها در لایه‌ی repository با WHERE tenant_id انجام می‌شود.

CREATE TABLE IF NOT EXISTS product_units (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id         UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    unit_name          TEXT NOT NULL,
    conversion_to_base NUMERIC(20, 6) NOT NULL,
    barcode            TEXT NOT NULL DEFAULT '',
    is_active          BOOLEAN NOT NULL DEFAULT TRUE,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT product_units_conversion_positive CHECK (conversion_to_base > 0),
    CONSTRAINT product_units_unique_name UNIQUE (product_id, unit_name)
);

CREATE INDEX IF NOT EXISTS idx_product_units_product ON product_units(tenant_id, product_id);

-- 000123_store_services
--
-- تعریف خدمات (ماژول فروشگاه): آیتم تجاری غیرانبارداری — فقط داده‌ی پایه.
-- خدمت موجودی، رسید/حواله، حرکت انبار و سند حسابداری ندارد؛ سرفصل درآمد/هزینه‌ی
-- خدمات بعداً در قالب‌های موتور سند (خرید/فروش) تعیین می‌شود، نه در خود خدمت.
-- واحد شمارش از registry مشترک units (همان واحدهای کالا) است.

CREATE TABLE services (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code        VARCHAR(30) NOT NULL,
    code_mode   VARCHAR(10) NOT NULL,          -- auto: سیستم کد می‌دهد | manual: کاربر وارد می‌کند
    description VARCHAR(300) NOT NULL,         -- شرح خدمت
    unit_price  NUMERIC(20, 2) NOT NULL DEFAULT 0, -- فی پیش‌فرض؛ در خرید/فروش قابل تغییر
    unit_id     UUID NOT NULL REFERENCES units(id),
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_by  UUID,
    updated_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT services_code_unique UNIQUE (tenant_id, code),
    CONSTRAINT services_code_mode CHECK (code_mode IN ('auto', 'manual')),
    CONSTRAINT services_code_not_blank CHECK (btrim(code) <> ''),
    CONSTRAINT services_description_not_blank CHECK (btrim(description) <> ''),
    CONSTRAINT services_unit_price_non_negative CHECK (unit_price >= 0)
);
CREATE INDEX idx_services_tenant_active ON services (tenant_id, is_active);
CREATE INDEX idx_services_tenant_description ON services (tenant_id, description);

-- شماره‌ی کد خودکار (همان الگوی party_sequences)
CREATE TABLE service_sequences (
    tenant_id   UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    last_number BIGINT NOT NULL DEFAULT 0
);

-- جست‌وجوی «شامل» روی کد و شرح: ایندکس trigram (اگر افزونه در دسترس باشد)
DO $$
BEGIN
    BEGIN
        CREATE EXTENSION IF NOT EXISTS pg_trgm;
    EXCEPTION WHEN OTHERS THEN
        RAISE NOTICE 'pg_trgm در دسترس نیست؛ جست‌وجوی خدمات بدون ایندکس trigram';
    END;
    IF EXISTS (SELECT 1 FROM pg_extension WHERE extname = 'pg_trgm') THEN
        EXECUTE 'CREATE INDEX idx_services_search ON services USING gin (code gin_trgm_ops, description gin_trgm_ops)';
    END IF;
END $$;

-- دسترسی‌ها (ماژول فروشگاه)؛ نقش‌هایی که طرف حساب را دارند، خدمات را هم می‌گیرند
INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'store:service:read',   'SAL', 'service', 'read',   'مشاهده خدمات'),
    (gen_random_uuid(), 'store:service:create', 'SAL', 'service', 'create', 'تعریف خدمت'),
    (gen_random_uuid(), 'store:service:update', 'SAL', 'service', 'update', 'ویرایش خدمت'),
    (gen_random_uuid(), 'store:service:delete', 'SAL', 'service', 'delete', 'حذف خدمت')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, np.id
  FROM role_permissions rp JOIN permissions op ON op.id = rp.permission_id
  JOIN permissions np ON np.code = 'store:service:' || op.action
 WHERE op.code LIKE 'store:party:%'
ON CONFLICT DO NOTHING;

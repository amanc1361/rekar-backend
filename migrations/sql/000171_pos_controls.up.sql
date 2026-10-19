-- 000171_pos_controls
-- کنترل قیمت، تخفیف و برگشت در صندوق (سمت سرور):
--   سقف تخفیف هر صندوق (درصد از مبلغ فهرست؛ پیش‌فرض صفر)، مجوزهای تغییر قیمت/تخفیف بیش از سقف/برگشت،
--   سابقه‌ی تغییر قیمت و تخفیف بیش از سقف.
ALTER TABLE cash_registers ADD COLUMN IF NOT EXISTS max_discount_percent NUMERIC(5, 2) NOT NULL DEFAULT 0
    CHECK (max_discount_percent >= 0 AND max_discount_percent <= 100);

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
    ('store:pos:price_override', 'STOREFRONT', 'pos', 'price_override', 'تغییر قیمت کالا در صندوق (با ثبت سابقه)'),
    ('store:pos:discount_override', 'STOREFRONT', 'pos', 'discount_override', 'تخفیف بیش از سقف صندوق (با ثبت سابقه)'),
    ('store:pos:return', 'STOREFRONT', 'pos', 'return', 'برگشت از فروش و استرداد وجه در صندوق')
ON CONFLICT (code) DO NOTHING;
-- نقش‌هایی که صندوق را مدیریت می‌کنند (نه نقش صندوقدار)
INSERT INTO role_permissions (role_id, permission_id)
SELECT DISTINCT rp.role_id, p.id FROM role_permissions rp
  JOIN permissions m ON m.id = rp.permission_id AND m.code = 'store:pos:manage'
  JOIN permissions p ON p.code IN ('store:pos:price_override', 'store:pos:discount_override', 'store:pos:return')
ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS pos_overrides (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    register_id  UUID NOT NULL,
    shift_id     UUID,
    request_id   UUID,
    user_id      UUID,
    kind         VARCHAR(10) NOT NULL CHECK (kind IN ('price', 'discount')),
    variant_id   UUID,
    list_amount  NUMERIC(20, 2) NOT NULL,
    applied      NUMERIC(20, 2) NOT NULL,
    reason       TEXT NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS pos_overrides_tenant_idx ON pos_overrides (tenant_id, created_at DESC);

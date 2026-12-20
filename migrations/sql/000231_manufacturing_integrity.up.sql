ALTER TABLE production_orders ADD COLUMN bom_snapshot jsonb;
ALTER TABLE production_orders ADD COLUMN bom_snapshot_at timestamptz;
ALTER TABLE production_orders ADD COLUMN snapshot_origin text;
ALTER TABLE production_orders ADD CONSTRAINT production_orders_snapshot_origin_check
    CHECK (snapshot_origin IS NULL OR snapshot_origin IN ('captured', 'legacy_current'));

-- Do not invent historical versions. Existing orders are captured lazily and explicitly marked legacy_current.
CREATE TABLE production_order_status_history (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id uuid NOT NULL REFERENCES tenants(id),
    production_order_id uuid NOT NULL REFERENCES production_orders(id),
    from_status text NOT NULL,
    to_status text NOT NULL,
    reason text NOT NULL DEFAULT '',
    user_id uuid REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX production_order_status_history_order_idx
    ON production_order_status_history(tenant_id, production_order_id, created_at, id);

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
    ('prd:cost:read', 'PRD', 'cost', 'read', 'مشاهده هزینه، دستمزد و بهای تولید'),
    ('prd:cost:create', 'PRD', 'cost', 'create', 'ثبت و تخصیص هزینه تولید'),
    ('prd:cost:delete', 'PRD', 'cost', 'delete', 'حذف هزینه جذب‌نشده تولید'),
    ('prd:settings:update', 'PRD', 'settings', 'update', 'مدیریت تنظیمات تولید'),
    ('prd:order:approve', 'PRD', 'order', 'approve', 'تأیید دستور تولید'),
    ('prd:order:release', 'PRD', 'order', 'release', 'آزادسازی و شروع دستور تولید'),
    ('prd:order:complete', 'PRD', 'order', 'complete', 'تکمیل عملیاتی دستور تولید'),
    ('prd:order:close', 'PRD', 'order', 'close', 'بستن و نهایی‌سازی بهای دستور تولید'),
    ('prd:order:cancel', 'PRD', 'order', 'cancel', 'لغو دستور تولید'),
    ('prd:order:hold', 'PRD', 'order', 'hold', 'توقف و ادامه دستور تولید')
ON CONFLICT (code) DO NOTHING;
-- No implicit financial grants to existing custom roles. Use the existing permission matrix.

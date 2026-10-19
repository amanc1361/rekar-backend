-- 000162_pos_registers
-- صندوق فروشگاهی جدید (ساختار جدید فروشگاه): هر فروش صندوق = فاکتور فروش استاندارد + قبض دریافت خزانه‌داری؛
-- این جدول‌ها فقط صندوق، شیفت، پیوند فروش↔فاکتور↔قبض و فاکتورهای معلق را نگه می‌دارند (سند مالی جدا ندارند).
CREATE TABLE IF NOT EXISTS cash_registers (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name             VARCHAR(80) NOT NULL,
    warehouse_id     UUID NOT NULL REFERENCES warehouses (id),
    cash_account_id  UUID NOT NULL REFERENCES cash_accounts (id),
    card_account_id  UUID REFERENCES cash_accounts (id),
    walk_in_party_id UUID REFERENCES parties (id),
    vat_enabled      BOOLEAN NOT NULL DEFAULT FALSE,
    send_to_tax      BOOLEAN NOT NULL DEFAULT FALSE,
    receipt_paper    VARCHAR(10) NOT NULL DEFAULT 'receipt' CHECK (receipt_paper IN ('receipt', 'a5', 'a4')),
    is_active        BOOLEAN NOT NULL DEFAULT TRUE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS register_shifts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    register_id   UUID NOT NULL REFERENCES cash_registers (id),
    user_id       UUID NOT NULL,
    opened_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    opening_float NUMERIC(20, 2) NOT NULL DEFAULT 0,
    closed_at     TIMESTAMPTZ,
    counted_cash  NUMERIC(20, 2),
    expected_cash NUMERIC(20, 2),
    note          TEXT NOT NULL DEFAULT '',
    status        VARCHAR(10) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed'))
);
-- هر صندوق حداکثر یک شیفت باز
CREATE UNIQUE INDEX IF NOT EXISTS register_shifts_open_uq ON register_shifts (register_id) WHERE status = 'open';

CREATE TABLE IF NOT EXISTS register_sales (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    shift_id          UUID NOT NULL REFERENCES register_shifts (id),
    register_id       UUID NOT NULL REFERENCES cash_registers (id),
    client_request_id UUID NOT NULL,
    invoice_id        UUID,
    receipt_id        UUID,
    invoice_number    BIGINT,
    total             NUMERIC(20, 2) NOT NULL DEFAULT 0,
    cash              NUMERIC(20, 2) NOT NULL DEFAULT 0,
    card              NUMERIC(20, 2) NOT NULL DEFAULT 0,
    credit            NUMERIC(20, 2) NOT NULL DEFAULT 0,
    change_given      NUMERIC(20, 2) NOT NULL DEFAULT 0,
    card_reference    VARCHAR(60) NOT NULL DEFAULT '',
    status            VARCHAR(12) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed')),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, client_request_id)
);
CREATE INDEX IF NOT EXISTS register_sales_shift_idx ON register_sales (shift_id, status);

CREATE TABLE IF NOT EXISTS register_holds (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    register_id UUID NOT NULL REFERENCES cash_registers (id) ON DELETE CASCADE,
    user_id     UUID NOT NULL,
    label       VARCHAR(80) NOT NULL DEFAULT '',
    payload     JSONB NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
    ('store:pos:sell',   'STOREFRONT', 'pos', 'sell',   'فروش در صندوق، باز و بستن شیفت خود، فاکتورهای معلق'),
    ('store:pos:manage', 'STOREFRONT', 'pos', 'manage', 'تعریف و ویرایش صندوق‌ها'),
    ('store:pos:report', 'STOREFRONT', 'pos', 'report', 'گزارش شیفت‌ها و فروش همه‌ی صندوق‌ها')
ON CONFLICT (code) DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN ('store:pos:sell', 'store:pos:manage', 'store:pos:report')
 WHERE r.is_system AND r.name = 'admin'
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code = 'store:pos:sell'
 WHERE r.is_system AND r.name IN ('cashier', 'seller')
ON CONFLICT DO NOTHING;

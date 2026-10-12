-- 000162_pos_rebuild
-- بازسازی صندوق فروشگاهی (docs/pos-rebuild.md): صندوق دیگر حساب کدینگ نمی‌شناسد؛ فروش = فاکتور فروش استاندارد فروشگاه،
-- دریافت = قبض دریافت خزانه‌داری. جدول‌های قدیمی صندوق حذف می‌شوند (داده‌ی واقعی نیست). صندوقداران (pos_cashiers) می‌مانند.
DROP TABLE IF EXISTS pos_payments, pos_sales, pos_sessions, pos_registers CASCADE;

-- صندوق: انبار برداشت کالا، حساب نقدی (صندوق) و حساب بانکی کارت‌خوان در خزانه‌داری، فهرست قیمت
CREATE TABLE pos_registers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    code            VARCHAR(20) NOT NULL,
    name            VARCHAR(100) NOT NULL,
    warehouse_id    UUID NOT NULL REFERENCES warehouses (id),
    cash_account_id UUID NOT NULL REFERENCES cash_accounts (id),
    card_account_id UUID REFERENCES cash_accounts (id),
    price_list_id   UUID REFERENCES price_lists (id),
    receipt_paper   VARCHAR(10) NOT NULL DEFAULT 'receipt' CHECK (receipt_paper IN ('receipt', 'a5', 'a4')),
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

-- شیفت: موجودی اولیه، شمارش پایان، نقد مورد انتظار و کسری/اضافه؛ حداکثر یک شیفت باز برای هر صندوق
CREATE TABLE pos_shifts (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    register_id   UUID NOT NULL REFERENCES pos_registers (id),
    cashier_id    UUID NOT NULL REFERENCES pos_cashiers (id),
    opened_by     UUID,
    opened_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    opening_cash  NUMERIC(20, 0) NOT NULL DEFAULT 0,
    closed_at     TIMESTAMPTZ,
    closed_by     UUID,
    counted_cash  NUMERIC(20, 0),
    expected_cash NUMERIC(20, 0),
    difference    NUMERIC(20, 0),
    notes         TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX pos_shifts_open_uq ON pos_shifts (register_id) WHERE closed_at IS NULL;
CREATE INDEX pos_shifts_tenant_idx ON pos_shifts (tenant_id, opened_at DESC);

-- فروش صندوق: شناسه از کلاینت (تکرارپذیر)؛ گام‌ها: pending ← invoiced ← completed (یا failed، قابل تکمیل دوباره)
CREATE TABLE pos_sales (
    id            UUID PRIMARY KEY,
    tenant_id     UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    shift_id      UUID NOT NULL REFERENCES pos_shifts (id),
    register_id   UUID NOT NULL REFERENCES pos_registers (id),
    cashier_id    UUID NOT NULL REFERENCES pos_cashiers (id),
    party_id      UUID NOT NULL,
    status        VARCHAR(12) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'invoiced', 'completed', 'failed')),
    invoice_id    UUID,
    receipt_id    UUID,
    total         NUMERIC(20, 0) NOT NULL DEFAULT 0,
    paid_cash     NUMERIC(20, 0) NOT NULL DEFAULT 0,
    paid_card     NUMERIC(20, 0) NOT NULL DEFAULT 0,
    credit_amount NUMERIC(20, 0) NOT NULL DEFAULT 0,
    change_amount NUMERIC(20, 0) NOT NULL DEFAULT 0,
    request       JSONB NOT NULL,
    error         TEXT NOT NULL DEFAULT '',
    created_by    UUID,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at  TIMESTAMPTZ
);
CREATE INDEX pos_sales_shift_idx ON pos_sales (shift_id, created_at);
CREATE INDEX pos_sales_tenant_idx ON pos_sales (tenant_id, created_at DESC);

-- فاکتورهای معلق (سبد نیمه‌کاره)
CREATE TABLE pos_held (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    register_id UUID NOT NULL REFERENCES pos_registers (id) ON DELETE CASCADE,
    title       VARCHAR(100) NOT NULL DEFAULT '',
    cart        JSONB NOT NULL,
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

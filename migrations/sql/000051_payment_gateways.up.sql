-- ════════════════════════════════════════════════════════════════════
-- Migration 000051: Payment Gateways + Transactions (Phase E)
-- ════════════════════════════════════════════════════════════════════
-- این migration:
--   ۱. payment_gateways — تنظیمات per-tenant per-provider (merchant_id رمزنگاری شده)
--   ۲. payment_transactions — رکورد هر تلاش پرداخت (initiate→verify lifecycle)
--   ۳. customer_orders.payment_transaction_id — لینک به آخرین تراکنش
-- ════════════════════════════════════════════════════════════════════

-- ── ۱. payment_gateways ────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS payment_gateways (
    id                  UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- نام provider: 'zarinpal', 'idpay', 'nextpay', 'payping' و غیره
    provider            VARCHAR(50)  NOT NULL,

    is_enabled          BOOLEAN      NOT NULL DEFAULT FALSE,
    -- sandbox/sandbox mode برای تست
    is_sandbox          BOOLEAN      NOT NULL DEFAULT FALSE,

    -- credentials — رمزنگاری‌شده (AES-GCM با کلید از env)
    -- فرمت: base64(nonce || ciphertext || tag)
    merchant_id_encrypted   TEXT     NOT NULL,
    api_key_encrypted       TEXT,    -- برخی drugcate ها (IDPay) از API key استفاده می‌کنند

    -- callback URL که gateway کاربر را پس می‌فرستد
    -- مثلاً: https://armita.rekar.shop/api/payment/callback
    -- اگر nil، از NEXT_PUBLIC_SHOP_URL ساخته می‌شود
    callback_url        TEXT,

    -- تنظیمات اضافی provider-specific (JSON)
    additional_config   JSONB,

    -- ۱ provider را برای فروشگاه آنلاین به‌عنوان پیش‌فرض نشان می‌دهد
    is_default          BOOLEAN      NOT NULL DEFAULT FALSE,

    created_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    created_by          UUID         REFERENCES users(id) ON DELETE SET NULL,

    -- هر provider per-tenant فقط یک ردیف
    CONSTRAINT uq_payment_gateway_tenant_provider UNIQUE (tenant_id, provider)
);

-- فقط ۱ default per-tenant
CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_gateways_default
    ON payment_gateways(tenant_id)
    WHERE is_default = TRUE;

CREATE INDEX IF NOT EXISTS idx_payment_gateways_tenant_enabled
    ON payment_gateways(tenant_id)
    WHERE is_enabled = TRUE;

COMMENT ON TABLE payment_gateways IS
  'تنظیمات درگاه‌های پرداخت per-tenant';

COMMENT ON COLUMN payment_gateways.merchant_id_encrypted IS
  'merchant_id رمزنگاری‌شده با AES-GCM (کلید از REKAR_ENCRYPTION_KEY env)';


-- ── ۲. payment_transactions ─────────────────────────────────────────
DO $$ BEGIN
  CREATE TYPE payment_transaction_status AS ENUM (
    'initiated',     -- درخواست به gateway فرستاده شد، authority دریافت شد
    'pending',       -- کاربر redirect شده، منتظر callback
    'succeeded',     -- gateway تأیید کرد، پول دریافت شد
    'failed',        -- gateway گفت ناموفق (insufficient funds, declined, etc)
    'cancelled',     -- کاربر cancel کرد در صفحه پرداخت
    'expired',       -- timeout — هیچ callback نیامد
    'refunded'       -- پول مرجوع شد
  );
EXCEPTION
  WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS payment_transactions (
    id                      UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID         NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    order_id                UUID         NOT NULL REFERENCES customer_orders(id) ON DELETE CASCADE,

    provider                VARCHAR(50)  NOT NULL,
    gateway_id              UUID         REFERENCES payment_gateways(id) ON DELETE SET NULL,

    status                  payment_transaction_status NOT NULL DEFAULT 'initiated',

    amount                  NUMERIC(20,2) NOT NULL CHECK (amount > 0),
    currency_code           VARCHAR(10)  NOT NULL DEFAULT 'IRR',

    -- شناسه‌ی provider-side:
    --   Zarinpal: Authority (مثل "A0000000000000000000000000000000abc123")
    --   IDPay:    id (uuid format)
    provider_authority      TEXT,

    -- شماره پیگیری بانک پس از تأیید موفق
    --   Zarinpal: ref_id
    --   IDPay:    track_id
    provider_ref_id         TEXT,

    -- URL که کاربر به آن redirect شده
    callback_url            TEXT,

    -- ── timing ────────────────────────────────────────────────────
    initiated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    completed_at            TIMESTAMPTZ,

    -- ── خطا ──────────────────────────────────────────────────────
    failure_code            VARCHAR(50),  -- 'GATEWAY_ERROR', 'AMOUNT_MISMATCH', 'EXPIRED', etc
    failure_reason          TEXT,

    -- ── audit raw responses ──────────────────────────────────────
    raw_initiate_response   JSONB,
    raw_verify_response     JSONB,

    -- ── ip & user agent برای forensics ──────────────────────────
    client_ip               VARCHAR(45),
    user_agent              TEXT,

    -- نسخه‌ی بازنویسی برای locking در verify (idempotency)
    version                 INT          NOT NULL DEFAULT 1
);

CREATE INDEX IF NOT EXISTS idx_payment_transactions_order
    ON payment_transactions(order_id, initiated_at DESC);

CREATE INDEX IF NOT EXISTS idx_payment_transactions_authority
    ON payment_transactions(provider_authority)
    WHERE provider_authority IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_payment_transactions_tenant_status
    ON payment_transactions(tenant_id, status, initiated_at DESC);

COMMENT ON TABLE payment_transactions IS
  'رکورد هر تلاش پرداخت — یک سفارش می‌تواند چندین تراکنش داشته باشد (retry)';


-- ── ۳. customer_orders.payment_transaction_id ────────────────────────
-- لینک به آخرین/فعلی payment_transaction
ALTER TABLE customer_orders
    ADD COLUMN IF NOT EXISTS payment_transaction_id UUID
    REFERENCES payment_transactions(id) ON DELETE SET NULL;


-- ── ۴. permissions ─────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('store:payment_gateway:read',   'STOREFRONT', 'payment_gateway', 'read',   'مشاهده درگاه‌های پرداخت'),
  ('store:payment_gateway:manage', 'STOREFRONT', 'payment_gateway', 'manage', 'مدیریت درگاه‌های پرداخت')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'store:payment_gateway:read', 'store:payment_gateway:manage'
  )
ON CONFLICT DO NOTHING;

-- 000172_shop_otps
-- کد تأیید پیامکی موبایل پیش از ثبت سفارش «پرداخت در محل» (جلوگیری از سفارش جعلی و قفل موجودی با رزرو)
CREATE TABLE IF NOT EXISTS shop_otps (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    mobile      VARCHAR(20) NOT NULL,
    code_hash   VARCHAR(64) NOT NULL,
    attempts    INT NOT NULL DEFAULT 0,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS shop_otps_lookup_idx ON shop_otps (tenant_id, mobile, created_at DESC);

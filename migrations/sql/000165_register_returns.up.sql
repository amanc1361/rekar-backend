-- 000165_register_returns
-- برگشت از فروش در صندوق: سند برگشت استاندارد فروشگاه + قبض پرداخت نقدی خزانه‌داری (استرداد وجه) — پیوند با شیفت
-- برای کم شدن نقد مورد انتظار. شناسه = شناسه‌ی درخواست کلاینت (تکرار بی‌اثر).
CREATE TABLE IF NOT EXISTS register_returns (
    id          UUID PRIMARY KEY,
    tenant_id   UUID NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    shift_id    UUID NOT NULL REFERENCES register_shifts (id),
    invoice_id  UUID NOT NULL,
    return_id   UUID,
    payment_id  UUID,
    total       NUMERIC(20, 2) NOT NULL DEFAULT 0,
    refund_cash NUMERIC(20, 2) NOT NULL DEFAULT 0,
    status      VARCHAR(12) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed')),
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS register_returns_shift_idx ON register_returns (shift_id);

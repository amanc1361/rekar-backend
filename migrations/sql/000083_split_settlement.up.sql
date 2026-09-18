-- 000083_split_settlement
-- تسویه‌ی ترکیبی فاکتور فروش.
--
-- تا الان هر فاکتور یک روش تسویه داشت (نقدی، کارتخوان، حواله، نسیه).
-- در عمل مشتری اغلب ترکیبی می‌پردازد: بخشی نقد، بخشی کارت، بقیه نسیه.
-- صندوق فروشگاهی این را از قبل داشت؛ حالا فاکتور فروش هم دارد.
--
-- ساختار: جدول خطوط تسویه. فیلد settlement_method روی سند برای
-- سازگاری عقب‌رو می‌ماند (فاکتورهای قدیمی و حالت تک‌روشی).

CREATE TABLE IF NOT EXISTS sales_settlement_lines (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    document_id        UUID NOT NULL REFERENCES sales_documents(id) ON DELETE CASCADE,
    -- cash | card | transfer  (نسیه خط ندارد — باقی‌مانده خودکار نسیه است)
    method             TEXT NOT NULL,
    amount             NUMERIC(20,2) NOT NULL CHECK (amount > 0),
    -- حساب صندوق/بانک؛ خالی = پیش‌فرض تنظیمات فروش
    cash_account_id    UUID REFERENCES ledger_accounts(id) ON DELETE SET NULL,
    reference          TEXT,
    sort_order         INT NOT NULL DEFAULT 0,
    -- پرداخت ساخته‌شده هنگام تأیید (برای ابطال هماهنگ)
    auto_payment_id    UUID REFERENCES sales_payments(id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_settlement_lines_doc
    ON sales_settlement_lines(tenant_id, document_id);

COMMENT ON TABLE sales_settlement_lines IS 'خطوط تسویه‌ی ترکیبی فاکتور — باقی‌مانده‌ی مبلغ نسیه است';

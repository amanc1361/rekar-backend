-- 000073_order_stages
-- «مراحل کار» قابل‌تعریف برای هر کسب‌وکار + تاریخچه + پیامک به مشتری.
--
-- چاپ بنر: طراحی → چاپ → لمینت → آماده‌ی تحویل
-- خدمات:   پذیرش → در حال انجام → آماده
-- تولیدی:  برنامه‌ریزی → تولید → کنترل کیفیت → آماده
-- هر tenant مراحل خودش را می‌سازد؛ برای هر مرحله می‌تواند پیامک خودکار به مشتری تعریف کند.
-- وضعیت‌های سیستمی سفارش (paid/shipped/…) دست‌نخورده می‌مانند؛ مرحله لایه‌ی کاری روی آن‌هاست.

CREATE TABLE IF NOT EXISTS order_stages (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,                 -- «طراحی»، «چاپ»
    color       TEXT NOT NULL DEFAULT 'gray',  -- gray | blue | amber | green | red | purple
    sort_order  INT  NOT NULL DEFAULT 0,
    is_final    BOOLEAN NOT NULL DEFAULT FALSE, -- مرحله‌ی پایانی (آماده‌ی تحویل)
    notify_sms  BOOLEAN NOT NULL DEFAULT FALSE, -- هنگام ورود به این مرحله پیامک برود
    sms_text    TEXT NOT NULL DEFAULT '',       -- قالب: {order} {stage} {name} {shop}
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_order_stages_tenant ON order_stages(tenant_id, sort_order);

-- مرحله‌ی فعلی روی سفارش آنلاین و روی فاکتور فروش (سفارش حضوری بنر هم مرحله دارد)
ALTER TABLE customer_orders ADD COLUMN IF NOT EXISTS stage_id UUID REFERENCES order_stages(id) ON DELETE SET NULL;
ALTER TABLE sales_documents ADD COLUMN IF NOT EXISTS stage_id UUID REFERENCES order_stages(id) ON DELETE SET NULL;

-- تاریخچه‌ی تغییر مرحله (برای پاسخ «کارم کجاست؟» و گزارش زمان هر مرحله)
CREATE TABLE IF NOT EXISTS order_stage_history (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    ref_type    TEXT NOT NULL,                 -- 'customer_order' | 'sales_document'
    ref_id      UUID NOT NULL,
    stage_id    UUID REFERENCES order_stages(id) ON DELETE SET NULL,
    stage_name  TEXT NOT NULL,                 -- snapshot
    note        TEXT NOT NULL DEFAULT '',
    sms_sent    BOOLEAN NOT NULL DEFAULT FALSE,
    changed_by  UUID,
    changed_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_order_stage_history_ref ON order_stage_history(tenant_id, ref_type, ref_id, changed_at);

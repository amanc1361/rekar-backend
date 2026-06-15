-- 000062_activity_logs
-- لاگ فعالیت سطح شرکت (company-wide activity log)
-- صاحب شرکت می‌تواند ببیند هر کاربر چه کارهایی روی اسناد و کل سیستم انجام داده.
--
-- طراحی denormalized: user_name و entity_label در خود رکورد ذخیره می‌شوند تا
-- نمایش لاگ بدون join سنگین و حتی پس از حذف کاربر/سند قابل خواندن بماند.

CREATE TABLE IF NOT EXISTS activity_logs (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    user_id      UUID,                       -- ممکن است NULL باشد (عملیات سیستمی)
    user_name    TEXT NOT NULL DEFAULT '',   -- نام کاربر در لحظه‌ی ثبت (denormalized)
    action       VARCHAR(40)  NOT NULL,      -- create | update | delete | confirm | void | post | login | ...
    entity_type  VARCHAR(60)  NOT NULL,      -- invoice | payment | product | customer | journal | ...
    entity_id    UUID,                       -- شناسه‌ی سند/موجودیت (در صورت وجود)
    entity_label TEXT NOT NULL DEFAULT '',   -- برچسب خوانا: مثلاً "فاکتور فروش ۱۰۲۳"
    summary      TEXT NOT NULL DEFAULT '',   -- توضیح کوتاه فارسی عملیات
    metadata     JSONB,                      -- جزئیات اختیاری (مبلغ، تغییرات و...)
    ip_address   INET,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ایندکس‌ها برای فیلتر سریع در نمای صاحب شرکت
CREATE INDEX IF NOT EXISTS idx_activity_logs_tenant_time
    ON activity_logs (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_activity_logs_tenant_user
    ON activity_logs (tenant_id, user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_activity_logs_tenant_entity
    ON activity_logs (tenant_id, entity_type, created_at DESC);

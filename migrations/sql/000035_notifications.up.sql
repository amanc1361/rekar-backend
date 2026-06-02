-- ════════════════════════════════════════════════════════════════════
-- Migration 000035: Notifications System
-- — اعلانات in-app + قوانین خودکار + scheduler
-- ════════════════════════════════════════════════════════════════════

-- ──────────────────────────────────────────────────────────────────
-- ۱) جدول notifications — اعلانات تولید شده
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS notifications (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- مخاطب: یا کاربر مشخص یا همه کاربران tenant
    user_id           UUID REFERENCES users(id) ON DELETE CASCADE,
    -- اگر user_id=NULL → اعلان tenant-wide (همه می‌بینند، read state per user)

    -- محتوا
    category          TEXT NOT NULL,           -- 'cheque' | 'budget' | 'bank' | 'adjustment' | 'fiscal' | 'system'
    type              TEXT NOT NULL,           -- specific type: 'cheque_due_soon', 'budget_overrun', ...
    severity          TEXT NOT NULL DEFAULT 'info'
                      CHECK (severity IN ('info', 'warning', 'danger', 'success')),

    title             VARCHAR(255) NOT NULL,
    message           TEXT NOT NULL,

    -- ارتباط با entity مشخص (اختیاری)
    related_type      VARCHAR(50),             -- 'cheque', 'journal', 'budget', 'bank_statement', ...
    related_id        UUID,

    -- action: کجا برود اگر کاربر کلیک کرد
    action_url        TEXT,
    action_label      VARCHAR(50),

    -- metadata اضافی
    metadata          JSONB DEFAULT '{}'::JSONB,

    -- timestamps
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- منبع تولید (برای دیباگ + جلوگیری از duplicate)
    -- 'rule:<rule_id>' یا 'manual' یا 'event:<event_type>'
    source            TEXT NOT NULL DEFAULT 'manual',
    -- dedup_key — اگر تنظیم شود، در همان بازه روزانه دو بار ساخته نمی‌شود
    dedup_key         VARCHAR(255)
);

CREATE INDEX IF NOT EXISTS idx_notifications_tenant_user
  ON notifications(tenant_id, user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_dedup
  ON notifications(tenant_id, dedup_key, created_at DESC)
  WHERE dedup_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_notifications_category
  ON notifications(tenant_id, category, created_at DESC);

COMMENT ON TABLE notifications IS
  'اعلانات تولید شده — هر کاربر یا کل tenant';

-- ──────────────────────────────────────────────────────────────────
-- ۲) جدول notification_reads — وضعیت خوانده شدن per user
-- ──────────────────────────────────────────────────────────────────
-- یک اعلان tenant-wide ممکن است توسط N کاربر دیده شود
-- پس وضعیت خوانده‌شدن جداگانه ذخیره می‌شود
CREATE TABLE IF NOT EXISTS notification_reads (
    notification_id   UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE,
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    read_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (notification_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_notification_reads_user
  ON notification_reads(user_id, read_at DESC);

-- ──────────────────────────────────────────────────────────────────
-- ۳) جدول alert_rules — قوانین خودکار تولید اعلان
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS alert_rules (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    name              VARCHAR(255) NOT NULL,
    description       TEXT,

    -- نوع قانون
    -- 'cheque_due_soon' | 'cheque_overdue' | 'budget_overrun' |
    -- 'unreconciled_bank' | 'open_entries_aged' | 'pending_adjustments'
    rule_type         TEXT NOT NULL,

    -- پارامترهای rule (JSONB برای flexibility)
    -- مثلاً برای cheque_due_soon: {"days_ahead": 7}
    -- برای budget_overrun: {"threshold_pct": 80}
    params            JSONB NOT NULL DEFAULT '{}'::JSONB,

    -- زمان‌بندی
    -- 'daily' | 'weekly' | 'on_event'
    schedule          TEXT NOT NULL DEFAULT 'daily',
    -- last_run_at: آخرین زمان اجرای rule
    last_run_at       TIMESTAMPTZ,
    -- next_run_at: زمان اجرای بعدی
    next_run_at       TIMESTAMPTZ,

    is_active         BOOLEAN NOT NULL DEFAULT TRUE,
    severity          TEXT NOT NULL DEFAULT 'warning'
                      CHECK (severity IN ('info', 'warning', 'danger', 'success')),

    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by        UUID REFERENCES users(id) ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_alert_rules_tenant
  ON alert_rules(tenant_id, is_active);
CREATE INDEX IF NOT EXISTS idx_alert_rules_next_run
  ON alert_rules(next_run_at)
  WHERE is_active = TRUE;

COMMENT ON TABLE alert_rules IS
  'قوانین خودکار تولید اعلان — توسط scheduler دوره‌ای اجرا می‌شوند';

-- ──────────────────────────────────────────────────────────────────
-- ۴) جدول notification_preferences — تنظیمات per user
-- ──────────────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS notification_preferences (
    user_id           UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,

    -- per category enable/disable
    enabled_categories JSONB NOT NULL DEFAULT '["cheque","budget","bank","adjustment","fiscal","system"]'::JSONB,
    -- آینده: email_enabled, sms_enabled

    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (user_id, tenant_id)
);

-- ──────────────────────────────────────────────────────────────────
-- ۵) قوانین پیش‌فرض برای tenant های جدید (template)
-- ──────────────────────────────────────────────────────────────────
-- وقتی tenant جدید ساخته می‌شود، می‌تواند از این template ها استفاده کند
-- (اعمال در sign-up logic)

-- ──────────────────────────────────────────────────────────────────
-- ۶) permissions
-- ──────────────────────────────────────────────────────────────────
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('NOTIF', 'اعلانات', 'اعلان‌ها، قوانین هشدار و تنظیمات اطلاع‌رسانی', 11, TRUE)
ON CONFLICT (code) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  sort_order = EXCLUDED.sort_order,
  is_active = EXCLUDED.is_active;

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('notif:read',         'NOTIF', 'notification',  'read',    'مشاهده اعلانات'),
  ('notif:manage',       'NOTIF', 'notification',  'manage',  'مدیریت اعلانات (حذف/علامت‌گذاری)'),
  ('notif:rule:read',    'NOTIF', 'alert_rule',    'read',    'مشاهده قوانین'),
  ('notif:rule:manage',  'NOTIF', 'alert_rule',    'manage',  'ساخت/ویرایش قوانین'),
  ('notif:run',          'NOTIF', 'engine',        'execute', 'اجرای دستی موتور اعلانات')
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'notif:read', 'notif:manage',
    'notif:rule:read', 'notif:rule:manage', 'notif:run'
  )
ON CONFLICT DO NOTHING;

-- اعطای notif:read به همه کاربران (همه باید بتوانند اعلانات خود را ببینند)
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'user'
  AND p.code = 'notif:read'
ON CONFLICT DO NOTHING;

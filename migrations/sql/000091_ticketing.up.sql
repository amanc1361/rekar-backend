-- 000091_ticketing
-- ماژول تیکتینگ و پشتیبانی.
--
-- چرا یک ماژول و نه چند تا: «پشتیبانی مشتری»، «درخواست داخلی»، «شکایت» و
-- «ارتباط کنترل‌شده‌ی دو کاربر» همگی یک چرخه‌ی یکسان دارند (ثبت → ارجاع →
-- پاسخ → بسته‌شدن) و فقط در نوع و سیاست دسترسی فرق می‌کنند. یک جدول با
-- ستون ticket_type باعث می‌شود گزارش‌گیری، SLA و تاریخچه یک‌بار نوشته شود.
--
-- دو گستره (scope):
--   internal → تیکت داخل یک شرکت (اعضای همان شرکت)
--   platform → تیکت شرکت با پشتیبانی خودِ سامانه (در پنل ادمین دیده می‌شود)
-- هر دو tenant_id دارند؛ تفاوت در اینکه چه کسی پاسخ می‌دهد.

-- ── واحدهای پشتیبانی ─────────────────────────────────────────────
-- پروژه مفهوم «شعبه» ندارد؛ سازمان = شرکت + اعضا + نقش‌ها. پس واحد را
-- خود ماژول تعریف می‌کند و اعضا از طریق ticket_department_members به آن
-- وصل می‌شوند.
CREATE TABLE IF NOT EXISTS ticket_departments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code        VARCHAR(40) NOT NULL,
    name        VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    -- مسئول پیش‌فرض واحد: تیکت بدون کارشناس به او ارجاع می‌شود
    lead_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    sort_order  SMALLINT NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX IF NOT EXISTS idx_ticket_departments_tenant ON ticket_departments(tenant_id, is_active);

-- عضویت کارشناس در واحد
CREATE TABLE IF NOT EXISTS ticket_department_members (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    department_id UUID NOT NULL REFERENCES ticket_departments(id) ON DELETE CASCADE,
    user_id       UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (department_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_ticket_dept_members_user ON ticket_department_members(tenant_id, user_id);

-- ── دسته‌بندی موضوعی ──────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS ticket_categories (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code          VARCHAR(40) NOT NULL,
    name          VARCHAR(120) NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    -- واحد پیش‌فرضی که تیکت این دسته به آن می‌رود
    department_id UUID REFERENCES ticket_departments(id) ON DELETE SET NULL,
    sort_order    SMALLINT NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);
CREATE INDEX IF NOT EXISTS idx_ticket_categories_tenant ON ticket_categories(tenant_id, is_active);

-- ── سیاست SLA ─────────────────────────────────────────────────────
-- زمان پاسخ اول و زمان حل، برحسب دقیقه. دقیق‌ترین تطابق برنده است:
-- (دسته + اولویت) > (دسته) > (اولویت) > پیش‌فرض کلی.
CREATE TABLE IF NOT EXISTS ticket_sla_policies (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name                VARCHAR(120) NOT NULL,
    category_id         UUID REFERENCES ticket_categories(id) ON DELETE CASCADE,
    priority            VARCHAR(10),   -- low|normal|high|urgent ، NULL = همه
    first_response_mins INTEGER NOT NULL DEFAULT 240,
    resolution_mins     INTEGER NOT NULL DEFAULT 1440,
    is_active           BOOLEAN NOT NULL DEFAULT TRUE,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT ck_sla_priority CHECK (priority IS NULL OR priority IN ('low','normal','high','urgent')),
    CONSTRAINT ck_sla_mins CHECK (first_response_mins > 0 AND resolution_mins > 0)
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_ticket_sla_match
    ON ticket_sla_policies (tenant_id, COALESCE(category_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(priority, ''));

-- ── تیکت ──────────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS tickets (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    -- شماره‌ی بدون حفره در سطح هر شرکت (مثل اسناد مالی)
    ticket_number  INTEGER NOT NULL,
    scope          VARCHAR(10) NOT NULL DEFAULT 'internal',
    ticket_type    VARCHAR(20) NOT NULL DEFAULT 'support',
    subject        VARCHAR(200) NOT NULL,
    status         VARCHAR(20) NOT NULL DEFAULT 'new',
    priority       VARCHAR(10) NOT NULL DEFAULT 'normal',

    category_id    UUID REFERENCES ticket_categories(id) ON DELETE SET NULL,
    department_id  UUID REFERENCES ticket_departments(id) ON DELETE SET NULL,

    requester_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    assignee_id    UUID REFERENCES users(id) ON DELETE SET NULL,
    -- گیرنده‌ی مشخص در گفتگوی کنترل‌شده‌ی کاربر↔کاربر
    recipient_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    -- پاسخ‌دهنده از سمت پشتیبانی سامانه (فقط برای scope=platform)
    platform_admin_id UUID REFERENCES platform_admins(id) ON DELETE SET NULL,

    -- اتصال به رکورد مالی: نوع + شناسه (بدون FK چون به جدول‌های مختلف وصل می‌شود)
    related_type   VARCHAR(40) NOT NULL DEFAULT '',
    related_id     UUID,
    related_label  VARCHAR(200) NOT NULL DEFAULT '',

    -- SLA
    sla_policy_id       UUID REFERENCES ticket_sla_policies(id) ON DELETE SET NULL,
    first_response_due  TIMESTAMPTZ,
    resolution_due      TIMESTAMPTZ,
    first_response_at   TIMESTAMPTZ,
    resolved_at         TIMESTAMPTZ,
    closed_at           TIMESTAMPTZ,
    -- برای مرتب‌سازی «آخرین فعالیت» بدون join
    last_activity_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    reopened_count      SMALLINT NOT NULL DEFAULT 0,

    -- رضایت‌سنجی پس از بسته‌شدن
    rating         SMALLINT,
    rating_comment TEXT NOT NULL DEFAULT '',

    is_private     BOOLEAN NOT NULL DEFAULT FALSE, -- فقط شرکت‌کنندگان ببینند
    created_by     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (tenant_id, ticket_number),
    CONSTRAINT ck_ticket_scope  CHECK (scope IN ('internal','platform')),
    CONSTRAINT ck_ticket_type   CHECK (ticket_type IN ('support','internal_request','complaint','violation_report','user_message')),
    CONSTRAINT ck_ticket_status CHECK (status IN ('new','open','pending_requester','answered','resolved','closed')),
    CONSTRAINT ck_ticket_prio   CHECK (priority IN ('low','normal','high','urgent')),
    CONSTRAINT ck_ticket_rating CHECK (rating IS NULL OR rating BETWEEN 1 AND 5)
);
CREATE INDEX IF NOT EXISTS idx_tickets_tenant_status   ON tickets(tenant_id, status, last_activity_at DESC);
CREATE INDEX IF NOT EXISTS idx_tickets_assignee        ON tickets(tenant_id, assignee_id, status);
CREATE INDEX IF NOT EXISTS idx_tickets_requester       ON tickets(tenant_id, requester_id, status);
CREATE INDEX IF NOT EXISTS idx_tickets_department      ON tickets(tenant_id, department_id, status);
CREATE INDEX IF NOT EXISTS idx_tickets_scope           ON tickets(scope, status, last_activity_at DESC);
CREATE INDEX IF NOT EXISTS idx_tickets_related         ON tickets(tenant_id, related_type, related_id);
-- تیکت‌هایی که SLA پاسخ اولشان هنوز سررسید نشده — برای هشدار و گزارش
CREATE INDEX IF NOT EXISTS idx_tickets_sla_open
    ON tickets(tenant_id, first_response_due)
    WHERE first_response_at IS NULL AND status NOT IN ('resolved','closed');

-- شماره‌ی بدون حفره: همان الگوی journal_sequences
CREATE TABLE IF NOT EXISTS ticket_sequences (
    tenant_id   UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    last_number INTEGER NOT NULL DEFAULT 0,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── پیام‌های تیکت ─────────────────────────────────────────────────
-- visibility=internal یعنی یادداشت بین کارشناسان؛ درخواست‌دهنده نمی‌بیند.
CREATE TABLE IF NOT EXISTS ticket_messages (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    ticket_id    UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    author_id    UUID REFERENCES users(id) ON DELETE SET NULL,
    author_admin_id UUID REFERENCES platform_admins(id) ON DELETE SET NULL,
    author_kind  VARCHAR(20) NOT NULL DEFAULT 'user',  -- user|platform_admin|system
    body         TEXT NOT NULL,
    visibility   VARCHAR(10) NOT NULL DEFAULT 'public',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    edited_at    TIMESTAMPTZ,
    CONSTRAINT ck_msg_visibility CHECK (visibility IN ('public','internal')),
    CONSTRAINT ck_msg_author_kind CHECK (author_kind IN ('user','platform_admin','system'))
);
CREATE INDEX IF NOT EXISTS idx_ticket_messages_ticket ON ticket_messages(ticket_id, created_at);

-- ── پیوست‌ها ──────────────────────────────────────────────────────
CREATE TABLE IF NOT EXISTS ticket_attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    ticket_id    UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    message_id   UUID REFERENCES ticket_messages(id) ON DELETE CASCADE,
    file_url     TEXT NOT NULL,
    file_name    VARCHAR(255) NOT NULL,
    content_type VARCHAR(100) NOT NULL DEFAULT '',
    size_bytes   BIGINT NOT NULL DEFAULT 0,
    uploaded_by  UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_ticket_attachments_ticket ON ticket_attachments(ticket_id, created_at);

-- ── شرکت‌کنندگان ──────────────────────────────────────────────────
-- پایه‌ی «ارتباط کنترل‌شده»: فقط این افراد (به‌علاوه‌ی دارندگان مجوز
-- مدیریتی) تیکت خصوصی را می‌بینند.
CREATE TABLE IF NOT EXISTS ticket_participants (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    ticket_id  UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role       VARCHAR(20) NOT NULL DEFAULT 'watcher', -- requester|assignee|recipient|watcher
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ticket_id, user_id),
    CONSTRAINT ck_participant_role CHECK (role IN ('requester','assignee','recipient','watcher'))
);
CREATE INDEX IF NOT EXISTS idx_ticket_participants_user ON ticket_participants(tenant_id, user_id);

-- ── تاریخچه‌ی رویدادها ────────────────────────────────────────────
-- هر تغییر وضعیت، ارجاع، تخصیص و تصمیم اینجا ثبت می‌شود و پاک نمی‌شود.
CREATE TABLE IF NOT EXISTS ticket_events (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    ticket_id  UUID NOT NULL REFERENCES tickets(id) ON DELETE CASCADE,
    actor_id   UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_admin_id UUID REFERENCES platform_admins(id) ON DELETE SET NULL,
    actor_kind VARCHAR(20) NOT NULL DEFAULT 'user',
    event_type VARCHAR(40) NOT NULL,  -- created|status_changed|assigned|referred|...
    from_value TEXT NOT NULL DEFAULT '',
    to_value   TEXT NOT NULL DEFAULT '',
    note       TEXT NOT NULL DEFAULT '',
    metadata   JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_ticket_events_ticket ON ticket_events(ticket_id, created_at);

-- ── ثبت ماژول در کاتالوگ فروش ─────────────────────────────────────
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
    ('TICKET','پشتیبانی و تیکت','تیکت مشتری، ارجاع بین کارشناسان، درخواست داخلی، SLA و گزارش عملکرد', 14, TRUE)
ON CONFLICT (code) DO UPDATE SET
    name = EXCLUDED.name, description = EXCLUDED.description, is_active = TRUE;

INSERT INTO module_features (module_code, feature_code, name, description, sort_order) VALUES
    ('TICKET','tkt.tickets',     'تیکت‌ها',            'ثبت، پاسخ و پیگیری تیکت', 1),
    ('TICKET','tkt.referral',    'ارجاع و تخصیص',      'ارجاع تیکت بین کارشناسان و واحدها', 2),
    ('TICKET','tkt.internal',    'درخواست داخلی',      'ثبت درخواست، شکایت و گزارش تخلف داخل شرکت', 3),
    ('TICKET','tkt.sla',         'SLA و زمان پاسخ',    'سیاست زمان پاسخ و حل، و هشدار نقض', 4),
    ('TICKET','tkt.reports',     'گزارش عملکرد',       'گزارش حجم، زمان پاسخ و عملکرد کارشناسان', 5),
    ('TICKET','tkt.settings',    'تنظیمات پشتیبانی',   'واحدها، دسته‌بندی‌ها و سیاست‌های SLA', 6)
ON CONFLICT (feature_code) DO NOTHING;

INSERT INTO module_prices (module_code, monthly_price, lifetime_price, annual_support_fee, is_core, is_purchasable)
VALUES ('TICKET', 0, 0, 0, FALSE, TRUE)
ON CONFLICT (module_code) DO UPDATE SET is_purchasable = TRUE, is_core = FALSE;

-- ── مجوزها ────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
    ('ticketing:ticket:read',    'TICKET', 'ticket',     'read',    'مشاهده تیکت‌ها'),
    ('ticketing:ticket:create',  'TICKET', 'ticket',     'create',  'ثبت تیکت جدید'),
    ('ticketing:ticket:reply',   'TICKET', 'ticket',     'reply',   'پاسخ به تیکت'),
    ('ticketing:ticket:assign',  'TICKET', 'ticket',     'assign',  'تخصیص و ارجاع تیکت'),
    ('ticketing:ticket:close',   'TICKET', 'ticket',     'close',   'حل و بستن تیکت'),
    ('ticketing:ticket:manage',  'TICKET', 'ticket',     'manage',  'مدیریت همه‌ی تیکت‌های شرکت'),
    ('ticketing:report:read',    'TICKET', 'report',     'read',    'مشاهده گزارش پشتیبانی'),
    ('ticketing:settings:read',  'TICKET', 'settings',   'read',    'مشاهده تنظیمات پشتیبانی'),
    ('ticketing:settings:update','TICKET', 'settings',   'update',  'تغییر واحدها، دسته‌ها و SLA')
ON CONFLICT (code) DO NOTHING;

-- نقش‌های سیستمی موجود این مجوزها را خودکار نمی‌گیرند (فقط مالک شرکت همه را
-- دارد). نقش «مدیر» را دستی مجهز می‌کنیم تا ماژول از روز اول قابل استفاده باشد.
-- نقش سیستمی با name شناخته می‌شود (جدول roles ستون code ندارد).
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
  FROM roles r
  CROSS JOIN permissions p
 WHERE r.tenant_id IS NULL
   AND r.is_system = TRUE
   AND r.name = 'admin'
   AND p.module_code = 'TICKET'
ON CONFLICT DO NOTHING;

-- نقش‌های دیگر (حسابدار، عضو، بیننده) مجوزهای پایه را می‌گیرند تا هر کارمند
-- بتواند درخواست ثبت کند، به همکار پیام دهد و پاسخ بخواند. قواعد سطح داده
-- (CanUserView) تضمین می‌کند که فقط تیکت‌های مرتبط با خودشان را می‌بینند.
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
  FROM roles r
  CROSS JOIN permissions p
 WHERE r.tenant_id IS NULL
   AND r.is_system = TRUE
   AND r.name IN ('accountant', 'member', 'viewer')
   AND p.code IN ('ticketing:ticket:read', 'ticketing:ticket:create', 'ticketing:ticket:reply')
ON CONFLICT DO NOTHING;

-- ── شرکت‌های موجود ماژول را می‌گیرند ──────────────────────────────
-- شرکت‌های جدید از طریق تریگر grant_core_modules_to_new_tenant خودکار
-- می‌گیرند (چون is_purchasable=TRUE است).
INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, note)
SELECT t.id, 'TICKET', 'lifetime', NOW(), NULL, TRUE, 'افزودن ماژول پشتیبانی و تیکت'
FROM tenants t
WHERE NOT EXISTS (
    SELECT 1 FROM tenant_subscriptions ts
    WHERE ts.tenant_id = t.id AND ts.module_code = 'TICKET' AND ts.is_active = TRUE
);

-- ── داده‌ی اولیه برای هر شرکت ─────────────────────────────────────
-- بدون یک واحد و چند دسته‌ی پیش‌فرض، کاربر در اولین ورود با فرم خالی
-- روبه‌رو می‌شود و نمی‌داند از کجا شروع کند.
INSERT INTO ticket_departments (tenant_id, code, name, description, sort_order)
SELECT t.id, 'support', 'پشتیبانی', 'واحد پیش‌فرض پاسخ‌گویی به تیکت‌ها', 1
FROM tenants t
ON CONFLICT (tenant_id, code) DO NOTHING;

INSERT INTO ticket_categories (tenant_id, code, name, department_id, sort_order)
SELECT d.tenant_id, c.code, c.name, d.id, c.sort_order
FROM ticket_departments d
CROSS JOIN (VALUES
    ('general',   'عمومی',            1),
    ('financial', 'مالی و حسابداری',  2),
    ('technical', 'فنی و نرم‌افزار',  3),
    ('complaint', 'شکایت و اعتراض',   4)
) AS c(code, name, sort_order)
WHERE d.code = 'support'
ON CONFLICT (tenant_id, code) DO NOTHING;

-- سیاست SLA پیش‌فرض بر اساس اولویت (بدون دسته)
INSERT INTO ticket_sla_policies (tenant_id, name, category_id, priority, first_response_mins, resolution_mins)
SELECT t.id, p.name, NULL, p.priority, p.frm, p.rm
FROM tenants t
CROSS JOIN (VALUES
    ('پاسخ فوری',  'urgent',  60,    240),
    ('پاسخ سریع',  'high',    240,   1440),
    ('پاسخ عادی',  'normal',  480,   2880),
    ('پاسخ کم‌فوریت','low',    1440,  10080)
) AS p(name, priority, frm, rm)
ON CONFLICT DO NOTHING;

-- ── داده‌ی اولیه برای شرکت‌های جدید ───────────────────────────────
-- سیدهای بالا فقط شرکت‌های موجود در لحظه‌ی مهاجرت را پوشش می‌دهند. بدون
-- این تریگر، هر شرکتی که بعداً ساخته شود ماژول پشتیبانی را با فرم خالی
-- می‌بیند: نه واحدی، نه دسته‌ای، نه SLA — و اولین تیکت هم ثبت نمی‌شود.
-- همان الگوی grant_core_modules_to_new_tenant در مهاجرت ۰۰۰۰۸۶.
CREATE OR REPLACE FUNCTION seed_ticketing_for_new_tenant()
RETURNS TRIGGER AS $$
DECLARE
    dept_id UUID;
BEGIN
    INSERT INTO ticket_departments (tenant_id, code, name, description, sort_order)
    VALUES (NEW.id, 'support', 'پشتیبانی', 'واحد پیش‌فرض پاسخ‌گویی به تیکت‌ها', 1)
    ON CONFLICT (tenant_id, code) DO NOTHING
    RETURNING id INTO dept_id;

    IF dept_id IS NULL THEN
        SELECT id INTO dept_id FROM ticket_departments
         WHERE tenant_id = NEW.id AND code = 'support';
    END IF;

    INSERT INTO ticket_categories (tenant_id, code, name, department_id, sort_order)
    SELECT NEW.id, c.code, c.name, dept_id, c.sort_order
    FROM (VALUES
        ('general',   'عمومی',           1),
        ('financial', 'مالی و حسابداری', 2),
        ('technical', 'فنی و نرم‌افزار', 3),
        ('complaint', 'شکایت و اعتراض',  4)
    ) AS c(code, name, sort_order)
    ON CONFLICT (tenant_id, code) DO NOTHING;

    INSERT INTO ticket_sla_policies (tenant_id, name, category_id, priority, first_response_mins, resolution_mins)
    SELECT NEW.id, p.name, NULL, p.priority, p.frm, p.rm
    FROM (VALUES
        ('پاسخ فوری',     'urgent', 60,   240),
        ('پاسخ سریع',     'high',   240,  1440),
        ('پاسخ عادی',     'normal', 480,  2880),
        ('پاسخ کم‌فوریت', 'low',    1440, 10080)
    ) AS p(name, priority, frm, rm)
    ON CONFLICT DO NOTHING;

    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_seed_ticketing ON tenants;
CREATE TRIGGER trg_seed_ticketing
    AFTER INSERT ON tenants
    FOR EACH ROW EXECUTE FUNCTION seed_ticketing_for_new_tenant();

COMMENT ON FUNCTION seed_ticketing_for_new_tenant() IS
    'شرکت جدید با یک واحد پشتیبانی، چهار دسته و چهار سیاست SLA شروع می‌کند';

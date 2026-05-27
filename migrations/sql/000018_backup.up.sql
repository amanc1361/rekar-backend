-- ─────────────────────────────────────────────────────────────────
-- 000018: Tenant backup / restore
-- ─────────────────────────────────────────────────────────────────

-- وضعیت backup
DO $$ BEGIN
    CREATE TYPE backup_status AS ENUM (
        'pending',
        'running',
        'completed',
        'failed'
    );
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

-- فرمت backup
DO $$ BEGIN
    CREATE TYPE backup_format AS ENUM ('json', 'sql');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

-- ──── Backups
CREATE TABLE IF NOT EXISTS tenant_backups (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    format             backup_format NOT NULL,
    status             backup_status NOT NULL DEFAULT 'pending',
    file_path          TEXT,
    file_size_bytes    BIGINT,
    sha256             TEXT,
    is_scheduled       BOOLEAN NOT NULL DEFAULT FALSE,
    table_counts       JSONB,
    error_message      TEXT,
    email_sent_to      TEXT,
    email_sent_at      TIMESTAMPTZ,
    created_by         UUID REFERENCES users(id),
    started_at         TIMESTAMPTZ,
    completed_at       TIMESTAMPTZ,
    expires_at         TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_tenant_backups_tenant ON tenant_backups(tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tenant_backups_status ON tenant_backups(status);

-- ──── Schedules
DO $$ BEGIN
    CREATE TYPE backup_frequency AS ENUM ('daily', 'weekly', 'monthly');
EXCEPTION WHEN duplicate_object THEN NULL; END $$;

CREATE TABLE IF NOT EXISTS tenant_backup_schedules (
    tenant_id         UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    is_active         BOOLEAN NOT NULL DEFAULT FALSE,
    frequency         backup_frequency NOT NULL DEFAULT 'weekly',
    format            backup_format NOT NULL DEFAULT 'json',
    retention_count   INT NOT NULL DEFAULT 5,
    email_to          TEXT,
    run_hour          INT NOT NULL DEFAULT 3,
    last_run_at       TIMESTAMPTZ,
    next_run_at       TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_backup_schedules_next_run
    ON tenant_backup_schedules(next_run_at)
    WHERE is_active = TRUE;

-- ──── Module + Permissions
INSERT INTO modules (code, name, description, sort_order, is_active) VALUES
  ('BACKUP', 'پشتیبان‌گیری', 'تهیه، بازیابی و زمان‌بندی پشتیبان شرکت', 10, TRUE)
ON CONFLICT (code) DO UPDATE SET
  name = EXCLUDED.name,
  description = EXCLUDED.description,
  sort_order = EXCLUDED.sort_order,
  is_active = EXCLUDED.is_active;

INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('backup:read',            'BACKUP', 'backup',   'read',     'مشاهده پشتیبان‌ها'),
  ('backup:create',          'BACKUP', 'backup',   'create',   'تهیه پشتیبان جدید'),
  ('backup:download',        'BACKUP', 'backup',   'download', 'دانلود فایل پشتیبان'),
  ('backup:delete',          'BACKUP', 'backup',   'delete',   'حذف فایل پشتیبان'),
  ('backup:schedule:read',   'BACKUP', 'schedule', 'read',     'مشاهده زمان‌بندی پشتیبان'),
  ('backup:schedule:update', 'BACKUP', 'schedule', 'update',   'تنظیم زمان‌بندی پشتیبان'),
  ('backup:restore',         'BACKUP', 'backup',   'restore',  'بازیابی پشتیبان به تنانت جدید')
ON CONFLICT (code) DO NOTHING;

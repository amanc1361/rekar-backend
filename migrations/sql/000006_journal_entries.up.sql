BEGIN;

-- ── سال‌های مالی (fiscal years) ─────────────────────────────────
-- اگر در migration های قبلی نبوده، اینجا می‌سازیم
-- ساختار ساده: هر شرکت چندین سال مالی دارد، یکی فعال است
CREATE TABLE IF NOT EXISTS fiscal_years (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name            VARCHAR(50) NOT NULL,        -- '۱۴۰۲'، 'سال مالی ۱۴۰۲'
    start_date      DATE NOT NULL,
    end_date        DATE NOT NULL,
    status          VARCHAR(20) NOT NULL DEFAULT 'open',  -- open | closing | closed | archived
    closed_at       TIMESTAMPTZ,
    closed_by       UUID REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, name),
    CHECK (start_date < end_date),
    CHECK (status IN ('open', 'closing', 'closed', 'archived'))
);
CREATE INDEX IF NOT EXISTS idx_fiscal_years_tenant ON fiscal_years(tenant_id);
CREATE INDEX IF NOT EXISTS idx_fiscal_years_active ON fiscal_years(tenant_id) WHERE status = 'open';

-- ── سرسند (journal entries) ─────────────────────────────────────
-- هر سند مجموعه‌ای از ردیف‌های موازنه (debit = credit)
-- چرخه: draft → temp → final (یک‌طرفه)
-- final شدن: شماره روزنامه تخصیص داده می‌شود، lock می‌شود
CREATE TYPE journal_status_enum AS ENUM ('draft', 'temp', 'final', 'voided');

CREATE TYPE journal_source_enum AS ENUM (
    'manual',      -- ثبت دستی
    'auto',        -- از قالب اتومات (پرداخت حقوق، استهلاک، ...)
    'aggregated',  -- ادغام چند سند (روزانه/هفتگی/ماهانه)
    'copy',        -- کپی از سند موجود
    'reversal',    -- معکوس کردن سند قطعی
    'closing',     -- اختتامیه سال
    'opening',     -- افتتاحیه سال
    'event'        -- از Posting Rules در ماژول‌های دیگر (فاز ۴)
);

CREATE TABLE journal_entries (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id     UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE RESTRICT,
    -- شماره‌گذاری
    document_number    INT NOT NULL,                    -- gap-free per fiscal year, ترتیب ساخت
    journal_number     INT,                             -- gap-free، فقط بعد از final
    reference_number   VARCHAR(50),                     -- شماره عطف (اختیاری)
    -- محتوا
    entry_date         DATE NOT NULL,
    description        TEXT NOT NULL,
    status             journal_status_enum NOT NULL DEFAULT 'draft',
    source             journal_source_enum NOT NULL DEFAULT 'manual',
    source_ref         UUID,                            -- اگر source=copy، id سند اصلی
    -- مجموع‌ها (cached برای سرعت در گزارش)
    total_debit        NUMERIC(28, 4) NOT NULL DEFAULT 0,
    total_credit       NUMERIC(28, 4) NOT NULL DEFAULT 0,
    -- audit
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by         UUID NOT NULL REFERENCES users(id),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by         UUID REFERENCES users(id),
    posted_at          TIMESTAMPTZ,                      -- زمان final
    posted_by          UUID REFERENCES users(id),
    voided_at          TIMESTAMPTZ,
    voided_by          UUID REFERENCES users(id),
    void_reason        TEXT,
    locked             BOOLEAN NOT NULL DEFAULT FALSE,   -- بعد از final = TRUE
    metadata           JSONB NOT NULL DEFAULT '{}',
    UNIQUE(tenant_id, fiscal_year_id, document_number),
    UNIQUE(tenant_id, fiscal_year_id, journal_number),  -- اجازه‌ی NULL تکراری
    CHECK (total_debit >= 0 AND total_credit >= 0),
    -- موازنه را در use-case چک می‌کنیم چون قبل از POST هم می‌توان draft داشت
    CHECK (
        status != 'final' OR (total_debit = total_credit AND total_debit > 0)
    ),
    CHECK (status != 'final' OR journal_number IS NOT NULL)
);
CREATE INDEX idx_entries_tenant_year ON journal_entries(tenant_id, fiscal_year_id);
CREATE INDEX idx_entries_date ON journal_entries(tenant_id, fiscal_year_id, entry_date);
CREATE INDEX idx_entries_status ON journal_entries(tenant_id, status);
CREATE INDEX idx_entries_doc_num ON journal_entries(tenant_id, fiscal_year_id, document_number);
CREATE INDEX idx_entries_journal_num ON journal_entries(tenant_id, fiscal_year_id, journal_number) WHERE journal_number IS NOT NULL;
CREATE INDEX idx_entries_source_ref ON journal_entries(source_ref) WHERE source_ref IS NOT NULL;

-- ── ردیف‌های سند ────────────────────────────────────────────────
CREATE TABLE journal_lines (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entry_id        UUID NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    line_no         INT NOT NULL,                    -- ترتیب نمایش (1, 2, 3, ...)
    account_id      UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    description     TEXT,
    -- مبلغ ارز پایه (تومان/ریال) — همیشه پر است، موازنه روی این چک می‌شود
    debit           NUMERIC(28, 4) NOT NULL DEFAULT 0 CHECK (debit >= 0),
    credit          NUMERIC(28, 4) NOT NULL DEFAULT 0 CHECK (credit >= 0),
    -- ارز خارجی (اختیاری)
    currency_code   VARCHAR(3) REFERENCES currencies(code),  -- اگر NULL، یعنی ارز پایه
    fc_amount       NUMERIC(28, 4),                  -- مبلغ ارز خارجی
    exchange_rate   NUMERIC(28, 8),                  -- نرخ تبدیل به پایه
    -- audit
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(entry_id, line_no),
    CHECK (
        -- نمی‌تواند هم بدهکار هم بستانکار باشد
        (debit > 0 AND credit = 0) OR (debit = 0 AND credit > 0)
    ),
    CHECK (
        -- اگر ارز خارجی، باید نرخ و مبلغ هر دو پر باشند
        (currency_code IS NULL AND fc_amount IS NULL AND exchange_rate IS NULL) OR
        (currency_code IS NOT NULL AND fc_amount IS NOT NULL AND exchange_rate IS NOT NULL)
    )
);
CREATE INDEX idx_lines_entry ON journal_lines(entry_id);
CREATE INDEX idx_lines_account ON journal_lines(account_id);

-- ── ابعاد تفصیلی روی ردیف ──────────────────────────────────────
-- هر ردیف می‌تواند 0، 1، 2، ... بُعد داشته باشد
-- مثال: ردیف فروش با (مشتری=علی، مرکز هزینه=تهران، پروژه=A)
CREATE TABLE journal_line_dimensions (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    line_id           UUID NOT NULL REFERENCES journal_lines(id) ON DELETE CASCADE,
    dimension_type_id UUID NOT NULL REFERENCES dimension_types(id) ON DELETE RESTRICT,
    floating_sub_id   UUID NOT NULL REFERENCES floating_subs(id) ON DELETE RESTRICT,
    UNIQUE(line_id, dimension_type_id)  -- یک نوع بُعد فقط یکبار در ردیف
);
CREATE INDEX idx_dims_line ON journal_line_dimensions(line_id);
CREATE INDEX idx_dims_sub ON journal_line_dimensions(floating_sub_id);

-- ── سکوئنس‌های شماره‌گذاری ─────────────────────────────────────
-- per (tenant, fiscal_year, type) — gap-free
-- استفاده: SELECT next_number FROM journal_sequences ... FOR UPDATE
-- سپس UPDATE next_number = next_number + 1
CREATE TYPE sequence_type_enum AS ENUM ('document', 'journal');

CREATE TABLE journal_sequences (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    fiscal_year_id  UUID NOT NULL REFERENCES fiscal_years(id) ON DELETE CASCADE,
    sequence_type   sequence_type_enum NOT NULL,
    next_number     INT NOT NULL DEFAULT 1 CHECK (next_number >= 1),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, fiscal_year_id, sequence_type)
);

-- ── ادغام اسناد (aggregation references) ────────────────────────
-- وقتی چند سند در یک سند ادغامی خلاصه می‌شوند
CREATE TABLE journal_aggregations (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    aggregate_entry_id  UUID NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    source_entry_id     UUID NOT NULL REFERENCES journal_entries(id) ON DELETE RESTRICT,
    period_type         VARCHAR(20) NOT NULL,  -- 'daily' | 'weekly' | 'monthly'
    period_key          VARCHAR(20) NOT NULL,  -- '1402-12-10' یا '1402-W50' یا '1402-12'
    UNIQUE(aggregate_entry_id, source_entry_id),
    CHECK (period_type IN ('daily', 'weekly', 'monthly'))
);
CREATE INDEX idx_aggregations_source ON journal_aggregations(source_entry_id);
CREATE INDEX idx_aggregations_aggregate ON journal_aggregations(aggregate_entry_id);

-- ── قالب‌های سند (entry templates) ──────────────────────────────
-- قالب‌های آماده‌ی سند برای استفاده‌ی تکراری
CREATE TABLE entry_templates (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name            VARCHAR(255) NOT NULL,    -- 'پرداخت حقوق ماهانه'
    description     TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    -- ساختار قالب: ردیف‌ها به صورت JSON با placeholder ها
    -- [{"account_code":"5111","side":"debit","amount":"{salary}","description":"حقوق {month}"},...]
    template_data   JSONB NOT NULL,
    -- متغیرهای ورودی: [{"key":"salary","label":"مبلغ","type":"number"},...]
    variables       JSONB NOT NULL DEFAULT '[]',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by      UUID NOT NULL REFERENCES users(id),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(tenant_id, name)
);
CREATE INDEX idx_templates_tenant ON entry_templates(tenant_id) WHERE is_active = true;

-- ── اسناد دوره‌ای (recurring entries) ──────────────────────────
-- اسناد خودکار در روزهای مشخص (مثل استهلاک ماهانه، اجاره)
CREATE TABLE recurring_entries (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    template_id     UUID NOT NULL REFERENCES entry_templates(id) ON DELETE CASCADE,
    name            VARCHAR(255) NOT NULL,
    frequency       VARCHAR(20) NOT NULL,    -- 'daily' | 'weekly' | 'monthly' | 'yearly'
    day_of_month    INT,                      -- اگر monthly: کدام روز ماه
    day_of_week     INT,                      -- اگر weekly: کدام روز هفته (0-6)
    start_date      DATE NOT NULL,
    end_date        DATE,                     -- اختیاری
    last_run_date   DATE,
    next_run_date   DATE,
    is_active       BOOLEAN NOT NULL DEFAULT TRUE,
    -- مقادیر متغیرها برای اجرای خودکار
    variable_values JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_by      UUID NOT NULL REFERENCES users(id),
    CHECK (frequency IN ('daily', 'weekly', 'monthly', 'yearly'))
);
CREATE INDEX idx_recurring_active ON recurring_entries(tenant_id) WHERE is_active = true;
CREATE INDEX idx_recurring_next ON recurring_entries(next_run_date) WHERE is_active = true;

COMMIT;

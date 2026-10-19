-- 000139_treasury_reconciliation
--
-- تطبیق بانکی: هر تطبیق برای یک حساب بانکی و یک دوره؛ ردیف‌های صورتحساب بانک (دستی یا Import) با ردیف‌های
-- دفتر حسابداریِ تفصیلی همان حساب (منبع حقیقت گردش بانک) یک‌به‌یک تطبیق می‌شوند. تطبیق سند حسابداری نمی‌سازد.
CREATE TABLE treasury_reconciliations (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    cash_account_id   UUID NOT NULL REFERENCES cash_accounts(id),
    period_from       DATE NOT NULL,
    period_to         DATE NOT NULL,
    statement_opening NUMERIC(20, 2),
    statement_closing NUMERIC(20, 2),
    status            VARCHAR(10) NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'finalized', 'cancelled')),
    notes             TEXT,
    summary           JSONB,              -- خلاصه‌ی ثابت‌شده هنگام نهایی‌سازی
    version           INT NOT NULL DEFAULT 1,
    created_by        UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finalized_by      UUID,
    finalized_at      TIMESTAMPTZ,
    cancelled_by      UUID,
    cancelled_at      TIMESTAMPTZ,
    CONSTRAINT treasury_reconciliations_period CHECK (period_to >= period_from)
);
CREATE INDEX idx_treasury_reconciliations_account ON treasury_reconciliations (tenant_id, cash_account_id, period_from);

CREATE TABLE treasury_statement_lines (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    reconciliation_id UUID NOT NULL REFERENCES treasury_reconciliations(id),
    line_no           INT NOT NULL,
    txn_date          DATE NOT NULL,
    direction         VARCHAR(3) NOT NULL CHECK (direction IN ('in', 'out')),
    amount            NUMERIC(20, 2) NOT NULL CHECK (amount > 0),
    description       TEXT,
    reference         VARCHAR(100),   -- شماره‌ی پیگیری
    bank_txn_id       VARCHAR(100),   -- شناسه‌ی تراکنش بانک
    balance           NUMERIC(20, 2), -- مانده‌ی صورتحساب پس از تراکنش
    source            VARCHAR(30) NOT NULL DEFAULT 'manual', -- manual یا کلید آداپتور Import
    status            VARCHAR(12) NOT NULL DEFAULT 'unmatched' CHECK (status IN ('unmatched', 'suggested', 'matched', 'discrepancy')),
    journal_line_id   UUID REFERENCES journal_lines(id),
    match_note        TEXT,
    matched_by        UUID,
    matched_at        TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT treasury_statement_lines_no UNIQUE (reconciliation_id, line_no),
    CONSTRAINT treasury_statement_lines_match CHECK ((status = 'unmatched') = (journal_line_id IS NULL))
);
CREATE UNIQUE INDEX treasury_statement_lines_journal_unique ON treasury_statement_lines (reconciliation_id, journal_line_id) WHERE journal_line_id IS NOT NULL;
CREATE UNIQUE INDEX treasury_statement_lines_txn_unique ON treasury_statement_lines (reconciliation_id, bank_txn_id) WHERE bank_txn_id IS NOT NULL;
CREATE INDEX idx_treasury_statement_lines_rec ON treasury_statement_lines (reconciliation_id, txn_date);

CREATE TABLE treasury_reconciliation_events (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reconciliation_id UUID NOT NULL REFERENCES treasury_reconciliations(id),
    event             VARCHAR(20) NOT NULL,
    note              TEXT,
    user_id           UUID,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_treasury_reconciliation_events ON treasury_reconciliation_events (reconciliation_id, created_at);

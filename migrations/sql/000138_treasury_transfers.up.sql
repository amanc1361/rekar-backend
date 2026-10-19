-- 000138_treasury_transfers
-- انتقال وجه داخلی: یک عملیات واحد بین دو حساب نقدی همان شرکت (نه قبض دریافت + قبض پرداخت)، با کارمزد اختیاری.
CREATE TABLE treasury_transfers (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    transfer_number    BIGINT NOT NULL,
    transfer_date      DATE NOT NULL,
    source_account_id  UUID NOT NULL REFERENCES cash_accounts(id),
    dest_account_id    UUID NOT NULL REFERENCES cash_accounts(id),
    amount             NUMERIC(20, 2) NOT NULL CHECK (amount > 0),
    fee                NUMERIC(20, 2) NOT NULL DEFAULT 0 CHECK (fee >= 0),
    reference          VARCHAR(100),
    description        TEXT,
    status             VARCHAR(10) NOT NULL DEFAULT 'posted' CHECK (status IN ('posted', 'cancelled')),
    journal_voucher_id UUID,
    client_request_id  UUID,
    created_by         UUID,
    cancelled_by       UUID,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    cancelled_at       TIMESTAMPTZ,
    cancel_reason      TEXT,
    CONSTRAINT treasury_transfers_distinct CHECK (source_account_id <> dest_account_id),
    CONSTRAINT treasury_transfers_number_unique UNIQUE (tenant_id, transfer_number),
    CONSTRAINT treasury_transfers_request_unique UNIQUE (tenant_id, client_request_id)
);
CREATE INDEX idx_treasury_transfers_date ON treasury_transfers (tenant_id, transfer_date DESC);
CREATE INDEX idx_treasury_transfers_src ON treasury_transfers (source_account_id);
CREATE INDEX idx_treasury_transfers_dest ON treasury_transfers (dest_account_id);
-- گزارش چک‌های برگشتی و تاریخ وصول (رویداد ← چک)
CREATE INDEX idx_treasury_cheque_events_status ON treasury_cheque_events (tenant_id, to_status, event_date);

-- ════════════════════════════════════════════════════════════════════
-- Migration 000009: Inventory accounting integration
-- ════════════════════════════════════════════════════════════════════
-- Adds:
--   1. inventory_settings — default ledger accounts per tenant
--      (fallback when product doesn't have explicit accounts)
--   2. document_account_overrides — per-document counterparty account
--      (e.g. for receipt: choose A/P account, for issue: choose A/R or cash)

-- ── Inventory Settings ─────────────────────────────────────────────

CREATE TABLE IF NOT EXISTS inventory_settings (
    tenant_id                   UUID PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    -- Default ledger accounts (fallback if product has no specific account)
    default_inventory_account_id UUID REFERENCES ledger_accounts(id),  -- موجودی کالا (دارایی)
    default_cogs_account_id      UUID REFERENCES ledger_accounts(id),  -- قیمت تمام‌شده کالای فروش‌رفته (هزینه)
    default_revenue_account_id   UUID REFERENCES ledger_accounts(id),  -- درآمد فروش
    -- Counterparty defaults
    default_purchase_payable_account_id  UUID REFERENCES ledger_accounts(id), -- حساب‌های پرداختنی (تأمین‌کنندگان)
    default_sales_receivable_account_id  UUID REFERENCES ledger_accounts(id), -- حساب‌های دریافتنی (مشتریان)
    default_cash_account_id              UUID REFERENCES ledger_accounts(id), -- صندوق/بانک
    -- Adjustment accounts
    default_inventory_gain_account_id   UUID REFERENCES ledger_accounts(id),  -- مازاد انبارگردانی (درآمد)
    default_inventory_loss_account_id   UUID REFERENCES ledger_accounts(id),  -- کسری انبارگردانی (هزینه)
    -- Behavior settings
    auto_post_journal       BOOLEAN NOT NULL DEFAULT TRUE,    -- خودکار سند مالی final ثبت شود
    require_counterparty    BOOLEAN NOT NULL DEFAULT FALSE,   -- counterparty اجباری برای receipt/issue
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ── Per-document counterparty account ──────────────────────────────

-- اضافه کردن ستون برای override کردن طرف‌حساب در سند خاص
ALTER TABLE inventory_documents
    ADD COLUMN IF NOT EXISTS counterparty_account_id UUID REFERENCES ledger_accounts(id);

-- ── Posting tracking ────────────────────────────────────────────────

-- اضافه کردن ستون برای ردیابی سند معکوس (هنگام void)
ALTER TABLE inventory_documents
    ADD COLUMN IF NOT EXISTS reversal_journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_inv_docs_journal ON inventory_documents(journal_entry_id);
CREATE INDEX IF NOT EXISTS idx_inv_docs_reversal_journal ON inventory_documents(reversal_journal_entry_id);

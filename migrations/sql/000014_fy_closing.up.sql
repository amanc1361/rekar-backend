-- ════════════════════════════════════════════════════════════════════
-- Migration 000014: Fiscal Year Closing Workflow
-- — اتصال سال مالی به سندهای بستن و سود و زیان و افتتاحیه
-- — هر سال مالی می‌تونه چهار سند سیستمی داشته باشه:
--   1. closing_revenue_expense_entry_id — انتقال درآمد/هزینه به سود و زیان جاری
--   2. closing_profit_loss_entry_id — انتقال سود/زیان جاری به سود انباشته
--   3. closing_balance_sheet_entry_id — اختتامیه (بستن مانده‌های ترازنامه)
--   4. opening_entry_id — افتتاحیه‌ی سال بعد
-- ════════════════════════════════════════════════════════════════════

ALTER TABLE fiscal_years
  ADD COLUMN IF NOT EXISTS closing_revenue_expense_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS closing_profit_loss_entry_id     UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS closing_balance_sheet_entry_id   UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS opening_entry_id                 UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
  ADD COLUMN IF NOT EXISTS retained_earnings_account_id     UUID REFERENCES ledger_accounts(id),
  ADD COLUMN IF NOT EXISTS current_profit_loss_account_id   UUID REFERENCES ledger_accounts(id),
  ADD COLUMN IF NOT EXISTS opening_balance_account_id       UUID REFERENCES ledger_accounts(id),
  ADD COLUMN IF NOT EXISTS closing_balance_account_id       UUID REFERENCES ledger_accounts(id),
  -- پیش‌نیازهای بستن — وقتی این flag ها true بشن، سال آماده بستن نهایی است
  ADD COLUMN IF NOT EXISTS revenue_expense_closed_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS profit_loss_transferred_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS balance_sheet_closed_at TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS opening_entry_created_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_fy_closing_entries ON fiscal_years(closing_revenue_expense_entry_id);
CREATE INDEX IF NOT EXISTS idx_fy_opening_entry ON fiscal_years(opening_entry_id);

-- ──────────────────────────────────────────────────────────────────
-- اضافه کردن permissions جدید برای closing workflow
-- ──────────────────────────────────────────────────────────────────
INSERT INTO permissions (code, module_code, resource, action, description) VALUES
  ('acc:fiscal_year:close_re',          'ACC', 'fiscal_year', 'close_re',     'بستن حساب‌های درآمد و هزینه'),
  ('acc:fiscal_year:transfer_pl',       'ACC', 'fiscal_year', 'transfer_pl',  'انتقال سود/زیان به سود انباشته'),
  ('acc:fiscal_year:close_bs',          'ACC', 'fiscal_year', 'close_bs',     'صدور سند اختتامیه'),
  ('acc:fiscal_year:open_next',         'ACC', 'fiscal_year', 'open_next',    'صدور سند افتتاحیه سال بعد')
ON CONFLICT (code) DO NOTHING;

-- اعطا به admin
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id
FROM roles r CROSS JOIN permissions p
WHERE r.is_system = TRUE AND r.name = 'admin'
  AND p.code IN (
    'acc:fiscal_year:close_re',
    'acc:fiscal_year:transfer_pl',
    'acc:fiscal_year:close_bs',
    'acc:fiscal_year:open_next'
  )
ON CONFLICT DO NOTHING;

-- ──────────────────────────────────────────────────────────────────
-- اضافه کردن default accounts برای closing workflow
-- این accounts باید در seed_default_accounts قبلاً ایجاد شده باشن
-- اینجا فقط حساب‌های جدید مورد نیاز رو اگر نباشن می‌سازیم
-- ──────────────────────────────────────────────────────────────────

-- این حساب‌ها به‌صورت per-tenant از طریق use case ساخته می‌شوند
-- در seed_default_accounts اگه نبود، use case برای closing درست می‌کنه

-- Note: کد رفرنس برای حساب‌های مورد نیاز:
-- 3-3-01: سود (زیان) جاری          — Current Profit/Loss     [equity]
-- 3-4-01: سود (زیان) انباشته       — Retained Earnings       [equity]
-- 9-1-01: حساب اختتامیه           — Closing Account          [equity]
-- 9-2-01: حساب افتتاحیه           — Opening Account          [equity]

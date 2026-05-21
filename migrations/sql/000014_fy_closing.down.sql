ALTER TABLE fiscal_years
  DROP COLUMN IF EXISTS closing_revenue_expense_entry_id,
  DROP COLUMN IF EXISTS closing_profit_loss_entry_id,
  DROP COLUMN IF EXISTS closing_balance_sheet_entry_id,
  DROP COLUMN IF EXISTS opening_entry_id,
  DROP COLUMN IF EXISTS retained_earnings_account_id,
  DROP COLUMN IF EXISTS current_profit_loss_account_id,
  DROP COLUMN IF EXISTS opening_balance_account_id,
  DROP COLUMN IF EXISTS closing_balance_account_id,
  DROP COLUMN IF EXISTS revenue_expense_closed_at,
  DROP COLUMN IF EXISTS profit_loss_transferred_at,
  DROP COLUMN IF EXISTS balance_sheet_closed_at,
  DROP COLUMN IF EXISTS opening_entry_created_at;
DELETE FROM permissions WHERE code IN (
  'acc:fiscal_year:close_re',
  'acc:fiscal_year:transfer_pl',
  'acc:fiscal_year:close_bs',
  'acc:fiscal_year:open_next'
);

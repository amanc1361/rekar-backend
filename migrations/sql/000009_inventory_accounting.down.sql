ALTER TABLE inventory_documents DROP COLUMN IF EXISTS reversal_journal_entry_id;
ALTER TABLE inventory_documents DROP COLUMN IF EXISTS counterparty_account_id;
DROP TABLE IF EXISTS inventory_settings CASCADE;

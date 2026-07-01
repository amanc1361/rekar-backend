DROP INDEX IF EXISTS idx_journal_entries_import_batch;
ALTER TABLE journal_entries DROP COLUMN IF EXISTS import_batch_id;

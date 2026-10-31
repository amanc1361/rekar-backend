DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM journal_entries WHERE merged_into_entry_id IS NOT NULL) THEN
  RAISE EXCEPTION 'Undo active journal aggregations before downgrading';
 END IF;
END $$;
DROP INDEX uq_journal_document_merged_reservation;
DROP INDEX uq_journal_source_merged_reservation;
DROP INDEX idx_journal_merged_into;
ALTER TABLE journal_entries DROP COLUMN aggregation_reversed_at, DROP COLUMN merged_into_entry_id;

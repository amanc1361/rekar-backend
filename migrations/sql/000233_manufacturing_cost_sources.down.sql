DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM production_order_costs WHERE source_journal_line_id IS NOT NULL OR request_key IS NOT NULL) THEN
  RAISE EXCEPTION 'Cost allocation references exist; retain schema when rolling back application';
 END IF;
END $$;
ALTER TABLE production_order_costs DROP COLUMN source_journal_line_id,DROP COLUMN request_key;

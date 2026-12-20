DO $$ BEGIN IF EXISTS(SELECT 1 FROM inventory_transaction_line_serials WHERE reactivated)THEN RAISE EXCEPTION 'Serial reactivation history must be preserved';END IF;END $$;
ALTER TABLE inventory_transaction_line_serials DROP COLUMN reactivated;

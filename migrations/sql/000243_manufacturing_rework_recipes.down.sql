DO $$ BEGIN IF EXISTS(SELECT 1 FROM bills_of_materials WHERE purpose='rework')THEN RAISE EXCEPTION 'Rework recipe history exists; retain schema';END IF;END $$;
ALTER TABLE bills_of_materials DROP COLUMN purpose;

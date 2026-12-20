-- PostgreSQL cannot safely remove enum labels that may be referenced by history.
-- Application rollback retains these additive values. No rows/types are recreated.
DO $$ BEGIN NULL; END $$;

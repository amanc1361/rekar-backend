DO $$ BEGIN IF EXISTS(SELECT 1 FROM production_order_costs WHERE calculation_basis<>'amount'OR work_label<>'')THEN RAISE EXCEPTION 'Cost calculation history exists; retain schema';END IF;END $$;
ALTER TABLE production_order_costs DROP CONSTRAINT production_cost_basis_valid,DROP COLUMN calculation_basis,DROP COLUMN basis_quantity,DROP COLUMN unit_rate,DROP COLUMN work_label;

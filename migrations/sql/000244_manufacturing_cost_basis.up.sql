ALTER TABLE production_order_costs
 ADD COLUMN calculation_basis text NOT NULL DEFAULT 'amount'CHECK(calculation_basis IN('amount','hours','units')),
 ADD COLUMN basis_quantity numeric(18,4)NOT NULL DEFAULT 0,
 ADD COLUMN unit_rate numeric(20,4)NOT NULL DEFAULT 0,
 ADD COLUMN work_label varchar(200)NOT NULL DEFAULT '',
 ADD CONSTRAINT production_cost_basis_valid CHECK((calculation_basis='amount'AND basis_quantity=0 AND unit_rate=0)OR(calculation_basis IN('hours','units')AND basis_quantity>0 AND unit_rate>0 AND amount=round(basis_quantity*unit_rate,2)));

-- A referenced cost is allocated to production, not posted a second time.
ALTER TABLE production_order_costs
 ADD COLUMN source_journal_line_id uuid REFERENCES journal_lines(id),
 ADD COLUMN request_key text;
CREATE UNIQUE INDEX production_cost_request_key_idx
 ON production_order_costs(tenant_id,production_order_id,request_key) WHERE request_key IS NOT NULL;
CREATE INDEX production_cost_source_line_idx ON production_order_costs(source_journal_line_id) WHERE source_journal_line_id IS NOT NULL;

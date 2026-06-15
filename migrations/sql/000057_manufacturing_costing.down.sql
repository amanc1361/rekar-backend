DROP TABLE IF EXISTS manufacturing_settings;
DROP TABLE IF EXISTS production_order_costs;
DROP TYPE IF EXISTS prod_cost_type;
ALTER TABLE production_orders
  DROP COLUMN IF EXISTS cost_alloc_method,
  DROP COLUMN IF EXISTS scrap_method,
  DROP COLUMN IF EXISTS overhead_cost,
  DROP COLUMN IF EXISTS labor_cost,
  DROP COLUMN IF EXISTS total_cost;
DROP TYPE IF EXISTS cost_alloc_method;
DROP TYPE IF EXISTS scrap_cost_method;

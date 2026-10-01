-- 000111_inventory_cost_center
--
-- مرکز هزینه در سند انبار (مثلاً «حواله مصرف» تفصیلی مرکز هزینه می‌خواهد).
-- مثل طرف مقابل و پروژه: پرچم روی نوع عملیات، و منبع نگاشت از تفصیلی خود مرکز.
-- مقدار تازه‌ی enum در migration جدا، چون تا commit نشده قابل استفاده نیست.
ALTER TYPE inv_value_source ADD VALUE IF NOT EXISTS 'COST_CENTER_ACCOUNTING_DETAIL';
ALTER TABLE inventory_transaction_types ADD COLUMN requires_cost_center BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE inventory_transactions ADD COLUMN cost_center_id UUID REFERENCES cost_centers(id);

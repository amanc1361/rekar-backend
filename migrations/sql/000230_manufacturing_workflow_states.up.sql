-- Enum values need a committed migration before they can be used.
ALTER TYPE production_order_status ADD VALUE IF NOT EXISTS 'approved';
ALTER TYPE production_order_status ADD VALUE IF NOT EXISTS 'released';
ALTER TYPE production_order_status ADD VALUE IF NOT EXISTS 'on_hold';
ALTER TYPE production_order_status ADD VALUE IF NOT EXISTS 'closed';

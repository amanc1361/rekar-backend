-- ════════════════════════════════════════════════════════════════════
-- Migration 000029 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP TABLE IF EXISTS dimension_budgets;
DROP TABLE IF EXISTS cost_center_details;
DROP TABLE IF EXISTS project_details;

DROP INDEX IF EXISTS idx_floating_subs_path;
DROP INDEX IF EXISTS idx_floating_subs_parent;

ALTER TABLE floating_subs
  DROP COLUMN IF EXISTS path,
  DROP COLUMN IF EXISTS level,
  DROP COLUMN IF EXISTS parent_id;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'acc:cost_center:manage', 'acc:project:manage',
    'acc:dimension_budget:read', 'acc:dimension_budget:manage',
    'acc:report:by_dimension'
  )
);
DELETE FROM permissions WHERE code IN (
  'acc:cost_center:manage', 'acc:project:manage',
  'acc:dimension_budget:read', 'acc:dimension_budget:manage',
  'acc:report:by_dimension'
);

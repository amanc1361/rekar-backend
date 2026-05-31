-- ════════════════════════════════════════════════════════════════════
-- Migration 000030 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP TABLE IF EXISTS adjustment_schedules;
DROP TABLE IF EXISTS adjusting_entries;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'acc:adjusting:read', 'acc:adjusting:manage', 'acc:adjusting:execute'
  )
);
DELETE FROM permissions WHERE code IN (
  'acc:adjusting:read', 'acc:adjusting:manage', 'acc:adjusting:execute'
);

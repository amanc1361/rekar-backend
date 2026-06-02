-- ════════════════════════════════════════════════════════════════════
-- Migration 000035 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP TABLE IF EXISTS notification_preferences;
DROP TABLE IF EXISTS alert_rules;
DROP TABLE IF EXISTS notification_reads;
DROP TABLE IF EXISTS notifications;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'notif:read', 'notif:manage',
    'notif:rule:read', 'notif:rule:manage', 'notif:run'
  )
);
DELETE FROM permissions WHERE code IN (
  'notif:read', 'notif:manage',
  'notif:rule:read', 'notif:rule:manage', 'notif:run'
);

DELETE FROM modules WHERE code = 'NOTIF';

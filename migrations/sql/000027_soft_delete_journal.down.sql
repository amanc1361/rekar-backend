-- ════════════════════════════════════════════════════════════════════
-- Migration 000027 DOWN: Remove soft delete columns
-- ════════════════════════════════════════════════════════════════════

ALTER TABLE tenant_settings DROP COLUMN IF EXISTS numbering_mode;

DROP INDEX IF EXISTS idx_je_active;
DROP INDEX IF EXISTS idx_je_deleted_at;

ALTER TABLE journal_entries
  DROP COLUMN IF EXISTS delete_reason,
  DROP COLUMN IF EXISTS deleted_by,
  DROP COLUMN IF EXISTS deleted_at;

DELETE FROM role_permissions WHERE permission_id IN (
  SELECT id FROM permissions WHERE code IN (
    'acc:journal:soft_delete',
    'acc:journal:restore',
    'acc:journal:list_deleted',
    'acc:journal:renumber'
  )
);

DELETE FROM permissions WHERE code IN (
  'acc:journal:soft_delete',
  'acc:journal:restore',
  'acc:journal:list_deleted',
  'acc:journal:renumber'
);

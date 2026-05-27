DELETE FROM permissions WHERE module_code = 'BACKUP';
DELETE FROM modules WHERE code = 'BACKUP';
DROP TABLE IF EXISTS tenant_backup_schedules;
DROP TYPE  IF EXISTS backup_frequency;
DROP TABLE IF EXISTS tenant_backups;
DROP TYPE  IF EXISTS backup_format;
DROP TYPE  IF EXISTS backup_status;

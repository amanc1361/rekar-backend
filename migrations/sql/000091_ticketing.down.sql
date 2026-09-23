-- 000091_ticketing (down)
-- ترتیب حذف برعکس کلیدهای خارجی است. permissions و tenant_subscriptions
-- به modules(code) وابسته‌اند، پس باید قبل از حذف ردیف ماژول پاک شوند
-- (همان اشتباهی که در مهاجرت ۸۹ رخ داد).

DROP TABLE IF EXISTS ticket_events CASCADE;
DROP TABLE IF EXISTS ticket_participants CASCADE;
DROP TABLE IF EXISTS ticket_attachments CASCADE;
DROP TABLE IF EXISTS ticket_messages CASCADE;
DROP TABLE IF EXISTS ticket_sequences CASCADE;
DROP TABLE IF EXISTS tickets CASCADE;
DROP TABLE IF EXISTS ticket_sla_policies CASCADE;
DROP TABLE IF EXISTS ticket_categories CASCADE;
DROP TABLE IF EXISTS ticket_department_members CASCADE;
DROP TABLE IF EXISTS ticket_departments CASCADE;

DELETE FROM role_permissions
 WHERE permission_id IN (SELECT id FROM permissions WHERE module_code = 'TICKET');
DELETE FROM user_permissions
 WHERE permission_id IN (SELECT id FROM permissions WHERE module_code = 'TICKET');
DELETE FROM permissions WHERE module_code = 'TICKET';

DELETE FROM tenant_module_overrides WHERE module_code = 'TICKET';
DELETE FROM tenant_subscriptions   WHERE module_code = 'TICKET';
DELETE FROM module_features        WHERE module_code = 'TICKET';
DELETE FROM module_prices          WHERE module_code = 'TICKET';
DELETE FROM module_dependencies    WHERE module_code = 'TICKET' OR requires = 'TICKET';
DELETE FROM modules                WHERE code = 'TICKET';

DROP TRIGGER IF EXISTS trg_seed_ticketing ON tenants;
DROP FUNCTION IF EXISTS seed_ticketing_for_new_tenant();

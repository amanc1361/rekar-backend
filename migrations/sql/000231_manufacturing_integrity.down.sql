-- Refuse destructive rollback after the new workflow has been used.
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM production_order_status_history)
 OR EXISTS (SELECT 1 FROM production_orders WHERE bom_snapshot IS NOT NULL
            OR status::text IN ('approved','released','on_hold','closed')) THEN
   RAISE EXCEPTION 'Manufacturing history exists; keep the additive schema and roll back application only';
 END IF;
END $$;
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code IN
 ('prd:cost:read','prd:cost:create','prd:cost:delete','prd:settings:update','prd:order:approve','prd:order:release','prd:order:complete','prd:order:close','prd:order:cancel','prd:order:hold'));
DELETE FROM user_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code IN
 ('prd:cost:read','prd:cost:create','prd:cost:delete','prd:settings:update','prd:order:approve','prd:order:release','prd:order:complete','prd:order:close','prd:order:cancel','prd:order:hold'));
DELETE FROM permissions WHERE code IN
 ('prd:cost:read','prd:cost:create','prd:cost:delete','prd:settings:update','prd:order:approve','prd:order:release','prd:order:complete','prd:order:close','prd:order:cancel','prd:order:hold');
DROP TABLE production_order_status_history;
ALTER TABLE production_orders DROP COLUMN bom_snapshot, DROP COLUMN bom_snapshot_at, DROP COLUMN snapshot_origin;
-- PostgreSQL enum additions from 230 are deliberately retained to preserve compatibility.

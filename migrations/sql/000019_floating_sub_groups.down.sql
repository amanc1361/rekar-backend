DROP INDEX IF EXISTS idx_floating_subs_group;
ALTER TABLE floating_subs DROP COLUMN IF EXISTS group_id;
DROP TABLE IF EXISTS floating_sub_groups;

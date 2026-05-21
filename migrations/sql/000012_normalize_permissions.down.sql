-- Reverse permissions normalization (cleanup only)
DELETE FROM role_permissions WHERE role_id IN (SELECT id FROM roles WHERE is_system = TRUE);

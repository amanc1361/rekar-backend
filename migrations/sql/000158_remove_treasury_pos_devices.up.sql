-- 000158_remove_treasury_pos_devices
-- حذف کامل «دستگاه‌های POS» خزانه‌داری (دستگاه، تراکنش کارت‌خوان، تسویه و تنظیمات حساب‌های آن) — جزو خواسته‌ها نبود و با
-- حساب‌ها ارتباط ندارد. صندوق فروشگاهی (pos_sales، pos_registers، pos_sessions، pos_cashiers، pos_payments) دست نمی‌خورد.
DROP TABLE IF EXISTS pos_settlement_items, pos_settlements, pos_transactions, pos_devices CASCADE;

ALTER TABLE tenant_settings
    DROP COLUMN IF EXISTS pos_receivable_account_id,
    DROP COLUMN IF EXISTS pos_fee_account_id,
    DROP COLUMN IF EXISTS pos_revenue_account_id;

DELETE FROM role_permissions rp USING permissions p WHERE rp.permission_id = p.id AND p.code LIKE 'treasury:pos:%';
DELETE FROM user_permissions up USING permissions p WHERE up.permission_id = p.id AND p.code LIKE 'treasury:pos:%';
DELETE FROM permissions WHERE code LIKE 'treasury:pos:%';

DELETE FROM tenant_module_overrides WHERE feature_code = 'tre.pos';
DELETE FROM module_features WHERE feature_code = 'tre.pos';

UPDATE modules SET is_active = TRUE WHERE code = 'TRE';
INSERT INTO module_prices (module_code, monthly_price, is_core, is_purchasable)
VALUES ('TRE', 0, TRUE, TRUE) ON CONFLICT DO NOTHING;
INSERT INTO module_dependencies (module_code, requires) VALUES ('TRE','ACC') ON CONFLICT DO NOTHING;
UPDATE tenant_subscriptions SET is_active = TRUE WHERE module_code = 'TRE' AND cancelled_at IS NULL;
DELETE FROM tenant_subscriptions WHERE note = 'انتقال خودکار از ماژول خزانه‌داری';
UPDATE modules SET description = 'فاکتور فروش و خرید، مشتریان و تأمین‌کنندگان، برگشت‌ها، وصول' WHERE code = 'SAL';

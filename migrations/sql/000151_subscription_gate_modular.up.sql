-- 000151_subscription_gate_modular
--
-- دروازه‌ی اشتراک شرکت از مدل ماژولی (دست‌کم یک ماژول فعال) به‌جای ردیف اشتراک پلنی قدیمی؛ پیش‌نیازها:
--   ۱) خرید/تمدید برای مالک و مدیر: نقش سیستمی «مدیر» مجوز اشتراک می‌گیرد (نقش‌های سیستمی سراسری‌اند).
--   ۲) مشتری طرح پلنیِ پرداخت‌شده و فعال: ماژول‌های قابل خرید تا همان پایان طرح (تا با دروازه‌ی جدید بسته نشود).
--   ۳) شرکتی که هیچ ردیف ماژولی ندارد (پیش از دوره‌ی آزمایشی ماژولی ساخته شده): آزمایشی ۱۵ روزه، مثل شرکت تازه.

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p
 WHERE r.is_system AND r.name = 'admin' AND p.code IN ('subscription:read', 'subscription:buy')
ON CONFLICT DO NOTHING;

INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, billing_period, started_at, expires_at, is_active, is_trial, note)
SELECT s.tenant_id, mp.module_code, 'monthly', 'monthly', NOW(), s.current_period_end, TRUE, FALSE, 'تبدیل طرح پیشین'
  FROM subscriptions s
  JOIN module_prices mp ON mp.is_purchasable
  JOIN modules m ON m.code = mp.module_code AND m.is_active
 WHERE s.status = 'active' AND s.current_period_end > NOW()
   AND NOT EXISTS (SELECT 1 FROM tenant_subscriptions t WHERE t.tenant_id = s.tenant_id AND t.module_code = mp.module_code
                     AND t.is_active AND (t.expires_at IS NULL OR t.expires_at > NOW()));

INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, is_trial, note)
SELECT t.id, mp.module_code, 'trial', NOW(), NOW() + INTERVAL '15 days', TRUE, TRUE, 'دوره‌ی آزمایشی ۱۵ روزه'
  FROM tenants t
  JOIN module_prices mp ON mp.is_purchasable
  JOIN modules m ON m.code = mp.module_code AND m.is_active
 WHERE NOT EXISTS (SELECT 1 FROM tenant_subscriptions x WHERE x.tenant_id = t.id)
ON CONFLICT DO NOTHING;

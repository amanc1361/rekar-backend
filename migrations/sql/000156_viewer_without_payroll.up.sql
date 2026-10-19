-- 000156_viewer_without_payroll
-- نقش «مشاهده‌گر» (فقط خواندن) حقوق و دستمزد کارکنان را نمی‌بیند: اطلاعات حقوق محرمانه است و فقط با نقش/مجوز صریح دیده شود.
DELETE FROM role_permissions rp USING roles r, permissions p
 WHERE rp.role_id = r.id AND rp.permission_id = p.id AND r.is_system AND r.name = 'viewer' AND p.module_code = 'PAY';

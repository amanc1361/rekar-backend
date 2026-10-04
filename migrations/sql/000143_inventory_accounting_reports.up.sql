-- 000143_inventory_accounting_reports
--
-- گزارش‌های حسابداری انبار (مقدار + فی + مبلغ): دسترسی مستقل؛ گزارش‌های عمومی انبار فقط مقداری.
INSERT INTO permissions (id, code, module_code, resource, action, description) VALUES
    (gen_random_uuid(), 'inv:accounting_report:read', 'INV', 'accounting_report', 'read',
     'گزارش‌های حسابداری انبار (کارت حسابداری و کاردکس با فی و مبلغ — میانگین موزون و FIFO)')
ON CONFLICT (code) DO NOTHING;
-- نقش‌هایی که گزارش‌های مالی قبلی انبار را می‌دیدند (گزارش انبار + گزارش حسابداری) دسترسی را از دست ندهند
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp1.role_id, np.id FROM role_permissions rp1
  JOIN permissions p1 ON p1.id = rp1.permission_id AND p1.code = 'inv:report:read'
  JOIN role_permissions rp2 ON rp2.role_id = rp1.role_id
  JOIN permissions p2 ON p2.id = rp2.permission_id AND p2.code = 'acc:report:read'
  CROSS JOIN permissions np WHERE np.code = 'inv:accounting_report:read'
ON CONFLICT DO NOTHING;

-- ترتیب قطعی حرکت‌ها: تاریخ سند، سپس ترتیب درج (حرکت‌های یک تراکنش پایگاه داده created_at یکسان دارند: دو سوی انتقال،
-- برگشت و حرکت تازه‌ی اصلاح سند). برای ردیف‌های موجود به ترتیب فیزیکی درج مقدار می‌گیرد.
ALTER TABLE stock_movements ADD COLUMN IF NOT EXISTS seq BIGSERIAL;
CREATE INDEX IF NOT EXISTS idx_stock_mov_costing_order ON stock_movements (tenant_id, variant_id, movement_date, seq);

-- 000071_module_features_expand (down)
-- حذف زیرمجموعه‌های اضافه‌شده و بازگرداندن ترتیبِ ۳۰ زیرمجموعه‌ی اصلیِ 000059.

-- ۱) حذف زیرمجموعه‌های جدید
DELETE FROM module_features WHERE feature_code IN (
  -- ACC
  'acc.floating_subs','acc.cost_centers','acc.projects','acc.templates',
  'acc.recurring','acc.adjusting','acc.currencies','acc.fx','acc.budgets',
  'acc.bank','acc.import','acc.numbering',
  -- INV
  'inv.dashboard','inv.categories','inv.warehouses','inv.stock_counts',
  'inv.settings','inv.import',
  -- SAL
  'sal.dashboard','sal.quotes','sal.orders','sal.pricing','sal.visits',
  'sal.moadian','sal.settings',
  -- PURCHASES
  'pur.settings',
  -- TREASURY
  'tre.pos','tre.transactions','tre.transfers','tre.settings',
  -- PRD
  'prd.material_issues','prd.receipts','prd.reports','prd.settings',
  -- PAY
  'pay.contracts','pay.calculator','pay.periods','pay.loans',
  'pay.organization','pay.settings',
  -- FA
  'fa.categories','fa.disposals','fa.maintenance','fa.reports'
);

-- ۲) بازگرداندن sort_order ردیف‌های اصلی به مقادیر 000059
UPDATE module_features AS mf
SET sort_order = v.sort_order
FROM (VALUES
  ('acc.journal',1),('acc.coa',2),('acc.reports',3),('acc.dashboard',4),('acc.fiscal_year',5),
  ('sal.invoices',1),('sal.customers',2),('sal.payments',3),('sal.reports',4),('sal.agents',5),
  ('inv.products',1),('inv.documents',2),('inv.stock',3),('inv.reports',4),
  ('pur.invoices',1),('pur.suppliers',2),('pur.payments',3),('pur.reports',4),
  ('tre.cashbox',1),('tre.bank',2),('tre.cheques',3),('tre.reconcile',4),
  ('prd.bom',1),('prd.orders',2),('prd.costing',3),
  ('pay.employees',1),('pay.slips',2),('pay.reports',3),
  ('fa.assets',1),('fa.depreciation',2)
) AS v(feature_code, sort_order)
WHERE mf.feature_code = v.feature_code;

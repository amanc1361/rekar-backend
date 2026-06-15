-- 000058_performance_indexes
-- ایندکس‌های ترکیبی برای پایداری در حجم بالا (صدها هزار سند)
-- هدف: حذف Sort اضافی و Filter سطر‌به‌سطر در کوئری‌های پرتکرار لیست/گزارش.
-- همه با IF NOT EXISTS تا در صورت وجود قبلی خطا ندهد.

-- ── فروش: لیست اسناد (tenant + filter + sort document_date DESC, document_number DESC) ──
CREATE INDEX IF NOT EXISTS idx_sales_docs_tenant_date_num
  ON sales_documents (tenant_id, document_date DESC, document_number DESC);
CREATE INDEX IF NOT EXISTS idx_sales_docs_tenant_status_date
  ON sales_documents (tenant_id, status, document_date DESC);
CREATE INDEX IF NOT EXISTS idx_sales_docs_tenant_customer_date
  ON sales_documents (tenant_id, customer_id, document_date DESC);

-- ── خرید: همان الگو ──
CREATE INDEX IF NOT EXISTS idx_purchase_docs_tenant_date_num
  ON purchase_documents (tenant_id, document_date DESC, document_number DESC);
CREATE INDEX IF NOT EXISTS idx_purchase_docs_tenant_status_date
  ON purchase_documents (tenant_id, status, document_date DESC);
CREATE INDEX IF NOT EXISTS idx_purchase_docs_tenant_supplier_date
  ON purchase_documents (tenant_id, supplier_id, document_date DESC);

-- ── انبار: کاردکس (tenant + product + warehouse + movement_date) ──
-- کوئری: WHERE tenant_id=$1 AND product_id=$2 [AND warehouse_id] [AND movement_date BETWEEN]
CREATE INDEX IF NOT EXISTS idx_stock_mov_tenant_prod_wh_date
  ON stock_movements (tenant_id, product_id, warehouse_id, movement_date);
-- گزارش گردش انبار بر اساس تاریخ tenant-scoped (به‌جای ایندکس movement_date بدون tenant)
CREATE INDEX IF NOT EXISTS idx_stock_mov_tenant_date
  ON stock_movements (tenant_id, movement_date);

-- ── حسابداری: دفتر کل/معین (join journal_lines→entries by account + entry lookup) ──
-- jl.account_id = X سپس JOIN entries؛ ایندکس ترکیبی join را index-only می‌کند.
CREATE INDEX IF NOT EXISTS idx_lines_account_entry
  ON journal_lines (account_id, entry_id);

-- ── اسناد انبار (inventory_documents): لیست tenant + date ──
CREATE INDEX IF NOT EXISTS idx_inv_docs_tenant_date
  ON inventory_documents (tenant_id, document_date DESC);
CREATE INDEX IF NOT EXISTS idx_inv_docs_tenant_status_date
  ON inventory_documents (tenant_id, status, document_date DESC);

-- ── خزانه: تراکنش‌ها و چک‌ها (tenant + date) ──
CREATE INDEX IF NOT EXISTS idx_treasury_tx_tenant_date
  ON treasury_transactions (tenant_id, transaction_date DESC);

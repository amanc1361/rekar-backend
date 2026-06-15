-- 000058_performance_indexes (down)
DROP INDEX IF EXISTS idx_sales_docs_tenant_date_num;
DROP INDEX IF EXISTS idx_sales_docs_tenant_status_date;
DROP INDEX IF EXISTS idx_sales_docs_tenant_customer_date;
DROP INDEX IF EXISTS idx_purchase_docs_tenant_date_num;
DROP INDEX IF EXISTS idx_purchase_docs_tenant_status_date;
DROP INDEX IF EXISTS idx_purchase_docs_tenant_supplier_date;
DROP INDEX IF EXISTS idx_stock_mov_tenant_prod_wh_date;
DROP INDEX IF EXISTS idx_stock_mov_tenant_date;
DROP INDEX IF EXISTS idx_lines_account_entry;
DROP INDEX IF EXISTS idx_inv_docs_tenant_date;
DROP INDEX IF EXISTS idx_inv_docs_tenant_status_date;
DROP INDEX IF EXISTS idx_treasury_tx_tenant_date;

-- 000069_sales_settlement_method
-- نحوه‌ی تسویه روی فاکتور فروش — تا فروشگاه‌دار بدون دانش حسابداری، فروش نقدی را یک‌مرحله‌ای ثبت کند.
--
-- credit  = نسیه (رفتار قبلی: فقط بدهکاران/درآمد؛ دریافت جداگانه)
-- cash    = نقدی: هنگام تأیید، دریافت به مبلغ کل خودکار ثبت می‌شود (صندوق)
-- card    = کارتخوان: مثل نقدی ولی به حساب بانک/POS
-- transfer= حواله/کارت‌به‌کارت: به حساب بانک
--
-- مثل سپیدار/هلو: کاربر فقط «نقدی یا نسیه» را انتخاب می‌کند؛ بقیه خودکار است.

ALTER TABLE sales_documents
    ADD COLUMN IF NOT EXISTS settlement_method TEXT NOT NULL DEFAULT 'credit',
    ADD COLUMN IF NOT EXISTS settlement_account_id UUID REFERENCES ledger_accounts(id),
    ADD COLUMN IF NOT EXISTS auto_payment_id UUID REFERENCES sales_payments(id);

CREATE INDEX IF NOT EXISTS idx_sales_documents_auto_payment ON sales_documents(auto_payment_id) WHERE auto_payment_id IS NOT NULL;

-- 000096_wire_all_module_accounts
-- تکمیل نگاشت خودکار برای همه‌ی ماژول‌ها.
--
-- در migration 095 فقط انبار، فروش و تولید وصل شدند. سه جدول دیگر جا
-- افتاده بودند: خرید، حقوق و دستمزد، خزانه‌داری — یعنی آن ماژول‌ها
-- همچنان نیاز به تنظیم دستی داشتند و مشکل برای مشتری حل نشده بود.
--
-- صندوق فروشگاهی هم اضافه شد: هر صندوق حساب‌های خودش را می‌گیرد.

CREATE OR REPLACE FUNCTION wire_module_accounts(p_tenant UUID)
RETURNS VOID AS $$
DECLARE
    acc JSONB;
BEGIN
    SELECT jsonb_object_agg(code, id) INTO acc
      FROM ledger_accounts WHERE tenant_id = p_tenant AND is_postable;
    IF acc IS NULL THEN
        RETURN;  -- سرفصلی نیست (کاربر حرفه‌ای هنوز نساخته)
    END IF;

    -- ── انبار ─────────────────────────────────────────────────────
    INSERT INTO inventory_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    UPDATE inventory_settings SET
        default_inventory_account_id        = COALESCE(default_inventory_account_id,        (acc->>'1031')::uuid),
        default_cogs_account_id             = COALESCE(default_cogs_account_id,             (acc->>'5011')::uuid),
        default_revenue_account_id          = COALESCE(default_revenue_account_id,          (acc->>'4011')::uuid),
        default_purchase_payable_account_id = COALESCE(default_purchase_payable_account_id, (acc->>'2011')::uuid),
        default_sales_receivable_account_id = COALESCE(default_sales_receivable_account_id, (acc->>'1021')::uuid),
        default_cash_account_id             = COALESCE(default_cash_account_id,             (acc->>'1011')::uuid),
        default_inventory_gain_account_id   = COALESCE(default_inventory_gain_account_id,   (acc->>'4125')::uuid),
        default_inventory_loss_account_id   = COALESCE(default_inventory_loss_account_id,   (acc->>'5012')::uuid)
    WHERE tenant_id = p_tenant;

    -- ── فروش ──────────────────────────────────────────────────────
    INSERT INTO sales_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    UPDATE sales_settings SET
        default_receivable_account_id  = COALESCE(default_receivable_account_id,  (acc->>'1021')::uuid),
        default_revenue_account_id     = COALESCE(default_revenue_account_id,     (acc->>'4011')::uuid),
        default_tax_payable_account_id = COALESCE(default_tax_payable_account_id, (acc->>'2021')::uuid),
        default_discount_account_id    = COALESCE(default_discount_account_id,    (acc->>'4032')::uuid),
        default_cash_account_id        = COALESCE(default_cash_account_id,        (acc->>'1011')::uuid)
    WHERE tenant_id = p_tenant;

    -- ── خرید ──────────────────────────────────────────────────────
    -- مالیات خرید به 1029 می‌رود نه 2021: ارزش افزوده‌ی خرید دارایی
    -- است (قابل تهاتر)، نه بدهی.
    INSERT INTO purchases_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    UPDATE purchases_settings SET
        default_payable_account_id  = COALESCE(default_payable_account_id,  (acc->>'2011')::uuid),
        default_cash_account_id     = COALESCE(default_cash_account_id,     (acc->>'1011')::uuid),
        default_purchase_account_id = COALESCE(default_purchase_account_id, (acc->>'1031')::uuid),
        default_tax_account_id      = COALESCE(default_tax_account_id,      (acc->>'1029')::uuid)
    WHERE tenant_id = p_tenant;

    -- ── حقوق و دستمزد ─────────────────────────────────────────────
    -- pay_settings per سال مالی است نه per شرکت، پس ردیف نمی‌سازیم:
    -- فقط سال‌هایی که کاربر تعریف کرده به‌روز می‌شوند. ردیف سال جدید
    -- هنگام تعریف همان سال ساخته می‌شود.
    UPDATE pay_settings SET
        salary_expense_account_id     = COALESCE(salary_expense_account_id,     (acc->>'5111')::uuid),
        employer_insurance_account_id = COALESCE(employer_insurance_account_id, (acc->>'5115')::uuid),
        salary_payable_account_id     = COALESCE(salary_payable_account_id,     (acc->>'2031')::uuid),
        insurance_payable_account_id  = COALESCE(insurance_payable_account_id,  (acc->>'2025')::uuid),
        tax_payable_account_id        = COALESCE(tax_payable_account_id,        (acc->>'2023')::uuid),
        loan_receivable_account_id    = COALESCE(loan_receivable_account_id,    (acc->>'1024')::uuid)
    WHERE tenant_id = p_tenant;

    -- ── خزانه‌داری ─────────────────────────────────────────────────
    INSERT INTO treasury_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    -- default_bank_account_id عمداً پر نمی‌شود: به جدول bank_accounts
    -- اشاره دارد (حساب بانکی واقعی با شماره و شعبه)، نه به سرفصل. شرکت
    -- تازه هنوز حساب بانکی تعریف نکرده، پس چیزی برای وصل‌کردن نیست.
    UPDATE treasury_settings SET
        default_cheque_receivable_account_id= COALESCE(default_cheque_receivable_account_id,(acc->>'1022')::uuid),
        default_cheque_payable_account_id   = COALESCE(default_cheque_payable_account_id,   (acc->>'2012')::uuid),
        default_bank_fee_account_id         = COALESCE(default_bank_fee_account_id,         (acc->>'5165')::uuid)
    WHERE tenant_id = p_tenant;

    -- ── تولید ─────────────────────────────────────────────────────
    INSERT INTO manufacturing_settings (tenant_id) VALUES (p_tenant)
    ON CONFLICT (tenant_id) DO NOTHING;
    UPDATE manufacturing_settings SET
        overhead_account_id = COALESCE(overhead_account_id, (acc->>'5021')::uuid),
        labor_account_id    = COALESCE(labor_account_id,    (acc->>'1036')::uuid)
    WHERE tenant_id = p_tenant;

    -- ── صندوق‌های فروشگاهی ────────────────────────────────────────
    -- هر صندوق که حساب ندارد، پیش‌فرض می‌گیرد. کارتخوان به بانک
    -- می‌رود نه صندوق، چون پول کارتی به حساب بانکی می‌نشیند.
    UPDATE pos_registers SET
        cash_account_id    = COALESCE(cash_account_id,    (acc->>'1011')::uuid),
        card_account_id    = COALESCE(card_account_id,    (acc->>'1013')::uuid),
        revenue_account_id = COALESCE(revenue_account_id, (acc->>'4011')::uuid),
        vat_account_id     = COALESCE(vat_account_id,     (acc->>'2021')::uuid)
    WHERE tenant_id = p_tenant;
END;
$$ LANGUAGE plpgsql;

-- اجرای دوباره برای همه‌ی شرکت‌ها تا ماژول‌های جاافتاده هم وصل شوند.
-- COALESCE یعنی چیزی که از قبل تنظیم شده دست‌نخورده می‌ماند.
DO $$
DECLARE t RECORD;
BEGIN
    FOR t IN SELECT id FROM tenants LOOP
        PERFORM wire_module_accounts(t.id);
    END LOOP;
END $$;

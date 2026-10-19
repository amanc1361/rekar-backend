-- 000001_schema — schema پایه‌ی ریکار
--
-- جایگزین ۱۰۵ migration قبلی (با آن‌ها هم‌ارز است؛ آزموده با مقایسه‌ی کامل
-- schema و داده‌ی مرجع). از روی schema نهایی ساخته شده، نه با دست.
-- شامل داده‌ی مرجع: مجوزها و نقش‌ها، ماژول‌ها و قیمت‌ها و وابستگی‌ها،
-- دوره‌های صورت‌حساب، ارزها، انواع تفصیلی، کاتالوگ کدینگ پیش‌فرض، مدیر
-- پیش‌فرض پلتفرم و تنظیم زرین‌پال.
--
-- تغییر schema از این پس: فایل تازه از 000106 به بعد (make new-migration)؛
-- شماره‌های ۲ تا ۱۰۵ رزرو سوابق migrationهای ادغام‌شده‌اند.

-- توابعی که به جدول‌های بعدی ارجاع دارند؛ فقط در همین تراکنش
SET LOCAL check_function_bodies = false;

--
--

CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;

CREATE TYPE public.account_nature_enum AS ENUM (
    'debit',
    'credit'
);

CREATE TYPE public.account_type_enum AS ENUM (
    'asset',
    'liability',
    'equity',
    'revenue',
    'expense',
    'contra_asset',
    'contra_revenue',
    'memo',
    'control',
    'memorandum'
);

CREATE TYPE public.backup_format AS ENUM (
    'json',
    'sql'
);

CREATE TYPE public.backup_frequency AS ENUM (
    'daily',
    'weekly',
    'monthly'
);

CREATE TYPE public.backup_status AS ENUM (
    'pending',
    'running',
    'completed',
    'failed'
);

CREATE TYPE public.cheque_direction AS ENUM (
    'received',
    'issued'
);

CREATE TYPE public.cheque_status AS ENUM (
    'in_hand',
    'deposited',
    'cleared',
    'bounced',
    'returned_to_payer',
    'drafted',
    'issued',
    'paid',
    'cancelled'
);

CREATE TYPE public.contact_status AS ENUM (
    'new',
    'read',
    'replied',
    'archived'
);

CREATE TYPE public.contract_type_t AS ENUM (
    'permanent',
    'temporary',
    'project',
    'hourly'
);

CREATE TYPE public.cost_alloc_method AS ENUM (
    'by_quantity',
    'by_actual_materials'
);

CREATE TYPE public.customer_order_payment_method AS ENUM (
    'cod',
    'online_gateway',
    'card_to_card',
    'manual'
);

CREATE TYPE public.customer_order_status AS ENUM (
    'pending_payment',
    'paid',
    'preparing',
    'shipped',
    'delivered',
    'cancelled',
    'refunded'
);

CREATE TYPE public.employee_gender AS ENUM (
    'male',
    'female'
);

CREATE TYPE public.employee_status AS ENUM (
    'active',
    'inactive',
    'terminated'
);

CREATE TYPE public.fa_asset_status AS ENUM (
    'active',
    'under_repair',
    'idle',
    'disposed',
    'written_off'
);

CREATE TYPE public.fa_depreciation_method AS ENUM (
    'straight_line',
    'declining',
    'units_of_production'
);

CREATE TYPE public.fa_disposal_type AS ENUM (
    'sale',
    'scrap',
    'write_off',
    'transfer'
);

CREATE TYPE public.fa_maintenance_type AS ENUM (
    'routine',
    'repair',
    'overhaul',
    'inspection'
);

CREATE TYPE public.fa_period_status AS ENUM (
    'open',
    'calculated',
    'finalized'
);

CREATE TYPE public.inv_doc_status AS ENUM (
    'draft',
    'confirmed',
    'voided'
);

CREATE TYPE public.inv_doc_type AS ENUM (
    'receipt',
    'issue',
    'transfer',
    'adjustment_in',
    'adjustment_out',
    'return_in',
    'return_out',
    'opening'
);

CREATE TYPE public.journal_source_enum AS ENUM (
    'manual',
    'auto',
    'aggregated',
    'copy',
    'reversal',
    'closing',
    'opening',
    'event'
);

CREATE TYPE public.journal_status_enum AS ENUM (
    'draft',
    'temp',
    'final',
    'voided'
);

CREATE TYPE public.loan_status AS ENUM (
    'active',
    'paid_off',
    'cancelled'
);

CREATE TYPE public.loan_type_t AS ENUM (
    'salary_advance',
    'personal',
    'emergency',
    'other'
);

CREATE TYPE public.marital_status_t AS ENUM (
    'single',
    'married',
    'divorced',
    'widowed'
);

CREATE TYPE public.material_issue_status AS ENUM (
    'draft',
    'posted',
    'cancelled'
);

CREATE TYPE public.moadian_submission_status AS ENUM (
    'pending',
    'submitted',
    'accepted',
    'rejected',
    'error',
    'cancelled'
);

CREATE TYPE public.payment_method AS ENUM (
    'cash',
    'card',
    'cheque',
    'bank_transfer',
    'online'
);

CREATE TYPE public.payment_status AS ENUM (
    'pending',
    'redirected',
    'paid',
    'failed',
    'verified',
    'refunded'
);

CREATE TYPE public.payment_transaction_status AS ENUM (
    'initiated',
    'pending',
    'succeeded',
    'failed',
    'cancelled',
    'expired',
    'refunded'
);

CREATE TYPE public.payroll_payment_method AS ENUM (
    'bank_transfer',
    'cash',
    'cheque'
);

CREATE TYPE public.payroll_period_status AS ENUM (
    'open',
    'calculated',
    'finalized'
);

CREATE TYPE public.payroll_slip_status AS ENUM (
    'draft',
    'finalized',
    'paid',
    'cancelled'
);

CREATE TYPE public.pos_payment_method AS ENUM (
    'cash',
    'card',
    'cheque',
    'coupon',
    'loyalty_points',
    'store_credit',
    'on_account',
    'change'
);

CREATE TYPE public.pos_sale_status AS ENUM (
    'completed',
    'voided',
    'returned'
);

CREATE TYPE public.prod_cost_type AS ENUM (
    'overhead',
    'labor'
);

CREATE TYPE public.product_tracking_mode AS ENUM (
    'none',
    'batch',
    'serial'
);

CREATE TYPE public.product_type AS ENUM (
    'goods',
    'finished_goods',
    'semi_finished',
    'raw_material',
    'supplies',
    'spare_parts',
    'consigned_out',
    'consigned_in',
    'other_inventory'
);

CREATE TYPE public.production_order_status AS ENUM (
    'draft',
    'in_progress',
    'completed',
    'cancelled'
);

CREATE TYPE public.production_receipt_status AS ENUM (
    'draft',
    'posted',
    'cancelled'
);

CREATE TYPE public.purchase_doc_status AS ENUM (
    'draft',
    'confirmed',
    'invoiced',
    'voided'
);

CREATE TYPE public.purchase_doc_type AS ENUM (
    'order',
    'invoice',
    'return'
);

CREATE TYPE public.purchase_payment_method AS ENUM (
    'cash',
    'bank_transfer',
    'card',
    'cheque',
    'other'
);

CREATE TYPE public.sales_doc_status AS ENUM (
    'draft',
    'confirmed',
    'invoiced',
    'voided'
);

CREATE TYPE public.sales_doc_type AS ENUM (
    'quote',
    'order',
    'invoice',
    'return'
);

CREATE TYPE public.scrap_cost_method AS ENUM (
    'absorb',
    'separate'
);

CREATE TYPE public.sequence_type_enum AS ENUM (
    'document',
    'journal'
);

CREATE TYPE public.serial_status AS ENUM (
    'in_stock',
    'sold',
    'returned',
    'defective',
    'reserved'
);

CREATE TYPE public.stock_count_status AS ENUM (
    'draft',
    'counting',
    'completed',
    'cancelled'
);

CREATE TYPE public.stock_movement_type AS ENUM (
    'in',
    'out',
    'transfer_in',
    'transfer_out',
    'adjustment_in',
    'adjustment_out',
    'opening'
);

CREATE TYPE public.subscription_status AS ENUM (
    'trial',
    'active',
    'expired',
    'cancelled'
);

CREATE TYPE public.treasury_account_type AS ENUM (
    'cash_box',
    'bank_account'
);

CREATE TYPE public.treasury_direction AS ENUM (
    'in',
    'out'
);

CREATE TYPE public.treasury_method AS ENUM (
    'cash',
    'transfer',
    'card',
    'pos',
    'online',
    'cheque',
    'other'
);

CREATE FUNCTION public.check_je_fy_open() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
  fy_status TEXT;
BEGIN
  -- وضعیت سال مالی را می‌گیریم
  SELECT status INTO fy_status
  FROM fiscal_years
  WHERE id = NEW.fiscal_year_id;

  IF fy_status IS NULL THEN
    RAISE EXCEPTION 'fiscal year % not found', NEW.fiscal_year_id;
  END IF;

  -- سال closed و archived: جلوگیری مگر برای سیستم‌سندها
  IF fy_status IN ('closed', 'archived') THEN
    IF NEW.source IS NULL OR NEW.source NOT IN ('closing', 'opening') THEN
      RAISE EXCEPTION 'cannot create journal entry in closed/archived fiscal year (status=%, source=%)', fy_status, NEW.source
        USING HINT = 'reopen the fiscal year first', ERRCODE = 'P0001';
    END IF;
  END IF;

  -- سال closing: همه چیز اجازه ولی فقط با source = closing/opening (در engine کنترل می‌شود)
  -- در سطح DB اجازه می‌دهیم چون ممکن است یک سند برگشتی هم در حالت closing بیاید

  RETURN NEW;
END;
$$;

CREATE FUNCTION public.create_trial_subscription() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    INSERT INTO subscriptions (tenant_id, status, trial_starts_at, trial_ends_at, has_used_trial)
    VALUES (NEW.id, 'trial', NOW(), NOW() + INTERVAL '15 days', TRUE);
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.enforce_single_default_bom() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NEW.is_default THEN
        UPDATE bills_of_materials
        SET is_default = FALSE
        WHERE tenant_id = NEW.tenant_id
          AND product_id = NEW.product_id
          AND id <> NEW.id;
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.fiscal_years_no_overlap() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('fiscal_years:' || NEW.tenant_id::text));
    IF EXISTS (SELECT 1 FROM fiscal_years f
                WHERE f.tenant_id = NEW.tenant_id AND f.id <> NEW.id
                  AND f.start_date <= NEW.end_date AND NEW.start_date <= f.end_date) THEN
        RAISE EXCEPTION 'دوره‌ی مالی با دوره‌ی دیگری هم‌پوشانی دارد' USING ERRCODE = '23P01';
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.grant_core_modules_to_new_tenant() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    INSERT INTO tenant_subscriptions (tenant_id, module_code, billing_type, started_at, expires_at, is_active, is_trial, note)
    SELECT NEW.id, mp.module_code, 'trial', NOW(), NOW() + INTERVAL '15 days', TRUE, TRUE,
           'دوره‌ی آزمایشی ۱۵ روزه'
    FROM module_prices mp
    JOIN modules m ON m.code = mp.module_code AND m.is_active = TRUE
    WHERE mp.is_purchasable = TRUE
    ON CONFLICT DO NOTHING;
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.resolve_price(p_price_list_id uuid, p_product_id uuid, p_base_price numeric, p_quantity numeric) RETURNS numeric
    LANGUAGE plpgsql IMMUTABLE
    AS $$
DECLARE
    v_method TEXT;
    v_absolute DECIMAL;
    v_multiplier DECIMAL;
    v_offset DECIMAL;
    v_fallback BOOLEAN;
BEGIN
    -- اگر price_list_id null باشد، قیمت پایه برمی‌گردد
    IF p_price_list_id IS NULL THEN
        RETURN p_base_price;
    END IF;

    -- یافتن match بهترین: بزرگ‌ترین min_quantity که <= quantity
    SELECT pricing_method, absolute_price, formula_multiplier, formula_offset
    INTO v_method, v_absolute, v_multiplier, v_offset
    FROM price_list_items
    WHERE price_list_id = p_price_list_id
      AND product_id = p_product_id
      AND min_quantity <= p_quantity
    ORDER BY min_quantity DESC
    LIMIT 1;

    IF NOT FOUND THEN
        -- محصول در price list نیست
        SELECT fallback_to_product_price INTO v_fallback
        FROM price_lists WHERE id = p_price_list_id;

        IF v_fallback IS TRUE THEN
            RETURN p_base_price;
        ELSE
            RETURN NULL;  -- مشخص نشده — caller باید decide کند
        END IF;
    END IF;

    IF v_method = 'absolute' THEN
        RETURN COALESCE(v_absolute, p_base_price);
    ELSIF v_method = 'formula' THEN
        RETURN GREATEST(0, p_base_price * COALESCE(v_multiplier, 1) + COALESCE(v_offset, 0));
    END IF;

    RETURN p_base_price;
END;
$$;

CREATE FUNCTION public.seed_default_chart_of_accounts(p_tenant uuid) RETURNS integer
    LANGUAGE plpgsql
    AS $$
DECLARE
    v_count INT := 0;
    n INT;
BEGIN
    IF EXISTS (SELECT 1 FROM ledger_accounts WHERE tenant_id = p_tenant) THEN
        RETURN 0;
    END IF;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv)
    SELECT p_tenant, NULL, c.code, c.name, c.account_type, c.nature, 0, c.code, FALSE, TRUE, TRUE
      FROM coa_default_accounts c WHERE c.level = 0;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv, atr)
    SELECT p_tenant, g.id, c.code, c.name, g.account_type,
           CASE c.atr WHEN 2 THEN 'debit'::account_nature_enum
                      WHEN 3 THEN 'credit'::account_nature_enum
                      ELSE g.nature END,
           1, g.code || '/' || c.code, FALSE, FALSE, TRUE, c.atr
      FROM coa_default_accounts c
      JOIN ledger_accounts g ON g.tenant_id = p_tenant AND g.code = c.parent_code
     WHERE c.level = 1;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO ledger_accounts
        (tenant_id, parent_id, code, name, account_type, nature, level, path, is_postable, is_system, rsv)
    SELECT p_tenant, k.id, c.code, c.name, k.account_type, k.nature, 2, k.path || '/' || c.code, TRUE, FALSE, TRUE
      FROM coa_default_accounts c
      JOIN ledger_accounts k ON k.tenant_id = p_tenant AND k.code = c.parent_code
     WHERE c.level = 2;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    INSERT INTO moen_tafsili_types (tenant_id, moen_id, type_id)
    SELECT p_tenant, m.id, c.type_id
      FROM coa_default_moen_tafsili_types c
      JOIN ledger_accounts m ON m.tenant_id = p_tenant AND m.code = c.moen_code;

    INSERT INTO tafsili_accounts (tenant_id, type_id, moen_id, code, name, rsv)
    SELECT p_tenant, c.type_id, m.id, c.code, c.name, TRUE
      FROM coa_default_tafsilis c
      LEFT JOIN ledger_accounts m ON m.tenant_id = p_tenant AND m.code = c.moen_code;
    GET DIAGNOSTICS n = ROW_COUNT; v_count := v_count + n;

    RETURN v_count;
END;
$$;

CREATE FUNCTION public.seed_ticketing_for_new_tenant() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    dept_id UUID;
BEGIN
    INSERT INTO ticket_departments (tenant_id, code, name, description, sort_order)
    VALUES (NEW.id, 'support', 'پشتیبانی', 'واحد پیش‌فرض پاسخ‌گویی به تیکت‌ها', 1)
    ON CONFLICT (tenant_id, code) DO NOTHING
    RETURNING id INTO dept_id;

    IF dept_id IS NULL THEN
        SELECT id INTO dept_id FROM ticket_departments
         WHERE tenant_id = NEW.id AND code = 'support';
    END IF;

    INSERT INTO ticket_categories (tenant_id, code, name, department_id, sort_order)
    SELECT NEW.id, c.code, c.name, dept_id, c.sort_order
    FROM (VALUES
        ('general',   'عمومی',           1),
        ('financial', 'مالی و حسابداری', 2),
        ('technical', 'فنی و نرم‌افزار', 3),
        ('complaint', 'شکایت و اعتراض',  4)
    ) AS c(code, name, sort_order)
    ON CONFLICT (tenant_id, code) DO NOTHING;

    INSERT INTO ticket_sla_policies (tenant_id, name, category_id, priority, first_response_mins, resolution_mins)
    SELECT NEW.id, p.name, NULL, p.priority, p.frm, p.rm
    FROM (VALUES
        ('پاسخ فوری',     'urgent', 60,   240),
        ('پاسخ سریع',     'high',   240,  1440),
        ('پاسخ عادی',     'normal', 480,  2880),
        ('پاسخ کم‌فوریت', 'low',    1440, 10080)
    ) AS p(name, priority, frm, rm)
    ON CONFLICT DO NOTHING;

    RETURN NEW;
END;
$$;

CREATE FUNCTION public.setup_new_tenant_accounting() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM seed_default_chart_of_accounts(NEW.id);
    RETURN NEW;
END;
$$;

CREATE FUNCTION public.wire_module_accounts(p_tenant uuid) RETURNS void
    LANGUAGE plpgsql
    AS $$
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
$$;

CREATE TABLE public.account_balances (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    account_id uuid NOT NULL,
    dimension_signature character varying(64) DEFAULT ''::character varying NOT NULL,
    dimensions jsonb DEFAULT '{}'::jsonb NOT NULL,
    period character varying(7) NOT NULL,
    opening_debit numeric(28,4) DEFAULT 0 NOT NULL,
    opening_credit numeric(28,4) DEFAULT 0 NOT NULL,
    period_debit numeric(28,4) DEFAULT 0 NOT NULL,
    period_credit numeric(28,4) DEFAULT 0 NOT NULL,
    closing_debit numeric(28,4) GENERATED ALWAYS AS ((opening_debit + period_debit)) STORED,
    closing_credit numeric(28,4) GENERATED ALWAYS AS ((opening_credit + period_credit)) STORED,
    last_updated timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.account_budgets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    account_id uuid NOT NULL,
    annual_budget numeric(20,4) DEFAULT 0 NOT NULL,
    monthly_budget jsonb DEFAULT '[]'::jsonb NOT NULL,
    budget_type text DEFAULT 'soft'::text NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT account_budgets_annual_budget_check CHECK ((annual_budget >= (0)::numeric)),
    CONSTRAINT account_budgets_budget_type_check CHECK ((budget_type = ANY (ARRAY['soft'::text, 'hard'::text])))
);

CREATE TABLE public.accounting_audit_log (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    entity_type character varying(50) NOT NULL,
    entity_id uuid NOT NULL,
    action character varying(30) NOT NULL,
    user_id uuid NOT NULL,
    before_data jsonb,
    after_data jsonb,
    note text,
    ip_address inet,
    user_agent text,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.activity_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid,
    user_name text DEFAULT ''::text NOT NULL,
    action character varying(40) NOT NULL,
    entity_type character varying(60) NOT NULL,
    entity_id uuid,
    entity_label text DEFAULT ''::text NOT NULL,
    summary text DEFAULT ''::text NOT NULL,
    metadata jsonb,
    ip_address inet,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.agent_credentials (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    username character varying(50) NOT NULL,
    password_hash character varying(255) NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    last_login_at timestamp with time zone,
    last_login_ip character varying(45),
    failed_attempts integer DEFAULT 0 NOT NULL,
    locked_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    password_changed_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.agent_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    credential_id uuid NOT NULL,
    token_jti character varying(64) NOT NULL,
    device_info text,
    ip_address character varying(45),
    expires_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    revoked_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    last_used_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.alert_rules (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(255) NOT NULL,
    description text,
    rule_type text NOT NULL,
    params jsonb DEFAULT '{}'::jsonb NOT NULL,
    schedule text DEFAULT 'daily'::text NOT NULL,
    last_run_at timestamp with time zone,
    next_run_at timestamp with time zone,
    is_active boolean DEFAULT true NOT NULL,
    severity text DEFAULT 'warning'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    CONSTRAINT alert_rules_severity_check CHECK ((severity = ANY (ARRAY['info'::text, 'warning'::text, 'danger'::text, 'success'::text])))
);

CREATE TABLE public.audit_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid,
    user_id uuid,
    fiscal_year_id uuid,
    action character varying(100) NOT NULL,
    resource character varying(100) NOT NULL,
    resource_id uuid,
    old_data jsonb,
    new_data jsonb,
    ip_address inet,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.bank_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    description text,
    bank_name text NOT NULL,
    branch_name text,
    branch_code text,
    account_number text NOT NULL,
    iban text,
    card_number text,
    swift_code text,
    account_type text DEFAULT 'current'::text NOT NULL,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    ledger_account_id uuid,
    holder_name text,
    opening_balance numeric(20,4) DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    accounting_detail_id uuid
);

CREATE TABLE public.bank_match_links (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    bank_transaction_id uuid NOT NULL,
    journal_line_id uuid NOT NULL,
    matched_amount numeric(20,4) NOT NULL,
    match_type text DEFAULT 'manual'::text NOT NULL,
    confidence_score smallint DEFAULT 100,
    matched_at timestamp with time zone DEFAULT now() NOT NULL,
    matched_by uuid,
    CONSTRAINT bank_match_links_confidence_score_check CHECK (((confidence_score >= 0) AND (confidence_score <= 100))),
    CONSTRAINT bank_match_links_match_type_check CHECK ((match_type = ANY (ARRAY['auto'::text, 'manual'::text, 'suggested'::text])))
);

CREATE TABLE public.bank_reconciliations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    bank_account_id uuid NOT NULL,
    statement_id uuid NOT NULL,
    reconciliation_date date NOT NULL,
    bank_closing_balance numeric(20,4) NOT NULL,
    ledger_closing_balance numeric(20,4) NOT NULL,
    difference numeric(20,4) NOT NULL,
    total_matched numeric(20,4) NOT NULL,
    total_unmatched numeric(20,4) NOT NULL,
    notes text,
    status text DEFAULT 'completed'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    CONSTRAINT bank_reconciliations_status_check CHECK ((status = ANY (ARRAY['completed'::text, 'cancelled'::text])))
);

CREATE TABLE public.bank_statement_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    statement_id uuid NOT NULL,
    line_date date NOT NULL,
    description text NOT NULL,
    reference text,
    debit numeric(20,2) DEFAULT 0 NOT NULL,
    credit numeric(20,2) DEFAULT 0 NOT NULL,
    matched_transaction_id uuid,
    is_matched boolean DEFAULT false NOT NULL
);

CREATE TABLE public.bank_statements (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    bank_account_id uuid NOT NULL,
    statement_date date NOT NULL,
    period_start date NOT NULL,
    period_end date NOT NULL,
    opening_balance numeric(20,2) DEFAULT 0 NOT NULL,
    closing_balance numeric(20,2) NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    source text DEFAULT 'manual'::text NOT NULL,
    source_file_name character varying(255),
    status text DEFAULT 'open'::text NOT NULL,
    CONSTRAINT bank_statements_source_check CHECK ((source = ANY (ARRAY['manual'::text, 'csv_import'::text, 'api'::text]))),
    CONSTRAINT bank_statements_status_check CHECK ((status = ANY (ARRAY['open'::text, 'reconciled'::text, 'cancelled'::text])))
);

CREATE TABLE public.bank_transactions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    statement_id uuid NOT NULL,
    bank_account_id uuid NOT NULL,
    transaction_date date NOT NULL,
    value_date date,
    debit_amount numeric(20,4) DEFAULT 0 NOT NULL,
    credit_amount numeric(20,4) DEFAULT 0 NOT NULL,
    description text,
    reference_number character varying(100),
    counterparty character varying(255),
    match_status text DEFAULT 'unmatched'::text NOT NULL,
    running_balance numeric(20,4),
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT bank_transactions_check CHECK (((debit_amount >= (0)::numeric) AND (credit_amount >= (0)::numeric))),
    CONSTRAINT bank_transactions_check1 CHECK ((NOT ((debit_amount > (0)::numeric) AND (credit_amount > (0)::numeric)))),
    CONSTRAINT bank_transactions_check2 CHECK (((debit_amount + credit_amount) > (0)::numeric)),
    CONSTRAINT bank_transactions_match_status_check CHECK ((match_status = ANY (ARRAY['unmatched'::text, 'matched'::text, 'ignored'::text, 'partial'::text])))
);

CREATE TABLE public.billing_periods (
    code character varying(20) NOT NULL,
    name character varying(60) NOT NULL,
    months smallint NOT NULL,
    price_factor numeric(6,3) NOT NULL,
    sort_order smallint DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    CONSTRAINT billing_periods_months_check CHECK ((months > 0)),
    CONSTRAINT billing_periods_price_factor_check CHECK ((price_factor > (0)::numeric))
);

CREATE TABLE public.bills_of_materials (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    code character varying(50) NOT NULL,
    name character varying(200) NOT NULL,
    description text,
    version character varying(20) DEFAULT '1.0'::character varying NOT NULL,
    output_quantity numeric(20,4) DEFAULT 1 NOT NULL,
    output_unit character varying(20) NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT bills_of_materials_output_quantity_check CHECK ((output_quantity > (0)::numeric))
);

CREATE TABLE public.bom_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    bom_id uuid NOT NULL,
    component_product_id uuid NOT NULL,
    quantity numeric(20,4) NOT NULL,
    unit character varying(20) NOT NULL,
    wastage_percent numeric(5,2) DEFAULT 0 NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT bom_items_quantity_check CHECK ((quantity > (0)::numeric)),
    CONSTRAINT bom_items_wastage_percent_check CHECK (((wastage_percent >= (0)::numeric) AND (wastage_percent <= (100)::numeric)))
);

CREATE TABLE public.cash_boxes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    description text,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    ledger_account_id uuid,
    custodian_name text,
    location text,
    is_active boolean DEFAULT true NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    accounting_detail_id uuid
);

CREATE TABLE public.check_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    check_id uuid NOT NULL,
    event_type text NOT NULL,
    event_date date NOT NULL,
    related_bank_account_id uuid,
    related_counterparty_id uuid,
    reason text,
    journal_entry_id uuid,
    fee_amount numeric(20,4) DEFAULT 0 NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid
);

CREATE TABLE public.checks (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    direction text NOT NULL,
    cheque_number character varying(30) NOT NULL,
    cheque_serial character varying(30),
    amount numeric(20,4) NOT NULL,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    issue_date date NOT NULL,
    due_date date NOT NULL,
    bank_name character varying(100) NOT NULL,
    branch_name character varying(100),
    bank_account_id uuid,
    counterparty_id uuid,
    counterparty_name character varying(255) NOT NULL,
    payer_name character varying(255),
    status text DEFAULT 'in_hand'::text NOT NULL,
    notes_account_id uuid,
    description text,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT checks_amount_check CHECK ((amount > (0)::numeric)),
    CONSTRAINT checks_check CHECK ((due_date >= issue_date)),
    CONSTRAINT checks_direction_check CHECK ((direction = ANY (ARRAY['received'::text, 'issued'::text])))
);

CREATE TABLE public.cheque_books (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    bank_account_id uuid NOT NULL,
    series_number text NOT NULL,
    start_number integer NOT NULL,
    end_number integer NOT NULL,
    received_date date DEFAULT CURRENT_DATE NOT NULL,
    notes text,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.cheques (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    direction public.cheque_direction NOT NULL,
    status public.cheque_status NOT NULL,
    cheque_number text NOT NULL,
    serial_number text,
    bank_account_id uuid,
    cheque_book_id uuid,
    bank_name text,
    branch_name text,
    issue_date date NOT NULL,
    due_date date NOT NULL,
    cleared_date date,
    amount numeric(20,2) NOT NULL,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    payer_name text NOT NULL,
    payer_id_no text,
    payee_name text,
    customer_id uuid,
    supplier_id uuid,
    sales_payment_id uuid,
    purchase_payment_id uuid,
    journal_entry_id uuid,
    bounce_journal_entry_id uuid,
    deposited_to_account_id uuid,
    deposited_at timestamp with time zone,
    cleared_at timestamp with time zone,
    bounced_at timestamp with time zone,
    bounce_reason text,
    description text,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.coa_default_accounts (
    code character varying(10) NOT NULL,
    parent_code character varying(10),
    level smallint NOT NULL,
    name character varying(255) NOT NULL,
    account_type public.account_type_enum,
    nature public.account_nature_enum,
    atr smallint,
    CONSTRAINT coa_default_accounts_atr_check CHECK (((atr >= 1) AND (atr <= 3))),
    CONSTRAINT coa_default_accounts_check CHECK (((level = 0) = (parent_code IS NULL))),
    CONSTRAINT coa_default_accounts_check1 CHECK (((level = 0) = (account_type IS NOT NULL))),
    CONSTRAINT coa_default_accounts_level_check CHECK (((level >= 0) AND (level <= 2)))
);

CREATE TABLE public.coa_default_moen_tafsili_types (
    moen_code character varying(10) NOT NULL,
    type_id smallint NOT NULL
);

CREATE TABLE public.coa_default_tafsilis (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    type_id smallint NOT NULL,
    moen_code character varying(10),
    code character varying(7) NOT NULL,
    name character varying(255) NOT NULL,
    CONSTRAINT coa_default_tafsilis_check CHECK (((type_id = 0) = (moen_code IS NOT NULL)))
);

CREATE TABLE public.commission_rules (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    scope text NOT NULL,
    scope_id uuid,
    commission_type text NOT NULL,
    rate numeric(10,4),
    fixed_amount numeric(20,4),
    base text DEFAULT 'net'::text NOT NULL,
    priority integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT commission_rules_base_check CHECK ((base = ANY (ARRAY['gross'::text, 'net'::text, 'collected'::text]))),
    CONSTRAINT commission_rules_commission_type_check CHECK ((commission_type = ANY (ARRAY['percentage'::text, 'fixed'::text, 'mixed'::text]))),
    CONSTRAINT commission_rules_scope_check CHECK ((scope = ANY (ARRAY['all'::text, 'category'::text, 'product'::text, 'customer'::text])))
);

CREATE TABLE public.commissions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    sales_document_id uuid NOT NULL,
    agent_type_snapshot text NOT NULL,
    agent_code_snapshot character varying(50),
    agent_name_snapshot character varying(200),
    base_amount numeric(20,4) NOT NULL,
    share_percent numeric(10,4) DEFAULT 100 NOT NULL,
    commission_type text NOT NULL,
    rate numeric(10,4),
    fixed_amount numeric(20,4),
    calculated_amount numeric(20,4) NOT NULL,
    status text DEFAULT 'pending'::text NOT NULL,
    approved_at timestamp with time zone,
    approved_by uuid,
    paid_at timestamp with time zone,
    paid_by uuid,
    payment_journal_id uuid,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    base text DEFAULT 'net'::text NOT NULL,
    CONSTRAINT commissions_base_check CHECK ((base = ANY (ARRAY['gross'::text, 'net'::text, 'collected'::text]))),
    CONSTRAINT commissions_commission_type_check CHECK ((commission_type = ANY (ARRAY['percentage'::text, 'fixed'::text, 'mixed'::text]))),
    CONSTRAINT commissions_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'paid'::text, 'cancelled'::text])))
);

CREATE TABLE public.company_posting_overrides (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    template_line_id uuid NOT NULL,
    moen_id uuid NOT NULL,
    tafsili_id uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid
);

CREATE TABLE public.contact_messages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(150) NOT NULL,
    email character varying(255),
    phone character varying(20),
    subject character varying(255),
    message text NOT NULL,
    status public.contact_status DEFAULT 'new'::public.contact_status NOT NULL,
    admin_note text,
    ip_address character varying(64),
    user_agent text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.cost_center_details (
    floating_sub_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    center_type text DEFAULT 'department'::text NOT NULL,
    annual_budget numeric(20,4) DEFAULT 0 NOT NULL,
    manager_user_id uuid,
    address text,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT cost_center_details_center_type_check CHECK ((center_type = ANY (ARRAY['branch'::text, 'department'::text, 'team'::text, 'machine'::text, 'product_line'::text, 'other'::text])))
);

CREATE TABLE public.coupon_usages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    coupon_id uuid NOT NULL,
    sales_document_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    discount_applied numeric(20,4) NOT NULL,
    used_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.currencies (
    code character varying(3) NOT NULL,
    name character varying(100) NOT NULL,
    symbol character varying(10) DEFAULT ''::character varying NOT NULL,
    decimal_places integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL
);

CREATE TABLE public.customer_order_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    order_id uuid NOT NULL,
    line_no integer NOT NULL,
    product_id uuid NOT NULL,
    product_name character varying(300) NOT NULL,
    product_code character varying(100),
    unit_label character varying(50),
    quantity numeric(20,4) NOT NULL,
    unit_price numeric(20,2) NOT NULL,
    discount_amount numeric(20,2) DEFAULT 0 NOT NULL,
    tax_rate numeric(5,2) DEFAULT 0 NOT NULL,
    line_total numeric(20,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT customer_order_lines_quantity_check CHECK ((quantity > (0)::numeric)),
    CONSTRAINT customer_order_lines_unit_price_check CHECK ((unit_price >= (0)::numeric))
);

CREATE TABLE public.customer_orders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    order_number character varying(30) NOT NULL,
    status public.customer_order_status DEFAULT 'pending_payment'::public.customer_order_status NOT NULL,
    customer_id uuid,
    customer_name character varying(200) NOT NULL,
    customer_phone character varying(50) NOT NULL,
    customer_email character varying(200),
    shipping_address text NOT NULL,
    shipping_city character varying(100),
    shipping_province character varying(100),
    shipping_postal_code character varying(20),
    customer_note text,
    subtotal numeric(20,2) DEFAULT 0 NOT NULL,
    discount_amount numeric(20,2) DEFAULT 0 NOT NULL,
    tax_amount numeric(20,2) DEFAULT 0 NOT NULL,
    shipping_amount numeric(20,2) DEFAULT 0 NOT NULL,
    total_amount numeric(20,2) DEFAULT 0 NOT NULL,
    payment_method public.customer_order_payment_method,
    payment_reference character varying(200),
    paid_at timestamp with time zone,
    sales_document_id uuid,
    placed_at timestamp with time zone DEFAULT now() NOT NULL,
    confirmed_at timestamp with time zone,
    shipped_at timestamp with time zone,
    delivered_at timestamp with time zone,
    cancelled_at timestamp with time zone,
    cancelled_reason text,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    payment_transaction_id uuid,
    shipping_method_id uuid,
    shipping_method_name text DEFAULT ''::text NOT NULL,
    tracking_code character varying(120) DEFAULT ''::character varying NOT NULL,
    tracking_carrier character varying(120) DEFAULT ''::character varying NOT NULL,
    stage_id uuid
);

CREATE TABLE public.customers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    customer_type text DEFAULT 'person'::text NOT NULL,
    phone text,
    email text,
    address text,
    postal_code text,
    city text,
    national_id text,
    tax_id text,
    economic_code text,
    credit_limit numeric(20,2) DEFAULT 0 NOT NULL,
    payment_terms_days integer DEFAULT 0 NOT NULL,
    receivable_account_id uuid,
    floating_sub_id uuid,
    is_active boolean DEFAULT true NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    latitude numeric(10,7),
    longitude numeric(10,7),
    accounting_detail_id uuid
);

CREATE TABLE public.dimension_budgets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    account_id uuid NOT NULL,
    dimension_type_id uuid NOT NULL,
    floating_sub_id uuid NOT NULL,
    annual_budget numeric(20,4) DEFAULT 0 NOT NULL,
    monthly_budget jsonb DEFAULT '[]'::jsonb NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.dimension_types (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(30) NOT NULL,
    name character varying(100) NOT NULL,
    is_system boolean DEFAULT false NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.discount_coupons (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(50) NOT NULL,
    name character varying(100) NOT NULL,
    description text,
    discount_type text NOT NULL,
    discount_value numeric(20,4) NOT NULL,
    min_invoice_amount numeric(20,4) DEFAULT 0,
    max_discount_amount numeric(20,4),
    valid_from date NOT NULL,
    valid_to date NOT NULL,
    max_usage_total integer,
    max_usage_per_customer integer DEFAULT 1,
    current_usage_count integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT discount_coupons_check CHECK ((valid_to >= valid_from)),
    CONSTRAINT discount_coupons_discount_type_check CHECK ((discount_type = ANY (ARRAY['percentage'::text, 'fixed'::text]))),
    CONSTRAINT discount_coupons_discount_value_check CHECK ((discount_value > (0)::numeric))
);

CREATE TABLE public.entry_templates (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(255) NOT NULL,
    description text,
    is_active boolean DEFAULT true NOT NULL,
    template_data jsonb NOT NULL,
    variables jsonb DEFAULT '[]'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.exchange_rates (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    from_currency character varying(3) NOT NULL,
    to_currency character varying(3) NOT NULL,
    rate numeric(28,8) NOT NULL,
    rate_date date NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT exchange_rates_rate_check CHECK ((rate > (0)::numeric))
);

CREATE TABLE public.fa_assets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    category_id uuid NOT NULL,
    asset_no character varying(50) NOT NULL,
    name character varying(200) NOT NULL,
    description text,
    serial_no character varying(100),
    purchase_date date NOT NULL,
    in_service_date date NOT NULL,
    acquisition_cost numeric(20,2) NOT NULL,
    salvage_value numeric(20,2) DEFAULT 0 NOT NULL,
    depreciation_method public.fa_depreciation_method DEFAULT 'straight_line'::public.fa_depreciation_method NOT NULL,
    useful_life_months integer NOT NULL,
    declining_rate numeric(7,4),
    total_units numeric(20,2),
    units_produced_to_date numeric(20,2) DEFAULT 0 NOT NULL,
    status public.fa_asset_status DEFAULT 'active'::public.fa_asset_status NOT NULL,
    location character varying(200),
    custodian_employee_id uuid,
    accumulated_depreciation numeric(20,2) DEFAULT 0 NOT NULL,
    last_depreciated_date date,
    disposal_date date,
    disposal_amount numeric(20,2),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fa_assets_acquisition_cost_check CHECK ((acquisition_cost > (0)::numeric)),
    CONSTRAINT fa_assets_salvage_value_check CHECK ((salvage_value >= (0)::numeric)),
    CONSTRAINT fa_assets_useful_life_months_check CHECK ((useful_life_months > 0))
);

CREATE TABLE public.fa_categories (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(20) NOT NULL,
    name character varying(150) NOT NULL,
    cost_account_code character varying(20),
    accumulated_dep_account_code character varying(20),
    dep_expense_account_code character varying(20),
    default_useful_life_years integer DEFAULT 5 NOT NULL,
    default_dep_method public.fa_depreciation_method DEFAULT 'straight_line'::public.fa_depreciation_method NOT NULL,
    default_salvage_percent numeric(5,2) DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fa_categories_default_salvage_percent_check CHECK (((default_salvage_percent >= (0)::numeric) AND (default_salvage_percent < (100)::numeric))),
    CONSTRAINT fa_categories_default_useful_life_years_check CHECK ((default_useful_life_years > 0))
);

CREATE TABLE public.fa_depreciation_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    period_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    category_id uuid NOT NULL,
    opening_book_value numeric(20,2) NOT NULL,
    depreciation_amount numeric(20,2) NOT NULL,
    closing_book_value numeric(20,2) NOT NULL,
    method_used public.fa_depreciation_method NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fa_depreciation_lines_depreciation_amount_check CHECK ((depreciation_amount >= (0)::numeric))
);

CREATE TABLE public.fa_depreciation_periods (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid,
    year_jalali integer NOT NULL,
    month_jalali integer NOT NULL,
    period_no character varying(20) NOT NULL,
    end_date date NOT NULL,
    status public.fa_period_status DEFAULT 'open'::public.fa_period_status NOT NULL,
    journal_entry_id uuid,
    finalized_at timestamp with time zone,
    finalized_by uuid,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fa_depreciation_periods_month_jalali_check CHECK (((month_jalali >= 1) AND (month_jalali <= 12))),
    CONSTRAINT fa_depreciation_periods_year_jalali_check CHECK (((year_jalali >= 1300) AND (year_jalali <= 1500)))
);

CREATE TABLE public.fa_disposals (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    disposal_no character varying(50) NOT NULL,
    disposal_type public.fa_disposal_type NOT NULL,
    disposal_date date NOT NULL,
    acquisition_cost_snapshot numeric(20,2) NOT NULL,
    accumulated_dep_snapshot numeric(20,2) NOT NULL,
    book_value_snapshot numeric(20,2) NOT NULL,
    sale_amount numeric(20,2) DEFAULT 0 NOT NULL,
    gain_loss numeric(20,2) DEFAULT 0 NOT NULL,
    buyer_name character varying(200),
    reason text,
    journal_entry_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fa_disposals_sale_amount_check CHECK ((sale_amount >= (0)::numeric))
);

CREATE TABLE public.fa_maintenance (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    maintenance_no character varying(50) NOT NULL,
    maintenance_type public.fa_maintenance_type DEFAULT 'repair'::public.fa_maintenance_type NOT NULL,
    maintenance_date date NOT NULL,
    description text NOT NULL,
    cost numeric(20,2) DEFAULT 0 NOT NULL,
    vendor character varying(200),
    capitalize boolean DEFAULT false NOT NULL,
    performed_by uuid,
    journal_entry_id uuid,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fa_maintenance_cost_check CHECK ((cost >= (0)::numeric))
);

CREATE TABLE public.fiscal_years (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(100) NOT NULL,
    start_date date NOT NULL,
    end_date date NOT NULL,
    status character varying(20) DEFAULT 'open'::character varying NOT NULL,
    closed_at timestamp with time zone,
    closed_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    closing_revenue_expense_entry_id uuid,
    closing_profit_loss_entry_id uuid,
    closing_balance_sheet_entry_id uuid,
    opening_entry_id uuid,
    retained_earnings_account_id uuid,
    current_profit_loss_account_id uuid,
    opening_balance_account_id uuid,
    closing_balance_account_id uuid,
    revenue_expense_closed_at timestamp with time zone,
    profit_loss_transferred_at timestamp with time zone,
    balance_sheet_closed_at timestamp with time zone,
    opening_entry_created_at timestamp with time zone,
    description text,
    CONSTRAINT fiscal_years_status_check CHECK (((status)::text = ANY ((ARRAY['open'::character varying, 'closing'::character varying, 'closed'::character varying, 'archived'::character varying])::text[]))),
    CONSTRAINT valid_dates CHECK ((end_date > start_date))
);

CREATE TABLE public.floating_subs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    dimension_type_id uuid NOT NULL,
    code character varying(50) NOT NULL,
    name character varying(255) NOT NULL,
    description text,
    is_active boolean DEFAULT true NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    parent_id uuid,
    level integer DEFAULT 0 NOT NULL,
    path text DEFAULT ''::text NOT NULL,
    price_list_id uuid,
    credit_limit numeric(20,4),
    latitude numeric(10,7),
    longitude numeric(10,7)
);

CREATE TABLE public.internal_transfers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    transfer_number integer NOT NULL,
    transfer_date date NOT NULL,
    from_type public.treasury_account_type NOT NULL,
    from_cash_box_id uuid,
    from_bank_id uuid,
    to_type public.treasury_account_type NOT NULL,
    to_cash_box_id uuid,
    to_bank_id uuid,
    amount numeric(20,2) NOT NULL,
    fee numeric(20,2) DEFAULT 0 NOT NULL,
    fee_account_id uuid,
    method public.treasury_method DEFAULT 'transfer'::public.treasury_method NOT NULL,
    reference text,
    description text,
    out_transaction_id uuid,
    in_transaction_id uuid,
    journal_entry_id uuid,
    is_voided boolean DEFAULT false NOT NULL,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL
);

CREATE TABLE public.inv_document_sequences (
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    document_type public.inv_doc_type NOT NULL,
    last_number integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.inventory_batches (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    batch_number text NOT NULL,
    manufacture_date date,
    expiry_date date,
    quantity numeric(20,4) DEFAULT 0 NOT NULL,
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.inventory_document_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    document_id uuid NOT NULL,
    line_no integer NOT NULL,
    product_id uuid NOT NULL,
    quantity numeric(20,4) NOT NULL,
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    total_cost numeric(20,4) DEFAULT 0 NOT NULL,
    description text,
    CONSTRAINT inventory_document_lines_quantity_check CHECK ((quantity > (0)::numeric))
);

CREATE TABLE public.inventory_documents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    document_type public.inv_doc_type NOT NULL,
    document_number integer NOT NULL,
    status public.inv_doc_status DEFAULT 'draft'::public.inv_doc_status NOT NULL,
    document_date date NOT NULL,
    source_warehouse_id uuid,
    destination_warehouse_id uuid,
    reference text,
    counterparty_id uuid,
    description text,
    journal_entry_id uuid,
    confirmed_at timestamp with time zone,
    confirmed_by uuid,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    counterparty_account_id uuid,
    reversal_journal_entry_id uuid
);

CREATE TABLE public.inventory_serials (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    warehouse_id uuid,
    serial_number text NOT NULL,
    status public.serial_status DEFAULT 'in_stock'::public.serial_status NOT NULL,
    batch_id uuid,
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    sold_at timestamp with time zone,
    note text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.inventory_settings (
    tenant_id uuid NOT NULL,
    default_inventory_account_id uuid,
    default_cogs_account_id uuid,
    default_revenue_account_id uuid,
    default_purchase_payable_account_id uuid,
    default_sales_receivable_account_id uuid,
    default_cash_account_id uuid,
    default_inventory_gain_account_id uuid,
    default_inventory_loss_account_id uuid,
    auto_post_journal boolean DEFAULT true NOT NULL,
    require_counterparty boolean DEFAULT false NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    allow_negative_stock boolean DEFAULT false NOT NULL
);

CREATE TABLE public.journal_aggregations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    aggregate_entry_id uuid NOT NULL,
    source_entry_id uuid NOT NULL,
    period_type character varying(20) NOT NULL,
    period_key character varying(20) NOT NULL,
    CONSTRAINT journal_aggregations_period_type_check CHECK (((period_type)::text = ANY ((ARRAY['daily'::character varying, 'weekly'::character varying, 'monthly'::character varying])::text[])))
);

CREATE TABLE public.journal_entries (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    document_number integer NOT NULL,
    journal_number integer,
    reference_number character varying(50),
    entry_date date NOT NULL,
    description text NOT NULL,
    status public.journal_status_enum DEFAULT 'draft'::public.journal_status_enum NOT NULL,
    source public.journal_source_enum DEFAULT 'manual'::public.journal_source_enum NOT NULL,
    source_ref uuid,
    total_debit numeric(28,4) DEFAULT 0 NOT NULL,
    total_credit numeric(28,4) DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid,
    posted_at timestamp with time zone,
    posted_by uuid,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    locked boolean DEFAULT false NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    deleted_at timestamp with time zone,
    deleted_by uuid,
    delete_reason text,
    import_batch_id uuid,
    posting_document_type_id uuid,
    source_module character varying(50),
    source_document_type character varying(64),
    source_document_id character varying(100),
    source_document_number character varying(100),
    source_revision bigint,
    CONSTRAINT journal_entries_check CHECK (((total_debit >= (0)::numeric) AND (total_credit >= (0)::numeric))),
    CONSTRAINT journal_entries_check1 CHECK (((status <> 'final'::public.journal_status_enum) OR ((total_debit = total_credit) AND (total_debit > (0)::numeric)))),
    CONSTRAINT journal_entries_check2 CHECK (((status <> 'final'::public.journal_status_enum) OR (journal_number IS NOT NULL)))
);

CREATE TABLE public.journal_entry_attachments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    entry_id uuid NOT NULL,
    file_name character varying(255) NOT NULL,
    content_type character varying(120) NOT NULL,
    size_bytes integer NOT NULL,
    storage_key text NOT NULL,
    uploaded_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT journal_entry_attachments_size_bytes_check CHECK (((size_bytes > 0) AND (size_bytes <= 512000)))
);

CREATE TABLE public.journal_line_dimensions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    line_id uuid NOT NULL,
    dimension_type_id uuid NOT NULL,
    floating_sub_id uuid NOT NULL
);

CREATE TABLE public.journal_line_tafsilis (
    line_id uuid NOT NULL,
    tafsili_id uuid NOT NULL,
    sort_order smallint DEFAULT 0 NOT NULL
);

CREATE TABLE public.journal_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    entry_id uuid NOT NULL,
    line_no integer NOT NULL,
    account_id uuid NOT NULL,
    description text,
    debit numeric(28,4) DEFAULT 0 NOT NULL,
    credit numeric(28,4) DEFAULT 0 NOT NULL,
    currency_code character varying(3),
    fc_amount numeric(28,4),
    exchange_rate numeric(28,8),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    template_line_id uuid,
    CONSTRAINT journal_lines_check CHECK ((((debit > (0)::numeric) AND (credit = (0)::numeric)) OR ((debit = (0)::numeric) AND (credit > (0)::numeric)))),
    CONSTRAINT journal_lines_check1 CHECK ((((currency_code IS NULL) AND (fc_amount IS NULL) AND (exchange_rate IS NULL)) OR ((currency_code IS NOT NULL) AND (fc_amount IS NOT NULL) AND (exchange_rate IS NOT NULL)))),
    CONSTRAINT journal_lines_credit_check CHECK ((credit >= (0)::numeric)),
    CONSTRAINT journal_lines_debit_check CHECK ((debit >= (0)::numeric))
);

CREATE TABLE public.journal_sequences (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    sequence_type public.sequence_type_enum NOT NULL,
    next_number integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT journal_sequences_next_number_check CHECK ((next_number >= 1))
);

CREATE TABLE public.ledger_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    parent_id uuid,
    code character varying(30) NOT NULL,
    name character varying(255) NOT NULL,
    description text,
    account_type public.account_type_enum NOT NULL,
    nature public.account_nature_enum NOT NULL,
    level integer DEFAULT 0 NOT NULL,
    path text NOT NULL,
    is_postable boolean DEFAULT false NOT NULL,
    is_system boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    required_dimensions jsonb DEFAULT '[]'::jsonb NOT NULL,
    allowed_dimensions jsonb DEFAULT '[]'::jsonb NOT NULL,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    is_cash boolean DEFAULT false NOT NULL,
    cash_flow_category text DEFAULT 'none'::text NOT NULL,
    atr smallint,
    rsv boolean DEFAULT false NOT NULL,
    CONSTRAINT chk_ledger_atr CHECK (((atr IS NULL) OR (atr = ANY (ARRAY[1, 2, 3])))),
    CONSTRAINT chk_no_self_parent CHECK ((id <> parent_id)),
    CONSTRAINT ledger_accounts_cash_flow_category_check CHECK ((cash_flow_category = ANY (ARRAY['operating'::text, 'investing'::text, 'financing'::text, 'none'::text])))
);

CREATE TABLE public.manufacturing_settings (
    tenant_id uuid NOT NULL,
    default_overhead_percent numeric(8,4) DEFAULT 0 NOT NULL,
    default_labor_per_unit numeric(20,2) DEFAULT 0 NOT NULL,
    overhead_account_id uuid,
    labor_account_id uuid,
    auto_apply_defaults boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.marketer_attributions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    marketer_agent_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    attributed_at date NOT NULL,
    valid_until date NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    CONSTRAINT marketer_attributions_status_check CHECK ((status = ANY (ARRAY['active'::text, 'expired'::text, 'revoked'::text])))
);

CREATE TABLE public.material_issue_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    issue_id uuid NOT NULL,
    product_id uuid NOT NULL,
    quantity numeric(20,4) NOT NULL,
    unit character varying(20) NOT NULL,
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    total_cost numeric(20,2) DEFAULT 0 NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT material_issue_items_quantity_check CHECK ((quantity > (0)::numeric))
);

CREATE TABLE public.material_issues (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    production_order_id uuid NOT NULL,
    issue_no character varying(50) NOT NULL,
    issue_date date NOT NULL,
    warehouse_id uuid,
    status public.material_issue_status DEFAULT 'draft'::public.material_issue_status NOT NULL,
    total_cost numeric(20,2) DEFAULT 0 NOT NULL,
    journal_entry_id uuid,
    notes text,
    posted_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.moadian_config (
    tenant_id uuid NOT NULL,
    economic_code text,
    taxpayer_id text,
    memory_id text,
    client_id text,
    private_key_pem text,
    environment text DEFAULT 'sandbox'::text NOT NULL,
    base_url text DEFAULT 'https://tp.tax.gov.ir'::text NOT NULL,
    is_active boolean DEFAULT false NOT NULL,
    cached_token text,
    cached_token_expires_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    org_public_key_pem text,
    org_key_id text
);

CREATE TABLE public.moadian_submissions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    sales_document_id uuid NOT NULL,
    ino text NOT NULL,
    irtaxid text,
    reference_number text,
    status public.moadian_submission_status DEFAULT 'pending'::public.moadian_submission_status NOT NULL,
    invoice_type integer DEFAULT 1 NOT NULL,
    invoice_subtype integer DEFAULT 1 NOT NULL,
    request_payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    response_payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    error_code text,
    error_message text,
    submitted_at timestamp with time zone,
    confirmed_at timestamp with time zone,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.module_dependencies (
    module_code character varying(20) NOT NULL,
    requires character varying(20) NOT NULL,
    CONSTRAINT module_dependencies_check CHECK (((module_code)::text <> (requires)::text))
);

CREATE TABLE public.module_features (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    module_code character varying(20) NOT NULL,
    feature_code character varying(40) NOT NULL,
    name character varying(120) NOT NULL,
    description text,
    sort_order smallint DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    price_irr bigint DEFAULT 0 NOT NULL,
    discount_percent numeric(5,2) DEFAULT 0 NOT NULL
);

CREATE TABLE public.module_prices (
    module_code character varying(20) NOT NULL,
    monthly_price numeric(15,0) DEFAULT 0 NOT NULL,
    lifetime_price numeric(15,0),
    annual_support_fee numeric(15,0),
    is_core boolean DEFAULT false NOT NULL,
    is_purchasable boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT module_prices_annual_support_fee_check CHECK ((annual_support_fee >= (0)::numeric)),
    CONSTRAINT module_prices_lifetime_price_check CHECK ((lifetime_price >= (0)::numeric)),
    CONSTRAINT module_prices_monthly_price_check CHECK ((monthly_price >= (0)::numeric))
);

CREATE TABLE public.modules (
    code character varying(20) NOT NULL,
    name character varying(100) NOT NULL,
    description text,
    sort_order smallint DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    is_sellable boolean DEFAULT true NOT NULL,
    price_irr bigint DEFAULT 0 NOT NULL,
    discount_percent numeric(5,2) DEFAULT 0 NOT NULL
);

CREATE TABLE public.moen_tafsili_types (
    tenant_id uuid NOT NULL,
    moen_id uuid NOT NULL,
    type_id smallint NOT NULL,
    CONSTRAINT chk_moen_type_not_dependent CHECK ((type_id <> 0))
);

CREATE TABLE public.notification_preferences (
    user_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    enabled_categories jsonb DEFAULT '["cheque", "budget", "bank", "adjustment", "fiscal", "system"]'::jsonb NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.notification_reads (
    notification_id uuid NOT NULL,
    user_id uuid NOT NULL,
    read_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.notifications (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid,
    category text NOT NULL,
    type text NOT NULL,
    severity text DEFAULT 'info'::text NOT NULL,
    title character varying(255) NOT NULL,
    message text NOT NULL,
    related_type character varying(50),
    related_id uuid,
    action_url text,
    action_label character varying(50),
    metadata jsonb DEFAULT '{}'::jsonb,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    source text DEFAULT 'manual'::text NOT NULL,
    dedup_key character varying(255),
    CONSTRAINT notifications_severity_check CHECK ((severity = ANY (ARRAY['info'::text, 'warning'::text, 'danger'::text, 'success'::text])))
);

CREATE TABLE public.order_stage_history (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    ref_type text NOT NULL,
    ref_id uuid NOT NULL,
    stage_id uuid,
    stage_name text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    sms_sent boolean DEFAULT false NOT NULL,
    changed_by uuid,
    changed_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.order_stages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name text NOT NULL,
    color text DEFAULT 'gray'::text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    is_final boolean DEFAULT false NOT NULL,
    notify_sms boolean DEFAULT false NOT NULL,
    sms_text text DEFAULT ''::text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pay_contracts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    contract_no character varying(50) NOT NULL,
    contract_type public.contract_type_t DEFAULT 'permanent'::public.contract_type_t NOT NULL,
    position_id uuid,
    start_date date NOT NULL,
    end_date date,
    working_days_per_month integer DEFAULT 30 NOT NULL,
    working_hours_per_day numeric(5,2) DEFAULT 8 NOT NULL,
    base_salary numeric(20,2) DEFAULT 0 NOT NULL,
    housing_allowance numeric(20,2) DEFAULT 0 NOT NULL,
    food_allowance numeric(20,2) DEFAULT 0 NOT NULL,
    child_allowance_per_child numeric(20,2) DEFAULT 0 NOT NULL,
    transportation_allowance numeric(20,2) DEFAULT 0 NOT NULL,
    other_allowances jsonb DEFAULT '[]'::jsonb NOT NULL,
    insurance_includes boolean DEFAULT true NOT NULL,
    tax_includes boolean DEFAULT true NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pay_departments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(50) NOT NULL,
    name character varying(200) NOT NULL,
    description text,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pay_employees (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    personnel_code character varying(50) NOT NULL,
    national_id character varying(20) NOT NULL,
    first_name character varying(100) NOT NULL,
    last_name character varying(100) NOT NULL,
    father_name character varying(100),
    birth_date date,
    gender public.employee_gender,
    marital_status public.marital_status_t,
    dependent_count integer DEFAULT 0 NOT NULL,
    child_count integer DEFAULT 0 NOT NULL,
    phone character varying(20),
    email character varying(200),
    address text,
    bank_name character varying(100),
    bank_account_no character varying(50),
    bank_sheba character varying(50),
    insurance_no character varying(50),
    tax_file_no character varying(50),
    hire_date date NOT NULL,
    termination_date date,
    termination_reason text,
    status public.employee_status DEFAULT 'active'::public.employee_status NOT NULL,
    department_id uuid,
    position_id uuid,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    accounting_detail_id uuid
);

CREATE TABLE public.pay_loans (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    loan_no character varying(50) NOT NULL,
    loan_type public.loan_type_t DEFAULT 'personal'::public.loan_type_t NOT NULL,
    principal_amount numeric(20,2) NOT NULL,
    installment_amount numeric(20,2) NOT NULL,
    installment_count integer NOT NULL,
    paid_installments integer DEFAULT 0 NOT NULL,
    start_date date NOT NULL,
    status public.loan_status DEFAULT 'active'::public.loan_status NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pay_loans_installment_amount_check CHECK ((installment_amount > (0)::numeric)),
    CONSTRAINT pay_loans_installment_count_check CHECK ((installment_count > 0)),
    CONSTRAINT pay_loans_principal_amount_check CHECK ((principal_amount > (0)::numeric))
);

CREATE TABLE public.pay_periods (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid,
    year_jalali integer NOT NULL,
    month_jalali integer NOT NULL,
    period_no character varying(20) NOT NULL,
    start_date date NOT NULL,
    end_date date NOT NULL,
    status public.payroll_period_status DEFAULT 'open'::public.payroll_period_status NOT NULL,
    journal_entry_id uuid,
    finalized_at timestamp with time zone,
    finalized_by uuid,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pay_periods_month_jalali_check CHECK (((month_jalali >= 1) AND (month_jalali <= 12)))
);

CREATE TABLE public.pay_positions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(50) NOT NULL,
    title character varying(200) NOT NULL,
    department_id uuid,
    description text,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pay_settings (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    year_jalali integer NOT NULL,
    minimum_wage_monthly numeric(20,2) DEFAULT 0 NOT NULL,
    minimum_housing numeric(20,2) DEFAULT 0 NOT NULL,
    minimum_food numeric(20,2) DEFAULT 0 NOT NULL,
    child_allowance_default numeric(20,2) DEFAULT 0 NOT NULL,
    insurance_employee_rate numeric(5,2) DEFAULT 7.00 NOT NULL,
    insurance_employer_rate numeric(5,2) DEFAULT 20.00 NOT NULL,
    unemployment_rate numeric(5,2) DEFAULT 3.00 NOT NULL,
    tax_exemption_monthly numeric(20,2) DEFAULT 0 NOT NULL,
    tax_brackets jsonb DEFAULT '[]'::jsonb NOT NULL,
    overtime_rate_multiplier numeric(5,2) DEFAULT 1.40 NOT NULL,
    salary_expense_account_id uuid,
    employer_insurance_account_id uuid,
    salary_payable_account_id uuid,
    insurance_payable_account_id uuid,
    tax_payable_account_id uuid,
    loan_receivable_account_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pay_slips (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    period_id uuid NOT NULL,
    employee_id uuid NOT NULL,
    contract_id uuid NOT NULL,
    slip_no character varying(50) NOT NULL,
    working_days numeric(5,2) DEFAULT 30 NOT NULL,
    vacation_days numeric(5,2) DEFAULT 0 NOT NULL,
    sick_days numeric(5,2) DEFAULT 0 NOT NULL,
    unpaid_leave_days numeric(5,2) DEFAULT 0 NOT NULL,
    overtime_hours numeric(8,2) DEFAULT 0 NOT NULL,
    base_salary_actual numeric(20,2) DEFAULT 0 NOT NULL,
    housing_allowance numeric(20,2) DEFAULT 0 NOT NULL,
    food_allowance numeric(20,2) DEFAULT 0 NOT NULL,
    child_allowance numeric(20,2) DEFAULT 0 NOT NULL,
    transportation_allowance numeric(20,2) DEFAULT 0 NOT NULL,
    overtime_amount numeric(20,2) DEFAULT 0 NOT NULL,
    bonus numeric(20,2) DEFAULT 0 NOT NULL,
    other_earnings jsonb DEFAULT '[]'::jsonb NOT NULL,
    total_earnings numeric(20,2) DEFAULT 0 NOT NULL,
    insurance_employee_share numeric(20,2) DEFAULT 0 NOT NULL,
    insurance_employer_share numeric(20,2) DEFAULT 0 NOT NULL,
    unemployment_insurance numeric(20,2) DEFAULT 0 NOT NULL,
    tax numeric(20,2) DEFAULT 0 NOT NULL,
    loan_deduction numeric(20,2) DEFAULT 0 NOT NULL,
    advance_deduction numeric(20,2) DEFAULT 0 NOT NULL,
    other_deductions jsonb DEFAULT '[]'::jsonb NOT NULL,
    total_deductions numeric(20,2) DEFAULT 0 NOT NULL,
    net_payable numeric(20,2) DEFAULT 0 NOT NULL,
    status public.payroll_slip_status DEFAULT 'draft'::public.payroll_slip_status NOT NULL,
    payment_method public.payroll_payment_method,
    payment_date date,
    payment_ref character varying(100),
    paid_at timestamp with time zone,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.payment_gateways (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    provider character varying(50) NOT NULL,
    is_enabled boolean DEFAULT false NOT NULL,
    is_sandbox boolean DEFAULT false NOT NULL,
    merchant_id_encrypted text NOT NULL,
    api_key_encrypted text,
    callback_url text,
    additional_config jsonb,
    is_default boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid
);

CREATE TABLE public.payment_transactions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    order_id uuid NOT NULL,
    provider character varying(50) NOT NULL,
    gateway_id uuid,
    status public.payment_transaction_status DEFAULT 'initiated'::public.payment_transaction_status NOT NULL,
    amount numeric(20,2) NOT NULL,
    currency_code character varying(10) DEFAULT 'IRR'::character varying NOT NULL,
    provider_authority text,
    provider_ref_id text,
    callback_url text,
    initiated_at timestamp with time zone DEFAULT now() NOT NULL,
    completed_at timestamp with time zone,
    failure_code character varying(50),
    failure_reason text,
    raw_initiate_response jsonb,
    raw_verify_response jsonb,
    client_ip character varying(45),
    user_agent text,
    version integer DEFAULT 1 NOT NULL,
    CONSTRAINT payment_transactions_amount_check CHECK ((amount > (0)::numeric))
);

CREATE TABLE public.period_locks (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    period character varying(7) NOT NULL,
    locked_at timestamp with time zone DEFAULT now() NOT NULL,
    locked_by uuid NOT NULL,
    reason text
);

CREATE TABLE public.permissions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code character varying(100) NOT NULL,
    module_code character varying(20),
    resource character varying(50) NOT NULL,
    action character varying(50) NOT NULL,
    description text
);

CREATE TABLE public.plan_modules (
    plan_id uuid NOT NULL,
    module_code character varying(20) NOT NULL,
    yearly_price numeric(15,2) NOT NULL,
    lifetime_price numeric(15,2),
    CONSTRAINT plan_modules_lifetime_price_check CHECK ((lifetime_price >= (0)::numeric)),
    CONSTRAINT plan_modules_yearly_price_check CHECK ((yearly_price >= (0)::numeric))
);

CREATE TABLE public.plans (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(100) NOT NULL,
    description text,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.platform_admins (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    username character varying(100) NOT NULL,
    password_hash character varying(255) NOT NULL,
    full_name character varying(150) NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    last_login_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pos_cashiers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    full_name character varying(150) NOT NULL,
    display_code character varying(20) NOT NULL,
    user_id uuid,
    pin_hash character varying(255) NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    last_login_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pos_devices (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(100) NOT NULL,
    terminal_id character varying(50),
    merchant_id character varying(50),
    bank_name character varying(100),
    bank_account_id uuid NOT NULL,
    receivable_account_id uuid,
    floating_sub_id uuid,
    is_active boolean DEFAULT true NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.pos_payments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    pos_sale_id uuid NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    method public.pos_payment_method NOT NULL,
    amount numeric(20,2) NOT NULL,
    details jsonb,
    cheque_id uuid,
    bank_account_id uuid,
    coupon_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pos_payments_amount_check CHECK ((amount >= (0)::numeric))
);

CREATE TABLE public.pos_registers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(100) NOT NULL,
    code character varying(20) NOT NULL,
    cash_account_id uuid,
    card_account_id uuid,
    revenue_account_id uuid,
    vat_account_id uuid,
    branch_id uuid,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cash_box_id uuid,
    bank_account_id uuid
);

CREATE TABLE public.pos_sales (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    sales_document_id uuid NOT NULL,
    session_id uuid NOT NULL,
    register_id uuid NOT NULL,
    cashier_id uuid NOT NULL,
    status public.pos_sale_status DEFAULT 'completed'::public.pos_sale_status NOT NULL,
    sale_number character varying(20) NOT NULL,
    total_amount numeric(20,2) NOT NULL,
    paid_amount numeric(20,2) DEFAULT 0 NOT NULL,
    change_amount numeric(20,2) DEFAULT 0 NOT NULL,
    customer_name character varying(200),
    notes text,
    receipt_printed boolean DEFAULT false NOT NULL,
    receipt_print_count integer DEFAULT 0 NOT NULL,
    returned_document_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    client_uuid uuid,
    offline_created_at timestamp with time zone,
    synced_at timestamp with time zone
);

CREATE TABLE public.pos_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    register_id uuid NOT NULL,
    cashier_id uuid NOT NULL,
    opened_at timestamp with time zone DEFAULT now() NOT NULL,
    closed_at timestamp with time zone,
    opening_cash numeric(18,2) NOT NULL,
    closing_cash_counted numeric(18,2),
    closing_cash_expected numeric(18,2),
    cash_variance numeric(18,2),
    total_sales numeric(18,2) DEFAULT 0 NOT NULL,
    total_cash numeric(18,2) DEFAULT 0 NOT NULL,
    total_card numeric(18,2) DEFAULT 0 NOT NULL,
    total_cheque numeric(18,2) DEFAULT 0 NOT NULL,
    total_other numeric(18,2) DEFAULT 0 NOT NULL,
    sales_count integer DEFAULT 0 NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chk_closed_after_opened CHECK (((closed_at IS NULL) OR (closed_at >= opened_at)))
);

CREATE TABLE public.pos_settlement_items (
    settlement_id uuid NOT NULL,
    transaction_id uuid NOT NULL,
    amount numeric(20,4) NOT NULL
);

CREATE TABLE public.pos_settlements (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    settlement_date date NOT NULL,
    device_id uuid,
    bank_account_id uuid NOT NULL,
    bank_transaction_id uuid,
    gross_amount numeric(20,4) NOT NULL,
    fee_amount numeric(20,4) DEFAULT 0 NOT NULL,
    net_amount numeric(20,4) NOT NULL,
    journal_entry_id uuid,
    status text DEFAULT 'matched'::text NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    CONSTRAINT pos_settlements_status_check CHECK ((status = ANY (ARRAY['matched'::text, 'disputed'::text])))
);

CREATE TABLE public.pos_transactions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    device_id uuid NOT NULL,
    transaction_date date NOT NULL,
    transaction_time time without time zone,
    amount numeric(20,4) NOT NULL,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    reference_number character varying(50),
    terminal_ref character varying(50),
    card_mask character varying(20),
    status text DEFAULT 'pending'::text NOT NULL,
    related_invoice_id uuid,
    related_invoice_type text,
    related_customer_id uuid,
    journal_entry_id uuid,
    reversal_journal_entry_id uuid,
    settlement_id uuid,
    imported_from text DEFAULT 'manual'::text NOT NULL,
    import_batch_id uuid,
    description text,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pos_transactions_amount_check CHECK ((amount > (0)::numeric)),
    CONSTRAINT pos_transactions_imported_from_check CHECK ((imported_from = ANY (ARRAY['manual'::text, 'file'::text, 'api'::text]))),
    CONSTRAINT pos_transactions_related_invoice_type_check CHECK ((related_invoice_type = ANY (ARRAY['sales'::text, 'purchase'::text, NULL::text]))),
    CONSTRAINT pos_transactions_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'settled'::text, 'reversed'::text, 'cancelled'::text])))
);

CREATE TABLE public.posting_admin_audit (
    id bigint NOT NULL,
    admin_id uuid,
    entity_type character varying(30) NOT NULL,
    entity_id uuid,
    action character varying(30) NOT NULL,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE SEQUENCE public.posting_admin_audit_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;

ALTER SEQUENCE public.posting_admin_audit_id_seq OWNED BY public.posting_admin_audit.id;

CREATE TABLE public.posting_contract_fields (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    document_type_id uuid NOT NULL,
    field_id uuid NOT NULL,
    is_required boolean DEFAULT true NOT NULL,
    sequence integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.posting_document_types (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code character varying(64) NOT NULL,
    title character varying(200) NOT NULL,
    description_template character varying(500) DEFAULT ''::character varying NOT NULL,
    status character varying(10) DEFAULT 'draft'::character varying NOT NULL,
    revision integer DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT posting_document_types_code_check CHECK (((code)::text ~ '^[A-Z][A-Z0-9_]*$'::text)),
    CONSTRAINT posting_document_types_status_check CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'active'::character varying, 'inactive'::character varying])::text[])))
);

CREATE TABLE public.posting_field_definitions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    key character varying(64) NOT NULL,
    field_type character varying(10) NOT NULL,
    title character varying(200) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT posting_field_definitions_field_type_check CHECK (((field_type)::text = ANY ((ARRAY['amount'::character varying, 'detail'::character varying])::text[]))),
    CONSTRAINT posting_field_definitions_key_check CHECK (((key)::text ~ '^[A-Z][A-Z0-9_]*$'::text))
);

CREATE TABLE public.posting_rules (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    event_type character varying(100) NOT NULL,
    name character varying(255) NOT NULL,
    description text,
    is_active boolean DEFAULT true NOT NULL,
    priority integer DEFAULT 0 NOT NULL,
    conditions jsonb DEFAULT '[]'::jsonb NOT NULL,
    postings jsonb NOT NULL,
    description_template text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.posting_template_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    document_type_id uuid NOT NULL,
    sequence integer NOT NULL,
    title character varying(200) NOT NULL,
    amount_field_id uuid NOT NULL,
    posting_side character varying(6) NOT NULL,
    default_moen_code character varying(10),
    detail_source character varying(12) DEFAULT 'none'::character varying NOT NULL,
    default_tafsili_id uuid,
    detail_field_id uuid,
    description_template character varying(500) DEFAULT ''::character varying NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT posting_template_lines_check CHECK ((((detail_source)::text <> 'from_request'::text) OR (detail_field_id IS NOT NULL))),
    CONSTRAINT posting_template_lines_check1 CHECK ((((detail_source)::text = 'from_request'::text) OR (detail_field_id IS NULL))),
    CONSTRAINT posting_template_lines_check2 CHECK ((((detail_source)::text = 'fixed'::text) OR (default_tafsili_id IS NULL))),
    CONSTRAINT posting_template_lines_detail_source_check CHECK (((detail_source)::text = ANY ((ARRAY['none'::character varying, 'fixed'::character varying, 'from_request'::character varying])::text[]))),
    CONSTRAINT posting_template_lines_posting_side_check CHECK (((posting_side)::text = ANY ((ARRAY['debit'::character varying, 'credit'::character varying])::text[])))
);

CREATE TABLE public.price_list_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    price_list_id uuid NOT NULL,
    product_id uuid NOT NULL,
    pricing_method text NOT NULL,
    absolute_price numeric(20,4),
    formula_multiplier numeric(10,6),
    formula_offset numeric(20,4),
    min_quantity numeric(20,4) DEFAULT 0,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT price_list_items_pricing_method_check CHECK ((pricing_method = ANY (ARRAY['absolute'::text, 'formula'::text])))
);

CREATE TABLE public.price_lists (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(100) NOT NULL,
    code character varying(50),
    description text,
    default_pricing_method text DEFAULT 'absolute'::text NOT NULL,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    fallback_to_product_price boolean DEFAULT true NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    valid_from date,
    valid_to date,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT price_lists_default_pricing_method_check CHECK ((default_pricing_method = ANY (ARRAY['absolute'::text, 'formula'::text])))
);

CREATE TABLE public.product_categories (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    parent_id uuid,
    name text NOT NULL,
    description text,
    path text DEFAULT ''::text NOT NULL,
    level integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    code text
);

CREATE TABLE public.product_images (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    thumb_url text NOT NULL,
    card_url text NOT NULL,
    large_url text NOT NULL,
    storage_keys jsonb DEFAULT '[]'::jsonb NOT NULL,
    width integer DEFAULT 0 NOT NULL,
    height integer DEFAULT 0 NOT NULL,
    alt_text text DEFAULT ''::text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    is_primary boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.product_locations (
    tenant_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    product_id uuid NOT NULL,
    location character varying(200) NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid,
    CONSTRAINT product_locations_location_check CHECK ((btrim((location)::text) <> ''::text))
);

CREATE TABLE public.product_option_values (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    option_id uuid NOT NULL,
    value text NOT NULL,
    price_delta numeric(20,4) DEFAULT 0 NOT NULL,
    delta_mode text DEFAULT 'fixed'::text NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL
);

CREATE TABLE public.product_options (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    key text NOT NULL,
    label text NOT NULL,
    kind text NOT NULL,
    role text DEFAULT ''::text NOT NULL,
    is_required boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    min_value numeric(20,4),
    max_value numeric(20,4),
    step_value numeric(20,4),
    default_value numeric(20,4),
    unit_label text DEFAULT ''::text NOT NULL,
    addon_price numeric(20,4) DEFAULT 0 NOT NULL,
    addon_price_mode text DEFAULT 'fixed'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT product_options_kind_chk CHECK ((kind = ANY (ARRAY['select'::text, 'number'::text, 'addon'::text])))
);

CREATE TABLE public.product_storefront (
    product_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    is_listed boolean DEFAULT false NOT NULL,
    online_price numeric(20,2),
    online_title character varying(300),
    online_description text,
    online_short_desc character varying(500),
    gallery_urls jsonb,
    is_featured boolean DEFAULT false NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    display_stock numeric(20,2),
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.product_units (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    unit_name text NOT NULL,
    conversion_to_base numeric(20,6) NOT NULL,
    barcode text DEFAULT ''::text NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT product_units_conversion_positive CHECK ((conversion_to_base > (0)::numeric))
);

CREATE TABLE public.production_order_costs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    production_order_id uuid NOT NULL,
    cost_type public.prod_cost_type NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    amount numeric(20,2) DEFAULT 0 NOT NULL,
    source_account_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.production_orders (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid,
    order_no character varying(50) NOT NULL,
    product_id uuid NOT NULL,
    bom_id uuid NOT NULL,
    planned_quantity numeric(20,4) NOT NULL,
    produced_quantity numeric(20,4) DEFAULT 0 NOT NULL,
    wasted_quantity numeric(20,4) DEFAULT 0 NOT NULL,
    source_warehouse_id uuid,
    destination_warehouse_id uuid,
    status public.production_order_status DEFAULT 'draft'::public.production_order_status NOT NULL,
    planned_start_date date,
    planned_end_date date,
    actual_start_date date,
    actual_end_date date,
    total_material_cost numeric(20,2) DEFAULT 0 NOT NULL,
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cost_alloc_method public.cost_alloc_method DEFAULT 'by_actual_materials'::public.cost_alloc_method NOT NULL,
    scrap_method public.scrap_cost_method DEFAULT 'absorb'::public.scrap_cost_method NOT NULL,
    overhead_cost numeric(20,2) DEFAULT 0 NOT NULL,
    labor_cost numeric(20,2) DEFAULT 0 NOT NULL,
    total_cost numeric(20,2) DEFAULT 0 NOT NULL,
    sales_document_id uuid,
    sales_line_id uuid,
    CONSTRAINT production_orders_planned_quantity_check CHECK ((planned_quantity > (0)::numeric))
);

CREATE TABLE public.production_receipts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    production_order_id uuid NOT NULL,
    receipt_no character varying(50) NOT NULL,
    receipt_date date NOT NULL,
    warehouse_id uuid,
    quantity numeric(20,4) NOT NULL,
    wasted_quantity numeric(20,4) DEFAULT 0 NOT NULL,
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    total_cost numeric(20,2) DEFAULT 0 NOT NULL,
    status public.production_receipt_status DEFAULT 'draft'::public.production_receipt_status NOT NULL,
    journal_entry_id uuid,
    notes text,
    posted_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT production_receipts_quantity_check CHECK ((quantity > (0)::numeric))
);

CREATE TABLE public.products (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    category_id uuid,
    code text NOT NULL,
    name text NOT NULL,
    description text,
    product_type public.product_type DEFAULT 'goods'::public.product_type NOT NULL,
    base_unit text DEFAULT 'عدد'::text NOT NULL,
    track_stock boolean DEFAULT true NOT NULL,
    max_stock_level numeric(20,4),
    reorder_point numeric(20,4),
    barcode text,
    image_url text,
    tax_rate numeric(5,2) DEFAULT 0 NOT NULL,
    inventory_account_id uuid,
    cogs_account_id uuid,
    revenue_account_id uuid,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    tracking_mode public.product_tracking_mode DEFAULT 'none'::public.product_tracking_mode NOT NULL,
    pricing_mode text DEFAULT 'fixed'::text NOT NULL,
    base_price numeric(20,4) DEFAULT 0 NOT NULL,
    pricing_unit_label text DEFAULT ''::text NOT NULL,
    parent_product_id uuid,
    has_variants boolean DEFAULT false NOT NULL,
    variant_attrs jsonb,
    variant_label text DEFAULT ''::text NOT NULL,
    production_mode text DEFAULT 'none'::text NOT NULL,
    mto_quantity_source text DEFAULT 'quantity'::text NOT NULL,
    CONSTRAINT products_variant_one_level CHECK ((NOT ((has_variants = true) AND (parent_product_id IS NOT NULL))))
);

CREATE TABLE public.purchase_document_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    document_id uuid NOT NULL,
    line_no integer NOT NULL,
    product_id uuid NOT NULL,
    description text,
    quantity numeric(20,4) NOT NULL,
    unit_price numeric(20,2) NOT NULL,
    discount_pct numeric(5,2) DEFAULT 0 NOT NULL,
    discount_amount numeric(20,2) DEFAULT 0 NOT NULL,
    tax_rate numeric(5,2) DEFAULT 0 NOT NULL,
    tax_amount numeric(20,2) DEFAULT 0 NOT NULL,
    line_total numeric(20,2) NOT NULL
);

CREATE TABLE public.purchase_documents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    document_type public.purchase_doc_type NOT NULL,
    document_number integer NOT NULL,
    status public.purchase_doc_status DEFAULT 'draft'::public.purchase_doc_status NOT NULL,
    document_date date NOT NULL,
    due_date date,
    supplier_id uuid NOT NULL,
    warehouse_id uuid,
    reference text,
    description text,
    parent_document_id uuid,
    subtotal numeric(20,2) DEFAULT 0 NOT NULL,
    discount_amount numeric(20,2) DEFAULT 0 NOT NULL,
    overall_discount numeric(20,2) DEFAULT 0 NOT NULL,
    overall_discount_pct numeric(5,2) DEFAULT 0 NOT NULL,
    tax_amount numeric(20,2) DEFAULT 0 NOT NULL,
    total_amount numeric(20,2) DEFAULT 0 NOT NULL,
    paid_amount numeric(20,2) DEFAULT 0 NOT NULL,
    journal_entry_id uuid,
    inventory_doc_id uuid,
    reversal_journal_entry_id uuid,
    confirmed_at timestamp with time zone,
    confirmed_by uuid,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.purchase_payment_allocations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    payment_id uuid NOT NULL,
    purchase_document_id uuid NOT NULL,
    amount numeric(20,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.purchase_payments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    payment_number integer NOT NULL,
    payment_date date NOT NULL,
    supplier_id uuid NOT NULL,
    purchase_document_id uuid,
    method public.purchase_payment_method DEFAULT 'cash'::public.purchase_payment_method NOT NULL,
    amount numeric(20,2) NOT NULL,
    reference text,
    description text,
    cash_account_id uuid,
    journal_entry_id uuid,
    reversal_journal_entry_id uuid,
    is_voided boolean DEFAULT false NOT NULL,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL
);

CREATE TABLE public.purchases_settings (
    tenant_id uuid NOT NULL,
    default_payable_account_id uuid,
    default_cash_account_id uuid,
    default_purchase_account_id uuid,
    default_tax_account_id uuid,
    default_warehouse_id uuid,
    default_supplier_floating_sub_id uuid,
    default_tax_rate numeric(5,2) DEFAULT 9 NOT NULL,
    require_supplier_code boolean DEFAULT false NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.recurring_entries (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    template_id uuid NOT NULL,
    name character varying(255) NOT NULL,
    frequency character varying(20) NOT NULL,
    day_of_month integer,
    day_of_week integer,
    start_date date NOT NULL,
    end_date date,
    last_run_date date,
    next_run_date date,
    is_active boolean DEFAULT true NOT NULL,
    variable_values jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    CONSTRAINT recurring_entries_frequency_check CHECK (((frequency)::text = ANY ((ARRAY['daily'::character varying, 'weekly'::character varying, 'monthly'::character varying, 'yearly'::character varying])::text[])))
);

CREATE TABLE public.role_permissions (
    role_id uuid NOT NULL,
    permission_id uuid NOT NULL
);

CREATE TABLE public.roles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid,
    name character varying(100) NOT NULL,
    description text,
    is_system boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chk_system_role_no_tenant CHECK ((((is_system = true) AND (tenant_id IS NULL)) OR (is_system = false)))
);

CREATE TABLE public.sales_agents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid,
    code character varying(50) NOT NULL,
    full_name character varying(200) NOT NULL,
    national_code character varying(20),
    phone character varying(50),
    email character varying(100),
    address text,
    agent_type text NOT NULL,
    territory text,
    can_issue_invoices boolean DEFAULT false NOT NULL,
    visit_allowance_per_day numeric(20,4),
    default_commission_type text,
    default_commission_rate numeric(10,4),
    default_fixed_per_invoice numeric(20,4),
    default_commission_base text,
    marketer_validity_months integer,
    status text DEFAULT 'active'::text NOT NULL,
    hire_date date,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sales_agents_agent_type_check CHECK ((agent_type = ANY (ARRAY['sales_rep'::text, 'visitor'::text, 'marketer'::text]))),
    CONSTRAINT sales_agents_default_commission_base_check CHECK ((default_commission_base = ANY (ARRAY['gross'::text, 'net'::text, 'collected'::text, NULL::text]))),
    CONSTRAINT sales_agents_default_commission_type_check CHECK ((default_commission_type = ANY (ARRAY['percentage'::text, 'fixed'::text, 'mixed'::text, NULL::text]))),
    CONSTRAINT sales_agents_status_check CHECK ((status = ANY (ARRAY['active'::text, 'inactive'::text])))
);

CREATE TABLE public.sales_document_agents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    sales_document_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    share_percent numeric(10,4) DEFAULT 100 NOT NULL,
    is_primary boolean DEFAULT false NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sales_document_agents_share_percent_check CHECK (((share_percent > (0)::numeric) AND (share_percent <= (100)::numeric)))
);

CREATE TABLE public.sales_document_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    document_id uuid NOT NULL,
    line_no integer NOT NULL,
    product_id uuid NOT NULL,
    quantity numeric(20,4) NOT NULL,
    unit_price numeric(20,2) NOT NULL,
    discount_pct numeric(5,2) DEFAULT 0 NOT NULL,
    discount_amount numeric(20,2) DEFAULT 0 NOT NULL,
    tax_rate numeric(5,2) DEFAULT 0 NOT NULL,
    tax_amount numeric(20,2) DEFAULT 0 NOT NULL,
    line_subtotal numeric(20,2) DEFAULT 0 NOT NULL,
    line_total numeric(20,2) DEFAULT 0 NOT NULL,
    description text,
    base_unit_price numeric(20,4),
    item_discount_type text,
    item_discount_value numeric(20,4) DEFAULT 0,
    item_discount_amount numeric(20,4) DEFAULT 0,
    unit_name text DEFAULT ''::text NOT NULL,
    unit_quantity numeric(20,4) DEFAULT 0 NOT NULL,
    conversion_factor numeric(20,6) DEFAULT 1 NOT NULL,
    options_snapshot jsonb,
    options_summary text DEFAULT ''::text NOT NULL,
    CONSTRAINT sales_document_lines_item_discount_type_check CHECK ((item_discount_type = ANY (ARRAY['percentage'::text, 'fixed'::text, NULL::text]))),
    CONSTRAINT sales_document_lines_quantity_check CHECK ((quantity > (0)::numeric))
);

CREATE TABLE public.sales_document_sequences (
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    document_type public.sales_doc_type NOT NULL,
    last_number integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.sales_documents (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    document_type public.sales_doc_type NOT NULL,
    document_number integer NOT NULL,
    status public.sales_doc_status DEFAULT 'draft'::public.sales_doc_status NOT NULL,
    document_date date NOT NULL,
    due_date date,
    customer_id uuid NOT NULL,
    warehouse_id uuid,
    reference text,
    description text,
    parent_document_id uuid,
    subtotal numeric(20,2) DEFAULT 0 NOT NULL,
    discount_amount numeric(20,2) DEFAULT 0 NOT NULL,
    tax_amount numeric(20,2) DEFAULT 0 NOT NULL,
    total_amount numeric(20,2) DEFAULT 0 NOT NULL,
    paid_amount numeric(20,2) DEFAULT 0 NOT NULL,
    journal_entry_id uuid,
    inventory_doc_id uuid,
    reversal_journal_entry_id uuid,
    confirmed_at timestamp with time zone,
    confirmed_by uuid,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    overall_discount numeric(20,2) DEFAULT 0 NOT NULL,
    overall_discount_pct numeric(5,2) DEFAULT 0 NOT NULL,
    moadian_irtaxid text,
    moadian_reference text,
    moadian_status public.moadian_submission_status,
    moadian_submitted_at timestamp with time zone,
    price_list_id uuid,
    doc_discount_type text,
    doc_discount_value numeric(20,4) DEFAULT 0,
    doc_discount_amount numeric(20,4) DEFAULT 0,
    coupon_id uuid,
    coupon_discount_amount numeric(20,4) DEFAULT 0,
    total_discount_amount numeric(20,4) DEFAULT 0,
    sales_agent_id uuid,
    agent_role_snapshot text,
    creation_latitude numeric(10,7),
    creation_longitude numeric(10,7),
    signature_data_url text,
    signed_at timestamp with time zone,
    settlement_method text DEFAULT 'credit'::text NOT NULL,
    settlement_account_id uuid,
    auto_payment_id uuid,
    stage_id uuid,
    CONSTRAINT sales_documents_doc_discount_type_check CHECK ((doc_discount_type = ANY (ARRAY['percentage'::text, 'fixed'::text, NULL::text])))
);

CREATE TABLE public.sales_line_attachments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    line_id uuid NOT NULL,
    file_name text NOT NULL,
    file_url text NOT NULL,
    storage_key text NOT NULL,
    content_type text DEFAULT ''::text NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.sales_payment_allocations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    payment_id uuid NOT NULL,
    sales_document_id uuid NOT NULL,
    amount numeric(20,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sales_payment_allocations_amount_check CHECK ((amount > (0)::numeric))
);

CREATE TABLE public.sales_payment_sequences (
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    last_number integer DEFAULT 0 NOT NULL
);

CREATE TABLE public.sales_payments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    payment_number integer NOT NULL,
    payment_date date NOT NULL,
    customer_id uuid NOT NULL,
    sales_document_id uuid,
    method public.payment_method NOT NULL,
    amount numeric(20,2) NOT NULL,
    reference text,
    description text,
    cash_account_id uuid,
    journal_entry_id uuid,
    reversal_journal_entry_id uuid,
    status public.sales_doc_status DEFAULT 'confirmed'::public.sales_doc_status NOT NULL,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sales_payments_amount_check CHECK ((amount > (0)::numeric))
);

CREATE TABLE public.sales_settings (
    tenant_id uuid NOT NULL,
    default_warehouse_id uuid,
    default_receivable_account_id uuid,
    default_revenue_account_id uuid,
    default_tax_payable_account_id uuid,
    default_discount_account_id uuid,
    default_cash_account_id uuid,
    default_tax_rate numeric(5,2) DEFAULT 9.00 NOT NULL,
    auto_post_journal boolean DEFAULT true NOT NULL,
    auto_create_inventory_doc boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    commission_expense_account_id uuid,
    commission_payable_account_id uuid
);

CREATE TABLE public.sales_settlement_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    document_id uuid NOT NULL,
    method text NOT NULL,
    amount numeric(20,2) NOT NULL,
    cash_account_id uuid,
    reference text,
    sort_order integer DEFAULT 0 NOT NULL,
    auto_payment_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sales_settlement_lines_amount_check CHECK ((amount > (0)::numeric))
);

CREATE TABLE public.shipping_methods (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(120) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    cost_type character varying(20) DEFAULT 'flat'::character varying NOT NULL,
    base_cost numeric(18,0) DEFAULT 0 NOT NULL,
    free_above numeric(18,0),
    estimated_days character varying(60) DEFAULT ''::character varying NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.stock_count_lines (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    count_id uuid NOT NULL,
    product_id uuid NOT NULL,
    system_quantity numeric(20,4) DEFAULT 0 NOT NULL,
    counted_quantity numeric(20,4),
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.stock_counts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    count_number text NOT NULL,
    count_date date DEFAULT CURRENT_DATE NOT NULL,
    status public.stock_count_status DEFAULT 'draft'::public.stock_count_status NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    adjustment_in_doc_id uuid,
    adjustment_out_doc_id uuid,
    created_by uuid,
    completed_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.stock_items (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    product_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    quantity numeric(20,4) DEFAULT 0 NOT NULL,
    avg_cost numeric(20,4) DEFAULT 0 NOT NULL,
    total_value numeric(20,4) DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.stock_movements (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    document_id uuid NOT NULL,
    document_line_id uuid,
    movement_type public.stock_movement_type NOT NULL,
    movement_date date NOT NULL,
    product_id uuid NOT NULL,
    warehouse_id uuid NOT NULL,
    quantity numeric(20,4) NOT NULL,
    unit_cost numeric(20,4) DEFAULT 0 NOT NULL,
    total_cost numeric(20,4) DEFAULT 0 NOT NULL,
    balance_after_qty numeric(20,4) DEFAULT 0 NOT NULL,
    balance_after_value numeric(20,4) DEFAULT 0 NOT NULL,
    avg_cost_after numeric(20,4) DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    batch_id uuid
);

CREATE TABLE public.store_credit_movements (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    store_credit_id uuid NOT NULL,
    direction character varying(10) NOT NULL,
    amount numeric(20,2) NOT NULL,
    source character varying(50) NOT NULL,
    reference_id uuid,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    CONSTRAINT store_credit_movements_amount_check CHECK ((amount > (0)::numeric)),
    CONSTRAINT store_credit_movements_direction_check CHECK (((direction)::text = ANY ((ARRAY['credit'::character varying, 'debit'::character varying])::text[])))
);

CREATE TABLE public.store_credits (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    balance numeric(20,2) DEFAULT 0 NOT NULL,
    notes text,
    expires_at date,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chk_balance_nonneg CHECK ((balance >= (0)::numeric))
);

CREATE TABLE public.storefront_settings (
    tenant_id uuid NOT NULL,
    is_enabled boolean DEFAULT false NOT NULL,
    display_name character varying(200),
    tagline character varying(300),
    description text,
    logo_url text,
    cover_url text,
    theme_color character varying(20) DEFAULT '#15803d'::character varying,
    contact_phone character varying(50),
    contact_email character varying(200),
    address text,
    instagram_handle character varying(100),
    telegram_handle character varying(100),
    currency_label character varying(20) DEFAULT 'تومان'::character varying NOT NULL,
    min_order_amount numeric(20,2) DEFAULT 0 NOT NULL,
    allow_guest_checkout boolean DEFAULT true NOT NULL,
    delivery_note text,
    cash_on_delivery boolean DEFAULT true NOT NULL,
    online_payment boolean DEFAULT false NOT NULL,
    meta_title character varying(200),
    meta_description character varying(500),
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_by uuid
);

CREATE TABLE public.subscription_payments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    plan_id uuid,
    amount_irr bigint NOT NULL,
    status public.payment_status DEFAULT 'pending'::public.payment_status NOT NULL,
    gateway character varying(20) DEFAULT 'zarinpal'::character varying NOT NULL,
    gateway_authority character varying(100),
    gateway_ref_id character varying(100),
    gateway_card_pan character varying(30),
    gateway_response jsonb,
    activated_subscription_id uuid,
    initiated_at timestamp with time zone DEFAULT now() NOT NULL,
    paid_at timestamp with time zone,
    verified_at timestamp with time zone,
    failed_at timestamp with time zone,
    failure_reason text,
    initiated_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    module_cart jsonb,
    billing_type character varying(20),
    period_months smallint,
    with_support boolean DEFAULT false NOT NULL
);

CREATE TABLE public.subscription_plans (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code character varying(50) NOT NULL,
    name character varying(100) NOT NULL,
    description text,
    duration_days integer NOT NULL,
    price_irr bigint NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    limits jsonb DEFAULT '{}'::jsonb NOT NULL,
    display_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    discount_percent numeric(5,2) DEFAULT 0 NOT NULL,
    CONSTRAINT subscription_plans_discount_percent_check CHECK (((discount_percent >= (0)::numeric) AND (discount_percent <= (100)::numeric)))
);

CREATE TABLE public.subscriptions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    plan_id uuid,
    status public.subscription_status DEFAULT 'trial'::public.subscription_status NOT NULL,
    trial_starts_at timestamp with time zone DEFAULT now() NOT NULL,
    trial_ends_at timestamp with time zone NOT NULL,
    current_period_start timestamp with time zone,
    current_period_end timestamp with time zone,
    has_used_trial boolean DEFAULT true NOT NULL,
    cancelled_at timestamp with time zone,
    cancel_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.suppliers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    supplier_type text DEFAULT 'person'::text NOT NULL,
    phone text,
    email text,
    address text,
    postal_code text,
    city text,
    national_id text,
    tax_id text,
    economic_code text,
    payment_terms_days integer DEFAULT 0 NOT NULL,
    payable_account_id uuid,
    floating_sub_id uuid,
    is_active boolean DEFAULT true NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    accounting_detail_id uuid
);

CREATE TABLE public.system_currencies (
    code character varying(10) NOT NULL,
    name character varying(100) NOT NULL,
    symbol character varying(10),
    decimal_places smallint DEFAULT 0 NOT NULL
);

CREATE TABLE public.tafsili_accounts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    type_id smallint NOT NULL,
    moen_id uuid,
    code character varying(7) NOT NULL,
    name character varying(255) NOT NULL,
    rsv boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chk_tafsili_scope CHECK ((((type_id = 0) AND (moen_id IS NOT NULL)) OR ((type_id <> 0) AND (moen_id IS NULL)))),
    CONSTRAINT tafsili_accounts_code_check CHECK (((code)::text ~ '^[0-9]{7}$'::text))
);

CREATE TABLE public.tafsili_types (
    id smallint NOT NULL,
    name character varying(80) NOT NULL,
    sort_order smallint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tafsili_types_id_check CHECK ((id >= 0))
);

CREATE TABLE public.tenant_backup_schedules (
    tenant_id uuid NOT NULL,
    is_active boolean DEFAULT false NOT NULL,
    frequency public.backup_frequency DEFAULT 'weekly'::public.backup_frequency NOT NULL,
    format public.backup_format DEFAULT 'json'::public.backup_format NOT NULL,
    retention_count integer DEFAULT 5 NOT NULL,
    email_to text,
    run_hour integer DEFAULT 3 NOT NULL,
    last_run_at timestamp with time zone,
    next_run_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.tenant_backups (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    format public.backup_format NOT NULL,
    status public.backup_status DEFAULT 'pending'::public.backup_status NOT NULL,
    file_path text,
    file_size_bytes bigint,
    sha256 text,
    is_scheduled boolean DEFAULT false NOT NULL,
    table_counts jsonb,
    error_message text,
    email_sent_to text,
    email_sent_at timestamp with time zone,
    created_by uuid,
    started_at timestamp with time zone,
    completed_at timestamp with time zone,
    expires_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.tenant_currencies (
    tenant_id uuid NOT NULL,
    currency_code character varying(10) NOT NULL,
    is_base boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL
);

CREATE TABLE public.tenant_invitations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    invited_by uuid NOT NULL,
    phone character varying(20),
    email character varying(255),
    full_name character varying(150),
    channel character varying(10) DEFAULT 'sms'::character varying NOT NULL,
    token character varying(64) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    accepted_at timestamp with time zone,
    accepted_by_user_id uuid,
    revoked_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT tenant_invitations_channel_check CHECK (((channel)::text = ANY ((ARRAY['sms'::character varying, 'email'::character varying])::text[]))),
    CONSTRAINT tenant_invitations_check CHECK (((phone IS NOT NULL) OR (email IS NOT NULL))),
    CONSTRAINT tenant_invitations_check1 CHECK (((((channel)::text = 'sms'::text) AND (phone IS NOT NULL)) OR (((channel)::text = 'email'::text) AND (email IS NOT NULL))))
);

CREATE TABLE public.tenant_limits (
    tenant_id uuid NOT NULL,
    max_users integer,
    max_invoices_mo integer,
    max_storage_mb integer,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.tenant_module_overrides (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    module_code character varying(20) NOT NULL,
    feature_code character varying(40),
    is_enabled boolean NOT NULL,
    note text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.tenant_settings (
    tenant_id uuid NOT NULL,
    base_currency_code character varying(10) DEFAULT 'IRR'::character varying NOT NULL,
    fiscal_year_start smallint DEFAULT 1 NOT NULL,
    date_format character varying(20) DEFAULT 'jalali'::character varying NOT NULL,
    language character varying(10) DEFAULT 'fa'::character varying NOT NULL,
    timezone character varying(50) DEFAULT 'Asia/Tehran'::character varying NOT NULL,
    decimal_places smallint DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    numbering_mode text DEFAULT 'gap_allowed'::text NOT NULL,
    fx_gain_account_id uuid,
    fx_loss_account_id uuid,
    rate_source text DEFAULT 'manual'::text NOT NULL,
    notes_receivable_account_id uuid,
    notes_payable_account_id uuid,
    notes_in_collection_account_id uuid,
    pos_receivable_account_id uuid,
    pos_fee_account_id uuid,
    pos_revenue_account_id uuid,
    CONSTRAINT tenant_settings_date_format_check CHECK (((date_format)::text = ANY ((ARRAY['jalali'::character varying, 'gregorian'::character varying])::text[]))),
    CONSTRAINT tenant_settings_decimal_places_check CHECK (((decimal_places >= 0) AND (decimal_places <= 4))),
    CONSTRAINT tenant_settings_fiscal_year_start_check CHECK (((fiscal_year_start >= 1) AND (fiscal_year_start <= 12))),
    CONSTRAINT tenant_settings_language_check CHECK (((language)::text = ANY ((ARRAY['fa'::character varying, 'en'::character varying])::text[]))),
    CONSTRAINT tenant_settings_numbering_mode_check CHECK ((numbering_mode = ANY (ARRAY['gap_allowed'::text, 'compact'::text]))),
    CONSTRAINT tenant_settings_rate_source_check CHECK ((rate_source = ANY (ARRAY['manual'::text, 'cbi'::text, 'tgju'::text])))
);

CREATE TABLE public.tenant_subscriptions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    module_code character varying(20) NOT NULL,
    billing_type character varying(20) NOT NULL,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone,
    is_active boolean DEFAULT true NOT NULL,
    price_paid numeric(15,2),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    billing_period character varying(20),
    support_until timestamp with time zone,
    is_trial boolean DEFAULT false NOT NULL,
    auto_renew boolean DEFAULT false NOT NULL,
    cancelled_at timestamp with time zone,
    note text,
    CONSTRAINT tenant_subscriptions_billing_type_check CHECK (((billing_type)::text = ANY ((ARRAY['monthly'::character varying, 'quarterly'::character varying, 'biannual'::character varying, 'annual'::character varying, 'yearly'::character varying, 'lifetime'::character varying, 'trial'::character varying])::text[])))
);

CREATE TABLE public.tenant_users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    is_owner boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    joined_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.tenants (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    owner_id uuid NOT NULL,
    name character varying(200) NOT NULL,
    legal_name character varying(200),
    national_id character varying(20),
    tax_id character varying(20),
    logo_url text,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    subdomain character varying(63),
    business_type text DEFAULT 'company'::text NOT NULL,
    ui_mode text DEFAULT 'full'::text NOT NULL,
    onboarding_completed_at timestamp with time zone,
    CONSTRAINT chk_tenants_subdomain_format CHECK (((subdomain IS NULL) OR (((subdomain)::text ~ '^[a-z0-9]([a-z0-9-]*[a-z0-9])?$'::text) AND ((length((subdomain)::text) >= 2) AND (length((subdomain)::text) <= 63)))))
);

CREATE TABLE public.ticket_attachments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    message_id uuid,
    file_url text NOT NULL,
    file_name character varying(255) NOT NULL,
    content_type character varying(100) DEFAULT ''::character varying NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    uploaded_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.ticket_categories (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(40) NOT NULL,
    name character varying(120) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    department_id uuid,
    sort_order smallint DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.ticket_department_members (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    department_id uuid NOT NULL,
    user_id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.ticket_departments (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(40) NOT NULL,
    name character varying(120) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    lead_user_id uuid,
    sort_order smallint DEFAULT 0 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.ticket_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    actor_id uuid,
    actor_admin_id uuid,
    actor_kind character varying(20) DEFAULT 'user'::character varying NOT NULL,
    event_type character varying(40) NOT NULL,
    from_value text DEFAULT ''::text NOT NULL,
    to_value text DEFAULT ''::text NOT NULL,
    note text DEFAULT ''::text NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.ticket_messages (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    author_id uuid,
    author_admin_id uuid,
    author_kind character varying(20) DEFAULT 'user'::character varying NOT NULL,
    body text NOT NULL,
    visibility character varying(10) DEFAULT 'public'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    edited_at timestamp with time zone,
    CONSTRAINT ck_msg_author_kind CHECK (((author_kind)::text = ANY ((ARRAY['user'::character varying, 'platform_admin'::character varying, 'system'::character varying])::text[]))),
    CONSTRAINT ck_msg_visibility CHECK (((visibility)::text = ANY ((ARRAY['public'::character varying, 'internal'::character varying])::text[])))
);

CREATE TABLE public.ticket_participants (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    ticket_id uuid NOT NULL,
    user_id uuid NOT NULL,
    role character varying(20) DEFAULT 'watcher'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_participant_role CHECK (((role)::text = ANY ((ARRAY['requester'::character varying, 'assignee'::character varying, 'recipient'::character varying, 'watcher'::character varying])::text[])))
);

CREATE TABLE public.ticket_sequences (
    tenant_id uuid NOT NULL,
    last_number integer DEFAULT 0 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.ticket_sla_policies (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(120) NOT NULL,
    category_id uuid,
    priority character varying(10),
    first_response_mins integer DEFAULT 240 NOT NULL,
    resolution_mins integer DEFAULT 1440 NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_sla_mins CHECK (((first_response_mins > 0) AND (resolution_mins > 0))),
    CONSTRAINT ck_sla_priority CHECK (((priority IS NULL) OR ((priority)::text = ANY ((ARRAY['low'::character varying, 'normal'::character varying, 'high'::character varying, 'urgent'::character varying])::text[]))))
);

CREATE TABLE public.tickets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    ticket_number integer NOT NULL,
    scope character varying(10) DEFAULT 'internal'::character varying NOT NULL,
    ticket_type character varying(20) DEFAULT 'support'::character varying NOT NULL,
    subject character varying(200) NOT NULL,
    status character varying(20) DEFAULT 'new'::character varying NOT NULL,
    priority character varying(10) DEFAULT 'normal'::character varying NOT NULL,
    category_id uuid,
    department_id uuid,
    requester_id uuid NOT NULL,
    assignee_id uuid,
    recipient_id uuid,
    platform_admin_id uuid,
    related_type character varying(40) DEFAULT ''::character varying NOT NULL,
    related_id uuid,
    related_label character varying(200) DEFAULT ''::character varying NOT NULL,
    sla_policy_id uuid,
    first_response_due timestamp with time zone,
    resolution_due timestamp with time zone,
    first_response_at timestamp with time zone,
    resolved_at timestamp with time zone,
    closed_at timestamp with time zone,
    last_activity_at timestamp with time zone DEFAULT now() NOT NULL,
    reopened_count smallint DEFAULT 0 NOT NULL,
    rating smallint,
    rating_comment text DEFAULT ''::text NOT NULL,
    is_private boolean DEFAULT false NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_ticket_prio CHECK (((priority)::text = ANY ((ARRAY['low'::character varying, 'normal'::character varying, 'high'::character varying, 'urgent'::character varying])::text[]))),
    CONSTRAINT ck_ticket_rating CHECK (((rating IS NULL) OR ((rating >= 1) AND (rating <= 5)))),
    CONSTRAINT ck_ticket_scope CHECK (((scope)::text = ANY ((ARRAY['internal'::character varying, 'platform'::character varying])::text[]))),
    CONSTRAINT ck_ticket_status CHECK (((status)::text = ANY ((ARRAY['new'::character varying, 'open'::character varying, 'pending_requester'::character varying, 'answered'::character varying, 'resolved'::character varying, 'closed'::character varying])::text[]))),
    CONSTRAINT ck_ticket_type CHECK (((ticket_type)::text = ANY ((ARRAY['support'::character varying, 'internal_request'::character varying, 'complaint'::character varying, 'violation_report'::character varying, 'user_message'::character varying])::text[])))
);

CREATE TABLE public.treasury_settings (
    tenant_id uuid NOT NULL,
    default_cash_box_id uuid,
    default_bank_account_id uuid,
    default_cheque_receivable_account_id uuid,
    default_cheque_payable_account_id uuid,
    default_bank_fee_account_id uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);

CREATE TABLE public.treasury_transactions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    fiscal_year_id uuid NOT NULL,
    transaction_number integer NOT NULL,
    transaction_date date NOT NULL,
    direction public.treasury_direction NOT NULL,
    method public.treasury_method DEFAULT 'cash'::public.treasury_method NOT NULL,
    account_type public.treasury_account_type NOT NULL,
    cash_box_id uuid,
    bank_account_id uuid,
    amount numeric(20,2) NOT NULL,
    currency_code character varying(3) DEFAULT 'IRR'::character varying NOT NULL,
    counterparty_account_id uuid,
    reference text,
    description text,
    cheque_id uuid,
    sales_payment_id uuid,
    purchase_payment_id uuid,
    transfer_id uuid,
    journal_entry_id uuid,
    reversal_journal_entry_id uuid,
    is_reconciled boolean DEFAULT false NOT NULL,
    reconciled_at timestamp with time zone,
    bank_statement_ref text,
    is_voided boolean DEFAULT false NOT NULL,
    voided_at timestamp with time zone,
    voided_by uuid,
    void_reason text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid NOT NULL
);

CREATE TABLE public.user_permissions (
    tenant_user_id uuid NOT NULL,
    permission_id uuid NOT NULL,
    granted boolean NOT NULL
);

CREATE TABLE public.user_roles (
    tenant_user_id uuid NOT NULL,
    role_id uuid NOT NULL
);

CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    email character varying(255),
    phone character varying(20) NOT NULL,
    password_hash character varying(255) NOT NULL,
    full_name character varying(150) NOT NULL,
    avatar_url text,
    is_active boolean DEFAULT true NOT NULL,
    is_verified boolean DEFAULT false NOT NULL,
    last_login_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    phone_verified_at timestamp with time zone,
    CONSTRAINT chk_phone_verified_consistency CHECK ((((is_verified = true) AND (phone_verified_at IS NOT NULL)) OR (is_verified = false)))
);

CREATE VIEW public.v_account_actuals AS
 SELECT je.tenant_id,
    je.fiscal_year_id,
    a.id AS account_id,
    a.code AS account_code,
    a.name AS account_name,
    a.account_type,
    (EXTRACT(month FROM je.entry_date))::integer AS month_no,
    sum(jl.debit) AS total_debit,
    sum(jl.credit) AS total_credit,
        CASE
            WHEN (a.account_type = 'revenue'::public.account_type_enum) THEN (sum(jl.credit) - sum(jl.debit))
            WHEN (a.account_type = 'expense'::public.account_type_enum) THEN (sum(jl.debit) - sum(jl.credit))
            ELSE (sum(jl.debit) - sum(jl.credit))
        END AS actual_amount
   FROM ((public.journal_lines jl
     JOIN public.journal_entries je ON ((je.id = jl.entry_id)))
     JOIN public.ledger_accounts a ON ((a.id = jl.account_id)))
  WHERE ((je.status = 'final'::public.journal_status_enum) AND (je.deleted_at IS NULL))
  GROUP BY je.tenant_id, je.fiscal_year_id, a.id, a.code, a.name, a.account_type, (EXTRACT(month FROM je.entry_date));

CREATE VIEW public.v_pos_daily_summary AS
 SELECT tenant_id,
    device_id,
    transaction_date,
    count(*) AS transaction_count,
    sum(amount) AS total_amount,
    sum(
        CASE
            WHEN (status = 'pending'::text) THEN amount
            ELSE (0)::numeric
        END) AS pending_amount,
    sum(
        CASE
            WHEN (status = 'settled'::text) THEN amount
            ELSE (0)::numeric
        END) AS settled_amount,
    sum(
        CASE
            WHEN (status = 'reversed'::text) THEN amount
            ELSE (0)::numeric
        END) AS reversed_amount,
    sum(
        CASE
            WHEN (status = 'cancelled'::text) THEN amount
            ELSE (0)::numeric
        END) AS cancelled_amount
   FROM public.pos_transactions
  GROUP BY tenant_id, device_id, transaction_date;

CREATE VIEW public.v_upcoming_checks AS
 SELECT id,
    tenant_id,
    direction,
    cheque_number,
    amount,
    currency_code,
    issue_date,
    due_date,
    bank_name,
    counterparty_name,
    status,
    (due_date - CURRENT_DATE) AS days_until_due,
        CASE
            WHEN ((due_date < CURRENT_DATE) AND (status = ANY (ARRAY['in_hand'::text, 'deposited'::text, 'issued'::text]))) THEN 'overdue'::text
            WHEN (due_date <= (CURRENT_DATE + '3 days'::interval)) THEN 'urgent'::text
            WHEN (due_date <= (CURRENT_DATE + '7 days'::interval)) THEN 'soon'::text
            WHEN (due_date <= (CURRENT_DATE + '30 days'::interval)) THEN 'upcoming'::text
            ELSE 'future'::text
        END AS urgency
   FROM public.checks c
  WHERE (status <> ALL (ARRAY['cleared'::text, 'cancelled'::text, 'bounced'::text, 'returned_to_payer'::text, 'endorsed'::text]));

CREATE TABLE public.visit_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    customer_id uuid NOT NULL,
    visit_date date NOT NULL,
    visit_time time without time zone,
    duration_minutes integer,
    outcome text NOT NULL,
    related_sales_doc_id uuid,
    notes text,
    location_address text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    created_by uuid,
    latitude numeric(10,7),
    longitude numeric(10,7),
    accuracy_meters integer,
    location_recorded_at timestamp with time zone,
    CONSTRAINT visit_logs_outcome_check CHECK ((outcome = ANY (ARRAY['order_placed'::text, 'no_order'::text, 'not_present'::text, 'rescheduled'::text, 'cancelled'::text])))
);

CREATE TABLE public.warehouses (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code text NOT NULL,
    name text NOT NULL,
    description text,
    address text,
    is_default boolean DEFAULT false NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    keeper_name character varying(200),
    phone character varying(30)
);

CREATE TABLE public.zarinpal_config (
    id integer DEFAULT 1 NOT NULL,
    merchant_id character varying(100) DEFAULT ''::character varying NOT NULL,
    is_sandbox boolean DEFAULT true NOT NULL,
    callback_url character varying(255) DEFAULT ''::character varying NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT zarinpal_config_id_check CHECK ((id = 1))
);

ALTER TABLE ONLY public.posting_admin_audit ALTER COLUMN id SET DEFAULT nextval('public.posting_admin_audit_id_seq'::regclass);

INSERT INTO public.billing_periods VALUES
	('monthly', 'ماهانه', 1, 1.000, 1, true),
	('quarterly', 'سه‌ماهه', 3, 2.850, 2, true),
	('biannual', 'شش‌ماهه', 6, 5.400, 3, true),
	('annual', 'سالانه', 12, 10.200, 4, true);

INSERT INTO public.coa_default_accounts VALUES
	('1', NULL, 0, 'دارایی‌های جاری', 'asset', 'debit', NULL),
	('2', NULL, 0, 'دارایی‌های غیرجاری', 'asset', 'debit', NULL),
	('3', NULL, 0, 'بدهی‌های جاری', 'liability', 'credit', NULL),
	('4', NULL, 0, 'بدهی‌های غیرجاری', 'liability', 'credit', NULL),
	('5', NULL, 0, 'حقوق صاحبان سهام', 'equity', 'credit', NULL),
	('6', NULL, 0, 'درآمدها', 'revenue', 'credit', NULL),
	('7', NULL, 0, 'هزینه‌ها', 'expense', 'debit', NULL),
	('8', NULL, 0, 'حساب‌های کنترلی', 'control', 'debit', NULL),
	('9', NULL, 0, 'حساب‌های انتظامی', 'memorandum', 'debit', NULL),
	('101', '1', 1, 'وجوه نقد', NULL, NULL, 2),
	('102', '1', 1, 'سرمایه گذاری های کوتاه مدت', NULL, NULL, 2),
	('103', '1', 1, 'حساب ها واسناد دریافتنی تجاری', NULL, NULL, 2),
	('104', '1', 1, 'سایر حساب ها واسناد دریافتنی', NULL, NULL, 2),
	('105', '1', 1, 'موجودی مواد و کالا', NULL, NULL, 2),
	('106', '1', 1, 'سفارشات و پیش پرداخت ها', NULL, NULL, 2),
	('201', '2', 1, 'دارایی های ثابت مشهود', NULL, NULL, 2),
	('202', '2', 1, 'دارایی های ثابت نامشهود', NULL, NULL, 2),
	('203', '2', 1, 'سرمایه گذاری های بلند مدت', NULL, NULL, 2),
	('204', '2', 1, 'سایر دارایی ها', NULL, NULL, 2),
	('301', '3', 1, 'حساب ها و اسناد پرداختنی تجاری', NULL, NULL, 3),
	('302', '3', 1, 'سایر حساب ها و اسناد پرداختنی', NULL, NULL, 3),
	('303', '3', 1, 'پیش دریافت ها', NULL, NULL, 3),
	('304', '3', 1, 'ذخیره مالیات', NULL, NULL, 1),
	('401', '4', 1, 'تسهیلات مالی پرداختنی', NULL, NULL, 3),
	('402', '4', 1, 'ذخیره مزایای پایان خدمت کارکنان', NULL, NULL, 3),
	('501', '5', 1, 'سرمایه', NULL, NULL, 3),
	('502', '5', 1, 'سود (زیان) انباشته', NULL, NULL, 1),
	('503', '5', 1, 'اندوخته ها', NULL, NULL, 3),
	('601', '6', 1, 'خالص فروش و ارائه خدمات', NULL, NULL, 3),
	('602', '6', 1, 'سایر در آمدهای عملیاتی', NULL, NULL, 3),
	('603', '6', 1, 'سایر درآمدهای غیر عملیاتی', NULL, NULL, 3),
	('701', '7', 1, 'بهای تمام شده کالای فروش رفته و خدمات', NULL, NULL, 2),
	('702', '7', 1, 'هزینه های تولیدی', NULL, NULL, 2),
	('703', '7', 1, 'هزینه های اداری و تشکیلاتی', NULL, NULL, 2),
	('704', '7', 1, 'هزینه های توزیع و فروش', NULL, NULL, 2),
	('705', '7', 1, 'هزینه های مالی', NULL, NULL, 2),
	('706', '7', 1, 'سایر هزینه های عملیاتی', NULL, NULL, 2),
	('707', '7', 1, 'سایر هزینه های غیر عملیاتی', NULL, NULL, 2),
	('801', '8', 1, 'کنترل سایر هزینه های قابل تسهیم', NULL, NULL, 1),
	('802', '8', 1, 'کنترل هزینه حقوق و دستمزد و مزایا', NULL, NULL, 1),
	('809', '8', 1, 'حساب‌های تراز افتتاحیه و اختتامیه', NULL, NULL, 1),
	('901', '9', 1, 'حسابهای انتظامی', NULL, NULL, 1),
	('902', '9', 1, 'طرف حسابهای انتظامی', NULL, NULL, 1),
	('10101', '101', 2, 'بانک', NULL, NULL, NULL),
	('10102', '101', 2, 'صندوق', NULL, NULL, NULL),
	('10103', '101', 2, 'تنخواه گردان', NULL, NULL, NULL),
	('10201', '102', 2, 'سرمایه گذاری های کوتاه مدت متفرقه', NULL, NULL, NULL),
	('10202', '102', 2, 'مشارکت های مالی کوتاه مدت', NULL, NULL, NULL),
	('10301', '103', 2, 'بدهکاران تجاری', NULL, NULL, NULL),
	('10302', '103', 2, 'چک های دریافتنی تجاری', NULL, NULL, NULL),
	('10303', '103', 2, 'چک های دریافتنی در جریان وصول تجاری', NULL, NULL, NULL),
	('10304', '103', 2, 'چک های دریافتنی برگشتی تجاری', NULL, NULL, NULL),
	('10305', '103', 2, 'ذخیره مطالبات مشکوک الوصول', NULL, NULL, NULL),
	('10401', '104', 2, 'بدهکاران غیر تجاری', NULL, NULL, NULL),
	('10403', '104', 2, 'چکهای دریافتنی درجریان وصول غیرتجاری', NULL, NULL, NULL),
	('10404', '104', 2, 'چکهای دریافتنی برگشتی غیرتجاری', NULL, NULL, NULL),
	('10405', '104', 2, 'مساعده کارکنان', NULL, NULL, NULL),
	('10406', '104', 2, 'وام کارکنان', NULL, NULL, NULL),
	('10407', '104', 2, 'مابه التفاوت ارزش افزوده خرید و فروش دریافتنی', NULL, NULL, NULL),
	('10408', '104', 2, 'ذخیره مطالبات مشکوک الوصول غیر تجاری', NULL, NULL, NULL),
	('10501', '105', 2, 'موجودی کالا', NULL, NULL, NULL),
	('10502', '105', 2, 'موجودی کالای نیمه ساخته', NULL, NULL, NULL),
	('10503', '105', 2, 'موجودی مواد اولیه مستقیم', NULL, NULL, NULL),
	('10504', '105', 2, 'موجودی مواد اولیه کمکی و بسته بندی', NULL, NULL, NULL),
	('10505', '105', 2, 'موجودی قطعات ولوازم یدکی', NULL, NULL, NULL),
	('10506', '105', 2, 'موجودی ضایعات', NULL, NULL, NULL),
	('10507', '105', 2, 'سایر موجودی ها', NULL, NULL, NULL),
	('10508', '105', 2, 'ارزش موجودی امانی ما نزد دیگران', NULL, NULL, NULL),
	('10509', '105', 2, 'ارزش موجودی در راه', NULL, NULL, NULL),
	('10510', '105', 2, 'ذخیره کاهش ارزش موجودی ها', NULL, NULL, NULL),
	('10601', '106', 2, 'پیش پرداخت خرید کالا و خدمات', NULL, NULL, NULL),
	('10602', '106', 2, 'سپرده بانکی', NULL, NULL, NULL),
	('10603', '106', 2, 'پیش پرداخت ارزش افزوده خرید', NULL, NULL, NULL),
	('10604', '106', 2, 'سایر پیش پرداخت ها', NULL, NULL, NULL),
	('10605', '106', 2, 'سایر سپرده ها', NULL, NULL, NULL),
	('20101', '201', 2, 'بهای تمام شده دارایی های ثابت مشهود', NULL, NULL, NULL),
	('20102', '201', 2, 'استهلاک انباشته دارایی های ثابت مشهود', NULL, NULL, NULL),
	('20103', '201', 2, 'دارایی های ثابت درحال تکمیل', NULL, NULL, NULL),
	('20201', '202', 2, 'حق الامتیازها', NULL, NULL, NULL),
	('20301', '203', 2, 'سرمایه گذاری در سایر شرکت ها', NULL, NULL, NULL),
	('20302', '203', 2, 'سایر سرمایه گذاری ها و مشارکت های مالی', NULL, NULL, NULL),
	('20401', '204', 2, 'هزینه های سنوات آتی', NULL, NULL, NULL),
	('30101', '301', 2, 'بستانکاران تجاری', NULL, NULL, NULL),
	('30102', '301', 2, 'چک های پرداختنی تجاری', NULL, NULL, NULL),
	('30201', '302', 2, 'بستانکاران غیرتجاری', NULL, NULL, NULL),
	('30202', '302', 2, 'چک های پرداختنی غیر تجاری', NULL, NULL, NULL),
	('30203', '302', 2, 'حقوق و دستمزد پرداختنی', NULL, NULL, NULL),
	('30204', '302', 2, 'حق بیمه حقوق پرداختنی', NULL, NULL, NULL),
	('30205', '302', 2, 'مالیات حقوق پرداختنی', NULL, NULL, NULL),
	('30206', '302', 2, 'مالیاتهای تکلیفی پرداختنی', NULL, NULL, NULL),
	('30207', '302', 2, 'مابه التفاوت ارزش افزوده خرید و فروش پرداختنی', NULL, NULL, NULL),
	('30208', '302', 2, 'ارزش موجودی امانی دیگران نزد ما', NULL, NULL, NULL),
	('30301', '303', 2, 'پیش دریافت فروش کالا و خدمات', NULL, NULL, NULL),
	('30302', '303', 2, 'پیش دریافت ارزش افزوده فروش', NULL, NULL, NULL),
	('30401', '304', 2, 'ذخیره مالیات بر درآمد', NULL, NULL, NULL),
	('40101', '401', 2, 'تسهیلات مالی بلندمدت پرداختنی', NULL, NULL, NULL),
	('40201', '402', 2, 'ذخیره سنوات کارکنان', NULL, NULL, NULL),
	('40202', '402', 2, 'ذخیره عیدی کارکنان', NULL, NULL, NULL),
	('40203', '402', 2, 'ذخیره مرخصی کارکنان', NULL, NULL, NULL),
	('50101', '501', 2, 'سرمایه صاحبان سهام', NULL, NULL, NULL),
	('50201', '502', 2, 'سود(زیان) سنواتی', NULL, NULL, NULL),
	('50202', '502', 2, 'سود(زیان) دوره جاری', NULL, NULL, NULL),
	('50301', '503', 2, 'اندوخته قانونی', NULL, NULL, NULL),
	('50302', '503', 2, 'سایر اندوخته ها', NULL, NULL, NULL),
	('60101', '601', 2, 'فروش کالا', NULL, NULL, NULL),
	('60102', '601', 2, 'درآمد خدمات', NULL, NULL, NULL),
	('60103', '601', 2, 'فروش محصولات', NULL, NULL, NULL),
	('60104', '601', 2, 'برگشت از فروش و تخفیفات', NULL, NULL, NULL),
	('60105', '601', 2, 'تخفیفات نقدی فروش', NULL, NULL, NULL),
	('60201', '602', 2, 'درآمد متفرقه عملیاتی', NULL, NULL, NULL),
	('60202', '602', 2, 'فروش مواد اولیه و قطعات', NULL, NULL, NULL),
	('60203', '602', 2, 'فروش ضایعات', NULL, NULL, NULL),
	('60204', '602', 2, 'فروش نیمه ساخته', NULL, NULL, NULL),
	('60205', '602', 2, 'فروش سایر موجودیها', NULL, NULL, NULL),
	('60206', '602', 2, 'اضافی انبار', NULL, NULL, NULL),
	('60301', '603', 2, 'درآمدهای متفرقه غیر عملیاتی', NULL, NULL, NULL),
	('60302', '603', 2, 'سود فروش اموال', NULL, NULL, NULL),
	('60303', '603', 2, 'سود تسعیر ارز', NULL, NULL, NULL),
	('70101', '701', 2, 'بهای تمام شده کالای فروش رفته', NULL, NULL, NULL),
	('70102', '701', 2, 'بهای تمام شده خدمات ارائه شده', NULL, NULL, NULL),
	('70103', '701', 2, 'بهای تمام شده محصولات فروش رفته', NULL, NULL, NULL),
	('70201', '702', 2, 'مواد مستقیم مصرف شده', NULL, NULL, NULL),
	('70202', '702', 2, 'هزینه حمل و تهیه مواد مصرفی', NULL, NULL, NULL),
	('70203', '702', 2, 'دستمزد مستقیم تسهیم شده', NULL, NULL, NULL),
	('70204', '702', 2, 'سربار مواد غیرمستقیم مصرف شده', NULL, NULL, NULL),
	('70205', '702', 2, 'سربار دستمزد غیرمستقیم تسهیم شده', NULL, NULL, NULL),
	('70206', '702', 2, 'سربار سایر هزینه های ساخت', NULL, NULL, NULL),
	('70301', '703', 2, 'هزینه حقوق و دستمزد اداری', NULL, NULL, NULL),
	('70302', '703', 2, 'هزینه سوخت گرمایشی اداری', NULL, NULL, NULL),
	('70303', '703', 2, 'هزینه سوخت ونگهداری وسائط نقلیه اداری', NULL, NULL, NULL),
	('70304', '703', 2, 'هزینه آب وبرق و تلفن اداری', NULL, NULL, NULL),
	('70305', '703', 2, 'هزینه ایاب و ذهاب ومسافرت', NULL, NULL, NULL),
	('70306', '703', 2, 'هزینه آبدارخانه وپذیرایی', NULL, NULL, NULL),
	('70307', '703', 2, 'هزینه اجاره محل و ماشین های اداری', NULL, NULL, NULL),
	('70308', '703', 2, 'هزینه حق بیمه', NULL, NULL, NULL),
	('70309', '703', 2, 'هزینه تعمیر و نگهداری اداری', NULL, NULL, NULL),
	('70310', '703', 2, 'هزینه مصارف وملزومات اداری', NULL, NULL, NULL),
	('70311', '703', 2, 'سایر هزینه های اداری', NULL, NULL, NULL),
	('70312', '703', 2, 'هزینه استهلاک دارایی های ثابت اداری', NULL, NULL, NULL),
	('70401', '704', 2, 'هزینه حمل و وسائط نقلیه فروش', NULL, NULL, NULL),
	('70402', '704', 2, 'هزینه تبلیغات و بازاریابی', NULL, NULL, NULL),
	('70403', '704', 2, 'هزینه انبارداری کالای آماده فروش', NULL, NULL, NULL),
	('70404', '704', 2, 'هزینه بسته بندی', NULL, NULL, NULL),
	('70405', '704', 2, 'هزینه حق العمل کاری', NULL, NULL, NULL),
	('70406', '704', 2, 'سایر هزینه های توزیع و فروش', NULL, NULL, NULL),
	('70501', '705', 2, 'هزینه کارمزد', NULL, NULL, NULL),
	('70502', '705', 2, 'هزینه تسهیلات مالی', NULL, NULL, NULL),
	('70503', '705', 2, 'هزینه خدمات مشاوره مالی', NULL, NULL, NULL),
	('70504', '705', 2, 'هزینه مطالبات سوخت شده و مشکوک الوصول', NULL, NULL, NULL),
	('70505', '705', 2, 'سایر هزینه های مالی', NULL, NULL, NULL),
	('70601', '706', 2, 'هزینه های متفرقه عملیاتی', NULL, NULL, NULL),
	('70602', '706', 2, 'قیمت تمام شده مواد اولیه و قطعات فروش رفته', NULL, NULL, NULL),
	('70603', '706', 2, 'قیمت تمام شده ضایعات فروش رفته', NULL, NULL, NULL),
	('70604', '706', 2, 'قیمت تمام شده نیمه ساخته فروش رفته', NULL, NULL, NULL),
	('70605', '706', 2, 'قیمت تمام شده سایر موجودیهای فروش رفته', NULL, NULL, NULL),
	('70606', '706', 2, 'کسری انبار', NULL, NULL, NULL),
	('70701', '707', 2, 'هزینه های متفرقه غیر عملیاتی', NULL, NULL, NULL),
	('70702', '707', 2, 'زیان فروش/خروج اموال', NULL, NULL, NULL),
	('70703', '707', 2, 'زیان تسعیر ارز', NULL, NULL, NULL),
	('80101', '801', 2, 'کنترل هزینه برق', NULL, NULL, NULL),
	('80102', '801', 2, 'کنترل هزینه آب', NULL, NULL, NULL),
	('80201', '802', 2, 'کنترل حقوق و دستمزد پایه', NULL, NULL, NULL),
	('80202', '802', 2, 'کنترل فوق العاده اضافه کاری', NULL, NULL, NULL),
	('80901', '809', 2, 'تراز افتتاحیه', NULL, NULL, NULL),
	('80902', '809', 2, 'تراز اختتامیه', NULL, NULL, NULL),
	('90101', '901', 2, 'حساب های انتظامی عهده ما', NULL, NULL, NULL),
	('90102', '901', 2, 'حساب های انتظامی عهده دیگران', NULL, NULL, NULL),
	('90201', '902', 2, 'طرف حساب های انتظامی عهده ما', NULL, NULL, NULL),
	('90202', '902', 2, 'طرف حساب های انتظامی عهده دیگران', NULL, NULL, NULL);

INSERT INTO public.coa_default_moen_tafsili_types VALUES
	('10101', 21),
	('10102', 22),
	('10103', 23),
	('10301', 11),
	('10301', 12),
	('10301', 13),
	('10301', 14),
	('10301', 15),
	('10301', 16),
	('10302', 11),
	('10302', 12),
	('10302', 13),
	('10302', 14),
	('10302', 15),
	('10302', 16),
	('10303', 11),
	('10303', 12),
	('10303', 13),
	('10303', 14),
	('10303', 15),
	('10303', 16),
	('10304', 11),
	('10304', 12),
	('10304', 13),
	('10304', 14),
	('10304', 15),
	('10304', 16),
	('10401', 11),
	('10401', 12),
	('10401', 13),
	('10401', 14),
	('10401', 15),
	('10401', 16),
	('10403', 11),
	('10403', 12),
	('10403', 13),
	('10403', 14),
	('10403', 15),
	('10403', 16),
	('10404', 11),
	('10404', 12),
	('10404', 13),
	('10404', 14),
	('10404', 15),
	('10404', 16),
	('10405', 14),
	('10406', 14),
	('10508', 11),
	('10508', 12),
	('10508', 13),
	('10508', 14),
	('10508', 15),
	('10508', 16),
	('10509', 11),
	('10509', 12),
	('10509', 13),
	('10509', 14),
	('10509', 15),
	('10509', 16),
	('10601', 11),
	('10601', 12),
	('10601', 13),
	('10601', 14),
	('10601', 15),
	('10601', 16),
	('30101', 11),
	('30101', 12),
	('30101', 13),
	('30101', 14),
	('30101', 15),
	('30101', 16),
	('30102', 11),
	('30102', 12),
	('30102', 13),
	('30102', 14),
	('30102', 15),
	('30102', 16),
	('30201', 11),
	('30201', 12),
	('30201', 13),
	('30201', 14),
	('30201', 15),
	('30201', 16),
	('30202', 11),
	('30202', 12),
	('30202', 13),
	('30202', 14),
	('30202', 15),
	('30202', 16),
	('30203', 14),
	('30208', 11),
	('30208', 12),
	('30208', 13),
	('30208', 14),
	('30208', 15),
	('30208', 16),
	('30301', 11),
	('30301', 12),
	('30301', 13),
	('30301', 14),
	('30301', 15),
	('30301', 16),
	('40201', 14),
	('40202', 14),
	('40203', 14),
	('50101', 13),
	('70201', 32),
	('70202', 32),
	('70203', 32),
	('70204', 32),
	('70205', 32),
	('70206', 32),
	('70301', 31),
	('70302', 31),
	('70303', 31),
	('70304', 31),
	('70305', 31),
	('70306', 31),
	('70307', 31),
	('70308', 31),
	('70309', 31),
	('70310', 31),
	('70311', 31),
	('70312', 31),
	('90102', 11),
	('90102', 12),
	('90102', 13),
	('90102', 14),
	('90102', 15),
	('90102', 16),
	('90201', 11),
	('90201', 12),
	('90201', 13),
	('90201', 14),
	('90201', 15),
	('90201', 16);

INSERT INTO public.coa_default_tafsilis VALUES
	('cdf0b956-96e6-467c-b1cb-e52375e6541e', 0, '10302', '0000001', 'چک های دریافتنی تجاری'),
	('599cff6c-688a-485a-8eb4-b8fe221d3144', 0, '10303', '0000001', 'چک های دریافتنی در جریان وصول تجاری'),
	('b45a5c7d-e4ff-4040-bfcb-a2fcf0f389e8', 0, '10304', '0000001', 'چک های دریافتنی برگشتی تجاری'),
	('fba6b174-1162-41ed-baeb-299cdf6f6069', 0, '10407', '0000001', 'مالیات ارزش افزوده دریافتنی'),
	('6174354a-596f-47df-8eab-0f8bcccecb26', 0, '10407', '0000002', 'عوارض ارزش افزوده دریافتنی'),
	('06cf2e0d-e652-4f63-a4c1-c2a02ab3dab4', 0, '10501', '0000001', 'موجودی کالاهای خریداری شده'),
	('cdf53d91-5c99-45a8-a371-4617e41f9375', 0, '10501', '0000002', 'موجودی محصولات'),
	('8df2bce1-9161-40da-b518-4a3a4a444c61', 0, '10502', '0000001', 'محصولات نیمه ساخته'),
	('d49798f1-603a-4c6d-b2b6-d5d938079371', 0, '10503', '0000001', 'موجودی مواد خام'),
	('a83ef300-a2d7-4032-bef3-7379e58e8da8', 0, '10504', '0000001', 'موجودی مواد خام کمکی'),
	('cc1c80d8-bfab-4d7f-b246-30751bb9e020', 0, '10505', '0000001', 'قطعات و لوازم یدکی'),
	('dc37f315-5c34-478f-ba7b-fff4a6ce60f2', 0, '10507', '0000001', 'قطعات و لوازم عمومی'),
	('951855a3-56d7-4d9c-af37-2ceeff377513', 0, '10603', '0000001', 'پیش پرداخت ارزش افزوده خرید'),
	('cb6a8699-eb7d-4f25-9331-3e7c6d73208e', 0, '20101', '0000001', 'زمین'),
	('d0bf34d7-d3aa-49cb-97e8-c4795305142e', 0, '20101', '0000002', 'ساختمان'),
	('d22a5be7-3313-4c47-bec4-d2e637a86898', 0, '20101', '0000003', 'تاسیسات'),
	('1434e97d-f223-4898-8a25-088e957dd931', 0, '20101', '0000004', 'ماشین آلات'),
	('5fca1d79-2bb8-4cdd-9b6f-6aa73e925732', 0, '20101', '0000005', 'ابزار آلات'),
	('5a80e2d0-80a9-43d6-99dc-e6860bbac38c', 0, '20101', '0000006', 'قالب ها'),
	('7d8007a7-c4f9-4b42-9003-c8d8a975c888', 0, '20101', '0000007', 'وسایط نقلیه'),
	('1d2a175a-0556-4617-812a-435988a99cb6', 0, '20101', '0000008', 'اثاثه و منصوبات'),
	('2b335f96-82f0-44be-a182-1a53ebb9dfaf', 0, '20101', '0000009', 'سایر دارایی های ثابت مشهود'),
	('b67dbad1-8c5f-4469-98ba-c5f2e5845b48', 0, '20102', '0000002', 'ساختمان'),
	('518cf2fd-7b32-4a50-bcce-45a2217e1e67', 0, '20102', '0000003', 'تاسیسات'),
	('298ce3d2-4857-4686-a4df-bfe81be58786', 0, '20102', '0000004', 'ماشین آلات'),
	('b424149e-3195-45f8-8aa3-89617bb1ce72', 0, '20102', '0000005', 'ابزار آلات'),
	('91e5ad2c-c761-45ca-b5b5-b67e231288ee', 0, '20102', '0000006', 'قالب ها'),
	('90886f1d-8603-41b4-bee7-c9e3eb649abb', 0, '20102', '0000007', 'وسایط نقلیه'),
	('a482d5ab-9093-49cf-94dc-527e9a7f8ab6', 0, '20102', '0000008', 'اثاثه و منصوبات'),
	('6a8ba6f5-8e3e-4481-98cf-b4f73a13f64e', 0, '20102', '0000009', 'سایر دارایی های ثابت مشهود'),
	('aa1ef2a9-333d-43d7-9993-cd2eda29ac5b', 0, '30102', '0000001', 'چک های پرداختنی تجاری'),
	('5b7eaf89-ddbf-4032-87e9-979ffa798d71', 0, '30207', '0000001', 'مالیات ارزش افزوده پرداختنی'),
	('91c15534-3d3d-47c5-8d23-f89c208281b8', 0, '30207', '0000002', 'عوارض ارزش افزوده پرداختنی'),
	('e793383e-a109-49bc-ad16-edffc783fcb2', 0, '30302', '0000001', 'پیش دریافت ارزش افزوده فروش'),
	('2c353b7d-3e80-4d91-96e5-843d0bdbffff', 0, '50201', '0000001', 'سود(زیان) سنواتی'),
	('05cac358-1f67-4218-8147-2dbf7f23e162', 0, '50202', '0000001', 'سود(زیان) دوره جاری'),
	('841efc8d-5e19-4907-9210-eaf5978d3567', 0, '60101', '0000001', 'فروش کالا'),
	('8b83387d-8e85-473a-a764-26f925c90447', 0, '60105', '0000001', 'تخفیفات دریافت'),
	('217a4c05-b1cf-4441-8968-55c438f46db3', 0, '60201', '0000001', 'درآمدهای متفرقه عملیاتی'),
	('28d75024-29ff-4b82-a4d8-aa238e60e31a', 0, '60201', '0000002', 'اضافات فاکتور فروش'),
	('b8ed84ac-3182-4ccb-87bb-7c13a2a5c417', 0, '60201', '0000003', 'کسورات رسید خرید'),
	('01ae9f5e-cfe3-4af6-9ca8-bdb7a103347a', 0, '60201', '0000004', 'تخفیفات قبض پرداخت'),
	('8836b011-ba4f-4b07-bdcc-ed8c3cfa7ca6', 0, '60301', '0000001', 'درآمدهای متفرقه غیر عملیاتی'),
	('671ad0ba-320e-4f85-b090-f5fe5531f677', 0, '70101', '0000001', 'بهای تمام شده کالای فروش رفته'),
	('6a1eb6c8-8519-4b70-8d6d-a91371c26270', 0, '70102', '0000001', 'هزینه سهم کارکن'),
	('58bc27e9-0ecc-4374-93ec-2035abce72eb', 0, '70402', '0000001', 'هزینه تبلیغات و بازاریابی'),
	('08ad7e1d-12b3-4fcc-a6d1-163fa8403f2d', 0, '70406', '0000001', 'هزینه سهم کارکن'),
	('abc0a4f9-72a7-4bc8-8067-83531d168f14', 0, '70601', '0000001', 'هزینه های متفرقه عملیاتی'),
	('600f2d51-745c-4778-8916-e74d52e43bf8', 0, '70601', '0000002', 'کسورات فاکتور فروش'),
	('fa4e5831-6dfb-4c5d-b460-6254450a3edf', 0, '70601', '0000003', 'تخفیفات قبض دریافت'),
	('1e6ece5b-0261-41b5-91c9-5eb87082dbac', 0, '70701', '0000001', 'هزینه های متفرقه غیر عملیاتی'),
	('f2b4a0c4-a37c-4d38-93fa-130fdfefb38d', 11, NULL, '1100001', 'خریداران متفرقه'),
	('9f078ef6-8138-401c-bf3d-4469ef25b170', 11, NULL, '1100002', 'فروشندگان متفرقه'),
	('fb784c2a-04e6-49b6-bd6a-c7707c9677cc', 12, NULL, '1200001', 'بازاریابان متفرقه'),
	('17ca19ca-6d19-4460-9801-033078fef606', 13, NULL, '1300001', 'شرکای متفرقه'),
	('99854283-4bc4-4f99-8055-28c3a341e12d', 14, NULL, '1400001', 'کارکنان متفرقه'),
	('40456985-1c9b-42b4-9a2d-7af716182ea6', 15, NULL, '1500001', 'رانندگان متفرقه'),
	('4a894396-bbc5-4df1-bbe1-9a3f2fa7c7c4', 16, NULL, '1600001', 'سایر اشخاص متفرقه');

INSERT INTO public.currencies VALUES
	('IRR', 'ریال ایران', 'ریال', 0, true),
	('USD', 'دلار آمریکا', '$', 2, true),
	('EUR', 'یورو', '€', 2, true),
	('AED', 'درهم امارات', 'د.إ', 2, true),
	('TRY', 'لیر ترکیه', '₺', 2, true),
	('CNY', 'یوان چین', '¥', 2, true),
	('GBP', 'پوند', '£', 2, true);

INSERT INTO public.module_dependencies VALUES
	('INV', 'ACC'),
	('SAL', 'ACC'),
	('SAL', 'INV'),
	('STOREFRONT', 'SAL'),
	('PRD', 'ACC'),
	('PRD', 'INV'),
	('PAY', 'ACC'),
	('FA', 'ACC'),
	('SHOP', 'SAL');

INSERT INTO public.module_features VALUES
	('9e46a52b-ba91-4a35-8608-d6b7f2bb7146', 'ACC', 'acc.dashboard', 'داشبورد مالی', NULL, 1, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('f9722eb4-b46c-4718-8983-0096e552016c', 'ACC', 'acc.coa', 'سرفصل‌ها (کدینگ)', NULL, 2, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('142d313f-2cd9-480a-aa4f-bd5dc50686af', 'ACC', 'acc.floating_subs', 'تفصیلی شناور', NULL, 3, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('5ff99a05-be3c-4f86-a67a-04bdfa28044a', 'ACC', 'acc.cost_centers', 'مراکز هزینه', NULL, 4, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('fb99d358-cd90-48bd-b4d3-5cf76d0acb80', 'ACC', 'acc.projects', 'پروژه‌ها', NULL, 5, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('d283edba-ca0f-4e6b-b4a6-2c0b91ad6717', 'ACC', 'acc.journal', 'اسناد حسابداری', NULL, 6, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('540b8c83-5d5b-46c9-80cb-1c953fa95740', 'ACC', 'acc.templates', 'قالب‌های سند', NULL, 7, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('74c1073a-0ccb-406a-8f5d-d96e05d93440', 'ACC', 'acc.recurring', 'اسناد دوره‌ای', NULL, 8, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('5e0df52c-94af-4175-a76a-bcfc9d3e3904', 'ACC', 'acc.adjusting', 'تعدیلات پایان دوره', NULL, 9, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('798fc03d-7243-4748-9782-61132760b0a0', 'ACC', 'acc.currencies', 'ارزها و نرخ تبدیل', NULL, 10, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('8964670e-44e2-4ffb-a9cf-907f19c17dba', 'ACC', 'acc.fx', 'تجدید ارزیابی ارز', NULL, 11, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('6a353ee6-39b2-4691-9402-4bed789da3f4', 'ACC', 'acc.budgets', 'بودجه‌بندی', NULL, 12, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('3da34258-96bf-4f45-aa95-db4aa2c71def', 'ACC', 'acc.bank', 'حساب‌های بانکی و مغایرت‌گیری', NULL, 13, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('6c488088-2670-410e-8fc5-1f52e1b52935', 'ACC', 'acc.reports', 'گزارش‌های مالی', NULL, 14, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('8b212c08-e2a1-415f-8313-035e4530ebb4', 'ACC', 'acc.fiscal_year', 'سال مالی', NULL, 15, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('ff4538ce-894d-41c9-8f20-a9296f2b7367', 'ACC', 'acc.import', 'بارگذاری از اکسل', NULL, 16, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('b486d491-2c36-46ff-ac38-f18081c05972', 'ACC', 'acc.numbering', 'شماره‌گذاری اسناد', NULL, 17, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('e5764c50-ff12-496c-9026-0c0d24446ad2', 'INV', 'inv.dashboard', 'پیشخوان و هشدارها', NULL, 1, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('71326852-3c05-4bfb-b50e-a61c98567027', 'INV', 'inv.products', 'کالاها', NULL, 2, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('5251cfb6-d5e1-4328-83c4-4ecd8bab84b3', 'INV', 'inv.categories', 'دسته‌بندی‌ها', NULL, 3, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('6304e086-db56-45ce-88da-d8caea3726ae', 'INV', 'inv.warehouses', 'انبارها', NULL, 4, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('8957acb4-2fe1-47c9-8239-9915c8983d40', 'INV', 'inv.documents', 'رسید و حواله', NULL, 5, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('c293e2d3-9db1-43df-ae29-aa8b2dd04177', 'INV', 'inv.stock', 'موجودی و کاردکس', NULL, 6, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('26b13d22-04e1-4e1b-8f4b-5af8ff2ba61e', 'INV', 'inv.stock_counts', 'انبارگردانی', NULL, 7, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('32320e65-80a9-48e4-b595-482521c42dcf', 'INV', 'inv.reports', 'گزارش‌های انبار', NULL, 8, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('3c77f9e6-a354-4daf-8ff5-1488c177be61', 'INV', 'inv.settings', 'تنظیمات انبار', NULL, 9, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('67a0b6a7-c338-435a-aee1-011fc9667d1b', 'INV', 'inv.import', 'بارگذاری انبار', NULL, 10, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('739ea9df-d980-474d-902d-a57735537e5a', 'SAL', 'sal.dashboard', 'پیشخوان فروش', NULL, 1, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('56e04ddf-ae11-4c13-b048-a9511e7d9210', 'SAL', 'sal.customers', 'مشتریان', NULL, 2, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('b03a3db0-17d8-4ac1-84e9-2620358b6d7a', 'SAL', 'sal.quotes', 'پیش‌فاکتورها', NULL, 3, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('ccf9ae37-89b7-4443-9bfd-16747d5ddcb4', 'SAL', 'sal.orders', 'سفارش‌های فروش', NULL, 4, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('738a78ee-029c-42a1-82d1-39dff7c09771', 'SAL', 'sal.invoices', 'فاکتورها', NULL, 5, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('c586b92d-d4d3-4860-8a0b-efc823520f8a', 'SAL', 'sal.payments', 'دریافت‌ها', NULL, 6, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('2892b9da-a442-44e0-a58a-d595437bc816', 'SAL', 'sal.pricing', 'قیمت‌گذاری و تخفیف', NULL, 7, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('bcf521a3-bc63-486c-b73e-eabb47c5233b', 'SAL', 'sal.agents', 'بازاریاب‌ها و کمیسیون', NULL, 8, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('6c80b2ed-a514-48ac-8554-ac3065469e58', 'SAL', 'sal.visits', 'ویزیت‌ها', NULL, 9, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('3c8f6d5a-73ab-4e29-9982-6151f4005e33', 'SAL', 'sal.moadian', 'سامانه مؤدیان', NULL, 10, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('6bfb7509-f045-48e8-aee3-49c62e003d3b', 'SAL', 'sal.reports', 'گزارش‌های فروش', NULL, 11, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('37d710aa-8a5b-4ac9-aa61-e9881682ffe2', 'SAL', 'sal.settings', 'تنظیمات فروش', NULL, 12, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('8d220d38-4835-4c71-80aa-9484e2b79c70', 'PURCHASES', 'pur.suppliers', 'تأمین‌کنندگان', NULL, 1, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('f88a9881-1c32-4303-9940-ff41abf61240', 'PURCHASES', 'pur.invoices', 'فاکتورهای خرید', NULL, 2, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('df43c09c-7a37-4fdc-870b-b2276fb03e4f', 'PURCHASES', 'pur.payments', 'پرداخت‌ها', NULL, 3, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('fe0fd742-4375-4d21-8469-fb168d06ce0f', 'PURCHASES', 'pur.reports', 'گزارش‌های خرید', NULL, 4, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('88bef526-f751-4946-b565-e17aab07ab23', 'PURCHASES', 'pur.settings', 'تنظیمات خرید', NULL, 5, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('ad31ffa3-9c17-4fc2-8426-6e54fa98ee27', 'TREASURY', 'tre.cashbox', 'صندوق', NULL, 1, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('d0418c65-0695-41eb-8fbb-d862a923b94c', 'TREASURY', 'tre.bank', 'بانک', NULL, 2, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('e4322836-4b01-4095-a793-82a433997bde', 'TREASURY', 'tre.cheques', 'چک‌ها', NULL, 3, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('8cb2aa26-f69d-41c1-9be2-ca24b885d11f', 'TREASURY', 'tre.pos', 'دستگاه‌های POS و کارت‌خوان', NULL, 4, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('5bd992c9-30f6-4525-ac95-4efaf99a59c1', 'TREASURY', 'tre.transactions', 'تراکنش‌ها', NULL, 5, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('388ac320-827c-4148-a301-303c5f354e4c', 'TREASURY', 'tre.transfers', 'انتقال داخلی', NULL, 6, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('66d1bdf8-751d-4880-8ac8-ee421ad9a147', 'TREASURY', 'tre.reconcile', 'مغایرت‌گیری بانکی', NULL, 7, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('5b58014d-8ece-411d-b096-28f1be621baa', 'TREASURY', 'tre.settings', 'تنظیمات خزانه', NULL, 8, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('080336a0-485d-4e43-9719-c6b90574c9cf', 'PRD', 'prd.bom', 'فرمول ساخت (BOM)', NULL, 1, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('a458c066-0728-4b38-b994-1e665b510bde', 'PRD', 'prd.orders', 'سفارش تولید', NULL, 2, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('9c67cc46-60f2-4ffd-9445-6c623e540c54', 'PRD', 'prd.material_issues', 'حواله‌های مصرف', NULL, 3, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('af99f201-904f-4d2c-85af-e5fead0c1c30', 'PRD', 'prd.receipts', 'رسیدهای تولید', NULL, 4, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('c4655077-438e-48fa-b399-a919aa572f0a', 'PRD', 'prd.costing', 'بهای تمام‌شده', NULL, 5, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('cff4e624-f740-45f7-b86a-52ff6306434e', 'PRD', 'prd.reports', 'گزارش‌های تولید', NULL, 6, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('0600ed65-d8f5-4829-b91d-610d94fedcba', 'PRD', 'prd.settings', 'تنظیمات تولید', NULL, 7, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('7f4662a6-8249-4f58-8e74-e951b0366f6d', 'PAY', 'pay.employees', 'پرسنل', NULL, 1, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('e5a5cfe3-1d5a-45dc-84db-45bfc3f65a9a', 'PAY', 'pay.contracts', 'احکام استخدام', NULL, 2, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('1a217754-fa7b-41c6-b856-40748e01f0b5', 'PAY', 'pay.calculator', 'محاسبه‌گر فیش', NULL, 3, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('ad611054-a0f6-4c85-9df1-84fc1b2c25ed', 'PAY', 'pay.periods', 'دوره‌های حقوقی', NULL, 4, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('56742906-5e03-4772-9fb0-545dff9d5b90', 'PAY', 'pay.slips', 'فیش حقوقی', NULL, 5, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('10612e4c-c297-455b-bdc3-7d46de41ef61', 'PAY', 'pay.loans', 'وام‌ها', NULL, 6, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('368c43d0-0b84-4ebf-835a-cfdffe475c62', 'PAY', 'pay.organization', 'دپارتمان‌ها و سمت‌ها', NULL, 7, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('3c21d074-ecaf-49f4-aa65-5c6e91fdd866', 'PAY', 'pay.reports', 'گزارش‌های حقوق', NULL, 8, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('18e60a42-ef08-4e11-848a-681f627e9fed', 'PAY', 'pay.settings', 'تنظیمات حقوق', NULL, 9, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('a89ab92e-851a-4d46-ae46-98df33184032', 'FA', 'fa.assets', 'دارایی‌ها', NULL, 1, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('70534044-5372-4869-a655-b0914f8ae6a4', 'FA', 'fa.categories', 'گروه‌های دارایی', NULL, 2, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('a5995da6-679c-4851-8861-418ac5d79ec9', 'FA', 'fa.depreciation', 'استهلاک', NULL, 3, true, '2026-09-30 04:37:45.651362+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('0b2d55f6-eb7f-4fcb-8b5a-4bbdd7310184', 'FA', 'fa.disposals', 'واگذاری دارایی', NULL, 4, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('90d86964-d94e-4cd2-b72e-402d729b8cd4', 'FA', 'fa.maintenance', 'تعمیرات و نگهداری', NULL, 5, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('ed29cded-4ef2-47d9-8195-c1cffc168ae5', 'FA', 'fa.reports', 'گزارش‌های دارایی ثابت', NULL, 6, true, '2026-09-30 04:37:46.14508+00', '2026-09-30 04:37:46.14508+00', 0, 0.00),
	('8cad0c1e-c458-42b2-94f0-d9670a3850df', 'STOREFRONT', 'sto.settings', 'تنظیمات فروشگاه', NULL, 1, true, '2026-09-30 04:37:46.185482+00', '2026-09-30 04:37:46.185482+00', 0, 0.00),
	('ee733733-f33a-40c3-9a10-795f81eff5cd', 'STOREFRONT', 'sto.registers', 'صندوق‌های فروشگاه', NULL, 3, true, '2026-09-30 04:37:46.185482+00', '2026-09-30 04:37:46.185482+00', 0, 0.00),
	('e31eca47-afd9-4b15-810c-a4cc7aa382b6', 'SHOP', 'sto.orders', 'سفارش‌ها', NULL, 2, true, '2026-09-30 04:37:46.185482+00', '2026-09-30 04:37:46.185482+00', 0, 0.00),
	('b73c6651-1950-4b1e-8368-bb6d3695e1b8', 'SHOP', 'sto.shipping', 'روش‌های ارسال', NULL, 4, true, '2026-09-30 04:37:46.185482+00', '2026-09-30 04:37:46.185482+00', 0, 0.00),
	('11dcfa59-ca0d-4a30-8c1a-c5832b0c2bd5', 'SHOP', 'sto.gateways', 'درگاه‌های پرداخت', NULL, 5, true, '2026-09-30 04:37:46.185482+00', '2026-09-30 04:37:46.185482+00', 0, 0.00),
	('b6005008-dcd4-40ca-810d-18fc30de6523', 'TICKET', 'tkt.tickets', 'تیکت‌ها', 'ثبت، پاسخ و پیگیری تیکت', 1, true, '2026-09-30 04:37:47.05511+00', '2026-09-30 04:37:47.05511+00', 0, 0.00),
	('5bbcff3b-c479-4849-97a5-94d9b499f638', 'TICKET', 'tkt.referral', 'ارجاع و تخصیص', 'ارجاع تیکت بین کارشناسان و واحدها', 2, true, '2026-09-30 04:37:47.05511+00', '2026-09-30 04:37:47.05511+00', 0, 0.00),
	('0f6f6429-6648-482f-9899-2c0389ed8e6e', 'TICKET', 'tkt.internal', 'درخواست داخلی', 'ثبت درخواست، شکایت و گزارش تخلف داخل شرکت', 3, true, '2026-09-30 04:37:47.05511+00', '2026-09-30 04:37:47.05511+00', 0, 0.00),
	('cc863a31-d8d1-4175-aa9b-e5f4bd3582ce', 'TICKET', 'tkt.sla', 'SLA و زمان پاسخ', 'سیاست زمان پاسخ و حل، و هشدار نقض', 4, true, '2026-09-30 04:37:47.05511+00', '2026-09-30 04:37:47.05511+00', 0, 0.00),
	('53f691b9-bfcf-4090-a9f2-3b3c072acc5a', 'TICKET', 'tkt.reports', 'گزارش عملکرد', 'گزارش حجم، زمان پاسخ و عملکرد کارشناسان', 5, true, '2026-09-30 04:37:47.05511+00', '2026-09-30 04:37:47.05511+00', 0, 0.00),
	('983d085d-3438-4f72-bb63-25e67828fc16', 'TICKET', 'tkt.settings', 'تنظیمات پشتیبانی', 'واحدها، دسته‌بندی‌ها و سیاست‌های SLA', 6, true, '2026-09-30 04:37:47.05511+00', '2026-09-30 04:37:47.05511+00', 0, 0.00);

INSERT INTO public.module_prices VALUES
	('ACC', 0, 0, 0, true, true, '2026-09-30 04:37:46.941491+00'),
	('INV', 0, 0, 0, false, true, '2026-09-30 04:37:46.941491+00'),
	('SAL', 0, 0, 0, false, true, '2026-09-30 04:37:46.941491+00'),
	('STOREFRONT', 0, 0, 0, false, true, '2026-09-30 04:37:46.941491+00'),
	('PRD', 0, 0, 0, false, true, '2026-09-30 04:37:46.941491+00'),
	('PAY', 0, 0, 0, false, true, '2026-09-30 04:37:46.941491+00'),
	('FA', 0, 0, 0, false, true, '2026-09-30 04:37:46.941491+00'),
	('PURCHASES', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('TREASURY', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('MOADIAN', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('SUBSCRIPTION', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('TENANT', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('ADMIN', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('BACKUP', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('NOTIF', 0, NULL, NULL, true, false, '2026-09-30 04:37:46.941491+00'),
	('SHOP', 0, 0, 0, false, true, '2026-09-30 04:37:46.992613+00'),
	('TICKET', 0, 0, 0, false, true, '2026-09-30 04:37:47.05511+00');

INSERT INTO public.modules VALUES
	('PURCHASES', 'خرید', 'تامین‌کنندگان، فاکتور و پرداخت خرید', 4, false, true, 0, 0.00),
	('TREASURY', 'خزانه‌داری', 'صندوق، بانک، چک و مغایرت بانکی', 5, false, true, 0, 0.00),
	('MOADIAN', 'سامانه مؤدیان', 'ارسال و پیگیری صورتحساب مالیاتی', 6, true, false, 0, 0.00),
	('SUBSCRIPTION', 'اشتراک', 'پلن‌ها، اشتراک و پرداخت‌ها', 7, true, false, 0, 0.00),
	('TENANT', 'مدیریت شرکت', 'تنظیمات، اعضا و نقش‌های شرکت', 8, true, false, 0, 0.00),
	('ADMIN', 'مدیریت سیستم', 'مدیریت کلان سیستم', 9, true, false, 0, 0.00),
	('BACKUP', 'پشتیبان‌گیری', 'تهیه، بازیابی و زمان‌بندی پشتیبان شرکت', 10, true, false, 0, 0.00),
	('NOTIF', 'اعلانات و هشدارها', 'سیستم اعلانات، قوانین هشدار و اطلاع‌رسانی', 80, true, false, 0, 0.00),
	('SHOP', 'فروشگاه آنلاین', 'سایت فروش، سفارش آنلاین، درگاه پرداخت، روش ارسال', 11, true, true, 0, 0.00),
	('STOREFRONT', 'صندوق فروشگاهی', 'صندوق، شیفت، بارکد، فروش آفلاین', 95, true, true, 0, 0.00),
	('SALES', 'فروش', 'فاکتور، مشتریان، وصول', 3, false, false, 0, 0.00),
	('POS', 'POS و کارت‌خوان', 'دستگاه‌های POS، تراکنش‌ها و تسویه', 90, false, false, 0, 0.00),
	('CSH', 'صندوق و بانک', 'دریافت، پرداخت، مغایرت بانکی', 6, false, false, 0, 0.00),
	('ACC', 'حسابداری', 'سرفصل‌ها، سند، دفاتر، تراز، سال مالی', 1, true, true, 0, 0.00),
	('INV', 'انبارداری', 'کالا، موجودی، کاردکس، انبارگردانی', 2, true, true, 0, 0.00),
	('SAL', 'خرید و فروش', 'فاکتور فروش و خرید، مشتریان و تأمین‌کنندگان، دریافت و پرداخت، صندوق و بانک، چک', 3, true, true, 0, 0.00),
	('PRD', 'تولید', 'فرمول ساخت، سفارش تولید، بهای تمام‌شده', 4, true, true, 0, 0.00),
	('PAY', 'حقوق و دستمزد', 'پرسنل، فیش، بیمه، مالیات', 5, true, true, 0, 0.00),
	('FA', 'دارایی ثابت', 'اموال، استهلاک، اسقاط', 0, true, true, 0, 0.00),
	('TICKET', 'پشتیبانی و تیکت', 'تیکت مشتری، ارجاع بین کارشناسان، درخواست داخلی، SLA و گزارش عملکرد', 14, true, true, 0, 0.00);

INSERT INTO public.permissions VALUES
	('c76c4f91-9323-400f-89b3-567b38e60a3b', 'acc:account:read', 'ACC', 'account', 'read', 'مشاهده حساب‌ها'),
	('c4233b74-1ebc-4716-9e1b-692bd3f7753e', 'acc:account:create', 'ACC', 'account', 'create', 'ایجاد حساب'),
	('710cd3d5-06fd-4898-9e87-8f1e52e8d340', 'acc:account:update', 'ACC', 'account', 'update', 'ویرایش حساب'),
	('19e71f1d-1113-4010-9436-2298915c17f3', 'acc:account:delete', 'ACC', 'account', 'delete', 'حذف حساب'),
	('32db66d6-01d3-4e1b-bae8-ff0dcbe29d99', 'acc:journal:read', 'ACC', 'journal', 'read', 'مشاهده اسناد'),
	('744dcb1c-a7e7-4a42-88b2-27cfc0b773fd', 'acc:journal:create', 'ACC', 'journal', 'create', 'ثبت سند'),
	('fe495b26-d4e4-4d16-8407-2444b53cc505', 'acc:journal:update', 'ACC', 'journal', 'update', 'ویرایش سند'),
	('3afdc3fc-8090-4a94-87e4-e0a82b20a9cc', 'acc:journal:delete', 'ACC', 'journal', 'delete', 'حذف سند'),
	('2aa670da-58ef-4b3a-9ed3-56dddd5e3da8', 'acc:journal:approve', 'ACC', 'journal', 'approve', 'تایید سند'),
	('ee5249cb-3af2-4ba1-9d7f-77fd701c636b', 'inv:product:read', 'INV', 'product', 'read', 'مشاهده کالا'),
	('c40db215-93c5-4367-a02b-7c07db8929aa', 'inv:product:create', 'INV', 'product', 'create', 'ایجاد کالا'),
	('a19e14f8-00c5-4b7c-a55b-9c8dd13dc0ae', 'inv:product:update', 'INV', 'product', 'update', 'ویرایش کالا'),
	('59f6de8e-f1f8-4d7f-9630-b519d4be55fd', 'inv:product:delete', 'INV', 'product', 'delete', 'حذف کالا'),
	('1a3cda1b-0b1f-4cf6-9d13-cc66ab875880', 'inv:receipt:create', 'INV', 'receipt', 'create', 'رسید انبار'),
	('9358ab42-d473-4640-a2bb-df0327596f66', 'inv:issue:create', 'INV', 'issue', 'create', 'حواله انبار'),
	('1eaa1a35-1bdc-4bcc-8f73-3a07df37f33f', 'sal:customer:read', 'SAL', 'customer', 'read', 'مشاهده مشتریان'),
	('7c5ef477-28d2-4692-afd3-0c00c781cbe5', 'sal:customer:create', 'SAL', 'customer', 'create', 'ایجاد مشتری'),
	('b9f7690f-2565-4f5f-8f3a-7c45fc263e3d', 'sal:invoice:read', 'SAL', 'invoice', 'read', 'مشاهده فاکتور'),
	('97757826-8c85-4826-986f-939ca2309366', 'sal:invoice:create', 'SAL', 'invoice', 'create', 'صدور فاکتور'),
	('dcee693e-e0c1-4fb5-b73a-ee73d77b9764', 'sal:invoice:update', 'SAL', 'invoice', 'update', 'ویرایش فاکتور'),
	('202f0885-e701-4f1e-a7e6-0a9bd734154b', 'sal:invoice:delete', 'SAL', 'invoice', 'delete', 'حذف فاکتور'),
	('15b186bb-92b5-4e76-97ab-6fb99aec6299', 'sal:invoice:approve', 'SAL', 'invoice', 'approve', 'تایید فاکتور'),
	('2e45307c-6b1f-4187-9735-3c1fb3e90edf', 'sal:report:view', 'SAL', 'report', 'view', 'گزارش فروش'),
	('4e96113f-8e31-4c2d-93f3-60eea41b1a8b', 'prd:bom:read', 'PRD', 'bom', 'read', 'مشاهده BOM'),
	('7593eb1d-83bc-43db-9671-4c21e0eca808', 'prd:bom:create', 'PRD', 'bom', 'create', 'ایجاد BOM'),
	('9ede61b6-62fb-4b2c-a4f4-369f008b8103', 'prd:order:create', 'PRD', 'order', 'create', 'دستور تولید'),
	('ccdf45d2-099a-4083-a5a7-89df6964fd12', 'prd:order:approve', 'PRD', 'order', 'approve', 'تایید تولید'),
	('0dc9a7d0-7c16-4981-8409-a97aa24432df', 'prd:report:view', 'PRD', 'report', 'view', 'گزارش تولید'),
	('d54d0914-8def-4a2a-954d-658de3958f78', 'pay:employee:read', 'PAY', 'employee', 'read', 'مشاهده کارکنان'),
	('33c87fc0-5d9f-435d-b169-8252bef8b9aa', 'pay:employee:create', 'PAY', 'employee', 'create', 'ایجاد کارمند'),
	('e346874d-da11-43b7-a077-3a4c415e9552', 'pay:employee:update', 'PAY', 'employee', 'update', 'ویرایش کارمند'),
	('86539373-79c2-44b1-bfdc-d1f408811411', 'pay:payroll:calc', 'PAY', 'payroll', 'calculate', 'محاسبه حقوق'),
	('1ca58c2a-13c7-481d-9ea2-5fae79ece665', 'pay:payroll:approve', 'PAY', 'payroll', 'approve', 'تایید حقوق'),
	('8507167b-0f17-46a5-820f-bf344f0dbb58', 'pay:report:view', 'PAY', 'report', 'view', 'گزارش حقوق'),
	('e006ac19-31c8-43ac-900e-4d9fc724ce4b', 'csh:receipt:create', 'CSH', 'receipt', 'create', 'دریافت وجه'),
	('d2f85d5d-e36f-4671-a490-00914c3ea1c0', 'csh:payment:create', 'CSH', 'payment', 'create', 'پرداخت وجه'),
	('7b44844f-d059-418e-ac96-eddf0fb04d9d', 'csh:bank:reconcile', 'CSH', 'bank', 'reconcile', 'مغایرت بانکی'),
	('c9420f24-5c15-46c1-aea2-46b5034e7cb7', 'csh:report:view', 'CSH', 'report', 'view', 'گزارش صندوق'),
	('e22b506f-9ebf-450c-a8c1-917c9a3d8643', 'inv:warehouse:read', 'INV', 'warehouse', 'read', 'مشاهده انبارها'),
	('47b7a01f-f1ca-44bc-8426-37bc787794b4', 'inv:warehouse:create', 'INV', 'warehouse', 'create', 'افزودن انبار'),
	('05beeb0c-2cc3-400d-a0e0-3b7daa95a572', 'inv:warehouse:update', 'INV', 'warehouse', 'update', 'ویرایش انبار'),
	('abd57acc-83fa-4e26-8f51-a7b709668834', 'inv:warehouse:delete', 'INV', 'warehouse', 'delete', 'حذف انبار'),
	('13c74f7f-f093-497f-9f39-cb78ec8fa4e2', 'inv:receipt:read', 'INV', 'receipt', 'read', 'مشاهده رسیدها'),
	('53debaf1-882c-4c62-8c33-a7215058f566', 'inv:receipt:confirm', 'INV', 'receipt', 'confirm', 'قطعی کردن رسید'),
	('13c909c1-afce-4c4c-8b82-f229687eb6db', 'inv:issue:read', 'INV', 'issue', 'read', 'مشاهده حواله‌ها'),
	('0a0aa78b-da8e-4e84-8e14-931494f2b03a', 'inv:issue:confirm', 'INV', 'issue', 'confirm', 'قطعی کردن حواله'),
	('6d37961d-c0be-4b51-899c-4bea209b5e10', 'inv:stock:read', 'INV', 'stock', 'read', 'مشاهده موجودی'),
	('1237cefc-62c5-442b-8a4a-2ee32ffc917e', 'sales:customer:read', 'SALES', 'customer', 'read', 'مشاهده مشتریان'),
	('6ff53390-c189-483e-aa50-f4f365ae1e00', 'sales:customer:create', 'SALES', 'customer', 'create', 'افزودن مشتری'),
	('9e474e54-480b-48a8-87a1-c1989e34bff2', 'sales:customer:update', 'SALES', 'customer', 'update', 'ویرایش مشتری'),
	('e872941e-fa71-4a50-a094-886249bb9a12', 'sales:customer:delete', 'SALES', 'customer', 'delete', 'حذف مشتری'),
	('ba960eaf-8059-4d80-ae72-82f892585484', 'sales:quote:read', 'SALES', 'quote', 'read', 'مشاهده پیش‌فاکتورها'),
	('84748d1c-923a-4dcc-8ec6-b44b958687e2', 'sales:quote:create', 'SALES', 'quote', 'create', 'ساخت پیش‌فاکتور'),
	('5d4bc9ca-9443-45ef-8fa4-caf55a21d9ae', 'sales:order:read', 'SALES', 'order', 'read', 'مشاهده سفارش‌ها'),
	('b74309fb-127c-4b75-a147-33d03d2c3187', 'sales:order:create', 'SALES', 'order', 'create', 'ثبت سفارش'),
	('fec99ef7-870c-4ddf-a03e-1c6af49e2b36', 'sales:invoice:read', 'SALES', 'invoice', 'read', 'مشاهده فاکتورها'),
	('1325c153-80e7-4b1a-b800-693a1c8f28f6', 'sales:invoice:create', 'SALES', 'invoice', 'create', 'ثبت فاکتور'),
	('d65e21c5-e346-4865-a3ef-af20452acbd7', 'sales:invoice:confirm', 'SALES', 'invoice', 'confirm', 'تأیید فاکتور'),
	('db65f9a8-2f7b-4c9e-be02-eaae4efdc5c4', 'sales:invoice:void', 'SALES', 'invoice', 'void', 'ابطال فاکتور'),
	('7e994f69-9556-41b5-9f1e-80db04e74815', 'sales:payment:read', 'SALES', 'payment', 'read', 'مشاهده دریافت‌ها'),
	('35750b03-9a35-4529-840f-2ae86e96f918', 'sales:payment:create', 'SALES', 'payment', 'create', 'ثبت دریافت'),
	('5b15f2cc-f53a-43d2-938f-6d6e3c5298ac', 'sales:report:view', 'SALES', 'report', 'view', 'مشاهده گزارش‌های فروش'),
	('68b26de3-11be-4075-80c1-89f609f301f1', 'sales:settings:manage', 'SALES', 'settings', 'manage', 'تنظیمات فروش'),
	('89d3f5bc-ddef-4927-82ba-a218b0c7fc24', 'tenant:settings:read', 'TENANT', 'settings', 'read', 'مشاهده تنظیمات شرکت'),
	('5c2ed92e-0674-4864-bc3e-1c0b42f1a816', 'tenant:settings:update', 'TENANT', 'settings', 'update', 'ویرایش تنظیمات شرکت'),
	('a72236f3-bb04-4fc3-a23d-980962cc9385', 'tenant:member:read', 'TENANT', 'member', 'read', 'مشاهده اعضای شرکت'),
	('ed8f3cdc-bacb-4bed-9175-e2d948454b0c', 'tenant:member:invite', 'TENANT', 'member', 'invite', 'دعوت عضو جدید'),
	('0b82083e-dc16-4043-9c96-46382fb540f3', 'tenant:member:update', 'TENANT', 'member', 'update', 'ویرایش عضو'),
	('fcfa45ba-6a77-4e41-9969-64f797682adb', 'tenant:member:remove', 'TENANT', 'member', 'remove', 'حذف عضو'),
	('d512eed3-3d11-48fd-81ca-19393bcc2241', 'tenant:role:read', 'TENANT', 'role', 'read', 'مشاهده نقش‌ها'),
	('5a431000-2f42-4873-b769-80a865c45513', 'tenant:role:create', 'TENANT', 'role', 'create', 'ایجاد نقش'),
	('6570c929-f2d9-4fb3-b766-e85f3188effa', 'tenant:role:update', 'TENANT', 'role', 'update', 'ویرایش نقش'),
	('5e0a0d22-f896-43f4-b51a-d2d5c59c0509', 'tenant:role:delete', 'TENANT', 'role', 'delete', 'حذف نقش'),
	('bc7cc43d-fcb3-458a-9450-3de0c750a797', 'tenant:role:assign', 'TENANT', 'role', 'assign', 'اختصاص نقش به عضو'),
	('21c70c97-5ab4-4cca-accb-873b332664f8', 'tenant:permission:manage', 'TENANT', 'permission', 'manage', 'مدیریت دسترسی‌های مستقیم اعضا'),
	('0444edba-7e2f-4497-9f83-ad0a7a61b46c', 'acc:journal:promote', 'ACC', 'journal', 'promote', 'ارتقای سند به موقت'),
	('5dd856ac-256d-4b89-a8ac-e8386b59442b', 'acc:journal:post', 'ACC', 'journal', 'post', 'قطعی‌سازی سند'),
	('7b9f7376-4557-4fb9-a411-908539ea9e34', 'acc:journal:void', 'ACC', 'journal', 'void', 'ابطال سند'),
	('3839c4a6-3c7b-4321-908a-29653348213e', 'acc:fiscal_year:read', 'ACC', 'fiscal_year', 'read', 'مشاهده سال مالی'),
	('392652e8-44a7-46a3-b584-eb45c4a3c72f', 'acc:fiscal_year:create', 'ACC', 'fiscal_year', 'create', 'ایجاد سال مالی'),
	('115c721a-0fb8-4613-b6c4-6d05a77adea1', 'acc:fiscal_year:update', 'ACC', 'fiscal_year', 'update', 'ویرایش سال مالی'),
	('a9930ba0-5393-48ea-abf7-2ac3cd54e3df', 'acc:fiscal_year:delete', 'ACC', 'fiscal_year', 'delete', 'حذف سال مالی'),
	('12240b9c-8c67-4d2e-ac69-a31e413ba1a2', 'acc:fiscal_year:close', 'ACC', 'fiscal_year', 'close', 'بستن سال مالی'),
	('2ad6bacd-91a9-448b-8f9e-d181c1ec1351', 'acc:report:read', 'ACC', 'report', 'read', 'مشاهده گزارش‌ها'),
	('c1c63a44-079e-40e5-bf1c-b2c90ba7703b', 'inv:category:read', 'INV', 'category', 'read', 'مشاهده دسته‌ها'),
	('8ef549dc-049a-499a-b482-5c135473e06b', 'inv:category:create', 'INV', 'category', 'create', 'ایجاد دسته'),
	('6c8c0b32-9059-4065-ae7d-331e10927ef9', 'inv:category:update', 'INV', 'category', 'update', 'ویرایش دسته'),
	('a7a61ecd-4ed9-46ca-a879-c1f77a9cee97', 'inv:category:delete', 'INV', 'category', 'delete', 'حذف دسته'),
	('14d88f64-84f8-4a3a-a87f-4d77b124993e', 'inv:document:read', 'INV', 'document', 'read', 'مشاهده اسناد انبار'),
	('9f2a4712-04c1-493d-b2a3-242a8eed41e2', 'inv:document:create', 'INV', 'document', 'create', 'ایجاد سند انبار'),
	('2da444a1-1554-49cd-9cbb-3d5f15656e0f', 'inv:document:update', 'INV', 'document', 'update', 'ویرایش سند انبار'),
	('dab70a07-df14-4c10-8410-87150e9e629a', 'inv:document:delete', 'INV', 'document', 'delete', 'حذف سند انبار'),
	('9757a449-0a00-4e3c-8f2b-abcfca0f6cc3', 'inv:document:confirm', 'INV', 'document', 'confirm', 'تأیید سند انبار'),
	('e9fafcf5-ecc3-43ac-8488-765922332081', 'inv:document:void', 'INV', 'document', 'void', 'ابطال سند انبار'),
	('dc250e8c-a238-4bd5-85e4-e36f62fcb6e8', 'inv:report:read', 'INV', 'report', 'read', 'مشاهده گزارش‌های انبار'),
	('abf3e4b7-d986-46af-8f76-9eacfb60ba71', 'inv:settings:read', 'INV', 'settings', 'read', 'مشاهده تنظیمات انبار'),
	('9c02e762-fa7c-4250-b22e-64e1f473e230', 'inv:settings:update', 'INV', 'settings', 'update', 'ویرایش تنظیمات انبار'),
	('a109a7a7-8383-4bcf-9708-3bbf8031dba1', 'sales:invoice:update', 'SALES', 'invoice', 'update', 'ویرایش سند فروش'),
	('6e05079c-1a1a-4c0d-b5c9-d663819facc4', 'sales:invoice:delete', 'SALES', 'invoice', 'delete', 'حذف سند فروش'),
	('b3a80e14-36ba-4bf6-a60d-be89f00bc46c', 'sales:payment:void', 'SALES', 'payment', 'void', 'ابطال دریافت'),
	('7c2860f5-ab0c-4d21-8da7-fbde7781ec17', 'sales:settings:read', 'SALES', 'settings', 'read', 'مشاهده تنظیمات فروش'),
	('1aeb1d3a-aaaf-4a9b-9786-5cfe2e7b467b', 'sales:settings:update', 'SALES', 'settings', 'update', 'ویرایش تنظیمات فروش'),
	('2dab5314-9eaf-46f5-bfaf-ea20030d36d8', 'sales:report:read', 'SALES', 'report', 'read', 'مشاهده گزارش‌های فروش'),
	('82b41464-336d-4b04-8e4d-a1a95262499b', 'purchases:supplier:read', 'PURCHASES', 'supplier', 'read', 'مشاهده تامین‌کنندگان'),
	('71af6fc9-167c-447b-8bb4-908042885d35', 'purchases:supplier:create', 'PURCHASES', 'supplier', 'create', 'افزودن تامین‌کننده'),
	('fff2c897-4d96-478d-b90a-82c494dcb3dc', 'purchases:supplier:update', 'PURCHASES', 'supplier', 'update', 'ویرایش تامین‌کننده'),
	('8fe9bac2-ba40-40b3-ac7e-5673c360cfca', 'purchases:supplier:delete', 'PURCHASES', 'supplier', 'delete', 'حذف تامین‌کننده'),
	('f10ad5cd-2b64-4288-9739-6db74cd8861f', 'purchases:invoice:read', 'PURCHASES', 'invoice', 'read', 'مشاهده اسناد خرید'),
	('eeb86a84-a346-4371-83ef-354df52ca366', 'purchases:invoice:create', 'PURCHASES', 'invoice', 'create', 'ایجاد سند خرید'),
	('8f9c5d11-d1a1-44c7-8164-9e1e6e6213d0', 'purchases:invoice:update', 'PURCHASES', 'invoice', 'update', 'ویرایش سند خرید'),
	('b880dc4a-a323-4a82-89f2-f02eb52ac2cd', 'purchases:invoice:delete', 'PURCHASES', 'invoice', 'delete', 'حذف سند خرید'),
	('602e3cef-45e7-456e-a65f-0ed65ee8165b', 'purchases:invoice:confirm', 'PURCHASES', 'invoice', 'confirm', 'تأیید سند خرید'),
	('4cf4a8d4-b52f-47d1-ab23-d7adde015b4a', 'purchases:invoice:void', 'PURCHASES', 'invoice', 'void', 'ابطال سند خرید'),
	('c7647636-6246-4a8d-9c3a-e61106d19c15', 'purchases:payment:read', 'PURCHASES', 'payment', 'read', 'مشاهده پرداخت‌ها'),
	('5b8d38f2-1c32-4d87-946f-2502fa421a08', 'purchases:payment:create', 'PURCHASES', 'payment', 'create', 'ثبت پرداخت'),
	('77629a83-d44c-478c-a64b-4fc8d128c2da', 'purchases:payment:void', 'PURCHASES', 'payment', 'void', 'ابطال پرداخت'),
	('2ddec81e-eaee-4378-a141-052c6c8e061b', 'purchases:settings:read', 'PURCHASES', 'settings', 'read', 'مشاهده تنظیمات خرید'),
	('e1f626f5-24b1-4ba3-9745-7264839beeb7', 'purchases:settings:update', 'PURCHASES', 'settings', 'update', 'ویرایش تنظیمات خرید'),
	('d9687fec-9344-49e8-a166-1069fabd3e40', 'purchases:report:read', 'PURCHASES', 'report', 'read', 'مشاهده گزارش‌های خرید'),
	('433efd87-6e40-4792-9329-ed9ab6461326', 'acc:fiscal_year:close_re', 'ACC', 'fiscal_year', 'close_re', 'بستن حساب‌های درآمد و هزینه'),
	('990458df-b4db-4abe-9571-fce7a735e617', 'acc:fiscal_year:transfer_pl', 'ACC', 'fiscal_year', 'transfer_pl', 'انتقال سود/زیان به سود انباشته'),
	('42267284-7e29-4d6b-8359-e00a92726471', 'acc:fiscal_year:close_bs', 'ACC', 'fiscal_year', 'close_bs', 'صدور سند اختتامیه'),
	('6613d595-c6db-4dcf-b132-b4b382b0343a', 'acc:fiscal_year:open_next', 'ACC', 'fiscal_year', 'open_next', 'صدور سند افتتاحیه سال بعد'),
	('6739bcb6-8d12-43ad-b272-56e94b8f14cb', 'treasury:cash_box:read', 'TREASURY', 'cash_box', 'read', 'مشاهده صندوق‌ها'),
	('e8418634-9b52-4b17-b023-bf998870e461', 'treasury:cash_box:create', 'TREASURY', 'cash_box', 'create', 'افزودن صندوق'),
	('d90443a4-f984-4c42-be77-45d0123001e5', 'treasury:cash_box:update', 'TREASURY', 'cash_box', 'update', 'ویرایش صندوق'),
	('770078b1-f449-4057-8efa-a3e0f63c1979', 'treasury:cash_box:delete', 'TREASURY', 'cash_box', 'delete', 'حذف صندوق'),
	('2b87f98a-79e1-47ff-aedb-b58bd68483d6', 'treasury:bank:read', 'TREASURY', 'bank', 'read', 'مشاهده حساب‌های بانکی'),
	('2ad4e63c-cfae-4315-a622-f7d834b743ae', 'treasury:bank:create', 'TREASURY', 'bank', 'create', 'افزودن حساب بانکی'),
	('49062115-3a27-4ab9-97a1-d16894932173', 'treasury:bank:update', 'TREASURY', 'bank', 'update', 'ویرایش حساب بانکی'),
	('7d9ca0bd-c45d-44a0-ae05-2ce775c60937', 'treasury:bank:delete', 'TREASURY', 'bank', 'delete', 'حذف حساب بانکی'),
	('8c576f9b-2c0d-4715-9ef5-640a9d9fcd28', 'treasury:transaction:read', 'TREASURY', 'transaction', 'read', 'مشاهده تراکنش‌ها'),
	('bb4f261f-89bf-482c-97d7-3c4543ef95f0', 'treasury:transaction:create', 'TREASURY', 'transaction', 'create', 'ثبت تراکنش'),
	('1f8bd485-2e85-4e2d-8bde-9afb94e0f5f5', 'treasury:transaction:void', 'TREASURY', 'transaction', 'void', 'ابطال تراکنش'),
	('6420c7ea-54fa-4c8d-bc1d-f4130220f472', 'treasury:transfer:read', 'TREASURY', 'transfer', 'read', 'مشاهده انتقال‌ها'),
	('a8ac72dd-8e76-41ee-b312-c9a901fa14cc', 'treasury:transfer:create', 'TREASURY', 'transfer', 'create', 'ثبت انتقال'),
	('99d8488f-4b51-4a3b-a8bb-c9facec039d9', 'treasury:transfer:void', 'TREASURY', 'transfer', 'void', 'ابطال انتقال'),
	('97c456a6-30f0-4e92-8a13-bb8b61fff30f', 'treasury:reconcile:read', 'TREASURY', 'reconcile', 'read', 'مشاهده تطبیق‌ها'),
	('b4c47ab5-fe36-47cb-b81f-eeeb779edfdc', 'treasury:reconcile:create', 'TREASURY', 'reconcile', 'create', 'ایجاد تطبیق'),
	('f9ab81a5-b105-4760-92ff-0dcffa3421c3', 'treasury:reconcile:match', 'TREASURY', 'reconcile', 'match', 'تطبیق تراکنش‌ها'),
	('abb099c6-f02b-469c-adb1-4791971e08f1', 'treasury:settings:read', 'TREASURY', 'settings', 'read', 'مشاهده تنظیمات'),
	('e09315e3-bd09-4811-a310-29dec87639d8', 'treasury:settings:update', 'TREASURY', 'settings', 'update', 'ویرایش تنظیمات'),
	('e47bef8c-89fc-4ee3-b962-86b4fc7d0047', 'treasury:report:read', 'TREASURY', 'report', 'read', 'مشاهده گزارش‌ها'),
	('0984dce1-b2c4-4d00-b9ea-bf8da53f0506', 'moadian:config:read', 'MOADIAN', 'config', 'read', 'مشاهده تنظیمات سامانه مؤدیان'),
	('790571d6-e041-4245-9f0a-1b8bf2cda56d', 'moadian:config:update', 'MOADIAN', 'config', 'update', 'ویرایش تنظیمات سامانه مؤدیان'),
	('427d7e9c-c6d9-4550-adb0-7fc422af0de2', 'moadian:submit:read', 'MOADIAN', 'submit', 'read', 'مشاهده ارسال‌های سامانه مؤدیان'),
	('abfd7da9-494c-4f11-bdf8-23a80b43c8c5', 'moadian:submit:create', 'MOADIAN', 'submit', 'create', 'ارسال صورتحساب به سامانه مؤدیان'),
	('eb978204-5782-4c6e-b802-18f60c82f61c', 'moadian:submit:cancel', 'MOADIAN', 'submit', 'cancel', 'ابطال ارسال در سامانه مؤدیان'),
	('88fb1c59-3fff-4846-b6f2-cbe26c41395c', 'subscription:read', 'SUBSCRIPTION', 'subscription', 'read', 'مشاهده اشتراک شرکت'),
	('94034e63-7815-4886-9dee-5dda91e0ff92', 'subscription:buy', 'SUBSCRIPTION', 'subscription', 'buy', 'خرید/تمدید اشتراک'),
	('ac66809e-83ea-4d98-b89a-7d7bc193d110', 'subscription:cancel', 'SUBSCRIPTION', 'subscription', 'cancel', 'لغو اشتراک'),
	('fffc9b22-1b35-440a-8191-c081b4cee227', 'admin:plans:manage', 'ADMIN', 'plans', 'manage', 'مدیریت پلن‌های سیستم'),
	('bd1eb25e-edec-43de-bf1d-9157fb3631ef', 'admin:payments:read', 'ADMIN', 'payments', 'read', 'مشاهده تمام پرداخت‌ها'),
	('8d13729b-d480-433f-b13c-2d948367d862', 'admin:zarinpal:config', 'ADMIN', 'zarinpal', 'config', 'تنظیمات زرین‌پال'),
	('0cfaba68-2f8f-4792-a28f-be812cbb163a', 'backup:read', 'BACKUP', 'backup', 'read', 'مشاهده پشتیبان‌ها'),
	('51ae8a16-9587-4321-9b01-8eaf2608d2b1', 'backup:create', 'BACKUP', 'backup', 'create', 'تهیه پشتیبان جدید'),
	('40b19b37-4c64-4692-9290-b17ebc8df37c', 'backup:download', 'BACKUP', 'backup', 'download', 'دانلود فایل پشتیبان'),
	('f6e02349-2a6c-4112-8969-320f20e60931', 'backup:delete', 'BACKUP', 'backup', 'delete', 'حذف فایل پشتیبان'),
	('2bd288c4-9714-4868-bc33-233011bdb2e4', 'backup:schedule:read', 'BACKUP', 'schedule', 'read', 'مشاهده زمان‌بندی پشتیبان'),
	('07ae8dd6-cbc5-4470-a244-f960f2be0dd6', 'backup:schedule:update', 'BACKUP', 'schedule', 'update', 'تنظیم زمان‌بندی پشتیبان'),
	('61704399-feb2-4a1e-8908-89211fbdb88b', 'backup:restore', 'BACKUP', 'backup', 'restore', 'بازیابی پشتیبان به تنانت جدید'),
	('62245fd7-1f39-4134-8794-c78feeb56bb8', 'prd:bom:update', 'PRD', 'bom', 'update', 'ویرایش فرمول ساخت'),
	('0b490254-0be7-40b7-baaf-a7882ed1a42a', 'prd:bom:delete', 'PRD', 'bom', 'delete', 'حذف فرمول ساخت'),
	('e6b31309-3940-40dc-a9ba-08dfff5c7561', 'prd:order:read', 'PRD', 'order', 'read', 'مشاهده سفارش‌های تولید'),
	('4ed51523-032e-46a1-b43b-80060aa40257', 'prd:order:update', 'PRD', 'order', 'update', 'ویرایش سفارش تولید'),
	('78b32920-390e-46ad-9fef-732f6b460622', 'prd:order:delete', 'PRD', 'order', 'delete', 'حذف سفارش تولید'),
	('6d6ba1a1-5104-4d07-9c70-0ed9811b700d', 'prd:issue:read', 'PRD', 'issue', 'read', 'مشاهده حواله مصرف'),
	('7d5b8fb3-de0d-4fda-a798-0383d6d9925a', 'prd:issue:create', 'PRD', 'issue', 'create', 'ایجاد حواله مصرف'),
	('3381e032-2755-4b58-87ad-3df1a3407488', 'prd:issue:post', 'PRD', 'issue', 'update', 'ثبت قطعی حواله مصرف'),
	('76e212b1-7d8b-43da-b3d9-7c71e3cc3e6c', 'prd:receipt:read', 'PRD', 'receipt', 'read', 'مشاهده رسید تولید'),
	('972d3a9c-d092-4c7c-be89-e4cf1a541454', 'prd:receipt:create', 'PRD', 'receipt', 'create', 'ایجاد رسید تولید'),
	('3bcb449b-5ba0-4d24-ba83-2219209f7085', 'prd:receipt:post', 'PRD', 'receipt', 'update', 'ثبت قطعی رسید تولید'),
	('2127831a-eee7-4c66-9b9b-59ac47a1ba30', 'pay:employee:delete', 'PAY', 'employee', 'delete', 'حذف پرسنل'),
	('46efbff7-a875-4bc2-be50-799d63e3b606', 'pay:contract:read', 'PAY', 'contract', 'read', 'مشاهده احکام'),
	('00ae0976-f170-4ead-8b49-0e7c0b76bf9a', 'pay:contract:create', 'PAY', 'contract', 'create', 'ایجاد حکم'),
	('933f9b7e-c78e-4da7-b5a2-bb90521e1460', 'pay:contract:update', 'PAY', 'contract', 'update', 'ویرایش حکم'),
	('d6013c85-f70c-4676-8808-0da15b3fce71', 'pay:contract:delete', 'PAY', 'contract', 'delete', 'حذف حکم'),
	('eba8d93b-c84a-4e77-b4ce-9521470a232c', 'pay:period:read', 'PAY', 'period', 'read', 'مشاهده دوره‌های حقوقی'),
	('24748bba-5f79-449c-800a-471459379b92', 'pay:period:create', 'PAY', 'period', 'create', 'ایجاد دوره حقوقی'),
	('9e01b979-2df3-4b95-acab-7de1aa3d2d9f', 'pay:period:calculate', 'PAY', 'period', 'update', 'محاسبه دوره'),
	('b4b33b37-f760-446f-ae06-8dc5fe67bbe0', 'pay:period:finalize', 'PAY', 'period', 'update', 'قطعی‌سازی دوره'),
	('ec6a0b43-ba70-44e2-93c3-e1389cbd0578', 'pay:slip:read', 'PAY', 'slip', 'read', 'مشاهده فیش حقوقی'),
	('99167aad-0b46-409c-9489-75f30f607e40', 'pay:slip:update', 'PAY', 'slip', 'update', 'ویرایش فیش'),
	('6c87fca1-0340-44aa-8ff4-7eb3edd3badb', 'pay:slip:pay', 'PAY', 'slip', 'update', 'ثبت پرداخت فیش'),
	('0bf8e6c9-138e-49e7-b5fb-8aabdcbbd559', 'pay:loan:read', 'PAY', 'loan', 'read', 'مشاهده وام'),
	('c4158a71-616b-4b36-b104-6aa230537cdd', 'pay:loan:create', 'PAY', 'loan', 'create', 'ایجاد وام'),
	('f1683972-dbcb-4d16-998b-69e786cc317c', 'pay:loan:update', 'PAY', 'loan', 'update', 'ویرایش وام'),
	('5bb53f60-acd9-4d05-8618-cb249734756b', 'pay:settings:read', 'PAY', 'settings', 'read', 'مشاهده تنظیمات حقوق و دستمزد'),
	('5e8c5a86-c0e4-484e-a21d-fb2102b5df9c', 'pay:settings:update', 'PAY', 'settings', 'update', 'ویرایش تنظیمات حقوق و دستمزد'),
	('29d92868-173e-4cdf-9b6b-f6672fe3d4f3', 'fa:category:read', 'FA', 'category', 'read', 'مشاهده گروه‌های دارایی'),
	('bfa00604-ee61-4385-9101-fab3dbbf4543', 'fa:category:create', 'FA', 'category', 'create', 'ایجاد گروه دارایی'),
	('a898f755-e4b8-4d7d-ae42-3f4faba2a48b', 'fa:category:update', 'FA', 'category', 'update', 'ویرایش گروه دارایی'),
	('833d6f1f-a32e-461d-b09b-6036e7a8008d', 'fa:category:delete', 'FA', 'category', 'delete', 'حذف گروه دارایی'),
	('315b4d32-1b0d-43ef-8b24-290e65b9b627', 'fa:asset:read', 'FA', 'asset', 'read', 'مشاهده دارایی'),
	('51296518-7510-4a8d-a1fb-942e842d90fc', 'fa:asset:create', 'FA', 'asset', 'create', 'ثبت دارایی'),
	('b0634fc0-19bb-4155-9465-e481d0fefe97', 'fa:asset:update', 'FA', 'asset', 'update', 'ویرایش دارایی'),
	('6489b5fb-adc8-49ea-af7d-9a37f42c5080', 'fa:asset:delete', 'FA', 'asset', 'delete', 'حذف دارایی'),
	('ac44d708-3640-45bd-aa41-4afd6dd1ba82', 'fa:depreciation:read', 'FA', 'depreciation', 'read', 'مشاهده استهلاک'),
	('0215cf26-e4c7-4e04-9dc1-19ec9b62e3b3', 'fa:depreciation:run', 'FA', 'depreciation', 'run', 'اجرای استهلاک ماهانه'),
	('72797cbd-42f5-4063-94d5-7d725bbfb485', 'fa:depreciation:finalize', 'FA', 'depreciation', 'finalize', 'قطعی‌سازی استهلاک و سند');
INSERT INTO public.permissions VALUES
	('f7053130-4f7e-49aa-866c-743155afc476', 'fa:maintenance:read', 'FA', 'maintenance', 'read', 'مشاهده تعمیرات'),
	('fb48d214-0250-404c-9e35-24fa4b68f7ff', 'fa:maintenance:create', 'FA', 'maintenance', 'create', 'ثبت تعمیر'),
	('2e7ce2e9-0bec-4ce9-8800-8bea32585681', 'fa:disposal:read', 'FA', 'disposal', 'read', 'مشاهده واگذاری'),
	('1aca36b6-d79b-44cf-bbe0-53b9e7a0696d', 'fa:disposal:create', 'FA', 'disposal', 'create', 'ثبت واگذاری دارایی'),
	('03bbd3bf-89d2-4391-b3be-bb412f91ecd0', 'acc:journal:soft_delete', 'ACC', 'journal', 'soft_delete', 'حذف نرم سند قطعی'),
	('c439cbbc-2893-449a-9657-ce87436d2890', 'acc:journal:restore', 'ACC', 'journal', 'restore', 'بازیابی سند حذف‌شده'),
	('02ef72db-d83e-4fd6-842c-9cd7c299f331', 'acc:journal:list_deleted', 'ACC', 'journal', 'list_deleted', 'مشاهده اسناد حذف‌شده'),
	('a563fd25-9619-44fc-a198-cdced4fa08d5', 'acc:journal:renumber', 'ACC', 'journal', 'renumber', 'فشرده‌سازی شماره‌گذاری'),
	('ff96f8ae-fd0c-424f-9140-e8909ca52001', 'acc:cost_center:manage', 'ACC', 'cost_center', 'manage', 'مدیریت مراکز هزینه'),
	('0454e80c-92a0-45e9-966e-3352d5c4a1e7', 'acc:project:manage', 'ACC', 'project', 'manage', 'مدیریت پروژه‌ها'),
	('bfe5f526-790b-4752-9ef7-6158a3d007de', 'acc:dimension_budget:read', 'ACC', 'dimension_budget', 'read', 'مشاهده بودجه ابعاد'),
	('644e4e71-0a96-4ba5-a975-f4d6dc896288', 'acc:dimension_budget:manage', 'ACC', 'dimension_budget', 'manage', 'مدیریت بودجه ابعاد'),
	('a432420d-f1b6-4037-b817-e92126c0bbf5', 'acc:report:by_dimension', 'ACC', 'report', 'by_dimension', 'گزارش‌های تحلیلی به تفکیک بُعد'),
	('0cb99e75-35ee-4ebe-93d6-afb50cefc5bb', 'acc:adjusting:read', 'ACC', 'adjusting', 'read', 'مشاهده تعدیلات پایان دوره'),
	('f7c75a77-999f-402e-8149-9faaaccd35cd', 'acc:adjusting:manage', 'ACC', 'adjusting', 'manage', 'مدیریت تعدیلات (افزودن، ویرایش، حذف)'),
	('4883ba2b-11e1-40d9-8e5a-2a799883b11b', 'acc:adjusting:execute', 'ACC', 'adjusting', 'execute', 'اجرای تعدیلات و صدور سند'),
	('b0c5a11c-4aa6-4ab5-8dc4-1ed6f71c52e7', 'acc:currency:read', 'ACC', 'currency', 'read', 'مشاهده ارزها و نرخ ارز'),
	('0d43a9da-d32d-4499-a068-9fe38796e7aa', 'acc:currency:manage', 'ACC', 'currency', 'manage', 'مدیریت ارزها و نرخ ارز'),
	('71727a00-ef57-48e8-afd6-72022ede5e2b', 'acc:fx:revaluate', 'ACC', 'fx', 'revaluate', 'اجرای تجدید ارزیابی ارز (FX revaluation)'),
	('16d04f36-8283-4953-b8ce-d3b35bb5d9bd', 'acc:fx:settings', 'ACC', 'fx', 'settings', 'تنظیمات حسابداری ارزی'),
	('0fdc7f9f-4f6c-49ec-a1ac-d767902dcb88', 'acc:budget:read', 'ACC', 'budget', 'read', 'مشاهده بودجه‌ها'),
	('a759c9e2-232c-47b0-ab6d-76a95b5bad0a', 'acc:budget:manage', 'ACC', 'budget', 'manage', 'مدیریت بودجه‌ها'),
	('a468193b-a717-470c-830d-6d4bb5341f28', 'acc:budget:variance', 'ACC', 'budget', 'variance', 'مشاهده گزارش انحراف بودجه'),
	('6195db96-ae36-4c83-ab6a-24a57b652137', 'acc:bank_account:read', 'ACC', 'bank_account', 'read', 'مشاهده حساب‌های بانکی'),
	('1dff3257-743b-41bf-ada7-4a3b18bf0111', 'acc:bank_account:manage', 'ACC', 'bank_account', 'manage', 'مدیریت حساب‌های بانکی'),
	('0927511d-656a-4150-b265-171d8d13dc8b', 'acc:bank_statement:read', 'ACC', 'bank_statement', 'read', 'مشاهده صورتحساب بانک'),
	('41e6160b-de31-45b2-a35a-6348e4c80e89', 'acc:bank_statement:manage', 'ACC', 'bank_statement', 'manage', 'بارگذاری/ویرایش صورتحساب'),
	('b721c7f9-ded4-4f34-b45b-086718238aca', 'acc:bank_match:manage', 'ACC', 'bank_match', 'manage', 'تطبیق تراکنش با دفتر'),
	('d78f0521-7277-406e-8c63-012b05c86e35', 'acc:bank_reconcile:execute', 'ACC', 'bank_reconcile', 'execute', 'اجرای مغایرت‌گیری نهایی'),
	('0a4bb715-a8c3-4c14-b07c-a0ace181fa29', 'notif:read', 'NOTIF', 'notification', 'read', 'مشاهده اعلانات'),
	('ec3da465-2302-48e6-9557-66733b1dba79', 'notif:manage', 'NOTIF', 'notification', 'manage', 'مدیریت اعلانات (حذف/علامت‌گذاری)'),
	('be7c9412-13aa-487b-88d0-622b1ab43a8e', 'notif:rule:read', 'NOTIF', 'alert_rule', 'read', 'مشاهده قوانین'),
	('e4f9bb3a-cda2-4867-9ca0-cf47db63f343', 'notif:rule:manage', 'NOTIF', 'alert_rule', 'manage', 'ساخت/ویرایش قوانین'),
	('52cdcaba-0e5d-4209-82bd-e3ef5dd6e785', 'notif:run', 'NOTIF', 'engine', 'execute', 'اجرای دستی موتور اعلانات'),
	('98390925-4019-49fa-9379-6912bf4a4f46', 'sales:pricelist:read', 'SALES', 'price_list', 'read', 'مشاهده لیست قیمت'),
	('16d0c2b0-d660-4dd3-8bf3-e22b268f420e', 'sales:pricelist:manage', 'SALES', 'price_list', 'manage', 'مدیریت لیست قیمت'),
	('ffd46e6e-b1a2-4b83-870e-65d34ae93e0e', 'sales:coupon:read', 'SALES', 'coupon', 'read', 'مشاهده کوپن'),
	('e93a59d8-2e13-4363-ab4b-5c117bf16dbb', 'sales:coupon:manage', 'SALES', 'coupon', 'manage', 'مدیریت کوپن'),
	('42f23878-9053-4afe-acf1-947de74de647', 'sales:agent:read', 'SALES', 'agent', 'read', 'مشاهده agents فروش'),
	('96713f71-e1d3-43b5-bb29-6999a5faf5b0', 'sales:agent:manage', 'SALES', 'agent', 'manage', 'مدیریت agents فروش'),
	('f0095cdd-500f-4d97-8f55-c5ef228c8f0b', 'sales:commission:read', 'SALES', 'commission', 'read', 'مشاهده کمیسیون‌ها'),
	('f337ed47-c3fd-413c-8aaf-2d0bee1729f3', 'sales:commission:manage', 'SALES', 'commission', 'manage', 'مدیریت کمیسیون‌ها (تأیید، لغو)'),
	('e737404e-c4b8-4dbb-8575-56f4d06235cb', 'sales:commission:pay', 'SALES', 'commission', 'pay', 'پرداخت کمیسیون'),
	('61ecde79-3fea-438d-a059-a3cd5b3b22c1', 'sales:visit:read', 'SALES', 'visit', 'read', 'مشاهده گزارش ویزیت'),
	('c9cf5ce0-f136-47b9-9d7b-d4fb4f032b00', 'sales:visit:manage', 'SALES', 'visit', 'manage', 'ثبت گزارش ویزیت'),
	('3ee47952-6b67-4681-b87d-436396fbf313', 'treasury:cheque:read', 'TREASURY', 'cheque', 'read', 'مشاهده چک‌ها'),
	('fa8f3586-a973-434f-9cb3-0a60afb151ee', 'treasury:cheque:manage', 'TREASURY', 'cheque', 'manage', 'ثبت و ویرایش چک‌ها'),
	('ee55f0d9-7efc-446c-be19-673a6eb1138a', 'treasury:cheque:operate', 'TREASURY', 'cheque', 'operate', 'انجام عملیات روی چک (وصول، برگشت، ظهرنویسی)'),
	('39dcfefd-b672-4ee2-9933-a7e32de2f47b', 'treasury:cheque:delete', 'TREASURY', 'cheque', 'delete', 'حذف چک'),
	('a3fd30f1-f920-4f40-8740-9d305e20803d', 'treasury:pos:read', 'TREASURY', 'pos', 'read', 'مشاهده POS'),
	('766209ca-16e2-49f9-a057-8bb1c1fd5275', 'treasury:pos:device:manage', 'TREASURY', 'pos_device', 'manage', 'مدیریت دستگاه‌های POS'),
	('5e57af43-85fe-4ac4-ba79-2f9161782576', 'treasury:pos:tx:manage', 'TREASURY', 'pos_tx', 'manage', 'ثبت/ویرایش تراکنش POS'),
	('b8fd9a1e-90d4-48dd-9a7e-a5a93f061994', 'treasury:pos:tx:delete', 'TREASURY', 'pos_tx', 'delete', 'حذف تراکنش POS'),
	('de87ae03-2054-4380-a2f7-37ff3cf5e357', 'treasury:pos:settle', 'TREASURY', 'pos_settle', 'execute', 'اجرای تسویه POS'),
	('a9359a43-a732-49cd-9c47-4a3559d08c16', 'store:cashier:read', 'STOREFRONT', 'cashier', 'read', 'مشاهده صندوقداران'),
	('b6f15cfe-ed2c-42cf-b846-86f6a8b6de12', 'store:cashier:manage', 'STOREFRONT', 'cashier', 'manage', 'مدیریت صندوقداران'),
	('1f4e5676-03c5-4011-8b9e-549f73a5df4b', 'store:session:read', 'STOREFRONT', 'session', 'read', 'مشاهده شیفت‌ها'),
	('f500aa0c-b085-4563-9eab-830213f5dd11', 'store:session:close', 'STOREFRONT', 'session', 'close', 'بستن شیفت'),
	('2a2907bf-c581-4220-a59a-4c161c6c7bf1', 'store:sale:create', 'STOREFRONT', 'sale', 'create', 'صدور فروش POS'),
	('7ed2f2c6-7f9c-4cb1-90ee-0d3d42ef2ac8', 'store:sale:void', 'STOREFRONT', 'sale', 'void', 'باطل کردن فروش POS'),
	('ca3b7ce3-ebc5-4d6f-8ba3-bb9b1aba232a', 'store:sale:read', 'STOREFRONT', 'sale', 'read', 'مشاهده فروش‌های POS'),
	('e03c5e79-8102-4f4d-9ff4-6617751187ef', 'store:credit:manage', 'STOREFRONT', 'store_credit', 'manage', 'مدیریت اعتبار فروشگاه'),
	('b0ee5c07-a81f-4013-a41f-083669ffb358', 'store:storefront:read', 'STOREFRONT', 'storefront', 'read', 'مشاهده تنظیمات فروشگاه آنلاین'),
	('46776521-6ff9-4d6c-82b7-c9d7733b33b9', 'store:storefront:manage', 'STOREFRONT', 'storefront', 'manage', 'مدیریت تنظیمات فروشگاه آنلاین'),
	('46b364f7-1d0a-4b46-864f-26785833db09', 'store:order:read', 'STOREFRONT', 'order', 'read', 'مشاهده سفارش‌های آنلاین'),
	('943361b3-3c94-4fea-a452-de1de24b7ab8', 'store:order:manage', 'STOREFRONT', 'order', 'manage', 'مدیریت سفارش‌های آنلاین (تأیید، ارسال)'),
	('ed54e839-f68f-4ffa-b16f-c29b4cd00d55', 'store:payment_gateway:read', 'STOREFRONT', 'payment_gateway', 'read', 'مشاهده درگاه‌های پرداخت'),
	('8c9cdd18-55b3-4a7c-afaa-44186934086f', 'store:payment_gateway:manage', 'STOREFRONT', 'payment_gateway', 'manage', 'مدیریت درگاه‌های پرداخت'),
	('a82ec969-c19c-46b2-92ca-adde9927cd87', 'ticketing:ticket:read', 'TICKET', 'ticket', 'read', 'مشاهده تیکت‌ها'),
	('09df2ca6-073f-4a03-8f7b-872ee08fee06', 'ticketing:ticket:create', 'TICKET', 'ticket', 'create', 'ثبت تیکت جدید'),
	('3660645b-e1b0-42f9-bd26-4a077780341c', 'ticketing:ticket:reply', 'TICKET', 'ticket', 'reply', 'پاسخ به تیکت'),
	('c96ee505-58c7-4439-85f1-53fc2c55fc68', 'ticketing:ticket:assign', 'TICKET', 'ticket', 'assign', 'تخصیص و ارجاع تیکت'),
	('dff75459-d3a9-4c16-b41c-9ffaca1f883f', 'ticketing:ticket:close', 'TICKET', 'ticket', 'close', 'حل و بستن تیکت'),
	('adb8ead7-60d9-4c24-a2ba-049fb8e503dd', 'ticketing:ticket:manage', 'TICKET', 'ticket', 'manage', 'مدیریت همه‌ی تیکت‌های شرکت'),
	('1a9f296c-ab98-448e-8b49-e227cdb5828c', 'ticketing:report:read', 'TICKET', 'report', 'read', 'مشاهده گزارش پشتیبانی'),
	('6867f954-1788-44a3-924d-329a0d5a32e7', 'ticketing:settings:read', 'TICKET', 'settings', 'read', 'مشاهده تنظیمات پشتیبانی'),
	('52f6a19c-ab63-4da5-a1b9-72691984f435', 'ticketing:settings:update', 'TICKET', 'settings', 'update', 'تغییر واحدها، دسته‌ها و SLA'),
	('18ff1830-d3e5-4ef0-ab32-70ec0bccf2e3', 'acc:posting:read', 'ACC', 'posting', 'read', 'مشاهده‌ی تنظیم حساب قالب‌های ثبت سند خودکار'),
	('0a7b6a8b-7891-4109-8ff8-6da2465a1926', 'acc:posting:manage', 'ACC', 'posting', 'manage', 'تغییر حساب قالب‌های ثبت سند خودکار برای شرکت');

INSERT INTO public.platform_admins VALUES
	('32df58d4-b949-41ba-9c91-16993a2aa21c', 'admin', '$2b$10$zluHVcTHZK6XepBb71NtjeIjc5Q5O4o.5/xb80ithGZjLCRanzVuS', 'مدیر پلتفرم', true, NULL, '2026-09-30 04:37:43.515747+00', '2026-09-30 04:37:43.515747+00');

INSERT INTO public.role_permissions VALUES
	('00000000-0000-0000-0000-000000000001', 'c76c4f91-9323-400f-89b3-567b38e60a3b'),
	('00000000-0000-0000-0000-000000000001', 'c4233b74-1ebc-4716-9e1b-692bd3f7753e'),
	('00000000-0000-0000-0000-000000000001', '710cd3d5-06fd-4898-9e87-8f1e52e8d340'),
	('00000000-0000-0000-0000-000000000001', '19e71f1d-1113-4010-9436-2298915c17f3'),
	('00000000-0000-0000-0000-000000000001', '32db66d6-01d3-4e1b-bae8-ff0dcbe29d99'),
	('00000000-0000-0000-0000-000000000001', '744dcb1c-a7e7-4a42-88b2-27cfc0b773fd'),
	('00000000-0000-0000-0000-000000000001', 'fe495b26-d4e4-4d16-8407-2444b53cc505'),
	('00000000-0000-0000-0000-000000000001', '3afdc3fc-8090-4a94-87e4-e0a82b20a9cc'),
	('00000000-0000-0000-0000-000000000001', '2aa670da-58ef-4b3a-9ed3-56dddd5e3da8'),
	('00000000-0000-0000-0000-000000000001', 'ee5249cb-3af2-4ba1-9d7f-77fd701c636b'),
	('00000000-0000-0000-0000-000000000001', 'c40db215-93c5-4367-a02b-7c07db8929aa'),
	('00000000-0000-0000-0000-000000000001', 'a19e14f8-00c5-4b7c-a55b-9c8dd13dc0ae'),
	('00000000-0000-0000-0000-000000000001', '59f6de8e-f1f8-4d7f-9630-b519d4be55fd'),
	('00000000-0000-0000-0000-000000000001', '1a3cda1b-0b1f-4cf6-9d13-cc66ab875880'),
	('00000000-0000-0000-0000-000000000001', '9358ab42-d473-4640-a2bb-df0327596f66'),
	('00000000-0000-0000-0000-000000000001', '1eaa1a35-1bdc-4bcc-8f73-3a07df37f33f'),
	('00000000-0000-0000-0000-000000000001', '7c5ef477-28d2-4692-afd3-0c00c781cbe5'),
	('00000000-0000-0000-0000-000000000001', 'b9f7690f-2565-4f5f-8f3a-7c45fc263e3d'),
	('00000000-0000-0000-0000-000000000001', '97757826-8c85-4826-986f-939ca2309366'),
	('00000000-0000-0000-0000-000000000001', 'dcee693e-e0c1-4fb5-b73a-ee73d77b9764'),
	('00000000-0000-0000-0000-000000000001', '202f0885-e701-4f1e-a7e6-0a9bd734154b'),
	('00000000-0000-0000-0000-000000000001', '15b186bb-92b5-4e76-97ab-6fb99aec6299'),
	('00000000-0000-0000-0000-000000000001', '2e45307c-6b1f-4187-9735-3c1fb3e90edf'),
	('00000000-0000-0000-0000-000000000001', '4e96113f-8e31-4c2d-93f3-60eea41b1a8b'),
	('00000000-0000-0000-0000-000000000001', '7593eb1d-83bc-43db-9671-4c21e0eca808'),
	('00000000-0000-0000-0000-000000000001', '9ede61b6-62fb-4b2c-a4f4-369f008b8103'),
	('00000000-0000-0000-0000-000000000001', 'ccdf45d2-099a-4083-a5a7-89df6964fd12'),
	('00000000-0000-0000-0000-000000000001', '0dc9a7d0-7c16-4981-8409-a97aa24432df'),
	('00000000-0000-0000-0000-000000000001', 'd54d0914-8def-4a2a-954d-658de3958f78'),
	('00000000-0000-0000-0000-000000000001', '33c87fc0-5d9f-435d-b169-8252bef8b9aa'),
	('00000000-0000-0000-0000-000000000001', 'e346874d-da11-43b7-a077-3a4c415e9552'),
	('00000000-0000-0000-0000-000000000001', '86539373-79c2-44b1-bfdc-d1f408811411'),
	('00000000-0000-0000-0000-000000000001', '1ca58c2a-13c7-481d-9ea2-5fae79ece665'),
	('00000000-0000-0000-0000-000000000001', '8507167b-0f17-46a5-820f-bf344f0dbb58'),
	('00000000-0000-0000-0000-000000000001', 'e006ac19-31c8-43ac-900e-4d9fc724ce4b'),
	('00000000-0000-0000-0000-000000000001', 'd2f85d5d-e36f-4671-a490-00914c3ea1c0'),
	('00000000-0000-0000-0000-000000000001', '7b44844f-d059-418e-ac96-eddf0fb04d9d'),
	('00000000-0000-0000-0000-000000000001', 'c9420f24-5c15-46c1-aea2-46b5034e7cb7'),
	('00000000-0000-0000-0000-000000000003', 'c76c4f91-9323-400f-89b3-567b38e60a3b'),
	('00000000-0000-0000-0000-000000000003', 'c4233b74-1ebc-4716-9e1b-692bd3f7753e'),
	('00000000-0000-0000-0000-000000000003', '710cd3d5-06fd-4898-9e87-8f1e52e8d340'),
	('00000000-0000-0000-0000-000000000003', '19e71f1d-1113-4010-9436-2298915c17f3'),
	('00000000-0000-0000-0000-000000000003', '32db66d6-01d3-4e1b-bae8-ff0dcbe29d99'),
	('00000000-0000-0000-0000-000000000003', '744dcb1c-a7e7-4a42-88b2-27cfc0b773fd'),
	('00000000-0000-0000-0000-000000000003', 'fe495b26-d4e4-4d16-8407-2444b53cc505'),
	('00000000-0000-0000-0000-000000000003', '3afdc3fc-8090-4a94-87e4-e0a82b20a9cc'),
	('00000000-0000-0000-0000-000000000003', '2aa670da-58ef-4b3a-9ed3-56dddd5e3da8'),
	('00000000-0000-0000-0000-000000000003', 'ee5249cb-3af2-4ba1-9d7f-77fd701c636b'),
	('00000000-0000-0000-0000-000000000003', '1eaa1a35-1bdc-4bcc-8f73-3a07df37f33f'),
	('00000000-0000-0000-0000-000000000003', 'b9f7690f-2565-4f5f-8f3a-7c45fc263e3d'),
	('00000000-0000-0000-0000-000000000003', '2e45307c-6b1f-4187-9735-3c1fb3e90edf'),
	('00000000-0000-0000-0000-000000000003', 'd54d0914-8def-4a2a-954d-658de3958f78'),
	('00000000-0000-0000-0000-000000000003', '8507167b-0f17-46a5-820f-bf344f0dbb58'),
	('00000000-0000-0000-0000-000000000003', 'e006ac19-31c8-43ac-900e-4d9fc724ce4b'),
	('00000000-0000-0000-0000-000000000003', 'd2f85d5d-e36f-4671-a490-00914c3ea1c0'),
	('00000000-0000-0000-0000-000000000003', '7b44844f-d059-418e-ac96-eddf0fb04d9d'),
	('00000000-0000-0000-0000-000000000003', 'c9420f24-5c15-46c1-aea2-46b5034e7cb7'),
	('00000000-0000-0000-0000-000000000002', 'c76c4f91-9323-400f-89b3-567b38e60a3b'),
	('00000000-0000-0000-0000-000000000002', 'c4233b74-1ebc-4716-9e1b-692bd3f7753e'),
	('00000000-0000-0000-0000-000000000002', '710cd3d5-06fd-4898-9e87-8f1e52e8d340'),
	('00000000-0000-0000-0000-000000000002', '19e71f1d-1113-4010-9436-2298915c17f3'),
	('00000000-0000-0000-0000-000000000002', '32db66d6-01d3-4e1b-bae8-ff0dcbe29d99'),
	('00000000-0000-0000-0000-000000000002', '744dcb1c-a7e7-4a42-88b2-27cfc0b773fd'),
	('00000000-0000-0000-0000-000000000002', 'fe495b26-d4e4-4d16-8407-2444b53cc505'),
	('00000000-0000-0000-0000-000000000002', '3afdc3fc-8090-4a94-87e4-e0a82b20a9cc'),
	('00000000-0000-0000-0000-000000000002', '2aa670da-58ef-4b3a-9ed3-56dddd5e3da8'),
	('00000000-0000-0000-0000-000000000002', 'ee5249cb-3af2-4ba1-9d7f-77fd701c636b'),
	('00000000-0000-0000-0000-000000000002', 'c40db215-93c5-4367-a02b-7c07db8929aa'),
	('00000000-0000-0000-0000-000000000002', 'a19e14f8-00c5-4b7c-a55b-9c8dd13dc0ae'),
	('00000000-0000-0000-0000-000000000002', '59f6de8e-f1f8-4d7f-9630-b519d4be55fd'),
	('00000000-0000-0000-0000-000000000002', '1a3cda1b-0b1f-4cf6-9d13-cc66ab875880'),
	('00000000-0000-0000-0000-000000000002', '9358ab42-d473-4640-a2bb-df0327596f66'),
	('00000000-0000-0000-0000-000000000002', '1eaa1a35-1bdc-4bcc-8f73-3a07df37f33f'),
	('00000000-0000-0000-0000-000000000002', '7c5ef477-28d2-4692-afd3-0c00c781cbe5'),
	('00000000-0000-0000-0000-000000000002', 'b9f7690f-2565-4f5f-8f3a-7c45fc263e3d'),
	('00000000-0000-0000-0000-000000000002', '97757826-8c85-4826-986f-939ca2309366'),
	('00000000-0000-0000-0000-000000000002', 'dcee693e-e0c1-4fb5-b73a-ee73d77b9764'),
	('00000000-0000-0000-0000-000000000002', '202f0885-e701-4f1e-a7e6-0a9bd734154b'),
	('00000000-0000-0000-0000-000000000002', '15b186bb-92b5-4e76-97ab-6fb99aec6299'),
	('00000000-0000-0000-0000-000000000002', '2e45307c-6b1f-4187-9735-3c1fb3e90edf'),
	('00000000-0000-0000-0000-000000000002', '4e96113f-8e31-4c2d-93f3-60eea41b1a8b'),
	('00000000-0000-0000-0000-000000000002', '7593eb1d-83bc-43db-9671-4c21e0eca808'),
	('00000000-0000-0000-0000-000000000002', '9ede61b6-62fb-4b2c-a4f4-369f008b8103'),
	('00000000-0000-0000-0000-000000000002', 'ccdf45d2-099a-4083-a5a7-89df6964fd12'),
	('00000000-0000-0000-0000-000000000002', '0dc9a7d0-7c16-4981-8409-a97aa24432df'),
	('00000000-0000-0000-0000-000000000002', 'd54d0914-8def-4a2a-954d-658de3958f78'),
	('00000000-0000-0000-0000-000000000002', '33c87fc0-5d9f-435d-b169-8252bef8b9aa'),
	('00000000-0000-0000-0000-000000000002', 'e346874d-da11-43b7-a077-3a4c415e9552'),
	('00000000-0000-0000-0000-000000000002', '86539373-79c2-44b1-bfdc-d1f408811411'),
	('00000000-0000-0000-0000-000000000002', '1ca58c2a-13c7-481d-9ea2-5fae79ece665'),
	('00000000-0000-0000-0000-000000000002', '8507167b-0f17-46a5-820f-bf344f0dbb58'),
	('00000000-0000-0000-0000-000000000002', 'e006ac19-31c8-43ac-900e-4d9fc724ce4b'),
	('00000000-0000-0000-0000-000000000002', 'd2f85d5d-e36f-4671-a490-00914c3ea1c0'),
	('00000000-0000-0000-0000-000000000002', '7b44844f-d059-418e-ac96-eddf0fb04d9d'),
	('00000000-0000-0000-0000-000000000002', 'c9420f24-5c15-46c1-aea2-46b5034e7cb7'),
	('00000000-0000-0000-0000-000000000002', 'e22b506f-9ebf-450c-a8c1-917c9a3d8643'),
	('00000000-0000-0000-0000-000000000002', '47b7a01f-f1ca-44bc-8426-37bc787794b4'),
	('00000000-0000-0000-0000-000000000002', '05beeb0c-2cc3-400d-a0e0-3b7daa95a572'),
	('00000000-0000-0000-0000-000000000002', 'abd57acc-83fa-4e26-8f51-a7b709668834'),
	('00000000-0000-0000-0000-000000000002', '13c74f7f-f093-497f-9f39-cb78ec8fa4e2'),
	('00000000-0000-0000-0000-000000000002', '53debaf1-882c-4c62-8c33-a7215058f566'),
	('00000000-0000-0000-0000-000000000002', '13c909c1-afce-4c4c-8b82-f229687eb6db'),
	('00000000-0000-0000-0000-000000000002', '0a0aa78b-da8e-4e84-8e14-931494f2b03a'),
	('00000000-0000-0000-0000-000000000002', '6d37961d-c0be-4b51-899c-4bea209b5e10'),
	('00000000-0000-0000-0000-000000000002', '1237cefc-62c5-442b-8a4a-2ee32ffc917e'),
	('00000000-0000-0000-0000-000000000002', '6ff53390-c189-483e-aa50-f4f365ae1e00'),
	('00000000-0000-0000-0000-000000000002', '9e474e54-480b-48a8-87a1-c1989e34bff2'),
	('00000000-0000-0000-0000-000000000002', 'e872941e-fa71-4a50-a094-886249bb9a12'),
	('00000000-0000-0000-0000-000000000002', 'ba960eaf-8059-4d80-ae72-82f892585484'),
	('00000000-0000-0000-0000-000000000002', '84748d1c-923a-4dcc-8ec6-b44b958687e2'),
	('00000000-0000-0000-0000-000000000002', '5d4bc9ca-9443-45ef-8fa4-caf55a21d9ae'),
	('00000000-0000-0000-0000-000000000002', 'b74309fb-127c-4b75-a147-33d03d2c3187'),
	('00000000-0000-0000-0000-000000000002', 'fec99ef7-870c-4ddf-a03e-1c6af49e2b36'),
	('00000000-0000-0000-0000-000000000002', '1325c153-80e7-4b1a-b800-693a1c8f28f6'),
	('00000000-0000-0000-0000-000000000002', 'd65e21c5-e346-4865-a3ef-af20452acbd7'),
	('00000000-0000-0000-0000-000000000002', 'db65f9a8-2f7b-4c9e-be02-eaae4efdc5c4'),
	('00000000-0000-0000-0000-000000000002', '7e994f69-9556-41b5-9f1e-80db04e74815'),
	('00000000-0000-0000-0000-000000000002', '35750b03-9a35-4529-840f-2ae86e96f918'),
	('00000000-0000-0000-0000-000000000002', '5b15f2cc-f53a-43d2-938f-6d6e3c5298ac'),
	('00000000-0000-0000-0000-000000000002', '68b26de3-11be-4075-80c1-89f609f301f1'),
	('00000000-0000-0000-0000-000000000002', '89d3f5bc-ddef-4927-82ba-a218b0c7fc24'),
	('00000000-0000-0000-0000-000000000002', '5c2ed92e-0674-4864-bc3e-1c0b42f1a816'),
	('00000000-0000-0000-0000-000000000002', 'a72236f3-bb04-4fc3-a23d-980962cc9385'),
	('00000000-0000-0000-0000-000000000002', 'ed8f3cdc-bacb-4bed-9175-e2d948454b0c'),
	('00000000-0000-0000-0000-000000000002', '0b82083e-dc16-4043-9c96-46382fb540f3'),
	('00000000-0000-0000-0000-000000000002', 'fcfa45ba-6a77-4e41-9969-64f797682adb'),
	('00000000-0000-0000-0000-000000000002', 'd512eed3-3d11-48fd-81ca-19393bcc2241'),
	('00000000-0000-0000-0000-000000000002', '5a431000-2f42-4873-b769-80a865c45513'),
	('00000000-0000-0000-0000-000000000002', '6570c929-f2d9-4fb3-b766-e85f3188effa'),
	('00000000-0000-0000-0000-000000000002', '5e0a0d22-f896-43f4-b51a-d2d5c59c0509'),
	('00000000-0000-0000-0000-000000000002', 'bc7cc43d-fcb3-458a-9450-3de0c750a797'),
	('00000000-0000-0000-0000-000000000002', '21c70c97-5ab4-4cca-accb-873b332664f8'),
	('00000000-0000-0000-0000-000000000002', '0444edba-7e2f-4497-9f83-ad0a7a61b46c'),
	('00000000-0000-0000-0000-000000000002', '5dd856ac-256d-4b89-a8ac-e8386b59442b'),
	('00000000-0000-0000-0000-000000000002', '7b9f7376-4557-4fb9-a411-908539ea9e34'),
	('00000000-0000-0000-0000-000000000002', '3839c4a6-3c7b-4321-908a-29653348213e'),
	('00000000-0000-0000-0000-000000000002', '392652e8-44a7-46a3-b584-eb45c4a3c72f'),
	('00000000-0000-0000-0000-000000000002', '115c721a-0fb8-4613-b6c4-6d05a77adea1'),
	('00000000-0000-0000-0000-000000000002', 'a9930ba0-5393-48ea-abf7-2ac3cd54e3df'),
	('00000000-0000-0000-0000-000000000002', '12240b9c-8c67-4d2e-ac69-a31e413ba1a2'),
	('00000000-0000-0000-0000-000000000002', '2ad6bacd-91a9-448b-8f9e-d181c1ec1351'),
	('00000000-0000-0000-0000-000000000002', 'c1c63a44-079e-40e5-bf1c-b2c90ba7703b'),
	('00000000-0000-0000-0000-000000000002', '8ef549dc-049a-499a-b482-5c135473e06b'),
	('00000000-0000-0000-0000-000000000002', '6c8c0b32-9059-4065-ae7d-331e10927ef9'),
	('00000000-0000-0000-0000-000000000002', 'a7a61ecd-4ed9-46ca-a879-c1f77a9cee97'),
	('00000000-0000-0000-0000-000000000002', '14d88f64-84f8-4a3a-a87f-4d77b124993e'),
	('00000000-0000-0000-0000-000000000002', '9f2a4712-04c1-493d-b2a3-242a8eed41e2'),
	('00000000-0000-0000-0000-000000000002', '2da444a1-1554-49cd-9cbb-3d5f15656e0f'),
	('00000000-0000-0000-0000-000000000002', 'dab70a07-df14-4c10-8410-87150e9e629a'),
	('00000000-0000-0000-0000-000000000002', '9757a449-0a00-4e3c-8f2b-abcfca0f6cc3'),
	('00000000-0000-0000-0000-000000000002', 'e9fafcf5-ecc3-43ac-8488-765922332081'),
	('00000000-0000-0000-0000-000000000002', 'dc250e8c-a238-4bd5-85e4-e36f62fcb6e8'),
	('00000000-0000-0000-0000-000000000002', 'abf3e4b7-d986-46af-8f76-9eacfb60ba71'),
	('00000000-0000-0000-0000-000000000002', '9c02e762-fa7c-4250-b22e-64e1f473e230'),
	('00000000-0000-0000-0000-000000000002', 'a109a7a7-8383-4bcf-9708-3bbf8031dba1'),
	('00000000-0000-0000-0000-000000000002', '6e05079c-1a1a-4c0d-b5c9-d663819facc4'),
	('00000000-0000-0000-0000-000000000002', 'b3a80e14-36ba-4bf6-a60d-be89f00bc46c'),
	('00000000-0000-0000-0000-000000000002', '7c2860f5-ab0c-4d21-8da7-fbde7781ec17'),
	('00000000-0000-0000-0000-000000000002', '1aeb1d3a-aaaf-4a9b-9786-5cfe2e7b467b'),
	('00000000-0000-0000-0000-000000000002', '2dab5314-9eaf-46f5-bfaf-ea20030d36d8'),
	('00000000-0000-0000-0000-000000000004', 'c76c4f91-9323-400f-89b3-567b38e60a3b'),
	('00000000-0000-0000-0000-000000000004', '32db66d6-01d3-4e1b-bae8-ff0dcbe29d99'),
	('00000000-0000-0000-0000-000000000004', 'ee5249cb-3af2-4ba1-9d7f-77fd701c636b'),
	('00000000-0000-0000-0000-000000000004', '1eaa1a35-1bdc-4bcc-8f73-3a07df37f33f'),
	('00000000-0000-0000-0000-000000000004', 'b9f7690f-2565-4f5f-8f3a-7c45fc263e3d'),
	('00000000-0000-0000-0000-000000000004', '4e96113f-8e31-4c2d-93f3-60eea41b1a8b'),
	('00000000-0000-0000-0000-000000000004', 'd54d0914-8def-4a2a-954d-658de3958f78'),
	('00000000-0000-0000-0000-000000000004', 'e22b506f-9ebf-450c-a8c1-917c9a3d8643'),
	('00000000-0000-0000-0000-000000000004', '13c74f7f-f093-497f-9f39-cb78ec8fa4e2'),
	('00000000-0000-0000-0000-000000000004', '13c909c1-afce-4c4c-8b82-f229687eb6db'),
	('00000000-0000-0000-0000-000000000004', '6d37961d-c0be-4b51-899c-4bea209b5e10'),
	('00000000-0000-0000-0000-000000000004', '1237cefc-62c5-442b-8a4a-2ee32ffc917e'),
	('00000000-0000-0000-0000-000000000004', 'ba960eaf-8059-4d80-ae72-82f892585484'),
	('00000000-0000-0000-0000-000000000004', '5d4bc9ca-9443-45ef-8fa4-caf55a21d9ae'),
	('00000000-0000-0000-0000-000000000004', 'fec99ef7-870c-4ddf-a03e-1c6af49e2b36'),
	('00000000-0000-0000-0000-000000000004', '7e994f69-9556-41b5-9f1e-80db04e74815'),
	('00000000-0000-0000-0000-000000000004', '89d3f5bc-ddef-4927-82ba-a218b0c7fc24'),
	('00000000-0000-0000-0000-000000000004', 'a72236f3-bb04-4fc3-a23d-980962cc9385'),
	('00000000-0000-0000-0000-000000000004', 'd512eed3-3d11-48fd-81ca-19393bcc2241'),
	('00000000-0000-0000-0000-000000000004', '3839c4a6-3c7b-4321-908a-29653348213e'),
	('00000000-0000-0000-0000-000000000004', '2ad6bacd-91a9-448b-8f9e-d181c1ec1351'),
	('00000000-0000-0000-0000-000000000004', 'c1c63a44-079e-40e5-bf1c-b2c90ba7703b'),
	('00000000-0000-0000-0000-000000000004', '14d88f64-84f8-4a3a-a87f-4d77b124993e'),
	('00000000-0000-0000-0000-000000000004', 'dc250e8c-a238-4bd5-85e4-e36f62fcb6e8'),
	('00000000-0000-0000-0000-000000000004', 'abf3e4b7-d986-46af-8f76-9eacfb60ba71'),
	('00000000-0000-0000-0000-000000000004', '7c2860f5-ab0c-4d21-8da7-fbde7781ec17'),
	('00000000-0000-0000-0000-000000000004', '2dab5314-9eaf-46f5-bfaf-ea20030d36d8'),
	('00000000-0000-0000-0000-000000000002', '82b41464-336d-4b04-8e4d-a1a95262499b'),
	('00000000-0000-0000-0000-000000000002', '71af6fc9-167c-447b-8bb4-908042885d35'),
	('00000000-0000-0000-0000-000000000002', 'fff2c897-4d96-478d-b90a-82c494dcb3dc'),
	('00000000-0000-0000-0000-000000000002', '8fe9bac2-ba40-40b3-ac7e-5673c360cfca'),
	('00000000-0000-0000-0000-000000000002', 'f10ad5cd-2b64-4288-9739-6db74cd8861f'),
	('00000000-0000-0000-0000-000000000002', 'eeb86a84-a346-4371-83ef-354df52ca366'),
	('00000000-0000-0000-0000-000000000002', '8f9c5d11-d1a1-44c7-8164-9e1e6e6213d0'),
	('00000000-0000-0000-0000-000000000002', 'b880dc4a-a323-4a82-89f2-f02eb52ac2cd'),
	('00000000-0000-0000-0000-000000000002', '602e3cef-45e7-456e-a65f-0ed65ee8165b'),
	('00000000-0000-0000-0000-000000000002', '4cf4a8d4-b52f-47d1-ab23-d7adde015b4a'),
	('00000000-0000-0000-0000-000000000002', 'c7647636-6246-4a8d-9c3a-e61106d19c15'),
	('00000000-0000-0000-0000-000000000002', '5b8d38f2-1c32-4d87-946f-2502fa421a08'),
	('00000000-0000-0000-0000-000000000002', '77629a83-d44c-478c-a64b-4fc8d128c2da');
INSERT INTO public.role_permissions VALUES
	('00000000-0000-0000-0000-000000000002', '2ddec81e-eaee-4378-a141-052c6c8e061b'),
	('00000000-0000-0000-0000-000000000002', 'e1f626f5-24b1-4ba3-9745-7264839beeb7'),
	('00000000-0000-0000-0000-000000000002', 'd9687fec-9344-49e8-a166-1069fabd3e40'),
	('00000000-0000-0000-0000-000000000004', '82b41464-336d-4b04-8e4d-a1a95262499b'),
	('00000000-0000-0000-0000-000000000004', 'f10ad5cd-2b64-4288-9739-6db74cd8861f'),
	('00000000-0000-0000-0000-000000000004', 'c7647636-6246-4a8d-9c3a-e61106d19c15'),
	('00000000-0000-0000-0000-000000000004', '2ddec81e-eaee-4378-a141-052c6c8e061b'),
	('00000000-0000-0000-0000-000000000004', 'd9687fec-9344-49e8-a166-1069fabd3e40'),
	('00000000-0000-0000-0000-000000000002', '433efd87-6e40-4792-9329-ed9ab6461326'),
	('00000000-0000-0000-0000-000000000002', '990458df-b4db-4abe-9571-fce7a735e617'),
	('00000000-0000-0000-0000-000000000002', '42267284-7e29-4d6b-8359-e00a92726471'),
	('00000000-0000-0000-0000-000000000002', '6613d595-c6db-4dcf-b132-b4b382b0343a'),
	('00000000-0000-0000-0000-000000000002', '6739bcb6-8d12-43ad-b272-56e94b8f14cb'),
	('00000000-0000-0000-0000-000000000002', 'e8418634-9b52-4b17-b023-bf998870e461'),
	('00000000-0000-0000-0000-000000000002', 'd90443a4-f984-4c42-be77-45d0123001e5'),
	('00000000-0000-0000-0000-000000000002', '770078b1-f449-4057-8efa-a3e0f63c1979'),
	('00000000-0000-0000-0000-000000000002', '2b87f98a-79e1-47ff-aedb-b58bd68483d6'),
	('00000000-0000-0000-0000-000000000002', '2ad4e63c-cfae-4315-a622-f7d834b743ae'),
	('00000000-0000-0000-0000-000000000002', '49062115-3a27-4ab9-97a1-d16894932173'),
	('00000000-0000-0000-0000-000000000002', '7d9ca0bd-c45d-44a0-ae05-2ce775c60937'),
	('00000000-0000-0000-0000-000000000002', '3ee47952-6b67-4681-b87d-436396fbf313'),
	('00000000-0000-0000-0000-000000000002', '39dcfefd-b672-4ee2-9933-a7e32de2f47b'),
	('00000000-0000-0000-0000-000000000002', '8c576f9b-2c0d-4715-9ef5-640a9d9fcd28'),
	('00000000-0000-0000-0000-000000000002', 'bb4f261f-89bf-482c-97d7-3c4543ef95f0'),
	('00000000-0000-0000-0000-000000000002', '1f8bd485-2e85-4e2d-8bde-9afb94e0f5f5'),
	('00000000-0000-0000-0000-000000000002', '6420c7ea-54fa-4c8d-bc1d-f4130220f472'),
	('00000000-0000-0000-0000-000000000002', 'a8ac72dd-8e76-41ee-b312-c9a901fa14cc'),
	('00000000-0000-0000-0000-000000000002', '99d8488f-4b51-4a3b-a8bb-c9facec039d9'),
	('00000000-0000-0000-0000-000000000002', '97c456a6-30f0-4e92-8a13-bb8b61fff30f'),
	('00000000-0000-0000-0000-000000000002', 'b4c47ab5-fe36-47cb-b81f-eeeb779edfdc'),
	('00000000-0000-0000-0000-000000000002', 'f9ab81a5-b105-4760-92ff-0dcffa3421c3'),
	('00000000-0000-0000-0000-000000000002', 'abb099c6-f02b-469c-adb1-4791971e08f1'),
	('00000000-0000-0000-0000-000000000002', 'e09315e3-bd09-4811-a310-29dec87639d8'),
	('00000000-0000-0000-0000-000000000002', 'e47bef8c-89fc-4ee3-b962-86b4fc7d0047'),
	('00000000-0000-0000-0000-000000000004', '6739bcb6-8d12-43ad-b272-56e94b8f14cb'),
	('00000000-0000-0000-0000-000000000004', '2b87f98a-79e1-47ff-aedb-b58bd68483d6'),
	('00000000-0000-0000-0000-000000000004', '3ee47952-6b67-4681-b87d-436396fbf313'),
	('00000000-0000-0000-0000-000000000004', '8c576f9b-2c0d-4715-9ef5-640a9d9fcd28'),
	('00000000-0000-0000-0000-000000000004', '6420c7ea-54fa-4c8d-bc1d-f4130220f472'),
	('00000000-0000-0000-0000-000000000004', '97c456a6-30f0-4e92-8a13-bb8b61fff30f'),
	('00000000-0000-0000-0000-000000000004', 'abb099c6-f02b-469c-adb1-4791971e08f1'),
	('00000000-0000-0000-0000-000000000004', 'e47bef8c-89fc-4ee3-b962-86b4fc7d0047'),
	('00000000-0000-0000-0000-000000000002', '03bbd3bf-89d2-4391-b3be-bb412f91ecd0'),
	('00000000-0000-0000-0000-000000000002', 'c439cbbc-2893-449a-9657-ce87436d2890'),
	('00000000-0000-0000-0000-000000000002', '02ef72db-d83e-4fd6-842c-9cd7c299f331'),
	('00000000-0000-0000-0000-000000000002', 'a563fd25-9619-44fc-a198-cdced4fa08d5'),
	('00000000-0000-0000-0000-000000000002', 'ff96f8ae-fd0c-424f-9140-e8909ca52001'),
	('00000000-0000-0000-0000-000000000002', '0454e80c-92a0-45e9-966e-3352d5c4a1e7'),
	('00000000-0000-0000-0000-000000000002', 'bfe5f526-790b-4752-9ef7-6158a3d007de'),
	('00000000-0000-0000-0000-000000000002', '644e4e71-0a96-4ba5-a975-f4d6dc896288'),
	('00000000-0000-0000-0000-000000000002', 'a432420d-f1b6-4037-b817-e92126c0bbf5'),
	('00000000-0000-0000-0000-000000000002', '0cb99e75-35ee-4ebe-93d6-afb50cefc5bb'),
	('00000000-0000-0000-0000-000000000002', 'f7c75a77-999f-402e-8149-9faaaccd35cd'),
	('00000000-0000-0000-0000-000000000002', '4883ba2b-11e1-40d9-8e5a-2a799883b11b'),
	('00000000-0000-0000-0000-000000000002', 'b0c5a11c-4aa6-4ab5-8dc4-1ed6f71c52e7'),
	('00000000-0000-0000-0000-000000000002', '0d43a9da-d32d-4499-a068-9fe38796e7aa'),
	('00000000-0000-0000-0000-000000000002', '71727a00-ef57-48e8-afd6-72022ede5e2b'),
	('00000000-0000-0000-0000-000000000002', '16d04f36-8283-4953-b8ce-d3b35bb5d9bd'),
	('00000000-0000-0000-0000-000000000002', '0fdc7f9f-4f6c-49ec-a1ac-d767902dcb88'),
	('00000000-0000-0000-0000-000000000002', 'a759c9e2-232c-47b0-ab6d-76a95b5bad0a'),
	('00000000-0000-0000-0000-000000000002', 'a468193b-a717-470c-830d-6d4bb5341f28'),
	('00000000-0000-0000-0000-000000000002', '6195db96-ae36-4c83-ab6a-24a57b652137'),
	('00000000-0000-0000-0000-000000000002', '1dff3257-743b-41bf-ada7-4a3b18bf0111'),
	('00000000-0000-0000-0000-000000000002', '0927511d-656a-4150-b265-171d8d13dc8b'),
	('00000000-0000-0000-0000-000000000002', '41e6160b-de31-45b2-a35a-6348e4c80e89'),
	('00000000-0000-0000-0000-000000000002', 'b721c7f9-ded4-4f34-b45b-086718238aca'),
	('00000000-0000-0000-0000-000000000002', 'd78f0521-7277-406e-8c63-012b05c86e35'),
	('00000000-0000-0000-0000-000000000002', '0a4bb715-a8c3-4c14-b07c-a0ace181fa29'),
	('00000000-0000-0000-0000-000000000002', 'ec3da465-2302-48e6-9557-66733b1dba79'),
	('00000000-0000-0000-0000-000000000002', 'be7c9412-13aa-487b-88d0-622b1ab43a8e'),
	('00000000-0000-0000-0000-000000000002', 'e4f9bb3a-cda2-4867-9ca0-cf47db63f343'),
	('00000000-0000-0000-0000-000000000002', '52cdcaba-0e5d-4209-82bd-e3ef5dd6e785'),
	('00000000-0000-0000-0000-000000000002', '98390925-4019-49fa-9379-6912bf4a4f46'),
	('00000000-0000-0000-0000-000000000002', '16d0c2b0-d660-4dd3-8bf3-e22b268f420e'),
	('00000000-0000-0000-0000-000000000002', 'ffd46e6e-b1a2-4b83-870e-65d34ae93e0e'),
	('00000000-0000-0000-0000-000000000002', 'e93a59d8-2e13-4363-ab4b-5c117bf16dbb'),
	('00000000-0000-0000-0000-000000000002', '42f23878-9053-4afe-acf1-947de74de647'),
	('00000000-0000-0000-0000-000000000002', '96713f71-e1d3-43b5-bb29-6999a5faf5b0'),
	('00000000-0000-0000-0000-000000000002', 'f0095cdd-500f-4d97-8f55-c5ef228c8f0b'),
	('00000000-0000-0000-0000-000000000002', 'f337ed47-c3fd-413c-8aaf-2d0bee1729f3'),
	('00000000-0000-0000-0000-000000000002', 'e737404e-c4b8-4dbb-8575-56f4d06235cb'),
	('00000000-0000-0000-0000-000000000002', '61ecde79-3fea-438d-a059-a3cd5b3b22c1'),
	('00000000-0000-0000-0000-000000000002', 'c9cf5ce0-f136-47b9-9d7b-d4fb4f032b00'),
	('00000000-0000-0000-0000-000000000002', 'fa8f3586-a973-434f-9cb3-0a60afb151ee'),
	('00000000-0000-0000-0000-000000000002', 'ee55f0d9-7efc-446c-be19-673a6eb1138a'),
	('00000000-0000-0000-0000-000000000002', 'a3fd30f1-f920-4f40-8740-9d305e20803d'),
	('00000000-0000-0000-0000-000000000002', '766209ca-16e2-49f9-a057-8bb1c1fd5275'),
	('00000000-0000-0000-0000-000000000002', '5e57af43-85fe-4ac4-ba79-2f9161782576'),
	('00000000-0000-0000-0000-000000000002', 'b8fd9a1e-90d4-48dd-9a7e-a5a93f061994'),
	('00000000-0000-0000-0000-000000000002', 'de87ae03-2054-4380-a2f7-37ff3cf5e357'),
	('00000000-0000-0000-0000-000000000002', 'a9359a43-a732-49cd-9c47-4a3559d08c16'),
	('00000000-0000-0000-0000-000000000002', 'b6f15cfe-ed2c-42cf-b846-86f6a8b6de12'),
	('00000000-0000-0000-0000-000000000002', '1f4e5676-03c5-4011-8b9e-549f73a5df4b'),
	('00000000-0000-0000-0000-000000000002', 'f500aa0c-b085-4563-9eab-830213f5dd11'),
	('00000000-0000-0000-0000-000000000002', '2a2907bf-c581-4220-a59a-4c161c6c7bf1'),
	('00000000-0000-0000-0000-000000000002', '7ed2f2c6-7f9c-4cb1-90ee-0d3d42ef2ac8'),
	('00000000-0000-0000-0000-000000000002', 'ca3b7ce3-ebc5-4d6f-8ba3-bb9b1aba232a'),
	('00000000-0000-0000-0000-000000000002', 'e03c5e79-8102-4f4d-9ff4-6617751187ef'),
	('00000000-0000-0000-0000-000000000002', 'b0ee5c07-a81f-4013-a41f-083669ffb358'),
	('00000000-0000-0000-0000-000000000002', '46776521-6ff9-4d6c-82b7-c9d7733b33b9'),
	('00000000-0000-0000-0000-000000000002', '46b364f7-1d0a-4b46-864f-26785833db09'),
	('00000000-0000-0000-0000-000000000002', '943361b3-3c94-4fea-a452-de1de24b7ab8'),
	('00000000-0000-0000-0000-000000000002', 'ed54e839-f68f-4ffa-b16f-c29b4cd00d55'),
	('00000000-0000-0000-0000-000000000002', '8c9cdd18-55b3-4a7c-afaa-44186934086f'),
	('00000000-0000-0000-0000-000000000002', 'a82ec969-c19c-46b2-92ca-adde9927cd87'),
	('00000000-0000-0000-0000-000000000002', '09df2ca6-073f-4a03-8f7b-872ee08fee06'),
	('00000000-0000-0000-0000-000000000002', '3660645b-e1b0-42f9-bd26-4a077780341c'),
	('00000000-0000-0000-0000-000000000002', 'c96ee505-58c7-4439-85f1-53fc2c55fc68'),
	('00000000-0000-0000-0000-000000000002', 'dff75459-d3a9-4c16-b41c-9ffaca1f883f'),
	('00000000-0000-0000-0000-000000000002', 'adb8ead7-60d9-4c24-a2ba-049fb8e503dd'),
	('00000000-0000-0000-0000-000000000002', '1a9f296c-ab98-448e-8b49-e227cdb5828c'),
	('00000000-0000-0000-0000-000000000002', '6867f954-1788-44a3-924d-329a0d5a32e7'),
	('00000000-0000-0000-0000-000000000002', '52f6a19c-ab63-4da5-a1b9-72691984f435'),
	('00000000-0000-0000-0000-000000000003', 'a82ec969-c19c-46b2-92ca-adde9927cd87'),
	('00000000-0000-0000-0000-000000000003', '09df2ca6-073f-4a03-8f7b-872ee08fee06'),
	('00000000-0000-0000-0000-000000000003', '3660645b-e1b0-42f9-bd26-4a077780341c'),
	('00000000-0000-0000-0000-000000000004', 'a82ec969-c19c-46b2-92ca-adde9927cd87'),
	('00000000-0000-0000-0000-000000000004', '09df2ca6-073f-4a03-8f7b-872ee08fee06'),
	('00000000-0000-0000-0000-000000000004', '3660645b-e1b0-42f9-bd26-4a077780341c'),
	('00000000-0000-0000-0000-000000000005', 'a82ec969-c19c-46b2-92ca-adde9927cd87'),
	('00000000-0000-0000-0000-000000000005', '09df2ca6-073f-4a03-8f7b-872ee08fee06'),
	('00000000-0000-0000-0000-000000000005', '3660645b-e1b0-42f9-bd26-4a077780341c'),
	('00000000-0000-0000-0000-000000000002', '18ff1830-d3e5-4ef0-ab32-70ec0bccf2e3'),
	('00000000-0000-0000-0000-000000000002', '0a7b6a8b-7891-4109-8ff8-6da2465a1926'),
	('00000000-0000-0000-0000-000000000003', '18ff1830-d3e5-4ef0-ab32-70ec0bccf2e3');

INSERT INTO public.roles VALUES
	('00000000-0000-0000-0000-000000000001', NULL, 'owner', 'مالک شرکت — دسترسی کامل به همه چیز', true, '2026-09-30 04:37:42.374873+00'),
	('00000000-0000-0000-0000-000000000002', NULL, 'admin', 'مدیر — مدیریت کاربران و تنظیمات', true, '2026-09-30 04:37:42.374873+00'),
	('00000000-0000-0000-0000-000000000003', NULL, 'accountant', 'حسابدار — کار با اسناد و گزارش‌ها', true, '2026-09-30 04:37:42.374873+00'),
	('00000000-0000-0000-0000-000000000004', NULL, 'viewer', 'بیننده — فقط مشاهده، بدون امکان ویرایش', true, '2026-09-30 04:37:42.374873+00'),
	('00000000-0000-0000-0000-000000000005', NULL, 'member', 'عضو — حداقل دسترسی پایه (پیش‌فرض هنگام invite)', true, '2026-09-30 04:37:42.374873+00');

INSERT INTO public.system_currencies VALUES
	('IRR', 'ریال ایران', '﷼', 0),
	('IRT', 'تومان', 'ت', 0),
	('USD', 'US Dollar', '$', 2),
	('EUR', 'Euro', '€', 2),
	('GBP', 'Pound', '£', 2),
	('AED', 'Dirham', 'د.إ', 2),
	('TRY', 'Lira', '₺', 2),
	('CNY', 'Yuan', '¥', 2);

INSERT INTO public.tafsili_types VALUES
	(0, 'وابسته به معین', 0, '2026-09-30 04:37:47.391251+00'),
	(11, 'خریدار/فروشنده', 1, '2026-09-30 04:37:47.391251+00'),
	(12, 'بازاریاب', 2, '2026-09-30 04:37:47.391251+00'),
	(13, 'شرکا', 3, '2026-09-30 04:37:47.391251+00'),
	(14, 'کارکنان', 4, '2026-09-30 04:37:47.391251+00'),
	(15, 'رانندگان', 5, '2026-09-30 04:37:47.391251+00'),
	(16, 'سایراشخاص', 6, '2026-09-30 04:37:47.391251+00'),
	(21, 'حسابهای بانکی', 7, '2026-09-30 04:37:47.391251+00'),
	(22, 'صندوق', 8, '2026-09-30 04:37:47.391251+00'),
	(23, 'تنخواه گردان ها', 9, '2026-09-30 04:37:47.391251+00'),
	(31, 'مرکز هزینه غیرتولیدی', 10, '2026-09-30 04:37:47.391251+00'),
	(32, 'مرکز هزینه تولیدی', 11, '2026-09-30 04:37:47.391251+00'),
	(33, 'مرکز هزینه خدماتی', 12, '2026-09-30 04:37:47.391251+00'),
	(41, 'محصولات', 13, '2026-09-30 04:37:47.391251+00'),
	(51, 'پروژه', 14, '2026-09-30 04:37:47.391251+00');

INSERT INTO public.zarinpal_config VALUES
	(1, '', true, '', '2026-09-30 04:37:43.329312+00');

SELECT pg_catalog.setval('public.posting_admin_audit_id_seq', 1, false);

ALTER TABLE ONLY public.account_balances
    ADD CONSTRAINT account_balances_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.account_balances
    ADD CONSTRAINT account_balances_tenant_id_fiscal_year_id_account_id_dimens_key UNIQUE (tenant_id, fiscal_year_id, account_id, dimension_signature, period);

ALTER TABLE ONLY public.account_budgets
    ADD CONSTRAINT account_budgets_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.account_budgets
    ADD CONSTRAINT account_budgets_tenant_id_fiscal_year_id_account_id_key UNIQUE (tenant_id, fiscal_year_id, account_id);

ALTER TABLE ONLY public.accounting_audit_log
    ADD CONSTRAINT accounting_audit_log_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.activity_logs
    ADD CONSTRAINT activity_logs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.agent_credentials
    ADD CONSTRAINT agent_credentials_agent_id_key UNIQUE (agent_id);

ALTER TABLE ONLY public.agent_credentials
    ADD CONSTRAINT agent_credentials_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.agent_credentials
    ADD CONSTRAINT agent_credentials_tenant_id_username_key UNIQUE (tenant_id, username);

ALTER TABLE ONLY public.agent_sessions
    ADD CONSTRAINT agent_sessions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.agent_sessions
    ADD CONSTRAINT agent_sessions_token_jti_key UNIQUE (token_jti);

ALTER TABLE ONLY public.alert_rules
    ADD CONSTRAINT alert_rules_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.bank_match_links
    ADD CONSTRAINT bank_match_links_bank_transaction_id_journal_line_id_key UNIQUE (bank_transaction_id, journal_line_id);

ALTER TABLE ONLY public.bank_match_links
    ADD CONSTRAINT bank_match_links_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.bank_reconciliations
    ADD CONSTRAINT bank_reconciliations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.bank_reconciliations
    ADD CONSTRAINT bank_reconciliations_statement_id_key UNIQUE (statement_id);

ALTER TABLE ONLY public.bank_statement_lines
    ADD CONSTRAINT bank_statement_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.bank_statements
    ADD CONSTRAINT bank_statements_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.bank_transactions
    ADD CONSTRAINT bank_transactions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.billing_periods
    ADD CONSTRAINT billing_periods_pkey PRIMARY KEY (code);

ALTER TABLE ONLY public.bills_of_materials
    ADD CONSTRAINT bills_of_materials_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.bills_of_materials
    ADD CONSTRAINT bills_of_materials_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.bom_items
    ADD CONSTRAINT bom_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.cash_boxes
    ADD CONSTRAINT cash_boxes_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.cash_boxes
    ADD CONSTRAINT cash_boxes_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.check_events
    ADD CONSTRAINT check_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.checks
    ADD CONSTRAINT checks_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.checks
    ADD CONSTRAINT checks_tenant_id_direction_cheque_number_bank_name_key UNIQUE (tenant_id, direction, cheque_number, bank_name);

ALTER TABLE ONLY public.cheque_books
    ADD CONSTRAINT cheque_books_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.cheque_books
    ADD CONSTRAINT cheque_books_tenant_id_bank_account_id_series_number_key UNIQUE (tenant_id, bank_account_id, series_number);

ALTER TABLE ONLY public.cheques
    ADD CONSTRAINT cheques_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.coa_default_accounts
    ADD CONSTRAINT coa_default_accounts_pkey PRIMARY KEY (code);

ALTER TABLE ONLY public.coa_default_moen_tafsili_types
    ADD CONSTRAINT coa_default_moen_tafsili_types_pkey PRIMARY KEY (moen_code, type_id);

ALTER TABLE ONLY public.coa_default_tafsilis
    ADD CONSTRAINT coa_default_tafsilis_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.commission_rules
    ADD CONSTRAINT commission_rules_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.commission_rules
    ADD CONSTRAINT commission_rules_tenant_id_agent_id_scope_scope_id_key UNIQUE (tenant_id, agent_id, scope, scope_id);

ALTER TABLE ONLY public.commissions
    ADD CONSTRAINT commissions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.company_posting_overrides
    ADD CONSTRAINT company_posting_overrides_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.company_posting_overrides
    ADD CONSTRAINT company_posting_overrides_tenant_id_template_line_id_key UNIQUE (tenant_id, template_line_id);

ALTER TABLE ONLY public.contact_messages
    ADD CONSTRAINT contact_messages_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.cost_center_details
    ADD CONSTRAINT cost_center_details_pkey PRIMARY KEY (floating_sub_id);

ALTER TABLE ONLY public.coupon_usages
    ADD CONSTRAINT coupon_usages_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.coupon_usages
    ADD CONSTRAINT coupon_usages_sales_document_id_key UNIQUE (sales_document_id);

ALTER TABLE ONLY public.currencies
    ADD CONSTRAINT currencies_pkey PRIMARY KEY (code);

ALTER TABLE ONLY public.customer_order_lines
    ADD CONSTRAINT customer_order_lines_order_id_line_no_key UNIQUE (order_id, line_no);

ALTER TABLE ONLY public.customer_order_lines
    ADD CONSTRAINT customer_order_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT customer_orders_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.dimension_budgets
    ADD CONSTRAINT dimension_budgets_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.dimension_budgets
    ADD CONSTRAINT dimension_budgets_tenant_id_fiscal_year_id_account_id_float_key UNIQUE (tenant_id, fiscal_year_id, account_id, floating_sub_id);

ALTER TABLE ONLY public.dimension_types
    ADD CONSTRAINT dimension_types_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.dimension_types
    ADD CONSTRAINT dimension_types_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.discount_coupons
    ADD CONSTRAINT discount_coupons_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.discount_coupons
    ADD CONSTRAINT discount_coupons_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.entry_templates
    ADD CONSTRAINT entry_templates_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.entry_templates
    ADD CONSTRAINT entry_templates_tenant_id_name_key UNIQUE (tenant_id, name);

ALTER TABLE ONLY public.exchange_rates
    ADD CONSTRAINT exchange_rates_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.exchange_rates
    ADD CONSTRAINT exchange_rates_tenant_id_from_currency_to_currency_rate_dat_key UNIQUE (tenant_id, from_currency, to_currency, rate_date);

ALTER TABLE ONLY public.fa_assets
    ADD CONSTRAINT fa_assets_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fa_assets
    ADD CONSTRAINT fa_assets_tenant_id_asset_no_key UNIQUE (tenant_id, asset_no);

ALTER TABLE ONLY public.fa_categories
    ADD CONSTRAINT fa_categories_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fa_categories
    ADD CONSTRAINT fa_categories_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.fa_depreciation_lines
    ADD CONSTRAINT fa_depreciation_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fa_depreciation_lines
    ADD CONSTRAINT fa_depreciation_lines_tenant_id_period_id_asset_id_key UNIQUE (tenant_id, period_id, asset_id);

ALTER TABLE ONLY public.fa_depreciation_periods
    ADD CONSTRAINT fa_depreciation_periods_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fa_depreciation_periods
    ADD CONSTRAINT fa_depreciation_periods_tenant_id_year_jalali_month_jalali_key UNIQUE (tenant_id, year_jalali, month_jalali);

ALTER TABLE ONLY public.fa_disposals
    ADD CONSTRAINT fa_disposals_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fa_disposals
    ADD CONSTRAINT fa_disposals_tenant_id_disposal_no_key UNIQUE (tenant_id, disposal_no);

ALTER TABLE ONLY public.fa_maintenance
    ADD CONSTRAINT fa_maintenance_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fa_maintenance
    ADD CONSTRAINT fa_maintenance_tenant_id_maintenance_no_key UNIQUE (tenant_id, maintenance_no);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_tenant_id_name_key UNIQUE (tenant_id, name);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_tenant_id_start_date_key UNIQUE (tenant_id, start_date);

ALTER TABLE ONLY public.floating_subs
    ADD CONSTRAINT floating_subs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.floating_subs
    ADD CONSTRAINT floating_subs_tenant_id_dimension_type_id_code_key UNIQUE (tenant_id, dimension_type_id, code);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_tenant_id_fiscal_year_id_transfer_number_key UNIQUE (tenant_id, fiscal_year_id, transfer_number);

ALTER TABLE ONLY public.inv_document_sequences
    ADD CONSTRAINT inv_document_sequences_pkey PRIMARY KEY (tenant_id, fiscal_year_id, document_type);

ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_tenant_id_product_id_warehouse_id_batch_n_key UNIQUE (tenant_id, product_id, warehouse_id, batch_number);

ALTER TABLE ONLY public.inventory_document_lines
    ADD CONSTRAINT inventory_document_lines_document_id_line_no_key UNIQUE (document_id, line_no);

ALTER TABLE ONLY public.inventory_document_lines
    ADD CONSTRAINT inventory_document_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_tenant_id_fiscal_year_id_document_type__key UNIQUE (tenant_id, fiscal_year_id, document_type, document_number);

ALTER TABLE ONLY public.inventory_serials
    ADD CONSTRAINT inventory_serials_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.inventory_serials
    ADD CONSTRAINT inventory_serials_tenant_id_product_id_serial_number_key UNIQUE (tenant_id, product_id, serial_number);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.journal_aggregations
    ADD CONSTRAINT journal_aggregations_aggregate_entry_id_source_entry_id_key UNIQUE (aggregate_entry_id, source_entry_id);

ALTER TABLE ONLY public.journal_aggregations
    ADD CONSTRAINT journal_aggregations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_tenant_id_fiscal_year_id_journal_number_key UNIQUE (tenant_id, fiscal_year_id, journal_number);

ALTER TABLE ONLY public.journal_entry_attachments
    ADD CONSTRAINT journal_entry_attachments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.journal_line_dimensions
    ADD CONSTRAINT journal_line_dimensions_line_id_dimension_type_id_key UNIQUE (line_id, dimension_type_id);

ALTER TABLE ONLY public.journal_line_dimensions
    ADD CONSTRAINT journal_line_dimensions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.journal_line_tafsilis
    ADD CONSTRAINT journal_line_tafsilis_pkey PRIMARY KEY (line_id, tafsili_id);

ALTER TABLE ONLY public.journal_lines
    ADD CONSTRAINT journal_lines_entry_id_line_no_key UNIQUE (entry_id, line_no);

ALTER TABLE ONLY public.journal_lines
    ADD CONSTRAINT journal_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.journal_sequences
    ADD CONSTRAINT journal_sequences_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.journal_sequences
    ADD CONSTRAINT journal_sequences_tenant_id_fiscal_year_id_sequence_type_key UNIQUE (tenant_id, fiscal_year_id, sequence_type);

ALTER TABLE ONLY public.ledger_accounts
    ADD CONSTRAINT ledger_accounts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ledger_accounts
    ADD CONSTRAINT ledger_accounts_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.manufacturing_settings
    ADD CONSTRAINT manufacturing_settings_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.marketer_attributions
    ADD CONSTRAINT marketer_attributions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.marketer_attributions
    ADD CONSTRAINT marketer_attributions_tenant_id_customer_id_marketer_agent__key UNIQUE (tenant_id, customer_id, marketer_agent_id);

ALTER TABLE ONLY public.material_issue_items
    ADD CONSTRAINT material_issue_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.material_issues
    ADD CONSTRAINT material_issues_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.material_issues
    ADD CONSTRAINT material_issues_tenant_id_issue_no_key UNIQUE (tenant_id, issue_no);

ALTER TABLE ONLY public.moadian_config
    ADD CONSTRAINT moadian_config_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.moadian_submissions
    ADD CONSTRAINT moadian_submissions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.module_dependencies
    ADD CONSTRAINT module_dependencies_pkey PRIMARY KEY (module_code, requires);

ALTER TABLE ONLY public.module_features
    ADD CONSTRAINT module_features_feature_code_key UNIQUE (feature_code);

ALTER TABLE ONLY public.module_features
    ADD CONSTRAINT module_features_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.module_prices
    ADD CONSTRAINT module_prices_pkey PRIMARY KEY (module_code);

ALTER TABLE ONLY public.modules
    ADD CONSTRAINT modules_pkey PRIMARY KEY (code);

ALTER TABLE ONLY public.moen_tafsili_types
    ADD CONSTRAINT moen_tafsili_types_pkey PRIMARY KEY (moen_id, type_id);

ALTER TABLE ONLY public.notification_preferences
    ADD CONSTRAINT notification_preferences_pkey PRIMARY KEY (user_id, tenant_id);

ALTER TABLE ONLY public.notification_reads
    ADD CONSTRAINT notification_reads_pkey PRIMARY KEY (notification_id, user_id);

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.order_stage_history
    ADD CONSTRAINT order_stage_history_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.order_stages
    ADD CONSTRAINT order_stages_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_contracts
    ADD CONSTRAINT pay_contracts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_contracts
    ADD CONSTRAINT pay_contracts_tenant_id_contract_no_key UNIQUE (tenant_id, contract_no);

ALTER TABLE ONLY public.pay_departments
    ADD CONSTRAINT pay_departments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_departments
    ADD CONSTRAINT pay_departments_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.pay_employees
    ADD CONSTRAINT pay_employees_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_employees
    ADD CONSTRAINT pay_employees_tenant_id_national_id_key UNIQUE (tenant_id, national_id);

ALTER TABLE ONLY public.pay_employees
    ADD CONSTRAINT pay_employees_tenant_id_personnel_code_key UNIQUE (tenant_id, personnel_code);

ALTER TABLE ONLY public.pay_loans
    ADD CONSTRAINT pay_loans_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_loans
    ADD CONSTRAINT pay_loans_tenant_id_loan_no_key UNIQUE (tenant_id, loan_no);

ALTER TABLE ONLY public.pay_periods
    ADD CONSTRAINT pay_periods_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_periods
    ADD CONSTRAINT pay_periods_tenant_id_year_jalali_month_jalali_key UNIQUE (tenant_id, year_jalali, month_jalali);

ALTER TABLE ONLY public.pay_positions
    ADD CONSTRAINT pay_positions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_positions
    ADD CONSTRAINT pay_positions_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_tenant_id_year_jalali_key UNIQUE (tenant_id, year_jalali);

ALTER TABLE ONLY public.pay_slips
    ADD CONSTRAINT pay_slips_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pay_slips
    ADD CONSTRAINT pay_slips_tenant_id_period_id_employee_id_key UNIQUE (tenant_id, period_id, employee_id);

ALTER TABLE ONLY public.pay_slips
    ADD CONSTRAINT pay_slips_tenant_id_slip_no_key UNIQUE (tenant_id, slip_no);

ALTER TABLE ONLY public.payment_gateways
    ADD CONSTRAINT payment_gateways_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.payment_transactions
    ADD CONSTRAINT payment_transactions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.period_locks
    ADD CONSTRAINT period_locks_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.period_locks
    ADD CONSTRAINT period_locks_tenant_id_fiscal_year_id_period_key UNIQUE (tenant_id, fiscal_year_id, period);

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_code_key UNIQUE (code);

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.plan_modules
    ADD CONSTRAINT plan_modules_pkey PRIMARY KEY (plan_id, module_code);

ALTER TABLE ONLY public.plans
    ADD CONSTRAINT plans_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.platform_admins
    ADD CONSTRAINT platform_admins_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.platform_admins
    ADD CONSTRAINT platform_admins_username_key UNIQUE (username);

ALTER TABLE ONLY public.pos_cashiers
    ADD CONSTRAINT pos_cashiers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_tenant_id_name_key UNIQUE (tenant_id, name);

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_tenant_id_terminal_id_key UNIQUE (tenant_id, terminal_id) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY public.pos_payments
    ADD CONSTRAINT pos_payments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_sessions
    ADD CONSTRAINT pos_sessions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_settlement_items
    ADD CONSTRAINT pos_settlement_items_pkey PRIMARY KEY (settlement_id, transaction_id);

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_tenant_id_device_id_reference_number_key UNIQUE (tenant_id, device_id, reference_number);

ALTER TABLE ONLY public.posting_admin_audit
    ADD CONSTRAINT posting_admin_audit_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.posting_contract_fields
    ADD CONSTRAINT posting_contract_fields_document_type_id_field_id_key UNIQUE (document_type_id, field_id);

ALTER TABLE ONLY public.posting_contract_fields
    ADD CONSTRAINT posting_contract_fields_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.posting_document_types
    ADD CONSTRAINT posting_document_types_code_key UNIQUE (code);

ALTER TABLE ONLY public.posting_document_types
    ADD CONSTRAINT posting_document_types_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.posting_field_definitions
    ADD CONSTRAINT posting_field_definitions_key_key UNIQUE (key);

ALTER TABLE ONLY public.posting_field_definitions
    ADD CONSTRAINT posting_field_definitions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.posting_rules
    ADD CONSTRAINT posting_rules_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.posting_rules
    ADD CONSTRAINT posting_rules_tenant_id_event_type_name_key UNIQUE (tenant_id, event_type, name);

ALTER TABLE ONLY public.posting_template_lines
    ADD CONSTRAINT posting_template_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.price_list_items
    ADD CONSTRAINT price_list_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.price_list_items
    ADD CONSTRAINT price_list_items_tenant_id_price_list_id_product_id_min_qua_key UNIQUE (tenant_id, price_list_id, product_id, min_quantity);

ALTER TABLE ONLY public.price_lists
    ADD CONSTRAINT price_lists_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.price_lists
    ADD CONSTRAINT price_lists_tenant_id_code_key UNIQUE (tenant_id, code) DEFERRABLE INITIALLY DEFERRED;

ALTER TABLE ONLY public.price_lists
    ADD CONSTRAINT price_lists_tenant_id_name_key UNIQUE (tenant_id, name);

ALTER TABLE ONLY public.product_categories
    ADD CONSTRAINT product_categories_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.product_categories
    ADD CONSTRAINT product_categories_tenant_id_parent_id_name_key UNIQUE (tenant_id, parent_id, name);

ALTER TABLE ONLY public.product_images
    ADD CONSTRAINT product_images_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.product_locations
    ADD CONSTRAINT product_locations_pkey PRIMARY KEY (warehouse_id, product_id);

ALTER TABLE ONLY public.product_option_values
    ADD CONSTRAINT product_option_values_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.product_option_values
    ADD CONSTRAINT product_option_values_unique UNIQUE (option_id, value);

ALTER TABLE ONLY public.product_options
    ADD CONSTRAINT product_options_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.product_options
    ADD CONSTRAINT product_options_unique_key UNIQUE (product_id, key);

ALTER TABLE ONLY public.product_storefront
    ADD CONSTRAINT product_storefront_pkey PRIMARY KEY (product_id);

ALTER TABLE ONLY public.product_units
    ADD CONSTRAINT product_units_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.product_units
    ADD CONSTRAINT product_units_unique_name UNIQUE (product_id, unit_name);

ALTER TABLE ONLY public.production_order_costs
    ADD CONSTRAINT production_order_costs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.production_order_costs
    ADD CONSTRAINT production_order_costs_production_order_id_id_key UNIQUE (production_order_id, id);

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_tenant_id_order_no_key UNIQUE (tenant_id, order_no);

ALTER TABLE ONLY public.production_receipts
    ADD CONSTRAINT production_receipts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.production_receipts
    ADD CONSTRAINT production_receipts_tenant_id_receipt_no_key UNIQUE (tenant_id, receipt_no);

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.purchase_document_lines
    ADD CONSTRAINT purchase_document_lines_document_id_line_no_key UNIQUE (document_id, line_no);

ALTER TABLE ONLY public.purchase_document_lines
    ADD CONSTRAINT purchase_document_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_tenant_id_fiscal_year_id_document_type_d_key UNIQUE (tenant_id, fiscal_year_id, document_type, document_number);

ALTER TABLE ONLY public.purchase_payment_allocations
    ADD CONSTRAINT purchase_payment_allocations_payment_id_purchase_document_i_key UNIQUE (payment_id, purchase_document_id);

ALTER TABLE ONLY public.purchase_payment_allocations
    ADD CONSTRAINT purchase_payment_allocations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_tenant_id_fiscal_year_id_payment_number_key UNIQUE (tenant_id, fiscal_year_id, payment_number);

ALTER TABLE ONLY public.purchases_settings
    ADD CONSTRAINT purchases_settings_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.recurring_entries
    ADD CONSTRAINT recurring_entries_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_pkey PRIMARY KEY (role_id, permission_id);

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_agents
    ADD CONSTRAINT sales_agents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_agents
    ADD CONSTRAINT sales_agents_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.sales_document_agents
    ADD CONSTRAINT sales_document_agents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_document_agents
    ADD CONSTRAINT sales_document_agents_sales_document_id_agent_id_key UNIQUE (sales_document_id, agent_id);

ALTER TABLE ONLY public.sales_document_lines
    ADD CONSTRAINT sales_document_lines_document_id_line_no_key UNIQUE (document_id, line_no);

ALTER TABLE ONLY public.sales_document_lines
    ADD CONSTRAINT sales_document_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_document_sequences
    ADD CONSTRAINT sales_document_sequences_pkey PRIMARY KEY (tenant_id, fiscal_year_id, document_type);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_tenant_id_fiscal_year_id_document_type_docu_key UNIQUE (tenant_id, fiscal_year_id, document_type, document_number);

ALTER TABLE ONLY public.sales_line_attachments
    ADD CONSTRAINT sales_line_attachments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_payment_allocations
    ADD CONSTRAINT sales_payment_allocations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_payment_sequences
    ADD CONSTRAINT sales_payment_sequences_pkey PRIMARY KEY (tenant_id, fiscal_year_id);

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_tenant_id_fiscal_year_id_payment_number_key UNIQUE (tenant_id, fiscal_year_id, payment_number);

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.sales_settlement_lines
    ADD CONSTRAINT sales_settlement_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.shipping_methods
    ADD CONSTRAINT shipping_methods_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.stock_count_lines
    ADD CONSTRAINT stock_count_lines_count_id_product_id_key UNIQUE (count_id, product_id);

ALTER TABLE ONLY public.stock_count_lines
    ADD CONSTRAINT stock_count_lines_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.stock_counts
    ADD CONSTRAINT stock_counts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.stock_counts
    ADD CONSTRAINT stock_counts_tenant_id_count_number_key UNIQUE (tenant_id, count_number);

ALTER TABLE ONLY public.stock_items
    ADD CONSTRAINT stock_items_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.stock_items
    ADD CONSTRAINT stock_items_tenant_id_product_id_warehouse_id_key UNIQUE (tenant_id, product_id, warehouse_id);

ALTER TABLE ONLY public.stock_movements
    ADD CONSTRAINT stock_movements_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.store_credit_movements
    ADD CONSTRAINT store_credit_movements_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.store_credits
    ADD CONSTRAINT store_credits_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.storefront_settings
    ADD CONSTRAINT storefront_settings_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.subscription_payments
    ADD CONSTRAINT subscription_payments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.subscription_plans
    ADD CONSTRAINT subscription_plans_code_key UNIQUE (code);

ALTER TABLE ONLY public.subscription_plans
    ADD CONSTRAINT subscription_plans_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.subscriptions
    ADD CONSTRAINT subscriptions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.subscriptions
    ADD CONSTRAINT subscriptions_tenant_id_key UNIQUE (tenant_id);

ALTER TABLE ONLY public.suppliers
    ADD CONSTRAINT suppliers_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.suppliers
    ADD CONSTRAINT suppliers_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.system_currencies
    ADD CONSTRAINT system_currencies_pkey PRIMARY KEY (code);

ALTER TABLE ONLY public.tafsili_accounts
    ADD CONSTRAINT tafsili_accounts_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tafsili_types
    ADD CONSTRAINT tafsili_types_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tenant_backup_schedules
    ADD CONSTRAINT tenant_backup_schedules_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.tenant_backups
    ADD CONSTRAINT tenant_backups_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tenant_currencies
    ADD CONSTRAINT tenant_currencies_pkey PRIMARY KEY (tenant_id, currency_code);

ALTER TABLE ONLY public.tenant_invitations
    ADD CONSTRAINT tenant_invitations_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tenant_invitations
    ADD CONSTRAINT tenant_invitations_token_key UNIQUE (token);

ALTER TABLE ONLY public.tenant_limits
    ADD CONSTRAINT tenant_limits_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.tenant_module_overrides
    ADD CONSTRAINT tenant_module_overrides_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.tenant_subscriptions
    ADD CONSTRAINT tenant_subscriptions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tenant_users
    ADD CONSTRAINT tenant_users_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tenant_users
    ADD CONSTRAINT tenant_users_tenant_id_user_id_key UNIQUE (tenant_id, user_id);

ALTER TABLE ONLY public.tenants
    ADD CONSTRAINT tenants_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tenants
    ADD CONSTRAINT tenants_subdomain_key UNIQUE (subdomain);

ALTER TABLE ONLY public.ticket_attachments
    ADD CONSTRAINT ticket_attachments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ticket_categories
    ADD CONSTRAINT ticket_categories_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ticket_categories
    ADD CONSTRAINT ticket_categories_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.ticket_department_members
    ADD CONSTRAINT ticket_department_members_department_id_user_id_key UNIQUE (department_id, user_id);

ALTER TABLE ONLY public.ticket_department_members
    ADD CONSTRAINT ticket_department_members_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ticket_departments
    ADD CONSTRAINT ticket_departments_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ticket_departments
    ADD CONSTRAINT ticket_departments_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.ticket_events
    ADD CONSTRAINT ticket_events_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ticket_messages
    ADD CONSTRAINT ticket_messages_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ticket_participants
    ADD CONSTRAINT ticket_participants_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.ticket_participants
    ADD CONSTRAINT ticket_participants_ticket_id_user_id_key UNIQUE (ticket_id, user_id);

ALTER TABLE ONLY public.ticket_sequences
    ADD CONSTRAINT ticket_sequences_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.ticket_sla_policies
    ADD CONSTRAINT ticket_sla_policies_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_tenant_id_ticket_number_key UNIQUE (tenant_id, ticket_number);

ALTER TABLE ONLY public.treasury_settings
    ADD CONSTRAINT treasury_settings_pkey PRIMARY KEY (tenant_id);

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_tenant_id_fiscal_year_id_transaction__key UNIQUE (tenant_id, fiscal_year_id, transaction_number);

ALTER TABLE ONLY public.pos_cashiers
    ADD CONSTRAINT uq_cashier_code UNIQUE (tenant_id, display_code);

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT uq_customer_order_number UNIQUE (tenant_id, order_number);

ALTER TABLE ONLY public.payment_gateways
    ADD CONSTRAINT uq_payment_gateway_tenant_provider UNIQUE (tenant_id, provider);

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT uq_pos_sale_doc UNIQUE (sales_document_id);

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT uq_pos_sale_number UNIQUE (tenant_id, sale_number);

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT uq_register_code UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.store_credits
    ADD CONSTRAINT uq_store_credit_customer UNIQUE (tenant_id, customer_id);

ALTER TABLE ONLY public.user_permissions
    ADD CONSTRAINT user_permissions_pkey PRIMARY KEY (tenant_user_id, permission_id);

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_pkey PRIMARY KEY (tenant_user_id, role_id);

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_phone_key UNIQUE (phone);

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.visit_logs
    ADD CONSTRAINT visit_logs_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.warehouses
    ADD CONSTRAINT warehouses_pkey PRIMARY KEY (id);

ALTER TABLE ONLY public.warehouses
    ADD CONSTRAINT warehouses_tenant_id_code_key UNIQUE (tenant_id, code);

ALTER TABLE ONLY public.zarinpal_config
    ADD CONSTRAINT zarinpal_config_pkey PRIMARY KEY (id);

CREATE INDEX idx_account_budgets_fy ON public.account_budgets USING btree (tenant_id, fiscal_year_id);

CREATE INDEX idx_account_budgets_lookup ON public.account_budgets USING btree (tenant_id, fiscal_year_id, account_id);

CREATE INDEX idx_accounts_parent ON public.ledger_accounts USING btree (parent_id) WHERE (parent_id IS NOT NULL);

CREATE INDEX idx_accounts_path ON public.ledger_accounts USING btree (tenant_id, path);

CREATE INDEX idx_accounts_postable ON public.ledger_accounts USING btree (tenant_id) WHERE ((is_postable = true) AND (is_active = true));

CREATE INDEX idx_accounts_tenant ON public.ledger_accounts USING btree (tenant_id);

CREATE INDEX idx_accounts_type ON public.ledger_accounts USING btree (tenant_id, account_type);

CREATE INDEX idx_activity_logs_tenant_entity ON public.activity_logs USING btree (tenant_id, entity_type, created_at DESC);

CREATE INDEX idx_activity_logs_tenant_time ON public.activity_logs USING btree (tenant_id, created_at DESC);

CREATE INDEX idx_activity_logs_tenant_user ON public.activity_logs USING btree (tenant_id, user_id, created_at DESC);

CREATE INDEX idx_agent_credentials_active ON public.agent_credentials USING btree (tenant_id, username) WHERE (is_active = true);

CREATE INDEX idx_agent_credentials_agent ON public.agent_credentials USING btree (agent_id);

CREATE INDEX idx_agent_sessions_agent ON public.agent_sessions USING btree (tenant_id, agent_id, expires_at) WHERE (revoked_at IS NULL);

CREATE INDEX idx_agent_sessions_jti ON public.agent_sessions USING btree (token_jti) WHERE (revoked_at IS NULL);

CREATE INDEX idx_aggregations_aggregate ON public.journal_aggregations USING btree (aggregate_entry_id);

CREATE INDEX idx_aggregations_source ON public.journal_aggregations USING btree (source_entry_id);

CREATE INDEX idx_alert_rules_next_run ON public.alert_rules USING btree (next_run_at) WHERE (is_active = true);

CREATE INDEX idx_alert_rules_tenant ON public.alert_rules USING btree (tenant_id, is_active);

CREATE INDEX idx_attributions_active ON public.marketer_attributions USING btree (tenant_id, valid_until) WHERE (status = 'active'::text);

CREATE INDEX idx_attributions_customer ON public.marketer_attributions USING btree (tenant_id, customer_id, status);

CREATE INDEX idx_audit_action ON public.accounting_audit_log USING btree (tenant_id, action);

CREATE INDEX idx_audit_date ON public.accounting_audit_log USING btree (tenant_id, created_at DESC);

CREATE INDEX idx_audit_entity ON public.accounting_audit_log USING btree (tenant_id, entity_type, entity_id);

CREATE INDEX idx_audit_resource ON public.audit_logs USING btree (resource, resource_id);

CREATE INDEX idx_audit_tenant ON public.audit_logs USING btree (tenant_id, created_at DESC);

CREATE INDEX idx_audit_user ON public.accounting_audit_log USING btree (tenant_id, user_id);

CREATE INDEX idx_backup_schedules_next_run ON public.tenant_backup_schedules USING btree (next_run_at) WHERE (is_active = true);

CREATE INDEX idx_balances_account_period ON public.account_balances USING btree (tenant_id, account_id, period);

CREATE INDEX idx_balances_year_period ON public.account_balances USING btree (tenant_id, fiscal_year_id, period);

CREATE INDEX idx_bank_accounts_tenant ON public.bank_accounts USING btree (tenant_id);

CREATE INDEX idx_bank_statements_status ON public.bank_statements USING btree (tenant_id, status);

CREATE INDEX idx_bank_statements_tenant_acc ON public.bank_statements USING btree (tenant_id, bank_account_id, period_end DESC);

CREATE INDEX idx_bank_stmt_bank ON public.bank_statements USING btree (bank_account_id);

CREATE INDEX idx_bank_stmt_lines_matched ON public.bank_statement_lines USING btree (matched_transaction_id) WHERE (matched_transaction_id IS NOT NULL);

CREATE INDEX idx_bank_stmt_lines_stmt ON public.bank_statement_lines USING btree (statement_id);

CREATE INDEX idx_bank_stmt_tenant ON public.bank_statements USING btree (tenant_id);

CREATE INDEX idx_bank_tx_date ON public.bank_transactions USING btree (tenant_id, bank_account_id, transaction_date DESC);

CREATE INDEX idx_bank_tx_statement ON public.bank_transactions USING btree (statement_id);

CREATE INDEX idx_bank_tx_unmatched ON public.bank_transactions USING btree (tenant_id, bank_account_id, transaction_date) WHERE (match_status = 'unmatched'::text);

CREATE INDEX idx_batches_expiry ON public.inventory_batches USING btree (tenant_id, expiry_date) WHERE (expiry_date IS NOT NULL);

CREATE INDEX idx_batches_product ON public.inventory_batches USING btree (tenant_id, product_id, warehouse_id);

CREATE INDEX idx_bom_default ON public.bills_of_materials USING btree (tenant_id, product_id, is_default) WHERE (is_default = true);

CREATE INDEX idx_bom_items_bom ON public.bom_items USING btree (bom_id, sort_order);

CREATE INDEX idx_bom_items_tenant ON public.bom_items USING btree (tenant_id);

CREATE INDEX idx_bom_tenant_product ON public.bills_of_materials USING btree (tenant_id, product_id);

CREATE INDEX idx_cash_boxes_tenant ON public.cash_boxes USING btree (tenant_id);

CREATE INDEX idx_cashiers_tenant_active ON public.pos_cashiers USING btree (tenant_id, is_active) WHERE (is_active = true);

CREATE INDEX idx_cashiers_user ON public.pos_cashiers USING btree (user_id) WHERE (user_id IS NOT NULL);

CREATE INDEX idx_check_events_check ON public.check_events USING btree (check_id, created_at);

CREATE INDEX idx_check_events_tenant ON public.check_events USING btree (tenant_id, event_date DESC);

CREATE INDEX idx_checks_counterparty ON public.checks USING btree (tenant_id, counterparty_id);

CREATE INDEX idx_checks_direction ON public.checks USING btree (tenant_id, direction, due_date);

CREATE INDEX idx_checks_due_date ON public.checks USING btree (tenant_id, due_date) WHERE (status <> ALL (ARRAY['cleared'::text, 'cancelled'::text]));

CREATE INDEX idx_checks_tenant_status ON public.checks USING btree (tenant_id, status, due_date);

CREATE INDEX idx_cheque_books_bank ON public.cheque_books USING btree (bank_account_id);

CREATE INDEX idx_cheque_books_tenant ON public.cheque_books USING btree (tenant_id);

CREATE INDEX idx_cheques_bank ON public.cheques USING btree (bank_account_id);

CREATE INDEX idx_cheques_customer ON public.cheques USING btree (customer_id) WHERE (customer_id IS NOT NULL);

CREATE INDEX idx_cheques_direction_status ON public.cheques USING btree (direction, status);

CREATE INDEX idx_cheques_due_date ON public.cheques USING btree (due_date);

CREATE INDEX idx_cheques_supplier ON public.cheques USING btree (supplier_id) WHERE (supplier_id IS NOT NULL);

CREATE INDEX idx_cheques_tenant ON public.cheques USING btree (tenant_id);

CREATE INDEX idx_commission_rules_agent ON public.commission_rules USING btree (agent_id, is_active);

CREATE INDEX idx_commission_rules_scope ON public.commission_rules USING btree (tenant_id, scope, scope_id) WHERE (is_active = true);

CREATE INDEX idx_commissions_agent ON public.commissions USING btree (tenant_id, agent_id, status);

CREATE INDEX idx_commissions_base_status ON public.commissions USING btree (tenant_id, sales_document_id, base, status) WHERE (status = 'pending'::text);

CREATE INDEX idx_commissions_doc ON public.commissions USING btree (sales_document_id);

CREATE INDEX idx_commissions_status ON public.commissions USING btree (tenant_id, status, created_at DESC);

CREATE INDEX idx_contact_messages_status ON public.contact_messages USING btree (status, created_at DESC);

CREATE INDEX idx_cost_center_details_tenant ON public.cost_center_details USING btree (tenant_id);

CREATE INDEX idx_cost_center_details_type ON public.cost_center_details USING btree (tenant_id, center_type);

CREATE INDEX idx_coupon_usages_customer ON public.coupon_usages USING btree (tenant_id, coupon_id, customer_id);

CREATE INDEX idx_coupons_active ON public.discount_coupons USING btree (tenant_id, valid_from, valid_to) WHERE (is_active = true);

CREATE INDEX idx_coupons_lookup ON public.discount_coupons USING btree (tenant_id, code, is_active);

CREATE INDEX idx_customer_order_lines_order ON public.customer_order_lines USING btree (order_id, line_no);

CREATE INDEX idx_customer_orders_phone ON public.customer_orders USING btree (tenant_id, customer_phone);

CREATE INDEX idx_customer_orders_tenant_status ON public.customer_orders USING btree (tenant_id, status, placed_at DESC);

CREATE INDEX idx_customers_name ON public.customers USING btree (tenant_id, name);

CREATE INDEX idx_customers_phone ON public.customers USING btree (phone) WHERE (phone IS NOT NULL);

CREATE INDEX idx_customers_tenant ON public.customers USING btree (tenant_id);

CREATE INDEX idx_dim_budgets_lookup ON public.dimension_budgets USING btree (tenant_id, fiscal_year_id, account_id);

CREATE INDEX idx_dim_budgets_sub ON public.dimension_budgets USING btree (tenant_id, floating_sub_id);

CREATE INDEX idx_dimension_types_tenant ON public.dimension_types USING btree (tenant_id);

CREATE INDEX idx_dims_line ON public.journal_line_dimensions USING btree (line_id);

CREATE INDEX idx_dims_sub ON public.journal_line_dimensions USING btree (floating_sub_id);

CREATE INDEX idx_entries_date ON public.journal_entries USING btree (tenant_id, fiscal_year_id, entry_date);

CREATE INDEX idx_entries_doc_num ON public.journal_entries USING btree (tenant_id, fiscal_year_id, document_number);

CREATE INDEX idx_entries_journal_num ON public.journal_entries USING btree (tenant_id, fiscal_year_id, journal_number) WHERE (journal_number IS NOT NULL);

CREATE INDEX idx_entries_source_ref ON public.journal_entries USING btree (source_ref) WHERE (source_ref IS NOT NULL);

CREATE INDEX idx_entries_status ON public.journal_entries USING btree (tenant_id, status);

CREATE INDEX idx_entries_tenant_year ON public.journal_entries USING btree (tenant_id, fiscal_year_id);

CREATE INDEX idx_fa_assets_active_dep ON public.fa_assets USING btree (tenant_id, status, last_depreciated_date) WHERE (status = 'active'::public.fa_asset_status);

CREATE INDEX idx_fa_assets_category ON public.fa_assets USING btree (tenant_id, category_id);

CREATE INDEX idx_fa_assets_tenant_status ON public.fa_assets USING btree (tenant_id, status);

CREATE INDEX idx_fa_categories_tenant ON public.fa_categories USING btree (tenant_id) WHERE (is_active = true);

CREATE INDEX idx_fa_dep_lines_asset ON public.fa_depreciation_lines USING btree (tenant_id, asset_id);

CREATE INDEX idx_fa_dep_lines_period ON public.fa_depreciation_lines USING btree (tenant_id, period_id);

CREATE INDEX idx_fa_dep_periods_tenant ON public.fa_depreciation_periods USING btree (tenant_id, year_jalali DESC, month_jalali DESC);

CREATE INDEX idx_fa_disposal_asset ON public.fa_disposals USING btree (tenant_id, asset_id);

CREATE INDEX idx_fa_disposal_date ON public.fa_disposals USING btree (tenant_id, disposal_date DESC);

CREATE INDEX idx_fa_maint_asset ON public.fa_maintenance USING btree (tenant_id, asset_id, maintenance_date DESC);

CREATE INDEX idx_fiscal_years_active ON public.fiscal_years USING btree (tenant_id) WHERE ((status)::text = 'open'::text);

CREATE INDEX idx_fiscal_years_tenant ON public.fiscal_years USING btree (tenant_id);

CREATE INDEX idx_fiscal_years_tenant_active ON public.fiscal_years USING btree (tenant_id, status) WHERE ((status)::text = 'open'::text);

CREATE INDEX idx_floating_subs_active ON public.floating_subs USING btree (tenant_id) WHERE (is_active = true);

CREATE INDEX idx_floating_subs_parent ON public.floating_subs USING btree (parent_id) WHERE (parent_id IS NOT NULL);

CREATE INDEX idx_floating_subs_path ON public.floating_subs USING btree (tenant_id, path);

CREATE INDEX idx_floating_subs_price_list ON public.floating_subs USING btree (price_list_id) WHERE (price_list_id IS NOT NULL);

CREATE INDEX idx_floating_subs_search ON public.floating_subs USING btree (tenant_id, name);

CREATE INDEX idx_floating_subs_tenant_type ON public.floating_subs USING btree (tenant_id, dimension_type_id);

CREATE INDEX idx_fy_closing_entries ON public.fiscal_years USING btree (closing_revenue_expense_entry_id);

CREATE INDEX idx_fy_opening_entry ON public.fiscal_years USING btree (opening_entry_id);

CREATE INDEX idx_internal_tx_tenant ON public.internal_transfers USING btree (tenant_id);

CREATE INDEX idx_inv_doc_lines_doc ON public.inventory_document_lines USING btree (document_id);

CREATE INDEX idx_inv_doc_lines_product ON public.inventory_document_lines USING btree (product_id);

CREATE INDEX idx_inv_docs_date ON public.inventory_documents USING btree (document_date);

CREATE INDEX idx_inv_docs_fy ON public.inventory_documents USING btree (fiscal_year_id);

CREATE INDEX idx_inv_docs_journal ON public.inventory_documents USING btree (journal_entry_id);

CREATE INDEX idx_inv_docs_reversal_journal ON public.inventory_documents USING btree (reversal_journal_entry_id);

CREATE INDEX idx_inv_docs_tenant ON public.inventory_documents USING btree (tenant_id);

CREATE INDEX idx_inv_docs_tenant_date ON public.inventory_documents USING btree (tenant_id, document_date DESC);

CREATE INDEX idx_inv_docs_tenant_status_date ON public.inventory_documents USING btree (tenant_id, status, document_date DESC);

CREATE INDEX idx_inv_docs_type ON public.inventory_documents USING btree (document_type);

CREATE INDEX idx_invitations_email ON public.tenant_invitations USING btree (lower((email)::text)) WHERE ((email IS NOT NULL) AND (accepted_at IS NULL) AND (revoked_at IS NULL));

CREATE INDEX idx_invitations_phone ON public.tenant_invitations USING btree (phone) WHERE ((phone IS NOT NULL) AND (accepted_at IS NULL) AND (revoked_at IS NULL));

CREATE INDEX idx_invitations_tenant ON public.tenant_invitations USING btree (tenant_id, accepted_at, revoked_at);

CREATE INDEX idx_invitations_token ON public.tenant_invitations USING btree (token) WHERE ((accepted_at IS NULL) AND (revoked_at IS NULL));

CREATE INDEX idx_je_active ON public.journal_entries USING btree (tenant_id, fiscal_year_id) WHERE (deleted_at IS NULL);

CREATE INDEX idx_je_deleted_at ON public.journal_entries USING btree (tenant_id, deleted_at) WHERE (deleted_at IS NOT NULL);

CREATE INDEX idx_journal_attachments_entry ON public.journal_entry_attachments USING btree (tenant_id, entry_id);

CREATE INDEX idx_journal_entries_import_batch ON public.journal_entries USING btree (tenant_id, import_batch_id) WHERE (import_batch_id IS NOT NULL);

CREATE INDEX idx_journal_entries_posting_type ON public.journal_entries USING btree (posting_document_type_id) WHERE (posting_document_type_id IS NOT NULL);

CREATE INDEX idx_journal_line_tafsilis_tafsili ON public.journal_line_tafsilis USING btree (tafsili_id);

CREATE INDEX idx_journal_lines_template_line ON public.journal_lines USING btree (template_line_id) WHERE (template_line_id IS NOT NULL);

CREATE INDEX idx_ledger_accounts_cf_category ON public.ledger_accounts USING btree (tenant_id, cash_flow_category) WHERE (cash_flow_category <> 'none'::text);

CREATE INDEX idx_ledger_accounts_is_cash ON public.ledger_accounts USING btree (tenant_id, is_cash) WHERE (is_cash = true);

CREATE INDEX idx_lines_account ON public.journal_lines USING btree (account_id);

CREATE INDEX idx_lines_account_entry ON public.journal_lines USING btree (account_id, entry_id);

CREATE INDEX idx_lines_entry ON public.journal_lines USING btree (entry_id);

CREATE INDEX idx_mat_issue_items_issue ON public.material_issue_items USING btree (issue_id, sort_order);

CREATE INDEX idx_mat_issue_order ON public.material_issues USING btree (production_order_id);

CREATE INDEX idx_mat_issue_tenant_status ON public.material_issues USING btree (tenant_id, status);

CREATE INDEX idx_match_bank_tx ON public.bank_match_links USING btree (bank_transaction_id);

CREATE INDEX idx_match_journal_line ON public.bank_match_links USING btree (journal_line_id);

CREATE INDEX idx_match_tenant ON public.bank_match_links USING btree (tenant_id);

CREATE INDEX idx_moadian_submissions_doc ON public.moadian_submissions USING btree (tenant_id, sales_document_id, created_at DESC);

CREATE INDEX idx_moadian_submissions_status ON public.moadian_submissions USING btree (tenant_id, status, created_at DESC);

CREATE INDEX idx_module_features_module ON public.module_features USING btree (module_code, sort_order);

CREATE INDEX idx_moen_tafsili_types_type ON public.moen_tafsili_types USING btree (tenant_id, type_id);

CREATE INDEX idx_notification_reads_user ON public.notification_reads USING btree (user_id, read_at DESC);

CREATE INDEX idx_notifications_category ON public.notifications USING btree (tenant_id, category, created_at DESC);

CREATE INDEX idx_notifications_dedup ON public.notifications USING btree (tenant_id, dedup_key, created_at DESC) WHERE (dedup_key IS NOT NULL);

CREATE INDEX idx_notifications_tenant_user ON public.notifications USING btree (tenant_id, user_id, created_at DESC);

CREATE INDEX idx_order_stage_history_ref ON public.order_stage_history USING btree (tenant_id, ref_type, ref_id, changed_at);

CREATE INDEX idx_order_stages_tenant ON public.order_stages USING btree (tenant_id, sort_order);

CREATE INDEX idx_pay_contract_active ON public.pay_contracts USING btree (tenant_id, is_active) WHERE (is_active = true);

CREATE INDEX idx_pay_contract_employee ON public.pay_contracts USING btree (tenant_id, employee_id);

CREATE INDEX idx_pay_dept_tenant ON public.pay_departments USING btree (tenant_id);

CREATE INDEX idx_pay_employee_dept ON public.pay_employees USING btree (tenant_id, department_id);

CREATE INDEX idx_pay_employee_tenant_status ON public.pay_employees USING btree (tenant_id, status);

CREATE INDEX idx_pay_loan_active ON public.pay_loans USING btree (tenant_id, status) WHERE (status = 'active'::public.loan_status);

CREATE INDEX idx_pay_loan_employee ON public.pay_loans USING btree (tenant_id, employee_id);

CREATE INDEX idx_pay_period_tenant_status ON public.pay_periods USING btree (tenant_id, status);

CREATE INDEX idx_pay_position_tenant ON public.pay_positions USING btree (tenant_id);

CREATE INDEX idx_pay_settings_tenant ON public.pay_settings USING btree (tenant_id);

CREATE INDEX idx_pay_slip_employee ON public.pay_slips USING btree (tenant_id, employee_id);

CREATE INDEX idx_pay_slip_period ON public.pay_slips USING btree (period_id);

CREATE INDEX idx_pay_slip_status ON public.pay_slips USING btree (tenant_id, status);

CREATE INDEX idx_payment_allocs_doc ON public.sales_payment_allocations USING btree (sales_document_id);

CREATE INDEX idx_payment_allocs_payment ON public.sales_payment_allocations USING btree (payment_id);

CREATE UNIQUE INDEX idx_payment_gateways_default ON public.payment_gateways USING btree (tenant_id) WHERE (is_default = true);

CREATE INDEX idx_payment_gateways_tenant_enabled ON public.payment_gateways USING btree (tenant_id) WHERE (is_enabled = true);

CREATE INDEX idx_payment_transactions_authority ON public.payment_transactions USING btree (provider_authority) WHERE (provider_authority IS NOT NULL);

CREATE INDEX idx_payment_transactions_order ON public.payment_transactions USING btree (order_id, initiated_at DESC);

CREATE INDEX idx_payment_transactions_tenant_status ON public.payment_transactions USING btree (tenant_id, status, initiated_at DESC);

CREATE INDEX idx_period_locks ON public.period_locks USING btree (tenant_id, fiscal_year_id, period);

CREATE INDEX idx_pl_items_lookup ON public.price_list_items USING btree (price_list_id, product_id, min_quantity DESC);

CREATE INDEX idx_pos_devices_bank_account ON public.pos_devices USING btree (bank_account_id);

CREATE INDEX idx_pos_devices_tenant ON public.pos_devices USING btree (tenant_id, is_active);

CREATE INDEX idx_pos_payments_method ON public.pos_payments USING btree (tenant_id, method, created_at DESC);

CREATE INDEX idx_pos_payments_sale ON public.pos_payments USING btree (pos_sale_id, sort_order);

CREATE INDEX idx_pos_sales_cashier ON public.pos_sales USING btree (cashier_id, created_at DESC);

CREATE INDEX idx_pos_sales_session_status ON public.pos_sales USING btree (session_id, status);

CREATE INDEX idx_pos_sales_tenant_created ON public.pos_sales USING btree (tenant_id, created_at DESC);

CREATE INDEX idx_pos_settlement_items_tx ON public.pos_settlement_items USING btree (transaction_id);

CREATE INDEX idx_pos_settlements_bank_tx ON public.pos_settlements USING btree (bank_transaction_id) WHERE (bank_transaction_id IS NOT NULL);

CREATE INDEX idx_pos_settlements_device ON public.pos_settlements USING btree (device_id, settlement_date DESC);

CREATE INDEX idx_pos_settlements_tenant ON public.pos_settlements USING btree (tenant_id, settlement_date DESC);

CREATE INDEX idx_pos_tx_device ON public.pos_transactions USING btree (device_id, transaction_date DESC);

CREATE INDEX idx_pos_tx_pending ON public.pos_transactions USING btree (tenant_id, device_id, transaction_date) WHERE (status = 'pending'::text);

CREATE INDEX idx_pos_tx_settlement ON public.pos_transactions USING btree (settlement_id) WHERE (settlement_id IS NOT NULL);

CREATE INDEX idx_pos_tx_status ON public.pos_transactions USING btree (tenant_id, status, transaction_date);

CREATE INDEX idx_pos_tx_tenant_date ON public.pos_transactions USING btree (tenant_id, transaction_date DESC);

CREATE INDEX idx_posting_admin_audit_entity ON public.posting_admin_audit USING btree (entity_type, entity_id, created_at DESC);

CREATE INDEX idx_posting_contract_doc ON public.posting_contract_fields USING btree (document_type_id);

CREATE INDEX idx_posting_lines_doc ON public.posting_template_lines USING btree (document_type_id, sequence);

CREATE INDEX idx_posting_rules_event ON public.posting_rules USING btree (tenant_id, event_type) WHERE (is_active = true);

CREATE UNIQUE INDEX idx_price_lists_default ON public.price_lists USING btree (tenant_id) WHERE (is_default = true);

CREATE INDEX idx_price_lists_tenant ON public.price_lists USING btree (tenant_id, is_active);

CREATE INDEX idx_prod_order_costs_order ON public.production_order_costs USING btree (production_order_id);

CREATE INDEX idx_prod_order_product ON public.production_orders USING btree (tenant_id, product_id);

CREATE INDEX idx_prod_order_tenant_status ON public.production_orders USING btree (tenant_id, status);

CREATE INDEX idx_prod_receipt_order ON public.production_receipts USING btree (production_order_id);

CREATE INDEX idx_prod_receipt_tenant_status ON public.production_receipts USING btree (tenant_id, status);

CREATE INDEX idx_product_categories_parent ON public.product_categories USING btree (parent_id);

CREATE INDEX idx_product_categories_tenant ON public.product_categories USING btree (tenant_id);

CREATE INDEX idx_product_images_product ON public.product_images USING btree (tenant_id, product_id, sort_order);

CREATE INDEX idx_product_locations_tenant ON public.product_locations USING btree (tenant_id, product_id);

CREATE INDEX idx_product_options_product ON public.product_options USING btree (tenant_id, product_id);

CREATE INDEX idx_product_storefront_listed ON public.product_storefront USING btree (tenant_id, is_featured DESC, sort_order) WHERE (is_listed = true);

CREATE INDEX idx_product_units_product ON public.product_units USING btree (tenant_id, product_id);

CREATE INDEX idx_production_orders_sales_doc ON public.production_orders USING btree (tenant_id, sales_document_id) WHERE (sales_document_id IS NOT NULL);

CREATE INDEX idx_products_category ON public.products USING btree (category_id);

CREATE INDEX idx_products_name ON public.products USING gin (to_tsvector('simple'::regconfig, name));

CREATE INDEX idx_products_parent ON public.products USING btree (tenant_id, parent_product_id) WHERE (parent_product_id IS NOT NULL);

CREATE INDEX idx_products_tenant ON public.products USING btree (tenant_id);

CREATE INDEX idx_purchase_doc_lines_doc ON public.purchase_document_lines USING btree (document_id);

CREATE INDEX idx_purchase_doc_lines_product ON public.purchase_document_lines USING btree (product_id);

CREATE INDEX idx_purchase_docs_fy ON public.purchase_documents USING btree (fiscal_year_id);

CREATE INDEX idx_purchase_docs_status ON public.purchase_documents USING btree (status);

CREATE INDEX idx_purchase_docs_supplier ON public.purchase_documents USING btree (supplier_id);

CREATE INDEX idx_purchase_docs_tenant ON public.purchase_documents USING btree (tenant_id);

CREATE INDEX idx_purchase_docs_tenant_date_num ON public.purchase_documents USING btree (tenant_id, document_date DESC, document_number DESC);

CREATE INDEX idx_purchase_docs_tenant_status_date ON public.purchase_documents USING btree (tenant_id, status, document_date DESC);

CREATE INDEX idx_purchase_docs_tenant_supplier_date ON public.purchase_documents USING btree (tenant_id, supplier_id, document_date DESC);

CREATE INDEX idx_purchase_pay_alloc_doc ON public.purchase_payment_allocations USING btree (purchase_document_id);

CREATE INDEX idx_purchase_pay_alloc_payment ON public.purchase_payment_allocations USING btree (payment_id);

CREATE INDEX idx_purchase_payments_doc ON public.purchase_payments USING btree (purchase_document_id);

CREATE INDEX idx_purchase_payments_supplier ON public.purchase_payments USING btree (supplier_id);

CREATE INDEX idx_purchase_payments_tenant ON public.purchase_payments USING btree (tenant_id);

CREATE INDEX idx_rates_lookup ON public.exchange_rates USING btree (tenant_id, from_currency, to_currency, rate_date DESC);

CREATE INDEX idx_reconciliations_account ON public.bank_reconciliations USING btree (tenant_id, bank_account_id, reconciliation_date DESC);

CREATE INDEX idx_recurring_active ON public.recurring_entries USING btree (tenant_id) WHERE (is_active = true);

CREATE INDEX idx_recurring_next ON public.recurring_entries USING btree (next_run_date) WHERE (is_active = true);

CREATE INDEX idx_registers_tenant_active ON public.pos_registers USING btree (tenant_id, is_active) WHERE (is_active = true);

CREATE INDEX idx_roles_tenant ON public.roles USING btree (tenant_id);

CREATE UNIQUE INDEX idx_roles_unique_system_name ON public.roles USING btree (name) WHERE ((tenant_id IS NULL) AND (is_system = true));

CREATE UNIQUE INDEX idx_roles_unique_tenant_name ON public.roles USING btree (tenant_id, name) WHERE (tenant_id IS NOT NULL);

CREATE INDEX idx_sales_agents_tenant ON public.sales_agents USING btree (tenant_id, status);

CREATE INDEX idx_sales_agents_type ON public.sales_agents USING btree (tenant_id, agent_type) WHERE (status = 'active'::text);

CREATE INDEX idx_sales_agents_user ON public.sales_agents USING btree (user_id) WHERE (user_id IS NOT NULL);

CREATE INDEX idx_sales_doc_agents_agent ON public.sales_document_agents USING btree (tenant_id, agent_id);

CREATE INDEX idx_sales_doc_agents_doc ON public.sales_document_agents USING btree (sales_document_id);

CREATE INDEX idx_sales_docs_customer ON public.sales_documents USING btree (customer_id);

CREATE INDEX idx_sales_docs_date ON public.sales_documents USING btree (document_date);

CREATE INDEX idx_sales_docs_fy ON public.sales_documents USING btree (fiscal_year_id);

CREATE INDEX idx_sales_docs_status ON public.sales_documents USING btree (status);

CREATE INDEX idx_sales_docs_tenant ON public.sales_documents USING btree (tenant_id);

CREATE INDEX idx_sales_docs_tenant_customer_date ON public.sales_documents USING btree (tenant_id, customer_id, document_date DESC);

CREATE INDEX idx_sales_docs_tenant_date_num ON public.sales_documents USING btree (tenant_id, document_date DESC, document_number DESC);

CREATE INDEX idx_sales_docs_tenant_status_date ON public.sales_documents USING btree (tenant_id, status, document_date DESC);

CREATE INDEX idx_sales_documents_agent ON public.sales_documents USING btree (tenant_id, sales_agent_id) WHERE (sales_agent_id IS NOT NULL);

CREATE INDEX idx_sales_documents_auto_payment ON public.sales_documents USING btree (auto_payment_id) WHERE (auto_payment_id IS NOT NULL);

CREATE INDEX idx_sales_documents_moadian_status ON public.sales_documents USING btree (tenant_id, moadian_status) WHERE (moadian_status IS NOT NULL);

CREATE INDEX idx_sales_line_attachments_line ON public.sales_line_attachments USING btree (tenant_id, line_id);

CREATE INDEX idx_sales_lines_doc ON public.sales_document_lines USING btree (document_id);

CREATE INDEX idx_sales_lines_product ON public.sales_document_lines USING btree (product_id);

CREATE INDEX idx_sales_payments_customer ON public.sales_payments USING btree (customer_id);

CREATE INDEX idx_sales_payments_invoice ON public.sales_payments USING btree (sales_document_id);

CREATE INDEX idx_sales_payments_tenant ON public.sales_payments USING btree (tenant_id);

CREATE INDEX idx_serials_number ON public.inventory_serials USING btree (tenant_id, serial_number);

CREATE INDEX idx_serials_product ON public.inventory_serials USING btree (tenant_id, product_id, status);

CREATE INDEX idx_sessions_cashier ON public.pos_sessions USING btree (cashier_id, opened_at DESC);

CREATE INDEX idx_sessions_tenant_opened ON public.pos_sessions USING btree (tenant_id, opened_at DESC);

CREATE INDEX idx_settlement_lines_doc ON public.sales_settlement_lines USING btree (tenant_id, document_id);

CREATE INDEX idx_shipping_methods_tenant ON public.shipping_methods USING btree (tenant_id, is_active, sort_order);

CREATE INDEX idx_stock_count_lines_count ON public.stock_count_lines USING btree (count_id);

CREATE INDEX idx_stock_counts_tenant ON public.stock_counts USING btree (tenant_id, status);

CREATE INDEX idx_stock_items_product ON public.stock_items USING btree (product_id);

CREATE INDEX idx_stock_items_warehouse ON public.stock_items USING btree (warehouse_id);

CREATE INDEX idx_stock_mov_tenant_date ON public.stock_movements USING btree (tenant_id, movement_date);

CREATE INDEX idx_stock_mov_tenant_prod_wh_date ON public.stock_movements USING btree (tenant_id, product_id, warehouse_id, movement_date);

CREATE INDEX idx_stock_movements_date ON public.stock_movements USING btree (movement_date);

CREATE INDEX idx_stock_movements_doc ON public.stock_movements USING btree (document_id);

CREATE INDEX idx_stock_movements_product_warehouse ON public.stock_movements USING btree (product_id, warehouse_id);

CREATE INDEX idx_stock_movements_tenant ON public.stock_movements USING btree (tenant_id);

CREATE INDEX idx_store_credit_movements_credit ON public.store_credit_movements USING btree (store_credit_id, created_at DESC);

CREATE INDEX idx_store_credits_tenant ON public.store_credits USING btree (tenant_id) WHERE (balance > (0)::numeric);

CREATE INDEX idx_subscription_payments_authority ON public.subscription_payments USING btree (gateway_authority);

CREATE INDEX idx_subscription_payments_status ON public.subscription_payments USING btree (status);

CREATE INDEX idx_subscription_payments_tenant ON public.subscription_payments USING btree (tenant_id);

CREATE INDEX idx_subscriptions_active ON public.tenant_subscriptions USING btree (tenant_id, module_code) WHERE (is_active = true);

CREATE INDEX idx_subscriptions_period_end ON public.subscriptions USING btree (current_period_end);

CREATE INDEX idx_subscriptions_status ON public.subscriptions USING btree (status);

CREATE INDEX idx_subscriptions_trial_ends ON public.subscriptions USING btree (trial_ends_at);

CREATE INDEX idx_suppliers_name ON public.suppliers USING btree (tenant_id, name);

CREATE INDEX idx_suppliers_phone ON public.suppliers USING btree (phone) WHERE (phone IS NOT NULL);

CREATE INDEX idx_suppliers_tenant ON public.suppliers USING btree (tenant_id);

CREATE INDEX idx_tafsili_by_type ON public.tafsili_accounts USING btree (tenant_id, type_id) WHERE is_active;

CREATE INDEX idx_templates_tenant ON public.entry_templates USING btree (tenant_id) WHERE (is_active = true);

CREATE INDEX idx_tenant_backups_status ON public.tenant_backups USING btree (status);

CREATE INDEX idx_tenant_backups_tenant ON public.tenant_backups USING btree (tenant_id, created_at DESC);

CREATE UNIQUE INDEX idx_tenant_one_base_currency ON public.tenant_currencies USING btree (tenant_id) WHERE (is_base = true);

CREATE INDEX idx_tenant_override_tenant ON public.tenant_module_overrides USING btree (tenant_id);

CREATE INDEX idx_tenant_subs_expiry ON public.tenant_subscriptions USING btree (expires_at) WHERE (is_active = true);

CREATE INDEX idx_tenant_users_user ON public.tenant_users USING btree (user_id);

CREATE INDEX idx_tenants_owner ON public.tenants USING btree (owner_id);

CREATE INDEX idx_tenants_subdomain ON public.tenants USING btree (subdomain) WHERE (subdomain IS NOT NULL);

CREATE INDEX idx_ticket_attachments_ticket ON public.ticket_attachments USING btree (ticket_id, created_at);

CREATE INDEX idx_ticket_categories_tenant ON public.ticket_categories USING btree (tenant_id, is_active);

CREATE INDEX idx_ticket_departments_tenant ON public.ticket_departments USING btree (tenant_id, is_active);

CREATE INDEX idx_ticket_dept_members_user ON public.ticket_department_members USING btree (tenant_id, user_id);

CREATE INDEX idx_ticket_events_ticket ON public.ticket_events USING btree (ticket_id, created_at);

CREATE INDEX idx_ticket_messages_ticket ON public.ticket_messages USING btree (ticket_id, created_at);

CREATE INDEX idx_ticket_participants_user ON public.ticket_participants USING btree (tenant_id, user_id);

CREATE INDEX idx_tickets_assignee ON public.tickets USING btree (tenant_id, assignee_id, status);

CREATE INDEX idx_tickets_department ON public.tickets USING btree (tenant_id, department_id, status);

CREATE INDEX idx_tickets_related ON public.tickets USING btree (tenant_id, related_type, related_id);

CREATE INDEX idx_tickets_requester ON public.tickets USING btree (tenant_id, requester_id, status);

CREATE INDEX idx_tickets_scope ON public.tickets USING btree (scope, status, last_activity_at DESC);

CREATE INDEX idx_tickets_sla_open ON public.tickets USING btree (tenant_id, first_response_due) WHERE ((first_response_at IS NULL) AND ((status)::text <> ALL ((ARRAY['resolved'::character varying, 'closed'::character varying])::text[])));

CREATE INDEX idx_tickets_tenant_status ON public.tickets USING btree (tenant_id, status, last_activity_at DESC);

CREATE INDEX idx_treasury_tx_bank ON public.treasury_transactions USING btree (bank_account_id) WHERE (bank_account_id IS NOT NULL);

CREATE INDEX idx_treasury_tx_cashbox ON public.treasury_transactions USING btree (cash_box_id) WHERE (cash_box_id IS NOT NULL);

CREATE INDEX idx_treasury_tx_date ON public.treasury_transactions USING btree (transaction_date);

CREATE INDEX idx_treasury_tx_reconciled ON public.treasury_transactions USING btree (is_reconciled);

CREATE INDEX idx_treasury_tx_tenant ON public.treasury_transactions USING btree (tenant_id);

CREATE INDEX idx_treasury_tx_tenant_date ON public.treasury_transactions USING btree (tenant_id, transaction_date DESC);

CREATE INDEX idx_users_email ON public.users USING btree (email);

CREATE INDEX idx_users_phone ON public.users USING btree (phone);

CREATE INDEX idx_visit_logs_agent_date ON public.visit_logs USING btree (tenant_id, agent_id, visit_date DESC);

CREATE INDEX idx_visit_logs_customer ON public.visit_logs USING btree (tenant_id, customer_id, visit_date DESC);

CREATE INDEX idx_visit_logs_location ON public.visit_logs USING btree (tenant_id, visit_date DESC) WHERE (latitude IS NOT NULL);

CREATE UNIQUE INDEX idx_warehouses_one_default ON public.warehouses USING btree (tenant_id) WHERE (is_default = true);

CREATE INDEX idx_warehouses_tenant ON public.warehouses USING btree (tenant_id);

CREATE UNIQUE INDEX uq_bank_accounts_detail ON public.bank_accounts USING btree (accounting_detail_id) WHERE (accounting_detail_id IS NOT NULL);

CREATE UNIQUE INDEX uq_cash_boxes_detail ON public.cash_boxes USING btree (accounting_detail_id) WHERE (accounting_detail_id IS NOT NULL);

CREATE UNIQUE INDEX uq_coa_default_tafsili_dep ON public.coa_default_tafsilis USING btree (moen_code, code) WHERE (moen_code IS NOT NULL);

CREATE UNIQUE INDEX uq_coa_default_tafsili_typed ON public.coa_default_tafsilis USING btree (code) WHERE (moen_code IS NULL);

CREATE UNIQUE INDEX uq_customers_detail ON public.customers USING btree (accounting_detail_id) WHERE (accounting_detail_id IS NOT NULL);

CREATE UNIQUE INDEX uq_entries_doc_num_active ON public.journal_entries USING btree (tenant_id, fiscal_year_id, document_number) WHERE (deleted_at IS NULL);

CREATE UNIQUE INDEX uq_journal_source_document ON public.journal_entries USING btree (tenant_id, source_module, source_document_type, source_document_id) WHERE ((source_document_id IS NOT NULL) AND (deleted_at IS NULL));

CREATE UNIQUE INDEX uq_pay_employees_detail ON public.pay_employees USING btree (accounting_detail_id) WHERE (accounting_detail_id IS NOT NULL);

CREATE UNIQUE INDEX uq_pos_sales_client_uuid ON public.pos_sales USING btree (tenant_id, client_uuid) WHERE (client_uuid IS NOT NULL);

CREATE UNIQUE INDEX uq_product_categories_tenant_code ON public.product_categories USING btree (tenant_id, code) WHERE ((code IS NOT NULL) AND (code <> ''::text));

CREATE UNIQUE INDEX uq_production_orders_sales_line ON public.production_orders USING btree (sales_line_id) WHERE (sales_line_id IS NOT NULL);

CREATE UNIQUE INDEX uq_session_register_open ON public.pos_sessions USING btree (register_id) WHERE (closed_at IS NULL);

CREATE UNIQUE INDEX uq_suppliers_detail ON public.suppliers USING btree (accounting_detail_id) WHERE (accounting_detail_id IS NOT NULL);

CREATE UNIQUE INDEX uq_tafsili_dependent ON public.tafsili_accounts USING btree (moen_id, code) WHERE (type_id = 0);

CREATE UNIQUE INDEX uq_tafsili_typed ON public.tafsili_accounts USING btree (tenant_id, code) WHERE (type_id <> 0);

CREATE UNIQUE INDEX uq_tenant_override ON public.tenant_module_overrides USING btree (tenant_id, module_code, COALESCE(feature_code, ''::character varying));

CREATE UNIQUE INDEX uq_ticket_sla_match ON public.ticket_sla_policies USING btree (tenant_id, COALESCE(category_id, '00000000-0000-0000-0000-000000000000'::uuid), COALESCE(priority, ''::character varying));

CREATE TRIGGER bom_single_default BEFORE INSERT OR UPDATE OF is_default ON public.bills_of_materials FOR EACH ROW WHEN ((new.is_default = true)) EXECUTE FUNCTION public.enforce_single_default_bom();

CREATE TRIGGER trg_check_je_fy_open BEFORE INSERT ON public.journal_entries FOR EACH ROW EXECUTE FUNCTION public.check_je_fy_open();

CREATE TRIGGER trg_check_je_fy_open_upd BEFORE UPDATE ON public.journal_entries FOR EACH ROW WHEN ((old.fiscal_year_id IS DISTINCT FROM new.fiscal_year_id)) EXECUTE FUNCTION public.check_je_fy_open();

CREATE TRIGGER trg_fiscal_years_no_overlap BEFORE INSERT OR UPDATE OF tenant_id, start_date, end_date ON public.fiscal_years FOR EACH ROW EXECUTE FUNCTION public.fiscal_years_no_overlap();

CREATE TRIGGER trg_grant_core_modules AFTER INSERT ON public.tenants FOR EACH ROW EXECUTE FUNCTION public.grant_core_modules_to_new_tenant();

CREATE TRIGGER trg_new_tenant_trial AFTER INSERT ON public.tenants FOR EACH ROW EXECUTE FUNCTION public.create_trial_subscription();

CREATE TRIGGER trg_seed_ticketing AFTER INSERT ON public.tenants FOR EACH ROW EXECUTE FUNCTION public.seed_ticketing_for_new_tenant();

CREATE TRIGGER trg_setup_tenant_accounting AFTER INSERT ON public.tenants FOR EACH ROW EXECUTE FUNCTION public.setup_new_tenant_accounting();

ALTER TABLE ONLY public.account_balances
    ADD CONSTRAINT account_balances_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.ledger_accounts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.account_balances
    ADD CONSTRAINT account_balances_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.account_balances
    ADD CONSTRAINT account_balances_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.account_budgets
    ADD CONSTRAINT account_budgets_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.ledger_accounts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.account_budgets
    ADD CONSTRAINT account_budgets_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.account_budgets
    ADD CONSTRAINT account_budgets_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.account_budgets
    ADD CONSTRAINT account_budgets_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.accounting_audit_log
    ADD CONSTRAINT accounting_audit_log_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.accounting_audit_log
    ADD CONSTRAINT accounting_audit_log_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);

ALTER TABLE ONLY public.activity_logs
    ADD CONSTRAINT activity_logs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.agent_credentials
    ADD CONSTRAINT agent_credentials_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.sales_agents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.agent_credentials
    ADD CONSTRAINT agent_credentials_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.agent_credentials
    ADD CONSTRAINT agent_credentials_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.agent_sessions
    ADD CONSTRAINT agent_sessions_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.sales_agents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.agent_sessions
    ADD CONSTRAINT agent_sessions_credential_id_fkey FOREIGN KEY (credential_id) REFERENCES public.agent_credentials(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.agent_sessions
    ADD CONSTRAINT agent_sessions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.alert_rules
    ADD CONSTRAINT alert_rules_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.alert_rules
    ADD CONSTRAINT alert_rules_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);

ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_accounting_detail_id_fkey FOREIGN KEY (accounting_detail_id) REFERENCES public.tafsili_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_ledger_account_id_fkey FOREIGN KEY (ledger_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.bank_accounts
    ADD CONSTRAINT bank_accounts_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_match_links
    ADD CONSTRAINT bank_match_links_bank_transaction_id_fkey FOREIGN KEY (bank_transaction_id) REFERENCES public.bank_transactions(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_match_links
    ADD CONSTRAINT bank_match_links_journal_line_id_fkey FOREIGN KEY (journal_line_id) REFERENCES public.journal_lines(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_match_links
    ADD CONSTRAINT bank_match_links_matched_by_fkey FOREIGN KEY (matched_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.bank_match_links
    ADD CONSTRAINT bank_match_links_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_reconciliations
    ADD CONSTRAINT bank_reconciliations_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_reconciliations
    ADD CONSTRAINT bank_reconciliations_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.bank_reconciliations
    ADD CONSTRAINT bank_reconciliations_statement_id_fkey FOREIGN KEY (statement_id) REFERENCES public.bank_statements(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.bank_reconciliations
    ADD CONSTRAINT bank_reconciliations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_statement_lines
    ADD CONSTRAINT bank_statement_lines_matched_transaction_id_fkey FOREIGN KEY (matched_transaction_id) REFERENCES public.treasury_transactions(id);

ALTER TABLE ONLY public.bank_statement_lines
    ADD CONSTRAINT bank_statement_lines_statement_id_fkey FOREIGN KEY (statement_id) REFERENCES public.bank_statements(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_statements
    ADD CONSTRAINT bank_statements_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.bank_statements
    ADD CONSTRAINT bank_statements_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_transactions
    ADD CONSTRAINT bank_transactions_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_transactions
    ADD CONSTRAINT bank_transactions_statement_id_fkey FOREIGN KEY (statement_id) REFERENCES public.bank_statements(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bank_transactions
    ADD CONSTRAINT bank_transactions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bills_of_materials
    ADD CONSTRAINT bills_of_materials_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.bills_of_materials
    ADD CONSTRAINT bills_of_materials_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bom_items
    ADD CONSTRAINT bom_items_bom_id_fkey FOREIGN KEY (bom_id) REFERENCES public.bills_of_materials(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.bom_items
    ADD CONSTRAINT bom_items_component_product_id_fkey FOREIGN KEY (component_product_id) REFERENCES public.products(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.bom_items
    ADD CONSTRAINT bom_items_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.cash_boxes
    ADD CONSTRAINT cash_boxes_accounting_detail_id_fkey FOREIGN KEY (accounting_detail_id) REFERENCES public.tafsili_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.cash_boxes
    ADD CONSTRAINT cash_boxes_ledger_account_id_fkey FOREIGN KEY (ledger_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.cash_boxes
    ADD CONSTRAINT cash_boxes_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.check_events
    ADD CONSTRAINT check_events_check_id_fkey FOREIGN KEY (check_id) REFERENCES public.checks(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.check_events
    ADD CONSTRAINT check_events_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.check_events
    ADD CONSTRAINT check_events_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.check_events
    ADD CONSTRAINT check_events_related_bank_account_id_fkey FOREIGN KEY (related_bank_account_id) REFERENCES public.bank_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.check_events
    ADD CONSTRAINT check_events_related_counterparty_id_fkey FOREIGN KEY (related_counterparty_id) REFERENCES public.floating_subs(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.check_events
    ADD CONSTRAINT check_events_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.checks
    ADD CONSTRAINT checks_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.checks
    ADD CONSTRAINT checks_counterparty_id_fkey FOREIGN KEY (counterparty_id) REFERENCES public.floating_subs(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.checks
    ADD CONSTRAINT checks_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.checks
    ADD CONSTRAINT checks_notes_account_id_fkey FOREIGN KEY (notes_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.checks
    ADD CONSTRAINT checks_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.cheque_books
    ADD CONSTRAINT cheque_books_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.cheque_books
    ADD CONSTRAINT cheque_books_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.cheques
    ADD CONSTRAINT cheques_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.cheques
    ADD CONSTRAINT cheques_bounce_journal_entry_id_fkey FOREIGN KEY (bounce_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.cheques
    ADD CONSTRAINT cheques_cheque_book_id_fkey FOREIGN KEY (cheque_book_id) REFERENCES public.cheque_books(id);

ALTER TABLE ONLY public.cheques
    ADD CONSTRAINT cheques_deposited_to_account_id_fkey FOREIGN KEY (deposited_to_account_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.cheques
    ADD CONSTRAINT cheques_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.cheques
    ADD CONSTRAINT cheques_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.coa_default_accounts
    ADD CONSTRAINT coa_default_accounts_parent_code_fkey FOREIGN KEY (parent_code) REFERENCES public.coa_default_accounts(code);

ALTER TABLE ONLY public.coa_default_moen_tafsili_types
    ADD CONSTRAINT coa_default_moen_tafsili_types_moen_code_fkey FOREIGN KEY (moen_code) REFERENCES public.coa_default_accounts(code);

ALTER TABLE ONLY public.coa_default_moen_tafsili_types
    ADD CONSTRAINT coa_default_moen_tafsili_types_type_id_fkey FOREIGN KEY (type_id) REFERENCES public.tafsili_types(id);

ALTER TABLE ONLY public.coa_default_tafsilis
    ADD CONSTRAINT coa_default_tafsilis_moen_code_fkey FOREIGN KEY (moen_code) REFERENCES public.coa_default_accounts(code);

ALTER TABLE ONLY public.coa_default_tafsilis
    ADD CONSTRAINT coa_default_tafsilis_type_id_fkey FOREIGN KEY (type_id) REFERENCES public.tafsili_types(id);

ALTER TABLE ONLY public.commission_rules
    ADD CONSTRAINT commission_rules_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.sales_agents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.commission_rules
    ADD CONSTRAINT commission_rules_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.commissions
    ADD CONSTRAINT commissions_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.sales_agents(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.commissions
    ADD CONSTRAINT commissions_approved_by_fkey FOREIGN KEY (approved_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.commissions
    ADD CONSTRAINT commissions_paid_by_fkey FOREIGN KEY (paid_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.commissions
    ADD CONSTRAINT commissions_payment_journal_id_fkey FOREIGN KEY (payment_journal_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.commissions
    ADD CONSTRAINT commissions_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.commissions
    ADD CONSTRAINT commissions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.company_posting_overrides
    ADD CONSTRAINT company_posting_overrides_moen_id_fkey FOREIGN KEY (moen_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.company_posting_overrides
    ADD CONSTRAINT company_posting_overrides_tafsili_id_fkey FOREIGN KEY (tafsili_id) REFERENCES public.tafsili_accounts(id);

ALTER TABLE ONLY public.company_posting_overrides
    ADD CONSTRAINT company_posting_overrides_template_line_id_fkey FOREIGN KEY (template_line_id) REFERENCES public.posting_template_lines(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.company_posting_overrides
    ADD CONSTRAINT company_posting_overrides_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.company_posting_overrides
    ADD CONSTRAINT company_posting_overrides_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.cost_center_details
    ADD CONSTRAINT cost_center_details_floating_sub_id_fkey FOREIGN KEY (floating_sub_id) REFERENCES public.floating_subs(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.cost_center_details
    ADD CONSTRAINT cost_center_details_manager_user_id_fkey FOREIGN KEY (manager_user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.cost_center_details
    ADD CONSTRAINT cost_center_details_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.coupon_usages
    ADD CONSTRAINT coupon_usages_coupon_id_fkey FOREIGN KEY (coupon_id) REFERENCES public.discount_coupons(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.coupon_usages
    ADD CONSTRAINT coupon_usages_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES public.floating_subs(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.coupon_usages
    ADD CONSTRAINT coupon_usages_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.coupon_usages
    ADD CONSTRAINT coupon_usages_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.customer_order_lines
    ADD CONSTRAINT customer_order_lines_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.customer_orders(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.customer_order_lines
    ADD CONSTRAINT customer_order_lines_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT customer_orders_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES public.customers(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT customer_orders_payment_transaction_id_fkey FOREIGN KEY (payment_transaction_id) REFERENCES public.payment_transactions(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT customer_orders_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT customer_orders_shipping_method_id_fkey FOREIGN KEY (shipping_method_id) REFERENCES public.shipping_methods(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT customer_orders_stage_id_fkey FOREIGN KEY (stage_id) REFERENCES public.order_stages(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.customer_orders
    ADD CONSTRAINT customer_orders_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_accounting_detail_id_fkey FOREIGN KEY (accounting_detail_id) REFERENCES public.tafsili_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_receivable_account_id_fkey FOREIGN KEY (receivable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.customers
    ADD CONSTRAINT customers_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.dimension_budgets
    ADD CONSTRAINT dimension_budgets_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.ledger_accounts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.dimension_budgets
    ADD CONSTRAINT dimension_budgets_dimension_type_id_fkey FOREIGN KEY (dimension_type_id) REFERENCES public.dimension_types(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.dimension_budgets
    ADD CONSTRAINT dimension_budgets_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.dimension_budgets
    ADD CONSTRAINT dimension_budgets_floating_sub_id_fkey FOREIGN KEY (floating_sub_id) REFERENCES public.floating_subs(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.dimension_budgets
    ADD CONSTRAINT dimension_budgets_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.dimension_types
    ADD CONSTRAINT dimension_types_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.discount_coupons
    ADD CONSTRAINT discount_coupons_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.discount_coupons
    ADD CONSTRAINT discount_coupons_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.entry_templates
    ADD CONSTRAINT entry_templates_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.entry_templates
    ADD CONSTRAINT entry_templates_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.exchange_rates
    ADD CONSTRAINT exchange_rates_from_currency_fkey FOREIGN KEY (from_currency) REFERENCES public.currencies(code);

ALTER TABLE ONLY public.exchange_rates
    ADD CONSTRAINT exchange_rates_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.exchange_rates
    ADD CONSTRAINT exchange_rates_to_currency_fkey FOREIGN KEY (to_currency) REFERENCES public.currencies(code);

ALTER TABLE ONLY public.fa_assets
    ADD CONSTRAINT fa_assets_category_id_fkey FOREIGN KEY (category_id) REFERENCES public.fa_categories(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.fa_assets
    ADD CONSTRAINT fa_assets_custodian_employee_id_fkey FOREIGN KEY (custodian_employee_id) REFERENCES public.pay_employees(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fa_assets
    ADD CONSTRAINT fa_assets_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.fa_categories
    ADD CONSTRAINT fa_categories_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.fa_depreciation_lines
    ADD CONSTRAINT fa_depreciation_lines_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.fa_assets(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.fa_depreciation_lines
    ADD CONSTRAINT fa_depreciation_lines_category_id_fkey FOREIGN KEY (category_id) REFERENCES public.fa_categories(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.fa_depreciation_lines
    ADD CONSTRAINT fa_depreciation_lines_period_id_fkey FOREIGN KEY (period_id) REFERENCES public.fa_depreciation_periods(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.fa_depreciation_lines
    ADD CONSTRAINT fa_depreciation_lines_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.fa_depreciation_periods
    ADD CONSTRAINT fa_depreciation_periods_finalized_by_fkey FOREIGN KEY (finalized_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fa_depreciation_periods
    ADD CONSTRAINT fa_depreciation_periods_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fa_depreciation_periods
    ADD CONSTRAINT fa_depreciation_periods_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.fa_disposals
    ADD CONSTRAINT fa_disposals_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.fa_assets(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.fa_disposals
    ADD CONSTRAINT fa_disposals_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.fa_maintenance
    ADD CONSTRAINT fa_maintenance_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.fa_assets(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.fa_maintenance
    ADD CONSTRAINT fa_maintenance_performed_by_fkey FOREIGN KEY (performed_by) REFERENCES public.pay_employees(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fa_maintenance
    ADD CONSTRAINT fa_maintenance_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_closed_by_fkey FOREIGN KEY (closed_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_closing_balance_account_id_fkey FOREIGN KEY (closing_balance_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_closing_balance_sheet_entry_id_fkey FOREIGN KEY (closing_balance_sheet_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_closing_profit_loss_entry_id_fkey FOREIGN KEY (closing_profit_loss_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_closing_revenue_expense_entry_id_fkey FOREIGN KEY (closing_revenue_expense_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_current_profit_loss_account_id_fkey FOREIGN KEY (current_profit_loss_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_opening_balance_account_id_fkey FOREIGN KEY (opening_balance_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_opening_entry_id_fkey FOREIGN KEY (opening_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_retained_earnings_account_id_fkey FOREIGN KEY (retained_earnings_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.fiscal_years
    ADD CONSTRAINT fiscal_years_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT fk_pos_tx_settlement FOREIGN KEY (settlement_id) REFERENCES public.pos_settlements(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.floating_subs
    ADD CONSTRAINT floating_subs_dimension_type_id_fkey FOREIGN KEY (dimension_type_id) REFERENCES public.dimension_types(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.floating_subs
    ADD CONSTRAINT floating_subs_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.floating_subs(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.floating_subs
    ADD CONSTRAINT floating_subs_price_list_id_fkey FOREIGN KEY (price_list_id) REFERENCES public.price_lists(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.floating_subs
    ADD CONSTRAINT floating_subs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_fee_account_id_fkey FOREIGN KEY (fee_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_from_bank_id_fkey FOREIGN KEY (from_bank_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_from_cash_box_id_fkey FOREIGN KEY (from_cash_box_id) REFERENCES public.cash_boxes(id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_in_transaction_id_fkey FOREIGN KEY (in_transaction_id) REFERENCES public.treasury_transactions(id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_out_transaction_id_fkey FOREIGN KEY (out_transaction_id) REFERENCES public.treasury_transactions(id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_to_bank_id_fkey FOREIGN KEY (to_bank_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.internal_transfers
    ADD CONSTRAINT internal_transfers_to_cash_box_id_fkey FOREIGN KEY (to_cash_box_id) REFERENCES public.cash_boxes(id);

ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_batches
    ADD CONSTRAINT inventory_batches_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.inventory_document_lines
    ADD CONSTRAINT inventory_document_lines_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.inventory_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_document_lines
    ADD CONSTRAINT inventory_document_lines_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id);

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_counterparty_account_id_fkey FOREIGN KEY (counterparty_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_destination_warehouse_id_fkey FOREIGN KEY (destination_warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_reversal_journal_entry_id_fkey FOREIGN KEY (reversal_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_source_warehouse_id_fkey FOREIGN KEY (source_warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.inventory_documents
    ADD CONSTRAINT inventory_documents_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_serials
    ADD CONSTRAINT inventory_serials_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES public.inventory_batches(id);

ALTER TABLE ONLY public.inventory_serials
    ADD CONSTRAINT inventory_serials_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_serials
    ADD CONSTRAINT inventory_serials_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.inventory_serials
    ADD CONSTRAINT inventory_serials_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_cash_account_id_fkey FOREIGN KEY (default_cash_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_cogs_account_id_fkey FOREIGN KEY (default_cogs_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_inventory_account_id_fkey FOREIGN KEY (default_inventory_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_inventory_gain_account_id_fkey FOREIGN KEY (default_inventory_gain_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_inventory_loss_account_id_fkey FOREIGN KEY (default_inventory_loss_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_purchase_payable_account_id_fkey FOREIGN KEY (default_purchase_payable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_revenue_account_id_fkey FOREIGN KEY (default_revenue_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_default_sales_receivable_account_id_fkey FOREIGN KEY (default_sales_receivable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.inventory_settings
    ADD CONSTRAINT inventory_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_aggregations
    ADD CONSTRAINT journal_aggregations_aggregate_entry_id_fkey FOREIGN KEY (aggregate_entry_id) REFERENCES public.journal_entries(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_aggregations
    ADD CONSTRAINT journal_aggregations_source_entry_id_fkey FOREIGN KEY (source_entry_id) REFERENCES public.journal_entries(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_deleted_by_fkey FOREIGN KEY (deleted_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_posted_by_fkey FOREIGN KEY (posted_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_posting_document_type_id_fkey FOREIGN KEY (posting_document_type_id) REFERENCES public.posting_document_types(id);

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.journal_entries
    ADD CONSTRAINT journal_entries_voided_by_fkey FOREIGN KEY (voided_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.journal_entry_attachments
    ADD CONSTRAINT journal_entry_attachments_entry_id_fkey FOREIGN KEY (entry_id) REFERENCES public.journal_entries(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_entry_attachments
    ADD CONSTRAINT journal_entry_attachments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_entry_attachments
    ADD CONSTRAINT journal_entry_attachments_uploaded_by_fkey FOREIGN KEY (uploaded_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.journal_line_dimensions
    ADD CONSTRAINT journal_line_dimensions_dimension_type_id_fkey FOREIGN KEY (dimension_type_id) REFERENCES public.dimension_types(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.journal_line_dimensions
    ADD CONSTRAINT journal_line_dimensions_floating_sub_id_fkey FOREIGN KEY (floating_sub_id) REFERENCES public.floating_subs(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.journal_line_dimensions
    ADD CONSTRAINT journal_line_dimensions_line_id_fkey FOREIGN KEY (line_id) REFERENCES public.journal_lines(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_line_tafsilis
    ADD CONSTRAINT journal_line_tafsilis_line_id_fkey FOREIGN KEY (line_id) REFERENCES public.journal_lines(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_line_tafsilis
    ADD CONSTRAINT journal_line_tafsilis_tafsili_id_fkey FOREIGN KEY (tafsili_id) REFERENCES public.tafsili_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.journal_lines
    ADD CONSTRAINT journal_lines_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.ledger_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.journal_lines
    ADD CONSTRAINT journal_lines_currency_code_fkey FOREIGN KEY (currency_code) REFERENCES public.currencies(code);

ALTER TABLE ONLY public.journal_lines
    ADD CONSTRAINT journal_lines_entry_id_fkey FOREIGN KEY (entry_id) REFERENCES public.journal_entries(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_lines
    ADD CONSTRAINT journal_lines_template_line_id_fkey FOREIGN KEY (template_line_id) REFERENCES public.posting_template_lines(id);

ALTER TABLE ONLY public.journal_sequences
    ADD CONSTRAINT journal_sequences_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.journal_sequences
    ADD CONSTRAINT journal_sequences_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ledger_accounts
    ADD CONSTRAINT ledger_accounts_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.ledger_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.ledger_accounts
    ADD CONSTRAINT ledger_accounts_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.manufacturing_settings
    ADD CONSTRAINT manufacturing_settings_labor_account_id_fkey FOREIGN KEY (labor_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.manufacturing_settings
    ADD CONSTRAINT manufacturing_settings_overhead_account_id_fkey FOREIGN KEY (overhead_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.manufacturing_settings
    ADD CONSTRAINT manufacturing_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.marketer_attributions
    ADD CONSTRAINT marketer_attributions_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.marketer_attributions
    ADD CONSTRAINT marketer_attributions_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES public.floating_subs(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.marketer_attributions
    ADD CONSTRAINT marketer_attributions_marketer_agent_id_fkey FOREIGN KEY (marketer_agent_id) REFERENCES public.sales_agents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.marketer_attributions
    ADD CONSTRAINT marketer_attributions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.material_issue_items
    ADD CONSTRAINT material_issue_items_issue_id_fkey FOREIGN KEY (issue_id) REFERENCES public.material_issues(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.material_issue_items
    ADD CONSTRAINT material_issue_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.material_issue_items
    ADD CONSTRAINT material_issue_items_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.material_issues
    ADD CONSTRAINT material_issues_production_order_id_fkey FOREIGN KEY (production_order_id) REFERENCES public.production_orders(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.material_issues
    ADD CONSTRAINT material_issues_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.material_issues
    ADD CONSTRAINT material_issues_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.moadian_config
    ADD CONSTRAINT moadian_config_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.moadian_submissions
    ADD CONSTRAINT moadian_submissions_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.moadian_submissions
    ADD CONSTRAINT moadian_submissions_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.moadian_submissions
    ADD CONSTRAINT moadian_submissions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.module_dependencies
    ADD CONSTRAINT module_dependencies_module_code_fkey FOREIGN KEY (module_code) REFERENCES public.modules(code) ON DELETE CASCADE;

ALTER TABLE ONLY public.module_dependencies
    ADD CONSTRAINT module_dependencies_requires_fkey FOREIGN KEY (requires) REFERENCES public.modules(code) ON DELETE CASCADE;

ALTER TABLE ONLY public.module_features
    ADD CONSTRAINT module_features_module_code_fkey FOREIGN KEY (module_code) REFERENCES public.modules(code) ON DELETE CASCADE;

ALTER TABLE ONLY public.module_prices
    ADD CONSTRAINT module_prices_module_code_fkey FOREIGN KEY (module_code) REFERENCES public.modules(code) ON DELETE CASCADE;

ALTER TABLE ONLY public.moen_tafsili_types
    ADD CONSTRAINT moen_tafsili_types_moen_id_fkey FOREIGN KEY (moen_id) REFERENCES public.ledger_accounts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.moen_tafsili_types
    ADD CONSTRAINT moen_tafsili_types_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.moen_tafsili_types
    ADD CONSTRAINT moen_tafsili_types_type_id_fkey FOREIGN KEY (type_id) REFERENCES public.tafsili_types(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.notification_preferences
    ADD CONSTRAINT notification_preferences_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.notification_preferences
    ADD CONSTRAINT notification_preferences_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.notification_reads
    ADD CONSTRAINT notification_reads_notification_id_fkey FOREIGN KEY (notification_id) REFERENCES public.notifications(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.notification_reads
    ADD CONSTRAINT notification_reads_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.order_stage_history
    ADD CONSTRAINT order_stage_history_stage_id_fkey FOREIGN KEY (stage_id) REFERENCES public.order_stages(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.order_stage_history
    ADD CONSTRAINT order_stage_history_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.order_stages
    ADD CONSTRAINT order_stages_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_contracts
    ADD CONSTRAINT pay_contracts_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES public.pay_employees(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pay_contracts
    ADD CONSTRAINT pay_contracts_position_id_fkey FOREIGN KEY (position_id) REFERENCES public.pay_positions(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_contracts
    ADD CONSTRAINT pay_contracts_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_departments
    ADD CONSTRAINT pay_departments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_employees
    ADD CONSTRAINT pay_employees_accounting_detail_id_fkey FOREIGN KEY (accounting_detail_id) REFERENCES public.tafsili_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pay_employees
    ADD CONSTRAINT pay_employees_department_id_fkey FOREIGN KEY (department_id) REFERENCES public.pay_departments(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_employees
    ADD CONSTRAINT pay_employees_position_id_fkey FOREIGN KEY (position_id) REFERENCES public.pay_positions(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_employees
    ADD CONSTRAINT pay_employees_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_loans
    ADD CONSTRAINT pay_loans_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES public.pay_employees(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pay_loans
    ADD CONSTRAINT pay_loans_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_periods
    ADD CONSTRAINT pay_periods_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_periods
    ADD CONSTRAINT pay_periods_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_positions
    ADD CONSTRAINT pay_positions_department_id_fkey FOREIGN KEY (department_id) REFERENCES public.pay_departments(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_positions
    ADD CONSTRAINT pay_positions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_employer_insurance_account_id_fkey FOREIGN KEY (employer_insurance_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_insurance_payable_account_id_fkey FOREIGN KEY (insurance_payable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_loan_receivable_account_id_fkey FOREIGN KEY (loan_receivable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_salary_expense_account_id_fkey FOREIGN KEY (salary_expense_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_salary_payable_account_id_fkey FOREIGN KEY (salary_payable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_tax_payable_account_id_fkey FOREIGN KEY (tax_payable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pay_settings
    ADD CONSTRAINT pay_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_slips
    ADD CONSTRAINT pay_slips_contract_id_fkey FOREIGN KEY (contract_id) REFERENCES public.pay_contracts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pay_slips
    ADD CONSTRAINT pay_slips_employee_id_fkey FOREIGN KEY (employee_id) REFERENCES public.pay_employees(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pay_slips
    ADD CONSTRAINT pay_slips_period_id_fkey FOREIGN KEY (period_id) REFERENCES public.pay_periods(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pay_slips
    ADD CONSTRAINT pay_slips_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.payment_gateways
    ADD CONSTRAINT payment_gateways_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.payment_gateways
    ADD CONSTRAINT payment_gateways_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.payment_transactions
    ADD CONSTRAINT payment_transactions_gateway_id_fkey FOREIGN KEY (gateway_id) REFERENCES public.payment_gateways(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.payment_transactions
    ADD CONSTRAINT payment_transactions_order_id_fkey FOREIGN KEY (order_id) REFERENCES public.customer_orders(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.payment_transactions
    ADD CONSTRAINT payment_transactions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.period_locks
    ADD CONSTRAINT period_locks_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.period_locks
    ADD CONSTRAINT period_locks_locked_by_fkey FOREIGN KEY (locked_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.period_locks
    ADD CONSTRAINT period_locks_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_module_code_fkey FOREIGN KEY (module_code) REFERENCES public.modules(code);

ALTER TABLE ONLY public.plan_modules
    ADD CONSTRAINT plan_modules_module_code_fkey FOREIGN KEY (module_code) REFERENCES public.modules(code);

ALTER TABLE ONLY public.plan_modules
    ADD CONSTRAINT plan_modules_plan_id_fkey FOREIGN KEY (plan_id) REFERENCES public.plans(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_cashiers
    ADD CONSTRAINT pos_cashiers_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_cashiers
    ADD CONSTRAINT pos_cashiers_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_cashiers
    ADD CONSTRAINT pos_cashiers_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_floating_sub_id_fkey FOREIGN KEY (floating_sub_id) REFERENCES public.floating_subs(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_receivable_account_id_fkey FOREIGN KEY (receivable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_devices
    ADD CONSTRAINT pos_devices_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_payments
    ADD CONSTRAINT pos_payments_pos_sale_id_fkey FOREIGN KEY (pos_sale_id) REFERENCES public.pos_sales(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_payments
    ADD CONSTRAINT pos_payments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_card_account_id_fkey FOREIGN KEY (card_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_cash_account_id_fkey FOREIGN KEY (cash_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_cash_box_id_fkey FOREIGN KEY (cash_box_id) REFERENCES public.cash_boxes(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_revenue_account_id_fkey FOREIGN KEY (revenue_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_registers
    ADD CONSTRAINT pos_registers_vat_account_id_fkey FOREIGN KEY (vat_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_cashier_id_fkey FOREIGN KEY (cashier_id) REFERENCES public.pos_cashiers(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_register_id_fkey FOREIGN KEY (register_id) REFERENCES public.pos_registers(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_returned_document_id_fkey FOREIGN KEY (returned_document_id) REFERENCES public.sales_documents(id);

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.pos_sessions(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_sales
    ADD CONSTRAINT pos_sales_voided_by_fkey FOREIGN KEY (voided_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_sessions
    ADD CONSTRAINT pos_sessions_cashier_id_fkey FOREIGN KEY (cashier_id) REFERENCES public.pos_cashiers(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_sessions
    ADD CONSTRAINT pos_sessions_register_id_fkey FOREIGN KEY (register_id) REFERENCES public.pos_registers(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_sessions
    ADD CONSTRAINT pos_sessions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_settlement_items
    ADD CONSTRAINT pos_settlement_items_settlement_id_fkey FOREIGN KEY (settlement_id) REFERENCES public.pos_settlements(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_settlement_items
    ADD CONSTRAINT pos_settlement_items_transaction_id_fkey FOREIGN KEY (transaction_id) REFERENCES public.pos_transactions(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_bank_transaction_id_fkey FOREIGN KEY (bank_transaction_id) REFERENCES public.bank_transactions(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_device_id_fkey FOREIGN KEY (device_id) REFERENCES public.pos_devices(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_settlements
    ADD CONSTRAINT pos_settlements_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_device_id_fkey FOREIGN KEY (device_id) REFERENCES public.pos_devices(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_related_customer_id_fkey FOREIGN KEY (related_customer_id) REFERENCES public.floating_subs(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_reversal_journal_entry_id_fkey FOREIGN KEY (reversal_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.pos_transactions
    ADD CONSTRAINT pos_transactions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.posting_contract_fields
    ADD CONSTRAINT posting_contract_fields_document_type_id_fkey FOREIGN KEY (document_type_id) REFERENCES public.posting_document_types(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.posting_contract_fields
    ADD CONSTRAINT posting_contract_fields_field_id_fkey FOREIGN KEY (field_id) REFERENCES public.posting_field_definitions(id);

ALTER TABLE ONLY public.posting_rules
    ADD CONSTRAINT posting_rules_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.posting_rules
    ADD CONSTRAINT posting_rules_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.posting_template_lines
    ADD CONSTRAINT posting_template_lines_amount_field_id_fkey FOREIGN KEY (amount_field_id) REFERENCES public.posting_field_definitions(id);

ALTER TABLE ONLY public.posting_template_lines
    ADD CONSTRAINT posting_template_lines_default_moen_code_fkey FOREIGN KEY (default_moen_code) REFERENCES public.coa_default_accounts(code);

ALTER TABLE ONLY public.posting_template_lines
    ADD CONSTRAINT posting_template_lines_default_tafsili_id_fkey FOREIGN KEY (default_tafsili_id) REFERENCES public.coa_default_tafsilis(id);

ALTER TABLE ONLY public.posting_template_lines
    ADD CONSTRAINT posting_template_lines_detail_field_id_fkey FOREIGN KEY (detail_field_id) REFERENCES public.posting_field_definitions(id);

ALTER TABLE ONLY public.posting_template_lines
    ADD CONSTRAINT posting_template_lines_document_type_id_fkey FOREIGN KEY (document_type_id) REFERENCES public.posting_document_types(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.price_list_items
    ADD CONSTRAINT price_list_items_price_list_id_fkey FOREIGN KEY (price_list_id) REFERENCES public.price_lists(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.price_list_items
    ADD CONSTRAINT price_list_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.price_list_items
    ADD CONSTRAINT price_list_items_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.price_lists
    ADD CONSTRAINT price_lists_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.price_lists
    ADD CONSTRAINT price_lists_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_categories
    ADD CONSTRAINT product_categories_parent_id_fkey FOREIGN KEY (parent_id) REFERENCES public.product_categories(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.product_categories
    ADD CONSTRAINT product_categories_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_images
    ADD CONSTRAINT product_images_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_images
    ADD CONSTRAINT product_images_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_locations
    ADD CONSTRAINT product_locations_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_locations
    ADD CONSTRAINT product_locations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_locations
    ADD CONSTRAINT product_locations_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.product_locations
    ADD CONSTRAINT product_locations_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_option_values
    ADD CONSTRAINT product_option_values_option_id_fkey FOREIGN KEY (option_id) REFERENCES public.product_options(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_options
    ADD CONSTRAINT product_options_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_options
    ADD CONSTRAINT product_options_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_storefront
    ADD CONSTRAINT product_storefront_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_storefront
    ADD CONSTRAINT product_storefront_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_units
    ADD CONSTRAINT product_units_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.product_units
    ADD CONSTRAINT product_units_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.production_order_costs
    ADD CONSTRAINT production_order_costs_production_order_id_fkey FOREIGN KEY (production_order_id) REFERENCES public.production_orders(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.production_order_costs
    ADD CONSTRAINT production_order_costs_source_account_id_fkey FOREIGN KEY (source_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.production_order_costs
    ADD CONSTRAINT production_order_costs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_bom_id_fkey FOREIGN KEY (bom_id) REFERENCES public.bills_of_materials(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_destination_warehouse_id_fkey FOREIGN KEY (destination_warehouse_id) REFERENCES public.warehouses(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_sales_line_id_fkey FOREIGN KEY (sales_line_id) REFERENCES public.sales_document_lines(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_source_warehouse_id_fkey FOREIGN KEY (source_warehouse_id) REFERENCES public.warehouses(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.production_orders
    ADD CONSTRAINT production_orders_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.production_receipts
    ADD CONSTRAINT production_receipts_production_order_id_fkey FOREIGN KEY (production_order_id) REFERENCES public.production_orders(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.production_receipts
    ADD CONSTRAINT production_receipts_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.production_receipts
    ADD CONSTRAINT production_receipts_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_category_id_fkey FOREIGN KEY (category_id) REFERENCES public.product_categories(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_cogs_account_id_fkey FOREIGN KEY (cogs_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_inventory_account_id_fkey FOREIGN KEY (inventory_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_parent_product_id_fkey FOREIGN KEY (parent_product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_revenue_account_id_fkey FOREIGN KEY (revenue_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.products
    ADD CONSTRAINT products_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.purchase_document_lines
    ADD CONSTRAINT purchase_document_lines_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.purchase_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.purchase_document_lines
    ADD CONSTRAINT purchase_document_lines_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id);

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_inventory_doc_id_fkey FOREIGN KEY (inventory_doc_id) REFERENCES public.inventory_documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_parent_document_id_fkey FOREIGN KEY (parent_document_id) REFERENCES public.purchase_documents(id);

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_reversal_journal_entry_id_fkey FOREIGN KEY (reversal_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_supplier_id_fkey FOREIGN KEY (supplier_id) REFERENCES public.suppliers(id);

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.purchase_documents
    ADD CONSTRAINT purchase_documents_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.purchase_payment_allocations
    ADD CONSTRAINT purchase_payment_allocations_payment_id_fkey FOREIGN KEY (payment_id) REFERENCES public.purchase_payments(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.purchase_payment_allocations
    ADD CONSTRAINT purchase_payment_allocations_purchase_document_id_fkey FOREIGN KEY (purchase_document_id) REFERENCES public.purchase_documents(id);

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_cash_account_id_fkey FOREIGN KEY (cash_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_purchase_document_id_fkey FOREIGN KEY (purchase_document_id) REFERENCES public.purchase_documents(id);

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_reversal_journal_entry_id_fkey FOREIGN KEY (reversal_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_supplier_id_fkey FOREIGN KEY (supplier_id) REFERENCES public.suppliers(id);

ALTER TABLE ONLY public.purchase_payments
    ADD CONSTRAINT purchase_payments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.purchases_settings
    ADD CONSTRAINT purchases_settings_default_cash_account_id_fkey FOREIGN KEY (default_cash_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.purchases_settings
    ADD CONSTRAINT purchases_settings_default_payable_account_id_fkey FOREIGN KEY (default_payable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.purchases_settings
    ADD CONSTRAINT purchases_settings_default_purchase_account_id_fkey FOREIGN KEY (default_purchase_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.purchases_settings
    ADD CONSTRAINT purchases_settings_default_tax_account_id_fkey FOREIGN KEY (default_tax_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.purchases_settings
    ADD CONSTRAINT purchases_settings_default_warehouse_id_fkey FOREIGN KEY (default_warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.purchases_settings
    ADD CONSTRAINT purchases_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.recurring_entries
    ADD CONSTRAINT recurring_entries_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.recurring_entries
    ADD CONSTRAINT recurring_entries_template_id_fkey FOREIGN KEY (template_id) REFERENCES public.entry_templates(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.recurring_entries
    ADD CONSTRAINT recurring_entries_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_permission_id_fkey FOREIGN KEY (permission_id) REFERENCES public.permissions(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_agents
    ADD CONSTRAINT sales_agents_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_agents
    ADD CONSTRAINT sales_agents_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_agents
    ADD CONSTRAINT sales_agents_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_document_agents
    ADD CONSTRAINT sales_document_agents_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.sales_agents(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.sales_document_agents
    ADD CONSTRAINT sales_document_agents_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_document_agents
    ADD CONSTRAINT sales_document_agents_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_document_lines
    ADD CONSTRAINT sales_document_lines_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.sales_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_document_lines
    ADD CONSTRAINT sales_document_lines_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_auto_payment_id_fkey FOREIGN KEY (auto_payment_id) REFERENCES public.sales_payments(id);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_coupon_id_fkey FOREIGN KEY (coupon_id) REFERENCES public.discount_coupons(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES public.customers(id);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_inventory_doc_id_fkey FOREIGN KEY (inventory_doc_id) REFERENCES public.inventory_documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_parent_document_id_fkey FOREIGN KEY (parent_document_id) REFERENCES public.sales_documents(id);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_price_list_id_fkey FOREIGN KEY (price_list_id) REFERENCES public.price_lists(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_reversal_journal_entry_id_fkey FOREIGN KEY (reversal_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_sales_agent_id_fkey FOREIGN KEY (sales_agent_id) REFERENCES public.sales_agents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_settlement_account_id_fkey FOREIGN KEY (settlement_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_stage_id_fkey FOREIGN KEY (stage_id) REFERENCES public.order_stages(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_documents
    ADD CONSTRAINT sales_documents_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.sales_line_attachments
    ADD CONSTRAINT sales_line_attachments_line_id_fkey FOREIGN KEY (line_id) REFERENCES public.sales_document_lines(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_line_attachments
    ADD CONSTRAINT sales_line_attachments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_payment_allocations
    ADD CONSTRAINT sales_payment_allocations_payment_id_fkey FOREIGN KEY (payment_id) REFERENCES public.sales_payments(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_payment_allocations
    ADD CONSTRAINT sales_payment_allocations_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id);

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_cash_account_id_fkey FOREIGN KEY (cash_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES public.customers(id);

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_reversal_journal_entry_id_fkey FOREIGN KEY (reversal_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_sales_document_id_fkey FOREIGN KEY (sales_document_id) REFERENCES public.sales_documents(id);

ALTER TABLE ONLY public.sales_payments
    ADD CONSTRAINT sales_payments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_commission_expense_account_id_fkey FOREIGN KEY (commission_expense_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_commission_payable_account_id_fkey FOREIGN KEY (commission_payable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_default_cash_account_id_fkey FOREIGN KEY (default_cash_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_default_discount_account_id_fkey FOREIGN KEY (default_discount_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_default_receivable_account_id_fkey FOREIGN KEY (default_receivable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_default_revenue_account_id_fkey FOREIGN KEY (default_revenue_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_default_tax_payable_account_id_fkey FOREIGN KEY (default_tax_payable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_default_warehouse_id_fkey FOREIGN KEY (default_warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.sales_settings
    ADD CONSTRAINT sales_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_settlement_lines
    ADD CONSTRAINT sales_settlement_lines_auto_payment_id_fkey FOREIGN KEY (auto_payment_id) REFERENCES public.sales_payments(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_settlement_lines
    ADD CONSTRAINT sales_settlement_lines_cash_account_id_fkey FOREIGN KEY (cash_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.sales_settlement_lines
    ADD CONSTRAINT sales_settlement_lines_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.sales_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.sales_settlement_lines
    ADD CONSTRAINT sales_settlement_lines_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.shipping_methods
    ADD CONSTRAINT shipping_methods_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_count_lines
    ADD CONSTRAINT stock_count_lines_count_id_fkey FOREIGN KEY (count_id) REFERENCES public.stock_counts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_count_lines
    ADD CONSTRAINT stock_count_lines_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id);

ALTER TABLE ONLY public.stock_count_lines
    ADD CONSTRAINT stock_count_lines_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_counts
    ADD CONSTRAINT stock_counts_adjustment_in_doc_id_fkey FOREIGN KEY (adjustment_in_doc_id) REFERENCES public.inventory_documents(id);

ALTER TABLE ONLY public.stock_counts
    ADD CONSTRAINT stock_counts_adjustment_out_doc_id_fkey FOREIGN KEY (adjustment_out_doc_id) REFERENCES public.inventory_documents(id);

ALTER TABLE ONLY public.stock_counts
    ADD CONSTRAINT stock_counts_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.stock_counts
    ADD CONSTRAINT stock_counts_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_counts
    ADD CONSTRAINT stock_counts_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.stock_items
    ADD CONSTRAINT stock_items_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_items
    ADD CONSTRAINT stock_items_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_items
    ADD CONSTRAINT stock_items_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_movements
    ADD CONSTRAINT stock_movements_batch_id_fkey FOREIGN KEY (batch_id) REFERENCES public.inventory_batches(id);

ALTER TABLE ONLY public.stock_movements
    ADD CONSTRAINT stock_movements_document_id_fkey FOREIGN KEY (document_id) REFERENCES public.inventory_documents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_movements
    ADD CONSTRAINT stock_movements_document_line_id_fkey FOREIGN KEY (document_line_id) REFERENCES public.inventory_document_lines(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_movements
    ADD CONSTRAINT stock_movements_product_id_fkey FOREIGN KEY (product_id) REFERENCES public.products(id);

ALTER TABLE ONLY public.stock_movements
    ADD CONSTRAINT stock_movements_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.stock_movements
    ADD CONSTRAINT stock_movements_warehouse_id_fkey FOREIGN KEY (warehouse_id) REFERENCES public.warehouses(id);

ALTER TABLE ONLY public.store_credit_movements
    ADD CONSTRAINT store_credit_movements_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.store_credit_movements
    ADD CONSTRAINT store_credit_movements_store_credit_id_fkey FOREIGN KEY (store_credit_id) REFERENCES public.store_credits(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.store_credit_movements
    ADD CONSTRAINT store_credit_movements_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.store_credits
    ADD CONSTRAINT store_credits_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES public.customers(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.store_credits
    ADD CONSTRAINT store_credits_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.storefront_settings
    ADD CONSTRAINT storefront_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.storefront_settings
    ADD CONSTRAINT storefront_settings_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.subscription_payments
    ADD CONSTRAINT subscription_payments_activated_subscription_id_fkey FOREIGN KEY (activated_subscription_id) REFERENCES public.subscriptions(id);

ALTER TABLE ONLY public.subscription_payments
    ADD CONSTRAINT subscription_payments_initiated_by_fkey FOREIGN KEY (initiated_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.subscription_payments
    ADD CONSTRAINT subscription_payments_plan_id_fkey FOREIGN KEY (plan_id) REFERENCES public.subscription_plans(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.subscription_payments
    ADD CONSTRAINT subscription_payments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.subscriptions
    ADD CONSTRAINT subscriptions_plan_id_fkey FOREIGN KEY (plan_id) REFERENCES public.subscription_plans(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.subscriptions
    ADD CONSTRAINT subscriptions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.suppliers
    ADD CONSTRAINT suppliers_accounting_detail_id_fkey FOREIGN KEY (accounting_detail_id) REFERENCES public.tafsili_accounts(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.suppliers
    ADD CONSTRAINT suppliers_payable_account_id_fkey FOREIGN KEY (payable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.suppliers
    ADD CONSTRAINT suppliers_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tafsili_accounts
    ADD CONSTRAINT tafsili_accounts_moen_id_fkey FOREIGN KEY (moen_id) REFERENCES public.ledger_accounts(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tafsili_accounts
    ADD CONSTRAINT tafsili_accounts_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tafsili_accounts
    ADD CONSTRAINT tafsili_accounts_type_id_fkey FOREIGN KEY (type_id) REFERENCES public.tafsili_types(id) ON DELETE RESTRICT;

ALTER TABLE ONLY public.tenant_backup_schedules
    ADD CONSTRAINT tenant_backup_schedules_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_backups
    ADD CONSTRAINT tenant_backups_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);

ALTER TABLE ONLY public.tenant_backups
    ADD CONSTRAINT tenant_backups_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_currencies
    ADD CONSTRAINT tenant_currencies_currency_code_fkey FOREIGN KEY (currency_code) REFERENCES public.system_currencies(code);

ALTER TABLE ONLY public.tenant_currencies
    ADD CONSTRAINT tenant_currencies_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_invitations
    ADD CONSTRAINT tenant_invitations_accepted_by_user_id_fkey FOREIGN KEY (accepted_by_user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_invitations
    ADD CONSTRAINT tenant_invitations_invited_by_fkey FOREIGN KEY (invited_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_invitations
    ADD CONSTRAINT tenant_invitations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_limits
    ADD CONSTRAINT tenant_limits_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_module_overrides
    ADD CONSTRAINT tenant_module_overrides_module_code_fkey FOREIGN KEY (module_code) REFERENCES public.modules(code) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_module_overrides
    ADD CONSTRAINT tenant_module_overrides_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_base_currency_code_fkey FOREIGN KEY (base_currency_code) REFERENCES public.system_currencies(code);

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_fx_gain_account_id_fkey FOREIGN KEY (fx_gain_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_fx_loss_account_id_fkey FOREIGN KEY (fx_loss_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_notes_in_collection_account_id_fkey FOREIGN KEY (notes_in_collection_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_notes_payable_account_id_fkey FOREIGN KEY (notes_payable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_notes_receivable_account_id_fkey FOREIGN KEY (notes_receivable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_pos_fee_account_id_fkey FOREIGN KEY (pos_fee_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_pos_receivable_account_id_fkey FOREIGN KEY (pos_receivable_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_pos_revenue_account_id_fkey FOREIGN KEY (pos_revenue_account_id) REFERENCES public.ledger_accounts(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tenant_settings
    ADD CONSTRAINT tenant_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_subscriptions
    ADD CONSTRAINT tenant_subscriptions_billing_period_fkey FOREIGN KEY (billing_period) REFERENCES public.billing_periods(code);

ALTER TABLE ONLY public.tenant_subscriptions
    ADD CONSTRAINT tenant_subscriptions_module_code_fkey FOREIGN KEY (module_code) REFERENCES public.modules(code);

ALTER TABLE ONLY public.tenant_subscriptions
    ADD CONSTRAINT tenant_subscriptions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_users
    ADD CONSTRAINT tenant_users_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenant_users
    ADD CONSTRAINT tenant_users_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tenants
    ADD CONSTRAINT tenants_owner_id_fkey FOREIGN KEY (owner_id) REFERENCES public.users(id);

ALTER TABLE ONLY public.ticket_attachments
    ADD CONSTRAINT ticket_attachments_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.ticket_messages(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_attachments
    ADD CONSTRAINT ticket_attachments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_attachments
    ADD CONSTRAINT ticket_attachments_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES public.tickets(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_attachments
    ADD CONSTRAINT ticket_attachments_uploaded_by_fkey FOREIGN KEY (uploaded_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.ticket_categories
    ADD CONSTRAINT ticket_categories_department_id_fkey FOREIGN KEY (department_id) REFERENCES public.ticket_departments(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.ticket_categories
    ADD CONSTRAINT ticket_categories_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_department_members
    ADD CONSTRAINT ticket_department_members_department_id_fkey FOREIGN KEY (department_id) REFERENCES public.ticket_departments(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_department_members
    ADD CONSTRAINT ticket_department_members_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_department_members
    ADD CONSTRAINT ticket_department_members_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_departments
    ADD CONSTRAINT ticket_departments_lead_user_id_fkey FOREIGN KEY (lead_user_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.ticket_departments
    ADD CONSTRAINT ticket_departments_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_events
    ADD CONSTRAINT ticket_events_actor_admin_id_fkey FOREIGN KEY (actor_admin_id) REFERENCES public.platform_admins(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.ticket_events
    ADD CONSTRAINT ticket_events_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.ticket_events
    ADD CONSTRAINT ticket_events_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_events
    ADD CONSTRAINT ticket_events_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES public.tickets(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_messages
    ADD CONSTRAINT ticket_messages_author_admin_id_fkey FOREIGN KEY (author_admin_id) REFERENCES public.platform_admins(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.ticket_messages
    ADD CONSTRAINT ticket_messages_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.ticket_messages
    ADD CONSTRAINT ticket_messages_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_messages
    ADD CONSTRAINT ticket_messages_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES public.tickets(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_participants
    ADD CONSTRAINT ticket_participants_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_participants
    ADD CONSTRAINT ticket_participants_ticket_id_fkey FOREIGN KEY (ticket_id) REFERENCES public.tickets(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_participants
    ADD CONSTRAINT ticket_participants_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_sequences
    ADD CONSTRAINT ticket_sequences_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_sla_policies
    ADD CONSTRAINT ticket_sla_policies_category_id_fkey FOREIGN KEY (category_id) REFERENCES public.ticket_categories(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.ticket_sla_policies
    ADD CONSTRAINT ticket_sla_policies_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_assignee_id_fkey FOREIGN KEY (assignee_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_category_id_fkey FOREIGN KEY (category_id) REFERENCES public.ticket_categories(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_department_id_fkey FOREIGN KEY (department_id) REFERENCES public.ticket_departments(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_platform_admin_id_fkey FOREIGN KEY (platform_admin_id) REFERENCES public.platform_admins(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_recipient_id_fkey FOREIGN KEY (recipient_id) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_requester_id_fkey FOREIGN KEY (requester_id) REFERENCES public.users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_sla_policy_id_fkey FOREIGN KEY (sla_policy_id) REFERENCES public.ticket_sla_policies(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.tickets
    ADD CONSTRAINT tickets_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.treasury_settings
    ADD CONSTRAINT treasury_settings_default_bank_account_id_fkey FOREIGN KEY (default_bank_account_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.treasury_settings
    ADD CONSTRAINT treasury_settings_default_bank_fee_account_id_fkey FOREIGN KEY (default_bank_fee_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.treasury_settings
    ADD CONSTRAINT treasury_settings_default_cash_box_id_fkey FOREIGN KEY (default_cash_box_id) REFERENCES public.cash_boxes(id);

ALTER TABLE ONLY public.treasury_settings
    ADD CONSTRAINT treasury_settings_default_cheque_payable_account_id_fkey FOREIGN KEY (default_cheque_payable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.treasury_settings
    ADD CONSTRAINT treasury_settings_default_cheque_receivable_account_id_fkey FOREIGN KEY (default_cheque_receivable_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.treasury_settings
    ADD CONSTRAINT treasury_settings_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_bank_account_id_fkey FOREIGN KEY (bank_account_id) REFERENCES public.bank_accounts(id);

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_cash_box_id_fkey FOREIGN KEY (cash_box_id) REFERENCES public.cash_boxes(id);

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_cheque_id_fkey FOREIGN KEY (cheque_id) REFERENCES public.cheques(id);

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_counterparty_account_id_fkey FOREIGN KEY (counterparty_account_id) REFERENCES public.ledger_accounts(id);

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_fiscal_year_id_fkey FOREIGN KEY (fiscal_year_id) REFERENCES public.fiscal_years(id);

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_journal_entry_id_fkey FOREIGN KEY (journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_reversal_journal_entry_id_fkey FOREIGN KEY (reversal_journal_entry_id) REFERENCES public.journal_entries(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.treasury_transactions
    ADD CONSTRAINT treasury_transactions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_permissions
    ADD CONSTRAINT user_permissions_permission_id_fkey FOREIGN KEY (permission_id) REFERENCES public.permissions(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_permissions
    ADD CONSTRAINT user_permissions_tenant_user_id_fkey FOREIGN KEY (tenant_user_id) REFERENCES public.tenant_users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_tenant_user_id_fkey FOREIGN KEY (tenant_user_id) REFERENCES public.tenant_users(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.visit_logs
    ADD CONSTRAINT visit_logs_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES public.sales_agents(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.visit_logs
    ADD CONSTRAINT visit_logs_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.visit_logs
    ADD CONSTRAINT visit_logs_customer_id_fkey FOREIGN KEY (customer_id) REFERENCES public.floating_subs(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.visit_logs
    ADD CONSTRAINT visit_logs_related_sales_doc_id_fkey FOREIGN KEY (related_sales_doc_id) REFERENCES public.sales_documents(id) ON DELETE SET NULL;

ALTER TABLE ONLY public.visit_logs
    ADD CONSTRAINT visit_logs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

ALTER TABLE ONLY public.warehouses
    ADD CONSTRAINT warehouses_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id) ON DELETE CASCADE;

--
--

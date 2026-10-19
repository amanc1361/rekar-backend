-- 000142_remove_legacy_treasury
--
-- حذف سه سیستم قدیمی (داده‌ی واقعی نداشتند): چک‌های داخل حسابداری، تطبیق بانکی قدیمی، و بخش‌های خزانه‌ی قدیمی جز
-- آنچه صندوق فروشگاهی (POS) تا بازطراحی لازم دارد: cash_boxes، bank_accounts، treasury_transactions، bank_transactions،
-- treasury_settings (و جدول‌های POS). ستون‌های cheque_id و statement_id این جدول‌ها می‌مانند (بی‌استفاده تا بازطراحی POS).

ALTER TABLE treasury_transactions DROP CONSTRAINT IF EXISTS treasury_transactions_cheque_id_fkey;
ALTER TABLE bank_transactions DROP CONSTRAINT IF EXISTS bank_transactions_statement_id_fkey;
-- تطبیق بانکی تازه: پیوند ردیف صورتحساب به ردیف دفتر مثل سایر پیوندهای خزانه به سند بدون FK (حذف سال مالی را نمی‌بندد؛ اعتبار در کد)
ALTER TABLE treasury_statement_lines DROP CONSTRAINT IF EXISTS treasury_statement_lines_journal_line_id_fkey;

DROP TABLE IF EXISTS bank_match_links, bank_reconciliations, bank_statement_lines, bank_statements, internal_transfers,
                     cheques, cheque_books, check_events, checks CASCADE;

-- دسترسی‌های سیستم‌های حذف‌شده (POS: treasury:bank:*، treasury:cash_box:*، treasury:pos:* می‌مانند)
DELETE FROM role_permissions WHERE permission_id IN (SELECT id FROM permissions WHERE code IN (
    'treasury:cheque:delete', 'treasury:cheque:manage', 'treasury:cheque:read',
    'treasury:transaction:create', 'treasury:transaction:read', 'treasury:transaction:void',
    'treasury:transfer:read', 'treasury:transfer:void', 'treasury:reconcile:create', 'treasury:reconcile:match', 'treasury:reconcile:read',
    'treasury:settings:read', 'treasury:settings:update',
    'acc:bank_account:manage', 'acc:bank_account:read', 'acc:bank_match:manage', 'acc:bank_reconcile:execute', 'acc:bank_statement:manage', 'acc:bank_statement:read'));
DELETE FROM permissions WHERE code IN (
    'treasury:cheque:delete', 'treasury:cheque:manage', 'treasury:cheque:read',
    'treasury:transaction:create', 'treasury:transaction:read', 'treasury:transaction:void',
    'treasury:transfer:read', 'treasury:transfer:void', 'treasury:reconcile:create', 'treasury:reconcile:match', 'treasury:reconcile:read',
    'treasury:settings:read', 'treasury:settings:update',
    'acc:bank_account:manage', 'acc:bank_account:read', 'acc:bank_match:manage', 'acc:bank_reconcile:execute', 'acc:bank_statement:manage', 'acc:bank_statement:read');

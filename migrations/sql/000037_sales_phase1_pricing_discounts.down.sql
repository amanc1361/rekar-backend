-- ════════════════════════════════════════════════════════════════════
-- Migration 000037 DOWN
-- ════════════════════════════════════════════════════════════════════

DROP FUNCTION IF EXISTS resolve_price(UUID, UUID, DECIMAL, DECIMAL);

ALTER TABLE sales_document_lines
    DROP COLUMN IF EXISTS base_unit_price,
    DROP COLUMN IF EXISTS item_discount_type,
    DROP COLUMN IF EXISTS item_discount_value,
    DROP COLUMN IF EXISTS item_discount_amount;

ALTER TABLE sales_documents
    DROP COLUMN IF EXISTS price_list_id,
    DROP COLUMN IF EXISTS doc_discount_type,
    DROP COLUMN IF EXISTS doc_discount_value,
    DROP COLUMN IF EXISTS doc_discount_amount,
    DROP COLUMN IF EXISTS coupon_id,
    DROP COLUMN IF EXISTS coupon_discount_amount,
    DROP COLUMN IF EXISTS subtotal,
    DROP COLUMN IF EXISTS total_discount_amount;

-- sales_settings.default_discount_account_id حذف نمی‌شود (از migration 010 است)

ALTER TABLE floating_subs
    DROP COLUMN IF EXISTS price_list_id,
    DROP COLUMN IF EXISTS credit_limit;

DROP TABLE IF EXISTS coupon_usages;
DROP TABLE IF EXISTS discount_coupons;
DROP TABLE IF EXISTS price_list_items;
DROP TABLE IF EXISTS price_lists;

DELETE FROM role_permissions WHERE permission_id IN (
    SELECT id FROM permissions WHERE code LIKE 'sales:pricelist:%' OR code LIKE 'sales:coupon:%'
);
DELETE FROM permissions WHERE code LIKE 'sales:pricelist:%' OR code LIKE 'sales:coupon:%';

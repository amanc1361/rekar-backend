-- ════════════════════════════════════════════════════════════════════
-- Migration 000043: Phase 4.5 — Signature on sales documents
-- ════════════════════════════════════════════════════════════════════
-- visitor از مشتری امضای دیجیتال می‌گیرد در زمان تحویل (proof-of-delivery)
-- ذخیره به‌صورت data URL (base64 PNG) در همان جدول
--
-- نکته: signature معمولاً 30-80KB است (PNG ~600x300 px)
-- اگر در آینده حجم مشکل شد، می‌توان به S3 منتقل کرد (همان pattern عکس‌ها)
-- ════════════════════════════════════════════════════════════════════

ALTER TABLE sales_documents
    ADD COLUMN IF NOT EXISTS signature_data_url TEXT,
    ADD COLUMN IF NOT EXISTS signed_at TIMESTAMPTZ;

COMMENT ON COLUMN sales_documents.signature_data_url IS
    'امضای دیجیتال مشتری به‌صورت data URL (base64 PNG). proof-of-delivery توسط visitor';

COMMENT ON COLUMN sales_documents.signed_at IS
    'زمان امضای فاکتور توسط مشتری';

-- 000072_product_images_attachments
-- گالری تصاویر محصول (چند عکس، سه سایز بهینه) + پیوست فایل به خط فاکتور.
--
-- product_images: هر عکس با سه URL (thumb 200 / card 600 / large 1600) که هنگام آپلود
--   سمت سرور ساخته می‌شوند. is_primary = عکس اصلی (products.image_url همچنان برای
--   سازگاری با کد قبلی، به thumb عکس اصلی اشاره می‌کند).
-- sales_line_attachments: فایل طرح/مشخصات مشتری روی خط فاکتور (بنر، سفارش تولیدی).

CREATE TABLE IF NOT EXISTS product_images (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    product_id  UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    thumb_url   TEXT NOT NULL,
    card_url    TEXT NOT NULL,
    large_url   TEXT NOT NULL,
    storage_keys JSONB NOT NULL DEFAULT '[]',  -- کلیدهای storage برای حذف
    width       INT NOT NULL DEFAULT 0,
    height      INT NOT NULL DEFAULT 0,
    alt_text    TEXT NOT NULL DEFAULT '',
    sort_order  INT NOT NULL DEFAULT 0,
    is_primary  BOOLEAN NOT NULL DEFAULT FALSE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_product_images_product ON product_images(tenant_id, product_id, sort_order);

CREATE TABLE IF NOT EXISTS sales_line_attachments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    line_id     UUID NOT NULL REFERENCES sales_document_lines(id) ON DELETE CASCADE,
    file_name   TEXT NOT NULL,
    file_url    TEXT NOT NULL,
    storage_key TEXT NOT NULL,
    content_type TEXT NOT NULL DEFAULT '',
    size_bytes  BIGINT NOT NULL DEFAULT 0,
    note        TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sales_line_attachments_line ON sales_line_attachments(tenant_id, line_id);

-- 000152_bom_item_unit
-- واحد ردیف فرمول ساخت از واحدهای تعریف‌شده‌ی خود کالا (پیش‌تر متن آزاد بود و به انبار وصل نبود؛ حواله همیشه به
-- واحد اصلی کالا ثبت می‌شد). خالی = واحد اصلی. برای فرمول‌های موجود، متن واحد با نام واحدهای همان کالا تطبیق داده می‌شود.
ALTER TABLE bom_items ADD COLUMN IF NOT EXISTS unit_id UUID REFERENCES units (id);

UPDATE bom_items bi SET unit_id = m.unit_id
  FROM (
    SELECT DISTINCT ON (bi2.id) bi2.id, pu.unit_id
      FROM bom_items bi2
      JOIN product_units pu ON pu.product_id = bi2.component_product_id AND pu.is_active
      JOIN units u ON u.id = pu.unit_id
     WHERE bi2.unit_id IS NULL AND btrim(u.name) = btrim(bi2.unit)
     ORDER BY bi2.id, pu.is_base DESC
  ) m
 WHERE bi.id = m.id;

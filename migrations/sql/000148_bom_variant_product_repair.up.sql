-- 000148_bom_variant_product_repair
--
-- انتخابگر کالای فرم فرمول ساخت/دستور تولید شناسه‌ی «گونه» را به‌جای «کالا» می‌فرستاد؛ فرمول درج می‌شد ولی چون خواندنش
-- به products وصل است «فرمول ساخت یافت نشد» می‌داد و ردیف نامرئی می‌ماند (و کد آن تکراری می‌شد).
-- ترمیم: هر شناسه‌ای که کالا نیست ولی گونه است، به کالای همان گونه وصل می‌شود (فقط ردیف‌های خراب).

UPDATE bills_of_materials b SET product_id = v.product_id, updated_at = now()
  FROM product_variants v
 WHERE v.id = b.product_id AND v.tenant_id = b.tenant_id
   AND NOT EXISTS (SELECT 1 FROM products p WHERE p.id = b.product_id);

UPDATE bom_items i SET component_product_id = v.product_id
  FROM product_variants v
 WHERE v.id = i.component_product_id AND v.tenant_id = i.tenant_id
   AND NOT EXISTS (SELECT 1 FROM products p WHERE p.id = i.component_product_id);

UPDATE production_orders o SET product_id = v.product_id, updated_at = now()
  FROM product_variants v
 WHERE v.id = o.product_id AND v.tenant_id = o.tenant_id
   AND NOT EXISTS (SELECT 1 FROM products p WHERE p.id = o.product_id);

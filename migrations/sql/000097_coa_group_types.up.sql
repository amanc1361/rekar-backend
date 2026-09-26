-- 000097_coa_group_types
-- دو نوع حساب تازه برای گروه‌های ۸ و ۹ کدینگ جدید:
--   control     — حساب‌های کنترلی (گروه ۸)
--   memorandum  — حساب‌های انتظامی (گروه ۹)
-- این دو نباید در ترازنامه یا سود و زیان بیایند، پس با هیچ‌کدام از
-- انواع قبلی (دارایی، بدهی، …) قابل نمایش نبودند.
--
-- جدا از migration بعدی است چون مقدار تازه‌ی enum در همان تراکنشی که
-- اضافه شده قابل استفاده نیست.
ALTER TYPE account_type_enum ADD VALUE IF NOT EXISTS 'control';
ALTER TYPE account_type_enum ADD VALUE IF NOT EXISTS 'memorandum';

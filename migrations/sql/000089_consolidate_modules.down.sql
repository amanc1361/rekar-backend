-- برگشت‌ناپذیر عملی: داده‌ی تکراری پاک شده. فقط وضعیت فعال بازمی‌گردد.
UPDATE modules SET is_active = TRUE WHERE code IN ('CSH','SALES','POS','PURCHASES');
DELETE FROM tenant_subscriptions WHERE note = 'یکپارچه‌سازی کاتالوگ ماژول';

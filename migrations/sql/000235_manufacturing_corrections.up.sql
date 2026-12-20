INSERT INTO permissions(code,module_code,resource,action,description)
 VALUES('prd:order:correct','PRD','order','correct','بازگشایی عملیاتی دستور تکمیل‌شده با علت برای اصلاح اسناد') ON CONFLICT(code) DO NOTHING;

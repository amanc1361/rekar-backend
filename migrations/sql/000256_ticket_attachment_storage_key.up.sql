-- کلید شیء storage پیوست تیکت جدا ذخیره می‌شود تا دانلود احرازشده و حذف
-- فایل به حدس‌زدن کلید از URL عمومی قدیمی وابسته نباشد. ردیف‌های قبلی
-- خالی می‌مانند و کلیدشان از file_url درمی‌آید.
ALTER TABLE ticket_attachments ADD COLUMN storage_key text NOT NULL DEFAULT '';

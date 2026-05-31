-- ════════════════════════════════════════════════════════════════════
-- Migration 000026: Closed Fiscal Year Constraints
-- — جلوگیری در سطح DB از ثبت سند حسابداری جدید در سال مالی بسته/بایگانی
-- — استثنا: سندهای سیستمی (closing/opening) که توسط خود engine ثبت می‌شوند
-- ════════════════════════════════════════════════════════════════════

CREATE OR REPLACE FUNCTION check_je_fy_open() RETURNS TRIGGER AS $$
DECLARE
  fy_status TEXT;
BEGIN
  -- وضعیت سال مالی را می‌گیریم
  SELECT status INTO fy_status
  FROM fiscal_years
  WHERE id = NEW.fiscal_year_id;

  IF fy_status IS NULL THEN
    RAISE EXCEPTION 'fiscal year % not found', NEW.fiscal_year_id;
  END IF;

  -- سال closed و archived: جلوگیری مگر برای سیستم‌سندها
  IF fy_status IN ('closed', 'archived') THEN
    IF NEW.source IS NULL OR NEW.source NOT IN ('closing', 'opening') THEN
      RAISE EXCEPTION 'cannot create journal entry in closed/archived fiscal year (status=%, source=%)', fy_status, NEW.source
        USING HINT = 'reopen the fiscal year first', ERRCODE = 'P0001';
    END IF;
  END IF;

  -- سال closing: همه چیز اجازه ولی فقط با source = closing/opening (در engine کنترل می‌شود)
  -- در سطح DB اجازه می‌دهیم چون ممکن است یک سند برگشتی هم در حالت closing بیاید

  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- اعمال trigger هنگام INSERT
DROP TRIGGER IF EXISTS trg_check_je_fy_open ON journal_entries;
CREATE TRIGGER trg_check_je_fy_open
  BEFORE INSERT ON journal_entries
  FOR EACH ROW
  EXECUTE FUNCTION check_je_fy_open();

-- اعمال trigger هنگام UPDATE (در صورت تغییر fiscal_year_id یا entry_date)
DROP TRIGGER IF EXISTS trg_check_je_fy_open_upd ON journal_entries;
CREATE TRIGGER trg_check_je_fy_open_upd
  BEFORE UPDATE ON journal_entries
  FOR EACH ROW
  WHEN (OLD.fiscal_year_id IS DISTINCT FROM NEW.fiscal_year_id)
  EXECUTE FUNCTION check_je_fy_open();

COMMENT ON FUNCTION check_je_fy_open() IS
  'جلوگیری از ثبت سند حسابداری در سال مالی بسته یا بایگانی شده. سیستم‌سندها (closing/opening) مستثنی هستند.';

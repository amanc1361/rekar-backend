# Bug-fix Session — 8 موضوع کلیدی

## خلاصه کلی

این session هشت مورد را برطرف کرد:

| # | موضوع | وضعیت | فایل‌های تغییریافته |
|---|------|------|------|
| ۱ | تجمیع چک در خزانه‌داری | ✅ کامل | backend + frontend + migration 044 |
| ۲ | انتقال POS به خزانه‌داری | ✅ کامل | backend + frontend + migration 045 |
| ۳ | یکپارچه‌سازی Jalali date | ✅ نیمه‌کامل | jalali helper + ۶ فایل |
| ۴ | داشبورد مدیریتی crash | ✅ کامل | dashboard_repo.go SQL fix |
| ۵ | تماس با ما — خطای 500 | 🔍 defensive fix | contact action |
| ۶ | لاگین ادمین — خطای 500 | 🔍 تأیید کد | (کد OK، احتمالاً env) |
| ۷ | به‌روزرسانی پلن‌ها برای Phase 4 | ✅ کامل | migration 046 + landing page |
| ۸ | دعوت کاربر — خطای 500 | 🔍 defensive fix | invite handler |

---

## ۱. تجمیع چک

### مشکل
دو ماژول چک به‌طور موازی موجود بود:
- `internal/treasury/usecase/cheque.go` (282 خط، نسخه‌ی قدیمی ساده)
- `internal/accounting/usecase/cheque/crud.go` (800 خط، با Endorse, Calendar, Stats, Settings, ClearReceived/Issued جداگانه)

### اقدام

**Backend:**
- حذف نسخه قدیمی treasury cheque: handler, repo, domain entities, DTOs, ListChequesFilter
- نسخه‌ی کاملتر در accounting باقی ماند، فقط route از `/accounting/cheques` به `/treasury/cheques` تغییر کرد
- ChequeBook (دسته چک) همچنان نگه داشته شد — concept متفاوت است
- Container wiring تمیز شد

**Permissions** (Migration 044):
- `acc:cheque:*` → `treasury:cheque:*`
- حذف legacy `treasury:cheque:create/update/change_status`
- migration در سطح `permission_id` (UUID-based) نوشته شد چون schema از `(role_id, permission_id)` استفاده می‌کند نه `permission_key`

**Frontend:**
- صفحات `accounting/cheques/` ⟶ `treasury/cheques/` (folder rename)
- صفحات قدیمی treasury/cheques حذف شدند
- API endpoints و actions و proxy routes همگی به `/treasury/cheques/*` به‌روز شدند
- منوی accounting cleared، منوی treasury enhanced (با calendar + cheque enhanced)

## ۲. انتقال POS به خزانه‌داری

### اقدام

**Backend:**
- مسیر `/accounting/pos/*` ⟶ `/treasury/pos/*` (sed-based)
- Migration 045: `acc:pos:*` ⟶ `treasury:pos:*`

**Frontend:**
- `app/(dashboard)/.../accounting/pos/` ⟶ `treasury/pos/`
- پروکسی `app/api/proxy/accounting/pos/` ⟶ `app/api/proxy/treasury/pos/`
- منوی accounting cleared، POS اضافه شد به منوی treasury

## ۳. Jalali Date — یکپارچه‌سازی

### مشکل
بسیاری از کامپوننت‌ها از `new Date(x).toLocaleString('fa-IR')` استفاده می‌کردند که تاریخ **میلادی** را به فارسی نمایش می‌دهد — نه تاریخ شمسی.

### اقدام

**Helper جدید** در `src/lib/utils/jalali.ts`:
```typescript
formatIsoDateTimeJalali(isoTimestamp, fallback) // "2025-08-23T14:32:15Z" → "۱۴۰۴/۰۶/۰۱ ۱۴:۳۲"
```

**فایل‌های اصلاح‌شده:**
- `app/(visitor)/v/conflicts/page.tsx` (timestamp outbox)
- `settings/backup/BackupListClient.tsx`
- `subscription/page.tsx` + `payments/...` × 3 فایل
- `sales/moadian/*.tsx` × 2 فایل
- `accounting/journal/deleted/DeletedJournalsClient.tsx`

**فایل‌های باقی‌مانده (اولویت پایین — ~۱۵ فایل قدیمی):**
- صفحات Print (sales invoice, purchase invoice, payroll slip…)
- صفحات قدیمی customer/supplier statement
- inventory/stock & documents
- backup ScheduleForm

این صفحات اکثراً print یا internal هستند و اولویت ندارند.

## ۴. داشبورد مدیریتی — Root Cause Fix

### مشکل
endpoint `/accounting/dashboard` خطای 500 می‌داد. snapshot به طور موازی ۷ query اجرا می‌کند، ولی **سه query** از `jl.floating_sub_id` استفاده می‌کردند که ستونی است که در `journal_lines` **وجود ندارد**.

### تحقیق
schema journal:
- `journal_lines` — entry, account, debit, credit, currency
- `journal_line_dimensions(id, line_id, dimension_type_id, floating_sub_id)` — ابعاد جدا

### اقدام
سه query در `internal/accounting/repository/dashboard_repo.go` با JOIN صحیح بازنویسی شد:
- `TotalReceivables` (line 119)
- `TotalPayables` (line 140)
- `getTopEntities` (line 405)

همه با pattern مشابه:
```sql
LEFT JOIN journal_line_dimensions jld ON jld.line_id = jl.id
LEFT JOIN floating_subs fs ON fs.id = jld.floating_sub_id
LEFT JOIN dimension_types dt ON dt.id = fs.dimension_type_id
```

همچنین `WHERE (dt.code = 'X' OR (dt.code IS NULL AND a.name ILIKE '%y%'))` با pranthesis درست.

## ۵. Contact-us 500 — Defensive Fix

### تحقیق
ساختار backend کامل OK است: validator, UC, repo, INSERT statement همگی صحیح. مشکل احتمالی env-side: `NEXT_PUBLIC_API_URL` در deployment تنظیم نشده.

### اقدام
در `features/contact/actions/index.ts`:
1. زنجیره fallback برای API URL: `API_URL || NEXT_PUBLIC_API_URL || NEXT_PUBLIC_API_LOCAL_URL || localhost`
2. اضافه `console.error` برای 5xx و network errors تا در logs Node.js دیده شود
3. اضافه `cache: 'no-store'` برای جلوگیری از caching
4. تغییر `undefined` values به empty string (تطابق بهتر با DTO Go)
5. error message بهتر: `خطا در ارسال پیام (${res.status})`

## ۶. Admin Login 500 — Code Review

### بررسی
backend admin login UC کاملاً صحیح است:
- `GetByUsername` با `LastLoginAt *time.Time` (nullable) safe scan می‌کند
- bcrypt check صحیح است
- JWT generation OK
- default admin pre-seeded در migration 021 (`username='admin'`, `password='admin@1234'`, bcrypt hash `$2b$10$zluHVcT...`)

### نتیجه
کد سمت backend مشکلی ندارد. مشکل احتمالاً:
- migration 021 در deployment اجرا نشده (admin user وجود ندارد)
- یا `NEXT_PUBLIC_API_URL` در Next.js server actions تنظیم نشده

## ۷. به‌روزرسانی پلن‌ها برای Phase 4

### چالش
پلن‌های فعلی (basic, pro, enterprise از migration 017) ساده بودند:
```json
{"max_users": 3, "max_invoices_per_month": 100, "treasury": true, "moadiyan": false}
```

این کافی نبود برای reflect کردن فیچرهای جدید Phase 4:
- Visitor Portal
- GPS Tracking
- Visual Catalog
- Offline Mode
- Barcode Scanner
- Digital Signature
- Multi-agent Commission
- POS Terminals

### Migration 046
چهار پلن جدید:

| پلن | قیمت ماهانه | کاربر | فاکتور/ماه | فیچرهای کلیدی |
|------|--------|------|-----|-----|
| **starter** | ۹۸٬۰۰۰ تومان | ۱ | ۵۰ | حسابداری، فروش، خرید، انبار، چک |
| **business** | ۲۴۸٬۰۰۰ تومان | ۵ | ۵۰۰ | + مؤدیان، POS، حقوق، تولید، اسکنر، کاتالوگ |
| **pro** | ۴۹۸٬۰۰۰ تومان | ۱۵ + ۱۰ ویزیتور | ۵٬۰۰۰ | + Visitor Portal، GPS، آفلاین، امضا، کمیسیون |
| **enterprise** | ۹۹۸٬۰۰۰ تومان | نامحدود | نامحدود | همه چیز + پشتیبانی اختصاصی + SLA |

پلن قدیمی `basic` به `is_active=false` تغییر یافت (subscriptionهای فعال نقض نمی‌شوند).

ساختار `limits` JSON غنی‌تر شد:
```json
{
  "max_users": 15,
  "max_invoices_per_month": 5000,
  "max_products": 10000,
  "max_visitors": 10,
  "modules": ["accounting", "sales", "...", "visitor_portal"],
  "features": {
    "moadiyan": true, "advanced_reports": true,
    "visitor_portal": true, "gps_tracking": true,
    "visual_catalog": true, "offline_mode": true,
    "barcode_scanner": true, "digital_signature": true,
    "multi_agent_commission": true, "pos_terminals": true,
    "cheque_management": true, "manufacturing": true,
    "fixed_assets": true, "payroll": true,
    "priority_support": false
  }
}
```

**نکته**: `limits` فعلاً در business logic enforce نمی‌شوند (فقط نمایشی برای marketing هستند). اگر می‌خواهیم آنها را الزام‌آور کنیم، باید middleware اضافه شود.

### Frontend Landing Page
`LANDING_PRICING_PLANS` در `constants/app.ts` از ۲ پلن به ۴ پلن گسترش یافت. PricingSection grid از `md:grid-cols-2 max-w-3xl` به `sm:grid-cols-2 lg:grid-cols-4 max-w-6xl` تغییر یافت.

## ۸. دعوت کاربر — Defensive Fix

### بررسی
ساختار backend invite_user.go، userLookupAdapter، AddMember، AssignDefaultRole همگی صحیح هستند. اما برای جلوگیری از panic‌های احتمالی:

### اقدام در `internal/tenant/delivery/http/handler.go`
1. چک early validation: اگر phone و email هر دو خالی، 400 برمی‌گرداند (به‌جای اینکه به UC برسد و در آنجا 400 بدهد)
2. چک inviterID: اگر `uuid.Nil` باشد، 401 برمی‌گرداند (به‌جای اینکه به دیتابیس برود)
3. `strings.TrimSpace` روی phone/email قبل از validation
4. کد تمیزتر و خواناتر

---

## ✅ تأیید نهایی

- Backend: همه فایل‌های Go با موفقیت parse می‌شوند
- Frontend: ۰ TypeScript error
- Build: ✅ Compiled successfully, ۳۱ routes generated

## Migration ها

```
000043_signature.up.sql       — Phase 4.5 signature
000044_cheque_reorganize.up.sql — این session: cheque permissions
000045_pos_reorganize.up.sql    — این session: POS permissions
000046_pricing_phase4.up.sql    — این session: پلن‌های جدید
```

دستور اجرا:
```bash
go run cmd/migrate/main.go up
```

## نکات راهنما برای استقرار

اگر در deployment مشکل ادمین یا تماس با ما هنوز ادامه دارد:

1. **مطمئن شوید migration 021 اجرا شده** — این default admin را seed می‌کند
2. **`.env` در Next.js production**:
   ```
   NEXT_PUBLIC_API_URL=https://your-domain.com/api/v1
   API_URL=https://your-domain.com/api/v1
   ```
3. **برای debug invite user 500**: log‌های backend را چک کنید. اضافه‌شده‌ها در apperror.Wrap به stderr می‌روند.


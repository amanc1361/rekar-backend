# Phase 4.5 — Polish: Barcode + Signature + Conflict UI

تاریخ: ۱۴۰۴/۰۳/۱۲

## 🎯 سه ویژگی نهایی

این Phase سه قابلیت بسیار موثر در فروش حضوری اضافه می‌کند:

1. **Barcode scanner** — اسکن بارکد محصول با دوربین، فوری در ProductPicker
2. **Signature pad** — امضای دیجیتال مشتری روی tablet (proof-of-delivery)
3. **Conflict resolution UI** — مدیریت دستی outbox برای آیتم‌های ناموفق

## 1️⃣ Barcode Scanner

### Strategy
- **اولویت 1**: `BarcodeDetector API` native (Chrome/Edge/Samsung Internet)
  - بدون library، سرعت بالا، CPU کم
- **fallback**: `@zxing/browser` (Safari iOS)
  - 200KB، dynamic import فقط در صورت نیاز

### پشتیبانی فرمت‌ها
EAN-13/EAN-8 (معمول‌ترین، 13/8 رقمی)، CODE-128 (alphanumeric)، CODE-39، QR، UPC-A/E

### UX
- overlay تمام‌صفحه با video preview
- guide frame وسط
- corners با border 4px
- scan-line animation
- بعد از detect: vibrate(50) + callback
- دکمه چرخش دوربین (front/back)

### Integration

**در ProductPicker (NewDocumentForm):**
- آیکن `ScanLine` در header
- کلیک → BarcodeScanner overlay
- detect → جستجو در cache local اول، اگر یافت شد مستقیم pick
- اگر نه: متن کد در search box گذاشته می‌شود تا server هم چک کند

**در `/v/catalog`:**
- FAB گرد green-primary گوشه پایین end
- کلیک → scanner → detect → query state ست می‌شود

### Files
- `components/BarcodeScanner.tsx` — Core component (~200 lines)
- `lib` در `package.json`: `@zxing/browser@0.1.5`, `@zxing/library@0.21.3`

## 2️⃣ Signature Pad

### معماری
- Canvas با pointer events (touch + mouse + stylus)
- Bezier smoothing برای امضای زیباتر
- retina-aware (devicePixelRatio)
- خروجی PNG با transparency به‌صورت data URL

### Backend
- **Migration 043**: `sales_documents.signature_data_url` (TEXT)، `signed_at` (TIMESTAMPTZ)
- **Repository**: `SetSignature(tenantID, id, dataURL)` با NULLIF برای حذف
- **UseCase**: `SetSignature` با validation:
  - حداکثر 500KB
  - باید با `data:image/` شروع شود
- **Visitor endpoint**: `PUT /visitor/portal/documents/{id}/signature`
  - permission gate: visitor فقط سند خودش
  - body: `{ signature_data_url: "data:image/png;base64,..." }`

### UX Flow
1. visitor فاکتور می‌سازد → submit
2. اگر `document_type === 'invoice'`: SignaturePad overlay باز می‌شود
3. مشتری روی tablet امضا می‌کند
4. کلیک "تأیید و ذخیره" → backend می‌فرستد → redirect به detail
5. اگر "بستن" (skip): فاکتور بدون امضا ذخیره شده، redirect

### Files
- `components/SignaturePad.tsx` — Core component (~200 lines)
- `internal/sales/usecase/documents/crud.go` — `SetSignature` method
- `internal/sales/repository/document_repo.go` — repo impl
- `internal/visitor_portal/delivery/http/handler.go` — `SetDocumentSignature`
- `migrations/sql/000043_signature.up.sql` و down

## 3️⃣ Conflict Resolution UI

### چرا لازم است
وقتی visitor آفلاین یک مشتری با `national_id` تکراری بسازد، در sync بعدی duplicate error می‌خورد. در Phase 4.4 فقط در outbox باقی می‌ماند با `attempts++`. الان UI داریم برای discard دستی یا retry.

### صفحه `/v/conflicts`
- لیست outbox با تقسیم به 2 بخش:
  - **"در انتظار اولین تلاش"**: `attempts === 0`
  - **"ناموفق"**: `attempts > 0` (با warning style + error message)
- دکمه "همگام‌سازی همه" بالا
- هر row:
  - نوع op (ساخت مشتری/ثبت ویزیت)
  - نام (از payload استخراج می‌شود)
  - timestamp، تعداد تلاش‌ها
  - last error
  - دکمه trash برای discard دستی

### Access
- در `/v/me`: کارت همگام‌سازی → اگر pending > 0، دکمه "مدیریت آیتم‌ها" → `/v/conflicts`

### Files
- `app/(visitor)/v/conflicts/page.tsx` — صفحه کامل

## ✅ Verification

- ✅ Backend: همه syntax-valid
- ✅ Frontend: ۰ TypeScript error
- ✅ Build: **31 routes** (30 → 31، با `/v/conflicts`)
- ✅ Bundle impact: ZXing dynamic import فقط در iOS

## 🚀 Test

### Barcode scanner
1. Chrome desktop: ProductPicker → آیکن ScanLine → camera permission → اسکن
2. iPhone Safari: همان جا → ZXing fallback خودکار

### Signature
1. PWA roll → customer → "فاکتور" → اضافه‌کردن line → submit
2. Signature pad باز می‌شود
3. روی canvas با انگشت بکش → تأیید
4. document detail نشان داده می‌شود (با امضا در DB)

### Conflicts
1. آفلاین کن (DevTools → Network → Offline)
2. مشتری جدید بساز (placeholder در cache)
3. حذف کن مشتری مشابه را از admin (server-side)
4. آنلاین کن → outbox sync → fail (constraint)
5. SyncStatusBar زرد می‌شود
6. `/v/me` → "مدیریت آیتم‌ها" → `/v/conflicts`
7. discard کن

## 🎨 USP در بازار ایران

| ویژگی | رکار | سپیدار | راهکاران | پارسیک |
|-------|------|--------|----------|--------|
| Barcode native | ✅ web | ❌ | محدود (Android) | ❌ |
| Barcode iOS support | ✅ ZXing | ❌ | ❌ | ❌ |
| Signature pad | ✅ | ❌ | enterprise only | ❌ |
| Conflict resolution UI | ✅ | ❌ | ❌ | ❌ |
| Bluetooth printing | 📋 4.6 | ✅ Android | ✅ | ✅ Android |

## 📋 محدودیت‌های دانسته

1. **Signature به‌جای امضای الکترونیکی قانونی** — این فقط proof-of-delivery است، نه امضای دیجیتال PKI. برای فاکتور الکترونیکی رسمی، باید با سامانه مودیان جدا integrate شود.
2. **Signature حجم** — هر امضا حدود 30-80KB در DB. اگر در آینده مشکل scale شد، باید به S3 منتقل شود.
3. **Barcode فقط در picker** — نه در فرم create customer/visit. می‌توان در آینده توسعه داد.
4. **Conflict UI لیست-نمایش است** — هنوز "merge" UI ندارد. اگر duplicate باشد، فقط discard می‌توان کرد. در Phase آینده می‌توان dialog هوشمند اضافه کرد.

## 🔮 پلن آینده Phase 4.6 (اختیاری)

- **ESC/POS Bluetooth printer** — چاپ مستقیم فاکتور با printer جیبی
- **Merge UI** برای duplicates
- **PDF export** فاکتور با signature embedded
- **Barcode bulk-add** برای create document با اسکن متعدد
- **Voice notes** برای visit

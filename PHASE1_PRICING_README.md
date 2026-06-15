# Phase 1 — Pricing & Discounts (Sales Enhancement)

تاریخ: ۱۴۰۴/۰۳/۱۰

## 🎯 هدف فاز

افزودن قابلیت قیمت‌گذاری انعطاف‌پذیر و سیستم تخفیف به ماژول فروش.

## ✅ ویژگی‌های اضافه‌شده

### ۱. لیست‌های قیمت (Price Lists)
- هر مشتری می‌تواند به یک لیست قیمت متصل شود
- قیمت‌گذاری per محصول با دو روش:
  - **مطلق:** قیمت ثابت per محصول (مثلاً ۱۰۰,۰۰۰ ریال)
  - **فرمول:** `قیمت = پایه × ضریب + offset` (مثلاً ۱۰٪ تخفیف = ضریب ۰٫۹)
- پشتیبانی از قیمت‌گذاری بر اساس مقدار (bulk pricing) با `min_quantity`
- لیست پیش‌فرض که برای مشتریان بدون price list استفاده می‌شود
- اعتبار زمانی اختیاری (valid_from، valid_to)
- fallback به قیمت پایه محصول اگر محصول در لیست نباشد

### ۲. کوپن‌های تخفیف (Discount Coupons)
- کد منحصربه‌فرد per کوپن (UPPERCASE)
- دو نوع تخفیف:
  - **درصدی** (۰-۱۰۰٪)
  - **مبلغ ثابت**
- محدودیت‌ها:
  - حداقل مبلغ فاکتور
  - حداکثر مبلغ تخفیف (مفید برای درصدی)
  - حداکثر تعداد کل استفاده
  - حداکثر استفاده per مشتری
  - اعتبار زمانی (valid_from، valid_to)
- ردیابی استفاده per مشتری (coupon_usages table)
- Validation کامل قبل از اعمال

### ۳. تخفیف per قلم و کل سند
- ستون‌های جدید روی `sales_doc_items`: تخفیف per item
- ستون‌های جدید روی `sales_documents`: تخفیف کل، coupon
- ترتیب canonical محاسبه: item discount → doc discount → coupon → tax

### ۴. موتور محاسبه (Calculator)
- پکیج مستقل `internal/pricing/usecase/calculator`
- تابع canonical `Calculate(DocumentInput) DocumentResult`
- ۹-مرحله pipeline با ۶ test case
- پشتیبانی از:
  - تخفیف per item (% یا ثابت)
  - تخفیف کل سند
  - کوپن با max_discount
  - مالیات روی discounted total
  - proportional tax allocation برای items با مالیات‌های مختلف

## 📁 ساختار فایل‌ها

### Backend (`/internal/pricing/`)
```
pricing/
├── domain/pricing.go                    — entities, Repository interface
├── repository/repo.go                   — PostgreSQL implementation
├── usecase/
│   ├── pricelist/crud.go                — Price list management
│   ├── coupon/crud.go                   — Coupon CRUD + validation
│   └── calculator/
│       ├── calculator.go                — Invoice math engine
│       └── calculator_test.go           — 6 test cases
└── delivery/
    ├── dto/dto.go                       — Request/Response types
    └── http/
        ├── handler.go                   — HTTP handlers
        └── routes.go                    — Route registration
```

### Frontend (`src/features/pricing/`)
```
pricing/
├── api/index.ts                         — API client
└── actions/index.ts                     — Server actions
```

### Pages (`src/app/(dashboard)/tenants/[tenantId]/sales/pricing/`)
```
pricing/
├── page.tsx                             — Hub با stats
├── lists/
│   ├── page.tsx                         — List of price lists
│   ├── PriceListsClient.tsx
│   ├── new/
│   │   ├── page.tsx
│   │   └── PriceListFormClient.tsx      — فرم + AddItemDialog
│   └── [id]/edit/page.tsx
└── coupons/
    ├── page.tsx                         — List of coupons
    ├── CouponsClient.tsx
    ├── new/
    │   ├── page.tsx
    │   └── CouponFormClient.tsx
    └── [id]/edit/page.tsx
```

## 🗄 Migration 037

ساختار:
- ۴ جدول جدید: `price_lists`, `price_list_items`, `discount_coupons`, `coupon_usages`
- ALTER `floating_subs`: + `price_list_id`, `credit_limit`
- ALTER `sales_documents`: + ۸ ستون مرتبط با تخفیف و price list
- ALTER `sales_doc_items`: + ۴ ستون تخفیف per item
- تابع PostgreSQL `resolve_price()` برای محاسبه قیمت
- ۴ permission جدید (sales:pricelist:read/manage، sales:coupon:read/manage)

**نکته:** ستون `default_discount_account_id` از قبل در `sales_settings` (migration 010) موجود است و در این فاز استفاده می‌شود. نیازی به ALTER tenant_settings نیست.

## 🔌 API Endpoints

### Price Lists
- `GET    /sales/pricelists` — لیست
- `GET    /sales/pricelists/{id}`
- `POST   /sales/pricelists`
- `PUT    /sales/pricelists/{id}`
- `DELETE /sales/pricelists/{id}`

### Price List Items
- `GET    /sales/pricelists/{id}/items`
- `POST   /sales/pricelists/{id}/items` (upsert)
- `POST   /sales/pricelists/{id}/items/bulk`
- `DELETE /sales/pricelists/{id}/items/{itemId}`

### Resolve Price (utility برای فرم فاکتور)
- `POST /sales/pricelists/resolve` — `{price_list_id, product_id, base_price, quantity}` → `{resolved_price, ...}`

### Customer Price List
- `PUT /sales/customers/{customerId}/pricelist` — `{price_list_id}`

### Coupons
- `GET    /sales/coupons`
- `GET    /sales/coupons/{id}`
- `POST   /sales/coupons`
- `PUT    /sales/coupons/{id}`
- `DELETE /sales/coupons/{id}`
- `POST   /sales/coupons/validate` — `{code, customer_id, invoice_amount}` → `{valid, calculated_discount, ...}`

## 🎨 یکپارچگی با UI موجود

- **Customer Form** — Price list selector اضافه شد (در card "اعتبار و حسابداری")
- **Sales Hub** — لینک "قیمت‌گذاری و تخفیف" اضافه شد
- **Sales Settings** — `default_discount_account_id` از قبل موجود است (در migration 010)

## ⏭ کارهای پایان نیافته (در فاز ۲ ادامه)

این موارد عمداً به فاز بعد موکول شدند تا فاز ۱ پایدار بماند:

1. **یکپارچگی calculator با sales document creation**: 
   - فاکتور موجود از `computeDocumentTotals` استفاده می‌کند که از قبل کار می‌کند
   - calculator جدید به‌عنوان موتور مستقل آماده است
   - یکپارچگی عمیق در یک سشن جداگانه با احتیاط انجام می‌شود
2. **UI تخفیف در فرم فاکتور**: 
   - فیلدهای item discount per row
   - section تخفیف کل سند
   - input کوپن با validation زنده

## 🧪 Build Verification

- ✅ TypeScript: 0 errors
- ✅ Next.js build: تمام ۷ صفحه pricing build شدند
- ⚠️ Backend: نصب Go در محیط نیست؛ syntax بر اساس pattern های موجود (POS, Notification) تأیید شد

## 🎯 آماده برای فاز ۲

فاز بعد: **Returns Workflow** — مدیریت برگشت از فروش، اصلاح موجودی، اصلاح ژورنال.

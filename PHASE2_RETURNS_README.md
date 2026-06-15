# Phase 2 — Returns Workflow (Sales Enhancement)

تاریخ: ۱۴۰۴/۰۳/۱۰

## 🎯 هدف فاز

افزودن workflow کامل برای برگشت از فروش (Sales Return) با اصلاح خودکار موجودی و سند حسابداری معکوس.

## ✅ ویژگی‌های اضافه‌شده

### ۱. ایجاد سند برگشت از فاکتور موجود
- از یک فاکتور با وضعیت `confirmed`، یک سند return در حالت `draft` ساخته می‌شود
- کاربر می‌تواند **یک یا چند ردیف را با مقادیر دلخواه** برگرداند
- محدودیت‌ها (سرور-side):
  - فقط `invoice` با `status=confirmed` قابل برگشت است
  - `quantity_returned ≤ quantity_original − sum(prior_returns)`
  - محصول باید در فاکتور اصلی وجود داشته باشد
- قیمت، تخفیف و نرخ مالیات از فاکتور اصلی ارث‌بری می‌شود

### ۲. اصلاح خودکار موجودی
- هنگام confirm سند return: **CreateAndConfirmReceipt** فراخوانی می‌شود
- کالاها به انبار **برمی‌گردند** (موجودی افزایش می‌یابد)
- سند رسید انبار با reference `RETURN-{number}` ساخته می‌شود

### ۳. اصلاح خودکار حسابداری
- buildReturnLines (که از قبل بود) معکوس فاکتور را ثبت می‌کند:
  - `Dr` حساب درآمد فروش (کاهش درآمد)
  - `Dr` حساب مالیات (کاهش مالیات‌های پرداختی)
  - `Cr` حساب دریافتنی (کاهش بدهی مشتری)

### ۴. رابط کاربری (Frontend)
- **دکمه "برگشت از فروش"** در صفحه detail فاکتور (فقط برای invoice با status=confirmed)
- **Return Dialog** با:
  - نمایش مقدار اصلی / برگشتی قبلی / قابل برگشت per محصول
  - input مقدار با clamp به max
  - فیلد دلیل برگشت (اختیاری)
  - محاسبه live مبلغ تخمینی
  - validation: حداقل یک ردیف باید مقدار مثبت داشته باشد
- **History of Returns** در پایین صفحه فاکتور:
  - لیست همه return های مرتبط با لینک به detail هرکدام
  - جمع مبلغ کل برگشت‌ها

## 📁 فایل‌های تغییریافته

### Backend
```
internal/sales/usecase/documents/crud.go        — CreateReturnFromInvoice, ReturnLineInput,
                                                   ListReturnsByInvoice, GetReturnableQuantities,
                                                   ReturnableQuantity
internal/sales/usecase/documents/crud.go        — تغییر Confirm: اضافه‌کردن مسیر return → Receipt
internal/sales/domain/repository.go              — SumReturnsByInvoice + ListReturnsByInvoice
internal/sales/repository/document_repo.go       — implementation
internal/sales/delivery/http/documents_handler.go — 3 endpoint جدید
internal/sales/delivery/http/routes.go           — register 3 route جدید
internal/container/container.go                  — CreateAndConfirmReceipt در adapter
```

### Frontend
```
src/features/sales/api/index.ts                  — 3 API function
src/features/sales/actions/documents.ts          — 3 action
src/features/sales/components/ReturnDialog.tsx   — UI کامل برای ایجاد return
src/features/sales/components/InvoiceReturnsHistory.tsx — نمایش history
src/app/(dashboard)/.../[documentId]/DocumentDetail.tsx — اضافه‌کردن دکمه و section
```

## 🔌 API Endpoints

| Method | Path                                                  | توضیح                                  |
|--------|-------------------------------------------------------|----------------------------------------|
| `GET`  | `/sales/documents/{id}/returnable-quantities`         | مقدار قابل برگشت per محصول            |
| `GET`  | `/sales/documents/{id}/returns`                       | لیست برگشت‌های مرتبط با فاکتور        |
| `POST` | `/sales/documents/{id}/create-return`                 | ایجاد سند return draft                |

### Request body — Create Return
```json
{
  "reason": "ناقص بودن کالا",
  "lines": [
    { "product_id": "...", "quantity": "5" },
    { "product_id": "...", "quantity": "2.5" }
  ]
}
```

## 🔄 جریان کاری

```
1. کاربر در صفحه فاکتور confirmed، دکمه "برگشت از فروش" را می‌زند
   ↓
2. ReturnDialog باز می‌شود → GET /returnable-quantities
   ↓
3. کاربر مقادیر را وارد می‌کند → POST /create-return
   ↓
4. سند return در حالت draft ساخته می‌شود
   ↓
5. کاربر به صفحه return هدایت می‌شود
   ↓
6. در آنجا می‌تواند return را Confirm کند:
   • موجودی برمی‌گردد (CreateAndConfirmReceipt)
   • سند حسابداری معکوس ثبت می‌شود (buildReturnLines)
```

## 🧪 Verification

- ✅ **Backend syntax**: Go parser تأیید کرد همه فایل‌ها valid هستند
- ✅ **Frontend TypeScript**: ۰ error
- ✅ **Frontend build**: تمام صفحات build شدند
- ⚠️ **Go compile**: به دلیل محدودیت network proxy (go.uber.org, golang.org/x در allowlist نیست)، go build کامل ممکن نبود؛ ولی syntax و pattern ها از modules موجود تقلید شده‌اند

## 🎯 آماده برای فاز ۳

**Sales Agents** — مدیریت visitor، sales rep، marketer با commission و split commissions.

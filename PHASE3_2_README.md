# Phase 3.2 — Commission Base & Lifecycle Refinement

تاریخ: ۱۴۰۴/۰۳/۱۲

## 🎯 هدف فاز ۳.۲

تکمیل مدل کمیسیون با ذخیره‌ی پایه (`base`) در سطر و تصحیح رفتار auto-approve:

1. **B1**: ذخیره‌ی `base` در رکورد `commissions`
2. **B2**: محاسبه‌ی amount درست بر اساس base (gross/net/collected)
3. **B3**: status اولیه‌ی هوشمند — `gross`/`net` فوراً approved، `collected` پایدار pending
4. **B4**: OnPaymentReceived فقط برای `collected` ها approve می‌کند
5. **B5**: UI با base column و filter

## ✅ تغییرات

### Migration 040
```sql
ALTER TABLE commissions
    ADD COLUMN base TEXT NOT NULL DEFAULT 'net'
    CHECK (base IN ('gross', 'net', 'collected'));

CREATE INDEX idx_commissions_base_status
    ON commissions(tenant_id, sales_document_id, base, status)
    WHERE status = 'pending';
```

### Backend

#### Domain
- `Commission`: + فیلد `Base CommissionBase`
- `CreateCommissionsForDocInput`: ساختار جدید با `GrossAmount`, `NetAmount`, `TotalAmount` (به‌جای تک‌فیلد `BaseAmount`؛ legacy حفظ شده)
- `CommissionFilters`: + `Base *CommissionBase`

#### Repository
- `commCols`: + `COALESCE(base, 'net')`
- `scanCommission`: scan base
- `CreateCommission`: INSERT با base
- `ListCommissions`: filter by base
- متد جدید **`ListPendingCollectedByDoc`** برای hook payment

#### Commission Engine (`CreateForDocument`)
- پیش‌فرض legacy حفظ شده: اگر فقط `BaseAmount` داده شود، هم gross و هم net = همان
- در حلقه‌ی هر share:
  - resolve rule → یافتن `rule.Base`
  - انتخاب `baseAmount`:
    - `gross` → `GrossAmount`
    - `net` → `NetAmount`
    - `collected` → `NetAmount` (پایه‌اش netاست؛ اما approve منوط به وصول)
  - status اولیه:
    - `gross`/`net` → **`approved`** (همان لحظه‌ی Confirm)
    - `collected` → **`pending`** (تا پرداخت کامل)
  - اگر `approved` و posting موجود → خودکار سند حسابداری ساخته می‌شود

#### Commission Engine (`OnPaymentReceived`)
- قبلاً: همه‌ی pending وقتی fully paid → approved (over-approve)
- حالا: فقط `pending` هایی که `base='collected'` دارند → approved
- استفاده از `ListPendingCollectedByDoc` با ایندکس بهینه
- پس از تغییر status، ساخت journal entry (Dr هزینه / Cr قابل پرداخت)

#### Sales Integration
- `CommissionIntegration.CreateForDocument`: signature تغییر یافت
  - قبل: `baseAmount decimal.Decimal`
  - حالا: `grossAmount, netAmount, totalAmount decimal.Decimal`
- `Confirm` فاکتور:
  - `grossAmount = Σ(qty × unit_price)` بدون هیچ تخفیف
  - `netAmount = doc.Subtotal`
  - `totalAmount = doc.TotalAmount`

#### Adapter
- `commissionAdapter.CreateForDocument` با signature جدید

#### Handler + DTO
- query param `?base=gross|net|collected` در `/sales/commissions`
- `CommissionResponse`: + `base`

### Frontend

#### Types
- `Commission`: + `base: CommissionBase`

#### API + Actions
- `listCommissionsApi` + `listCommissionsAction`: + `base?: CommissionBase` در opts

#### CommissionsListClient
- state جدید: `baseFilter`
- filtered: اعمال هم status و هم base
- chip row جدید: "فیلتر پایه: همه/قبل از تخفیف/پس از تخفیف/پس از وصول"
- ستون جدید "نوع پایه" در table با Badge:
  - `gross` → info (آبی)
  - `net` → default
  - `collected` → warning (زرد)

#### DocumentCommissionsSection
- ستون "پایه" در mini table با همان Badge variants

## 🔄 جریان end-to-end نهایی

```
1. Confirm فاکتور:
   - resolve rule per agent
   - بر اساس rule.Base انتخاب grossAmount/netAmount
   - محاسبه CalculatedAmount
   - status اولیه:
       gross/net   → approved + journal (Dr هزینه / Cr قابل پرداخت)
       collected   → pending
   ↓
2. پرداخت فاکتور (payment Create):
   - فاکتور fully paid؟
       بله → ListPendingCollectedByDoc → هر یک approve + journal
       خیر → هیچ‌کاری نمی‌کند
   ↓
3. /sales/commissions → "پرداخت" روی approved:
   - dialog با AccountPicker
   - MarkPaidWithCashAccount → journal (Dr قابل پرداخت / Cr cash) + status=paid
   ↓
4. Void فاکتور:
   - همه pending/approved → cancelled (paid حفظ)
```

## 📋 مثال رفتار

### قاعده agent: `percentage 10%, base=gross`
- فاکتور با خط: ۱۰۰,۰۰۰ ریال × ۱۰ = ۱,۰۰۰,۰۰۰
- تخفیف ۱۰٪ → subtotal = ۹۰۰,۰۰۰
- مالیات ۹٪ → total = ۹۸۱,۰۰۰
- **commission base = gross = ۱,۰۰۰,۰۰۰**
- commission = ۱۰۰,۰۰۰ ریال
- status اولیه: **approved** + journal خودکار

### قاعده agent: `percentage 5%, base=collected`
- همان فاکتور
- **commission base = net = ۹۰۰,۰۰۰**
- commission = ۴۵,۰۰۰ ریال
- status اولیه: **pending**
- پس از پرداخت کامل (۹۸۱,۰۰۰): **approved** + journal خودکار

## 🧪 Verification

- ✅ Go parser: همه فایل‌ها **valid**
- ✅ Frontend TypeScript: **۰ error**
- ✅ Next.js build: **successful** (~80s, 22 pages)
- ✅ Migration 040 با CHECK constraint و index بهینه

## 📊 وضعیت پروژه

| فاز | Backend | Frontend | Integration | Journal |
|---|---|---|---|---|
| ۱ — Pricing & Discounts | ✅ | ✅ | ✅ | — |
| ۲ — Returns | ✅ | ✅ | ✅ | ✅ |
| ۳ — Sales Agents | ✅ | ✅ | ✅ | — |
| ۳.۱ — Hardening | ✅ | ✅ | ✅ | ✅ |
| ۳.۲ — Base Refinement | ✅ | ✅ | ✅ | ✅ |
| ۴ — Email/SMS | 📋 | 📋 | — | — |

## ⚠️ migration ترتیب
037 → 038 → 039 → **040**

## 🎯 آماده برای فاز ۴

Email + SMS sharing برای quotes و invoices (Kavenegar + SMTP).

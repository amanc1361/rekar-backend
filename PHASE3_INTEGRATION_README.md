# Phase 3 — Sales ↔ Agents Integration (Completion)

تاریخ: ۱۴۰۴/۰۳/۱۱

## 🎯 هدف این بخش

اتصال خودکار agents/commission به جریان sales — به طوری که هنگام تأیید فاکتور، کمیسیون‌ها به‌صورت خودکار محاسبه و ذخیره شوند.

## ✅ تغییرات Backend

### Domain
- `SalesDocument`: + `SalesAgentID`, `AgentRoleSnapshot`
- `CreateSalesDocInput`: + `SalesAgentID`, `CommissionShares`
- جدید: type `CommissionShare { AgentID, SharePercent }`

### Repository
- `docCols` + scan + Create + Update به ستون‌های `sales_agent_id` و `agent_role_snapshot` به‌روزرسانی شد

### UseCase (CRUDUseCase)
- فیلد جدید `commission CommissionIntegration` (nil-safe)
- `NewCRUDUseCase` پارامتر جدید دریافت می‌کند
- در **Confirm** پس از posting:
  - اگر `doc.SalesAgentID` ست شده → ایجاد commission با share=100
  - وگرنه: چک active marketer attribution → ساخت با marketer
  - base = `doc.Subtotal` (پس از تخفیف، قبل از مالیات)
- در **Void**: همه‌ی commission های pending/approved لغو می‌شوند (paid حفظ می‌گردد)
- helper `resolveAgentShares` که اولویت‌ها را اعمال می‌کند

### Adapter (`commissionAdapter`)
- اتصال agents/commission → sales/documents بدون circular dependency
- 3 متد: `CreateForDocument`, `CancelByDoc`, `FindActiveMarketerForCustomer`
- compile-time assertion: `var _ salesdocuments.CommissionIntegration = (*commissionAdapter)(nil)`

### Container
- ترتیب init: pricing → agents → sales
- adapter ها به‌ترتیب پاس داده می‌شوند

### DTO + Handler
- `CreateSalesDocRequest`: + `sales_agent_id` + `commission_shares`
- `CommissionShareRequest`: { `agent_id`, `share_percent` }
- `SalesDocResponse`: + `sales_agent_id` + `agent_role_snapshot`
- handler `buildCommissionShares` parse می‌کند

## ✅ تغییرات Frontend

### DocumentForm
- import `AgentPicker` و `SalesAgent`
- state ها: `primaryAgent`, `extraShares`, `primaryShare`
- helper `buildSharesPayload` که payload نهایی را می‌سازد:
  - اگر فقط primary بود → undefined (backend share=100 می‌گیرد implicit)
  - اگر split بود → array شامل همه
- **Card UI جدید** (فقط برای invoice):
  - "agent اصلی" با AgentPicker
  - دکمه "agent دیگر" برای اضافه‌کردن split
  - input درصد share برای هر agent
  - validation visual: مجموع باید =100 (با اجازه ±0.01)
  - badge با رنگ موفق/خطا برای نمایش

### DocumentDetail
- import `DocumentCommissionsSection`
- نمایش لیست کمیسیون‌های فاکتور با:
  - نام agent + نوع + کد
  - سهم و مبلغ
  - status badge
  - لینک به صفحه مدیریت

### Types (api.ts)
- `SalesDocument`: + `sales_agent_id`, `agent_role_snapshot`
- `CreateSalesDocInput`: + همان فیلدها + `commission_shares`

## 🔄 جریان کاری end-to-end

```
1. کاربر فرم فاکتور را پر می‌کند
   - مشتری، اقلام، تخفیف، کوپن
   - (اختیاری) agent اصلی + split shares
   ↓
2. ذخیره (POST /sales/documents)
   - sales_agent_id در DB store می‌شود
   - commission_shares فقط در RAM (دائمی نیست؛ فقط برای Confirm استفاده می‌شود)
   ↓
3. کاربر فاکتور را تأیید (Confirm) می‌کند
   - inventory issue
   - journal entry (revenue + tax)
   - couponUsage record
   ↓ (Phase 3)
4. commission engine:
   - اگر primary agent هست → share=100
   - اگر فقط marketer attribution فعال → marketer با share=100
   - رول‌های override (per محصول/دسته/مشتری) با priority اعمال می‌شوند
   - یک record در `commissions` با status=pending
   ↓
5. حسابدار از /sales/commissions:
   - pending → approve (پس از وصول)
   - approved → mark-paid (پس از پرداخت)
   ↓
6. اگر فاکتور void شود:
   - commission های pending/approved → cancelled
   - paid حفظ می‌شود (audit)
```

## 🧪 Verification

- ✅ Go parser: همه فایل‌ها syntax-valid
- ✅ TypeScript: ۰ error
- ✅ Next.js build: successful (~65s)

## 🔮 محدودیت‌ها و بهبودهای آینده

1. **Split commission persistence**: در نسخه فعلی، shares صریح فقط در Confirm استفاده می‌شود اما در DB نگه‌داری نمی‌شود. اگر می‌خواهیم تاریخچه shares را قبل از Confirm ببینیم، نیاز به جدول `sales_document_agents` داریم.
2. **base=collected**: در نسخه فعلی، base در commission ثبت می‌شود ولی auto-approve هنگام payment هنوز پیاده‌سازی نشده.
3. **Journal entries برای commission**: approve و pay فعلاً فقط status update هستند؛ journal مرتبط (Dr هزینه کمیسیون / Cr کمیسیون قابل پرداخت) باید در یک phase بعدی اضافه شود.
4. **Sales settings UI**: حساب‌های پیش‌فرض `commission_expense_account_id` و `commission_payable_account_id` در DB هستند ولی UI تنظیمات هنوز فیلد آن‌ها را ندارد.

## 🎯 Phase 4 آماده شروع

Email + SMS sharing برای quotes و invoices (Kavenegar + SMTP).

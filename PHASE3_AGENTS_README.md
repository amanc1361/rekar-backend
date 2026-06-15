# Phase 3 — Sales Agents & Commissions

تاریخ: ۱۴۰۴/۰۳/۱۰

## 🎯 هدف فاز

ایجاد سیستم کامل مدیریت **سه نوع agent** (ویزیتور، فروشنده، بازاریاب) با موتور کمیسیون قابل تنظیم، split commission، attribution بازاریاب و ردیابی ویزیت‌ها.

## ✅ ویژگی‌های فاز ۳

### ۱. سه نوع Agent
- **sales_rep** (فروشنده): می‌تواند مستقیم فاکتور صادر کند
- **visitor** (ویزیتور): فلگ `can_issue_invoices` قابل تنظیم — یا سفارش می‌گیرد یا مستقیم فاکتور صادر می‌کند
- **marketer** (بازاریاب): فقط معرفی مشتری؛ کمیسیون مدت‌دار (lifetime در دوره اعتبار)

### ۲. موتور کمیسیون قابل تنظیم
- **سه روش محاسبه**:
  - `percentage`: درصدی از مبلغ پایه (مثلاً 5%)
  - `fixed`: مبلغ ثابت per فاکتور (مثلاً ۱۰۰,۰۰۰ ریال)
  - `mixed`: ترکیب درصد + مبلغ ثابت
- **سه پایه محاسبه**:
  - `gross`: قبل از تخفیف
  - `net`: پس از تخفیف، قبل از مالیات
  - `collected`: فقط پس از وصول پول
- **قواعد override** (`commission_rules`): می‌توانید کمیسیون متفاوت per:
  - محصول خاص
  - دسته محصول
  - مشتری خاص
  - "همه" (all)
- **الگوریتم resolve**: قاعده با priority بالاتر و scope جزئی‌تر اولویت دارد (`product > category > customer > all`)

### ۳. Split Commission
- یک فاکتور می‌تواند **چند agent با سهم درصدی متفاوت** داشته باشد
- اعتبارسنجی: مجموع share باید =100 (با اجازه‌ی ±0.01 برای rounding)
- هر share به‌صورت رکورد مستقل در `commissions` ذخیره می‌شود
- snapshot از کد و نام agent در commission نگه‌داری می‌شود (در صورت تغییر agent بعداً، فاکتور قدیمی همان مقادیر را نشان دهد)

### ۴. Lifecycle Status Machine
```
pending  →  approved  →  paid
   ↓
cancelled (از هر حالتی به‌جز paid)
```
- **pending**: فاکتور تأیید شده ولی هنوز پول مشتری وصول نشده
- **approved**: پول وصول شده، آماده پرداخت کمیسیون
- **paid**: پرداخت شد به agent (با لینک به journal entry پرداخت)
- **cancelled**: لغو شده (فاکتور void شد یا کمیسیون به دستی لغو شد)

### ۵. Marketer Attribution
- یک رکورد در `marketer_attributions` می‌سازد که این مشتری به این بازاریاب معرفی شده
- `valid_until` به‌صورت خودکار از `agent.marketer_validity_months` محاسبه می‌شود
- `FindActiveForCustomer` در یک تاریخ خاص ارجاع فعال را برمی‌گرداند → برای auto-attach بازاریاب به فاکتور

### ۶. Visit Logs
- ردیابی فعالیت ویزیتور: تاریخ، زمان، مدت، موقعیت، outcome
- **پنج نتیجه ممکن**: `order_placed`, `no_order`, `not_present`, `rescheduled`, `cancelled`
- اگر outcome = `order_placed`، می‌توان به سند فروش لینک داد
- **آمار خلاصه**: conversion rate per ویزیتور در بازه‌ی زمانی

## 📁 معماری

### Backend
```
internal/agents/
├── domain/agents.go              — تمام entity ها، enums، Repository interface
├── repository/repo.go            — PostgreSQL implementation
├── usecase/
│   ├── agent/crud.go             — CRUD agents + commission rules
│   ├── commission/engine.go      — موتور محاسبه و lifecycle
│   ├── attribution/crud.go       — مدیریت ارجاع بازاریاب
│   └── visit/crud.go             — ثبت و آمار ویزیت
└── delivery/
    ├── dto/dto.go                — request/response types
    └── http/
        ├── handler.go            — REST endpoints
        └── routes.go             — route registration

migrations/sql/000038_sales_phase3_agents_commissions.up.sql
```

### Database Tables
- `sales_agents` — اطلاعات agent با defaults کمیسیون
- `commission_rules` — قواعد override per scope
- `commissions` — کمیسیون محاسبه‌شده per (agent × document) — split-ready
- `marketer_attributions` — ارجاع‌های فعال/منقضی/لغوشده
- `visit_logs` — گزارش ویزیت با outcome و آمار

### Settings جدید
- `sales_settings.commission_expense_account_id` — حساب "هزینه کمیسیون"
- `sales_settings.commission_payable_account_id` — حساب "کمیسیون قابل پرداخت"

### Permissions
```
sales:agent:read         — مشاهده agents
sales:agent:manage       — مدیریت agents و rules
sales:commission:read    — مشاهده کمیسیون‌ها
sales:commission:manage  — تأیید/لغو کمیسیون
sales:commission:pay     — پرداخت کمیسیون
sales:visit:read         — مشاهده ویزیت‌ها
sales:visit:manage       — ثبت ویزیت
```

## 🔌 API Endpoints

### Agents
| Method | Path | توضیح |
|--------|------|-------|
| `GET`  | `/sales/agents` | فهرست (با فیلتر type، active، search) |
| `GET`  | `/sales/agents/{id}` | جزئیات |
| `POST` | `/sales/agents` | ایجاد |
| `PUT`  | `/sales/agents/{id}` | ویرایش |
| `DELETE` | `/sales/agents/{id}` | حذف (فقط بدون commission) |

### Commission Rules
| Method | Path | توضیح |
|--------|------|-------|
| `GET`  | `/sales/agents/{agentId}/rules` | قواعد agent |
| `PUT`  | `/sales/agents/{agentId}/rules` | upsert قاعده |
| `DELETE` | `/sales/agents/rules/{id}` | حذف قاعده |

### Commissions
| Method | Path | توضیح |
|--------|------|-------|
| `GET`  | `/sales/commissions` | فهرست با فیلترها |
| `GET`  | `/sales/commissions/{id}` | جزئیات |
| `GET`  | `/sales/documents/{docId}/commissions` | کمیسیون‌های یک فاکتور |
| `POST` | `/sales/commissions/{id}/approve` | تأیید (pending→approved) |
| `POST` | `/sales/commissions/{id}/cancel` | لغو |
| `POST` | `/sales/commissions/{id}/mark-paid` | علامت پرداخت‌شده |

### Attributions
| Method | Path | توضیح |
|--------|------|-------|
| `GET`  | `/sales/attributions` | فهرست (با فیلتر marketer/customer) |
| `GET`  | `/sales/attributions/{id}` | جزئیات |
| `POST` | `/sales/attributions` | ایجاد |
| `DELETE` | `/sales/attributions/{id}` | revoke |

### Visits
| Method | Path | توضیح |
|--------|------|-------|
| `GET`  | `/sales/visits` | فهرست با فیلترها |
| `GET`  | `/sales/visits/{id}` | جزئیات |
| `POST` | `/sales/visits` | ثبت ویزیت |
| `DELETE` | `/sales/visits/{id}` | حذف |
| `GET`  | `/sales/agents/{agentId}/visit-stats` | آمار خلاصه |

## 🧪 Verification

- ✅ **Backend syntax**: Go parser تأیید کرد ۵۸ پکیج syntax-valid هستند
- ✅ **Schema**: همه constraint ها و indexها در migration
- ⏳ **Frontend**: در سشن بعد ساخته می‌شود

## 🔄 آینده — Integration کامل با Sales

این‌ها در سشن بعد همراه با frontend انجام می‌شوند:

1. **اضافه‌کردن agent picker** به فرم فاکتور
2. **اتصال auto-create commission** هنگام confirm فاکتور
3. **auto-mark commissions paid** هنگام payment فاکتور
4. **cancel commissions** هنگام void فاکتور
5. **اتصال auto-attach marketer** از active attributions
6. **journal entry** برای approval کمیسیون:
   - `Dr` حساب "هزینه کمیسیون"
   - `Cr` حساب "کمیسیون قابل پرداخت"
7. **journal entry** برای پرداخت کمیسیون:
   - `Dr` حساب "کمیسیون قابل پرداخت"
   - `Cr` حساب نقد/بانک

## 🎯 آماده برای فاز ۴

**Quote/Invoice Sharing via Email + SMS** — همراه با Kavenegar و SMTP.

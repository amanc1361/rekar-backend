# Phase 4.1 — Visitor Portal Foundation

تاریخ: ۱۴۰۴/۰۳/۱۲

## 🎯 هدف فاز ۴.۱

ساخت یک Progressive Web App (PWA) برای visitor‌های شرکت که می‌توانند:
- روی تبلت/گوشی به‌صورت standalone (مثل اپ نصبی) اجرا شوند
- با username/password وارد شوند (که توسط مالک ساخته می‌شود)
- مشتری‌های شرکت را مرور و مشتری جدید ثبت کنند
- پیش‌فاکتور و فاکتور بسازند (فقط برای خود)

## 🏗️ معماری

**یک کد، همه دستگاه‌ها** — Next.js 16 PWA که روی Android tablet، iPad، iPhone، Windows tablet کار می‌کند. مزیت کلیدی نسبت به رقبا (سپیدار، راهکاران، پارسیک که همگی Android-only هستند).

```
Frontend                          Backend
├─ /app/(dashboard)/...           ├─ Admin routes (AuthMW + EnforcedTenantMW)
│  └─ مالک: ساخت credentials      │  ├─ /sales/agents/{id}/credential
│                                 │  ├─ /sales/agents/{id}/sessions
├─ /app/(visitor)/v/...           │  └─ /sales/agent-credentials
│  └─ PWA با touch-first UI       │
│     ├─ /v/login                 ├─ Public routes
│     ├─ /v/home                  │  └─ /visitor/auth/login
│     ├─ /v/customers             │
│     ├─ /v/customers/new         ├─ Visitor routes (VisitorMW)
│     ├─ /v/customers/[id]        │  ├─ /visitor/me
│     ├─ /v/new-quote/[id]        │  ├─ /visitor/logout
│     ├─ /v/new-invoice/[id]      │  ├─ /visitor/sessions
│     ├─ /v/documents             │  ├─ /visitor/portal/customers
│     └─ /v/me                    │  └─ /visitor/portal/documents
```

## ✅ تغییرات

### Migration 041
```sql
CREATE TABLE agent_credentials (
  id UUID PRIMARY KEY,
  tenant_id UUID,
  agent_id UUID UNIQUE,
  username VARCHAR(50),
  password_hash VARCHAR(255),
  is_active BOOLEAN,
  failed_attempts INT,
  locked_until TIMESTAMPTZ,
  ...
  UNIQUE(tenant_id, username)
);

CREATE TABLE agent_sessions (
  id UUID PRIMARY KEY,
  tenant_id UUID,
  agent_id UUID,
  credential_id UUID,
  token_jti VARCHAR(64) UNIQUE,
  device_info TEXT,
  ip_address VARCHAR(45),
  expires_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  ...
);
```

### Backend — پکیج جدید `internal/visitor_auth`
- **domain**: `AgentCredential`, `AgentSession` + `Repository` interface
- **repository**: PostgreSQL impl با JOIN به sales_agents برای computed fields
- **usecase/credential**: مدیریت توسط مالک (Create/Update/Delete/List/GenerateRandomPassword)
- **usecase/session**: 
  - `Login` با bcrypt timing-safe (حتی برای username inexistent یک fake bcrypt اجرا می‌شود)
  - Account lockout: ۵ تلاش ناموفق → ۱۵ دقیقه قفل
  - `ValidateToken` با چک revoke شدن session در DB
  - `Logout`, `RevokeAllForAgent`
- **delivery/dto + http/handler + routes**: کامل

### Backend — پکیج جدید `internal/visitor_portal`
Visitor-scoped proxy handlers برای sales operations:
- `ListCustomers`, `GetCustomer`, `CreateCustomer`
- `CreateDocument`, `ListMyDocuments`, `GetMyDocument`
- **permission gate**: agent_id از token enforced، نه از body
- visitor فقط documents با `sales_agent_id = خودش` می‌بیند

### Backend — Visitor JWT (`pkg/visitorjwt`)
- claims: `TenantID`, `AgentID`, `CredentialID`, `Role="visitor"`
- JTI برای revoke
- secret یکسان با JWT اصلی، expiry 7 روز

### Backend — Middleware `VisitorAuth`
- parse Bearer token → ValidateToken → set TenantID + VisitorAgentID + IsVisitor + SessionJTI در context
- مستقل از AuthMW اصلی

### Backend — تغییرات Sales domain
- `ListSalesDocOptions.SalesAgentID` filter اضافه شد
- Repo: where clause جدید برای `sales_agent_id = $n`

### Backend — Container + Router
- VisitorJwtService، credentialUseCase، visitorSessionUC، VisitorAuthHandler، VisitorMW، VisitorPortalHandler
- Routes: public login، authed visitor، admin credentials

### Frontend — Types و API
- `AgentCredential`, `AgentSession`, `CreateCredentialInput`, `UpdateCredentialInput`, `VisitorLoginResponse`
- Server actions برای admin: credential CRUD + sessions
- Client-side API: `visitorFetch` با localStorage token

### Frontend — Admin UI
- صفحه جدید `/sales/agents/[agentId]/credentials`:
  - فرم ساخت/ویرایش credential (با generate random password + copy)
  - نمایش اطلاعات آخرین ورود
  - لیست sessions فعال
  - دکمه‌های revoke all + delete credential
- لینک "ورود PWA" در لیست agents (فقط برای non-marketer)

### Frontend — PWA Visitor
- Route group مستقل `/v/...` با layout اختصاصی (RTL، touch-first، theme سبز)
- `public/visitor-manifest.json` با scope `/v/`، standalone mode
- `VisitorAuthGuard` که token را در `localStorage` چک می‌کند
- `VisitorBottomNav` با 4 آیتم
- `lib/session.ts`: get/set/clear visitor token
- `lib/client.ts`: `visitorFetch` با automatic Authorization header

### Frontend — Pages
1. **`/v/login`**: ورود زیبا با show/hide password، error handling
2. **`/v/home`**: داشبورد امروز (آمار، quick actions، اخیر)
3. **`/v/customers`**: لیست + جستجو با debounce
4. **`/v/customers/new`**: فرم ثبت مشتری
5. **`/v/customers/[id]`**: جزئیات مشتری + دکمه‌های پایین برای quote/invoice
6. **`/v/new-quote/[customerId]`** و **`/v/new-invoice/[customerId]`**: فرم سفارش
   - `NewDocumentForm` شیر شده بین دو route
   - product picker overlay با search
   - line-by-line UI (تعداد، قیمت، تخفیف، مالیات)
   - محاسبه‌ی real-time totals
   - sticky submit button پایین
7. **`/v/documents`**: لیست سفارش‌ها با filter (همه/فاکتور/پیش‌فاکتور)
8. **`/v/me`**: حساب کاربری + logout

## 🔐 امنیت

- **bcrypt** برای password hash
- **Timing-safe login**: حتی برای username غیر موجود، fake bcrypt اجرا می‌شود
- **Account lockout**: ۵ تلاش ناموفق → ۱۵ دقیقه قفل
- **JWT با revoke**: hatتر تمی `token_jti` در DB ذخیره می‌شود، middleware check می‌کند
- **Tenant isolation**: tenant_id از token (هرگز از body)
- **Agent scoping**: `sales_agent_id` خودکار از token در creation
- **Permission gate**: visitor فقط documents با agent_id خودش می‌بیند

## 🎨 USP در بازار ایران

| ویژگی | رکار PWA | سپیدار | راهکاران | پارسیک |
|-------|---------|--------|----------|--------|
| iOS support | ✅ | ❌ | ❌ | ❌ |
| نصب از App Store | بدون نیاز | ❌ | ❌ | ❌ |
| RTL UI native | ✅ | ✅ | ✅ | ✅ |
| Touch-first | ✅ | متوسط | متوسط | متوسط |
| یک کد همه دستگاه | ✅ | ❌ | ❌ | ❌ |
| Offline-first | 📋 4.4 | محدود | ✅ | ✅ |
| ثبت مشتری جدید | ✅ | ✅ | ✅ | ✅ |

## 🧪 Verification

- ✅ Backend: همه‌ی پکیج‌ها Go syntax-valid
- ✅ Frontend: ۰ TypeScript error
- ✅ Next.js build: **28 routes** (پیش از این 22 بود)

## 🔮 برنامه برای فازهای بعدی Phase 4

### 4.2 — کاتالوگ visual با عکس
- نمایش عکس محصولات در product picker
- صفحه `/v/catalog` با grid view
- upload عکس از طریق admin UI

### 4.3 — GPS و رصد ویزیتور
- ثبت ویزیت با موقعیت
- نقشه مشتری‌ها در `/v/customers`
- داشبورد admin برای رصد ویزیتورها

### 4.4 — Offline-first
- IndexedDB cache برای customers + products
- queue پیش‌نویس‌ها هنگام آفلاین
- background sync با service worker

### 4.5 — Polish + USPs
- اسکن بارکد با MediaDevices API
- signature pad روی tablet
- چاپ ESC/POS Bluetooth

## 📦 Migration ترتیب
037 → 038 → 039 → 040 → **041**

## 🚀 برای استفاده

1. مالک شرکت به `/sales/agents` می‌رود
2. روی agent مورد نظر، "ورود PWA" را می‌زند
3. username و password می‌سازد (یا generate random)
4. password را به visitor می‌دهد
5. visitor مرورگر را باز می‌کند، به `/v/login` می‌رود
6. وارد می‌شود، می‌تواند روی home screen نصب کند (Add to Home Screen)
7. حالا مثل یک اپ کار می‌کند

## ⚙️ محدودیت‌های دانسته

1. **Products endpoint** هنوز visitor-scoped نیست — از endpoint عمومی `/inventory/products` با visitor token استفاده می‌شود. اگر inventory middleware از user-context استفاده کند، خطا می‌دهد. اصلاح در 4.2.
2. **Fiscal years endpoint** نیز همان مسئله را دارد.
3. **Offline mode**: هنوز فعال نیست (4.4)
4. **Auto-set warehouse**: visitor warehouse انتخاب نمی‌کند — backend از default settings می‌گیرد
5. **Service worker**: manifest موجود است ولی sw.js هنوز نیست

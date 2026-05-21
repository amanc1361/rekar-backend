# Rekar Backend

بک‌اند **رکار**، یک سامانه حسابداری و عملیات تجاری SaaS چندمستاجره است که با Go، PostgreSQL و Redis توسعه داده شده است.

این پروژه برای مدیریت شرکت‌های مختلف در یک بستر مشترک طراحی شده و ماژول‌های احراز هویت، مدیریت مستاجر، کنترل دسترسی، حسابداری، انبار، فروش، خرید و خزانه‌داری را پوشش می‌دهد.

---

## فهرست

- [معرفی](#معرفی)
- [قابلیت‌ها](#قابلیت‌ها)
- [معماری](#معماری)
- [تکنولوژی‌ها](#تکنولوژی‌ها)
- [ساختار پروژه](#ساختار-پروژه)
- [پیش‌نیازها](#پیشنیازها)
- [تنظیمات](#تنظیمات)
- [راه‌اندازی سریع](#راهاندازی-سریع)
- [Docker](#docker)
- [Migrationها](#migrationها)
- [مسیرهای API](#مسیرهای-api)
- [فرآیند احراز هویت](#فرآیند-احراز-هویت)
- [کنترل دسترسی](#کنترل-دسترسی)
- [دستورهای Make](#دستورهای-make)
- [نکات Production](#نکات-production)

---

## معرفی

Rekar Backend لایه API سامانه رکار است. این سرویس با رویکرد modular و Clean Architecture پیاده‌سازی شده و برای سناریوهای مالی چندشرکته، کنترل دسترسی دقیق، ثبت رویدادهای مالی و عملیات روزمره کسب‌وکار طراحی شده است.

آدرس پایه API:

```text
/api/v1
```

بررسی سلامت سرویس:

```text
GET /api/v1/health
```

---

## قابلیت‌ها

- مدیریت چند شرکت یا tenant در یک سیستم واحد
- ثبت‌نام phone-first با OTP
- احراز هویت JWT با access token و refresh token
- نگهداری OTP، refresh token و blacklist خروج در Redis
- RBAC با نقش‌ها و دسترسی‌های tenant-scoped
- نقشه حساب، اسناد حسابداری، سال مالی، بستن سال مالی و گزارش‌های مالی
- مدیریت کالا، دسته‌بندی، انبار، موجودی، اسناد انبار و گزارش‌های انبار
- مدیریت مشتری، اسناد فروش، دریافت‌ها، صورتحساب و گزارش‌های فروش
- مدیریت تامین‌کننده، اسناد خرید، پرداخت‌ها، صورتحساب و گزارش‌های خرید
- خزانه‌داری شامل صندوق، بانک، چک، انتقال، تراکنش، مغایرت‌گیری و صورتحساب بانکی
- Migrationهای PostgreSQL برای schema و داده‌های اولیه
- راه‌اندازی محلی و production با Docker Compose

---

## معماری

پروژه بر اساس اصول Clean Architecture سازمان‌دهی شده است. هر ماژول تجاری، لایه‌های domain، usecase، repository و delivery خودش را دارد.

```text
internal/<module>/
├── domain/       # entityها و interfaceهای repository
├── usecase/      # منطق کسب‌وکار و workflowها
├── repository/   # پیاده‌سازی PostgreSQL / Redis
└── delivery/
    ├── http/     # handlerها و routeها
    └── dto/      # مدل‌های request و response
```

جهت وابستگی:

```text
delivery -> usecase -> domain <- repository
```

لایه `domain` به HTTP، دیتابیس، Redis، frameworkها و سرویس‌های خارجی وابسته نیست.

---

## تکنولوژی‌ها

- Go `1.25.5`
- PostgreSQL `16`
- Redis `7`
- `chi` برای routing
- `pgx/v5` برای اتصال به PostgreSQL
- `go-redis/v9` برای اتصال به Redis
- `zap` برای structured logging
- `validator/v10` برای validation
- `jwt/v5` برای مدیریت JWT
- `bcrypt` برای hash کردن رمز عبور
- `shopspring/decimal` برای محاسبات مالی دقیق
- `excelize` برای workflowهای مرتبط با فایل Excel
- Docker و Docker Compose

---

## ساختار پروژه

```text
.
├── main.go                 # نقطه شروع برنامه
├── internal/
│   ├── accounting/         # حسابداری، سند، سال مالی، گزارش‌ها
│   ├── auth/               # ثبت‌نام، ورود، OTP، فراموشی رمز
│   ├── container/          # wiring وابستگی‌ها
│   ├── inventory/          # کالا، انبار، موجودی، اسناد انبار
│   ├── purchases/          # تامین‌کنندگان، خرید، پرداخت، گزارش‌ها
│   ├── rbac/               # نقش‌ها، دسترسی‌ها، مجوز اعضا
│   ├── router/             # ثبت routeها و middlewareها
│   ├── sales/              # مشتریان، فروش، دریافت، گزارش‌ها
│   ├── shared/             # خطاها، middlewareها، response مشترک
│   ├── tenant/             # شرکت‌ها، اعضا، سال مالی
│   └── treasury/           # بانک، صندوق، چک، تراکنش، مغایرت‌گیری
├── migrations/sql/         # migrationهای دیتابیس
├── pkg/
│   ├── config/             # بارگذاری تنظیمات
│   ├── database/           # کلاینت PostgreSQL و Redis
│   ├── jwt/                # سرویس JWT
│   ├── logger/             # تنظیم logger
│   ├── sms/                # providerهای پیامک
│   └── utils/              # ابزارهای عمومی
├── Dockerfile
├── docker-compose.yml
├── Makefile
├── go.mod
└── go.sum
```

---

## پیش‌نیازها

برای توسعه محلی به موارد زیر نیاز دارید:

- Go `1.25+`
- Docker و Docker Compose
- `make`
- ابزار `golang-migrate`

نصب `golang-migrate`:

```bash
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest
```

---

## تنظیمات

برنامه تنظیمات را از environment variableها می‌خواند و در محیط توسعه فایل `.env` را هم به صورت خودکار load می‌کند.

اگر فایل نمونه دارید:

```bash
cp .env.example .env
```

در غیر این صورت یک فایل `.env` بسازید:

```env
APP_ENV=development
APP_PORT=8080
APP_NAME=rekar
APP_VERSION=1.0.0

DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=postgres
DB_NAME=rekar
DB_SSLMODE=disable
DB_MAX_CONNS=25
DB_MIN_CONNS=5
DB_CONN_MAX_LIFETIME=5m

REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_PASSWORD=
REDIS_DB=0

JWT_SECRET=change-me-to-a-long-random-secret
JWT_ACCESS_EXPIRY=15m
JWT_REFRESH_EXPIRY=168h

LOG_LEVEL=info
LOG_FORMAT=console

CORS_ALLOWED_ORIGINS=http://localhost:3000

SMS_PROVIDER=mock
SMS_API_KEY=
SMS_TEMPLATE_ID=0
SMS_PARAM_NAME=Code

OTP_CODE_TTL=2m
OTP_RESEND_COOLDOWN=60s
OTP_HOURLY_LIMIT=5
```

نکات مهم:

- مقدار `JWT_SECRET` باید طولانی، تصادفی و محرمانه باشد.
- مقدار `DB_PASSWORD` در production نباید مقدار پیش‌فرض باشد.
- مقدار `CORS_ALLOWED_ORIGINS` باید دامنه واقعی frontend باشد.
- اگر `SMS_PROVIDER=smsir` باشد، مقدارهای `SMS_API_KEY` و `SMS_TEMPLATE_ID` الزامی هستند.

---

## راه‌اندازی سریع

اجرای PostgreSQL و Redis:

```bash
make docker-up
```

اجرای migrationها:

```bash
make migrate-up
```

اجرای سرور:

```bash
make run
```

آدرس API:

```text
http://localhost:8080/api/v1
```

تست سلامت سرویس:

```bash
curl http://localhost:8080/api/v1/health
```

برای توسعه محلی، provider پیامک را mock بگذارید:

```env
SMS_PROVIDER=mock
```

در حالت mock، کد OTP در log برنامه چاپ می‌شود و پیامک واقعی ارسال نمی‌شود.

---

## Docker

اجرای فقط سرویس‌های زیرساختی:

```bash
make docker-up
```

اجرای migration داخل Docker:

```bash
make docker-migrate
```

اجرای کل stack:

```bash
make docker-all
```

در این حالت سرویس `migrate` قبل از `app` اجرا می‌شود. اگر migration موفق نباشد، app بالا نمی‌آید.

توقف سرویس‌ها:

```bash
make docker-down
```

سرویس‌های تعریف‌شده در `docker-compose.yml`:

- `postgres`
- `redis`
- `app`
- `migrate`

---

## Migrationها

مسیر migrationها:

```text
migrations/sql
```

در زمان اجرای برنامه، migrationها قبل از شروع HTTP server به صورت خودکار اجرا می‌شوند. فایل‌های SQL داخل binary نیز embed شده‌اند، بنابراین در deploymentهای بدون Docker هم برنامه می‌تواند جدول‌ها را بسازد یا به‌روزرسانی کند.

اجرای همه migrationهای اجرا نشده:

```bash
make migrate-up
```

برگشت یک migration:

```bash
make migrate-down
```

ساخت migration جدید:

```bash
make migrate-create NAME=add_new_feature
```

نمایش نسخه فعلی migration:

```bash
make migrate-status
```

---

## مسیرهای API

تمام مسیرها زیر `/api/v1` هستند.

### Auth

مسیرهای عمومی:

```text
POST /auth/register
POST /auth/verify-otp
POST /auth/resend-otp
POST /auth/login
POST /auth/refresh
POST /auth/forgot-password
POST /auth/verify-reset-otp
POST /auth/reset-password
```

مسیرهای محافظت‌شده:

```text
GET  /auth/me
POST /auth/logout
PUT  /auth/change-password
```

### Tenant

```text
GET    /tenants
POST   /tenants
GET    /tenants/{tenantID}
PUT    /tenants/{tenantID}/settings
GET    /tenants/{tenantID}/fiscal-years
POST   /tenants/{tenantID}/fiscal-years
POST   /tenants/{tenantID}/fiscal-years/{fyID}/close
POST   /tenants/{tenantID}/members/invite
GET    /tenants/{tenantID}/members
DELETE /tenants/{tenantID}/members/{memberID}
```

### RBAC

```text
GET    /permissions
GET    /tenants/{tenantID}/roles
POST   /tenants/{tenantID}/roles
GET    /tenants/{tenantID}/roles/{roleID}
PUT    /tenants/{tenantID}/roles/{roleID}
DELETE /tenants/{tenantID}/roles/{roleID}
PUT    /tenants/{tenantID}/roles/{roleID}/permissions
GET    /tenants/{tenantID}/members/{memberID}/roles
PUT    /tenants/{tenantID}/members/{memberID}/roles
GET    /tenants/{tenantID}/members/{memberID}/permissions
PUT    /tenants/{tenantID}/members/{memberID}/permissions
GET    /tenants/{tenantID}/members/{memberID}/effective-permissions
GET    /tenants/{tenantID}/permission-matrix
GET    /tenants/{tenantID}/my-permissions
```

### Accounting

```text
GET    /accounting/accounts
GET    /accounting/accounts/tree
GET    /accounting/accounts/search
GET    /accounting/accounts/{id}
POST   /accounting/accounts
POST   /accounting/accounts/seed-default
PUT    /accounting/accounts/{id}
DELETE /accounting/accounts/{id}

GET    /accounting/floating-subs
POST   /accounting/floating-subs
PUT    /accounting/floating-subs/{id}
DELETE /accounting/floating-subs/{id}
GET    /accounting/dimension-types

GET    /accounting/journal
POST   /accounting/journal
GET    /accounting/journal/{id}
PUT    /accounting/journal/{id}
DELETE /accounting/journal/{id}
POST   /accounting/journal/{id}/promote-temp
POST   /accounting/journal/{id}/post-final
POST   /accounting/journal/{id}/downgrade-draft
POST   /accounting/journal/{id}/void
POST   /accounting/journal/{id}/copy
POST   /accounting/journal/{id}/reverse

GET    /accounting/fiscal-years
GET    /accounting/fiscal-years/active
GET    /accounting/fiscal-years/{id}
POST   /accounting/fiscal-years
PUT    /accounting/fiscal-years/{id}
DELETE /accounting/fiscal-years/{id}
POST   /accounting/fiscal-years/{id}/close
POST   /accounting/fiscal-years/{id}/reopen

GET    /accounting/reports/trial-balance
GET    /accounting/reports/general-ledger/{accountId}
GET    /accounting/reports/subsidiary-ledger/{accountId}/{dimensionTypeId}
GET    /accounting/reports/journal-ledger
GET    /accounting/reports/balance-sheet
GET    /accounting/reports/profit-loss
GET    /accounting/reports/account-browse
```

### Inventory

```text
GET    /inventory/categories
POST   /inventory/categories
PUT    /inventory/categories/{id}
DELETE /inventory/categories/{id}

GET    /inventory/products
GET    /inventory/products/search
GET    /inventory/products/{id}
POST   /inventory/products
PUT    /inventory/products/{id}
DELETE /inventory/products/{id}

GET    /inventory/warehouses
GET    /inventory/warehouses/{id}
POST   /inventory/warehouses
PUT    /inventory/warehouses/{id}
DELETE /inventory/warehouses/{id}
POST   /inventory/warehouses/{id}/set-default

GET    /inventory/documents
GET    /inventory/documents/{id}
POST   /inventory/documents
PUT    /inventory/documents/{id}
DELETE /inventory/documents/{id}
POST   /inventory/documents/{id}/confirm
POST   /inventory/documents/{id}/void

GET    /inventory/stock
GET    /inventory/stock/products/{id}
GET    /inventory/reports/kardex/{productId}
GET    /inventory/reports/low-stock
GET    /inventory/reports/valuation
GET    /inventory/settings
PUT    /inventory/settings
```

### Sales

```text
GET    /sales/customers
GET    /sales/customers/search
GET    /sales/customers/{id}
POST   /sales/customers
PUT    /sales/customers/{id}
DELETE /sales/customers/{id}
GET    /sales/customers/{id}/balance
GET    /sales/customers/{id}/statement

GET    /sales/documents
GET    /sales/documents/{id}
POST   /sales/documents
PUT    /sales/documents/{id}
DELETE /sales/documents/{id}
POST   /sales/documents/{id}/confirm
POST   /sales/documents/{id}/void
POST   /sales/documents/{id}/convert-to-invoice
POST   /sales/documents/{id}/duplicate

GET    /sales/payments
GET    /sales/payments/{id}
POST   /sales/payments
POST   /sales/payments/{id}/void
GET    /sales/payments/{id}/allocations

GET    /sales/settings
PUT    /sales/settings
GET    /sales/reports/summary
GET    /sales/reports/by-period
GET    /sales/reports/top-customers
GET    /sales/reports/top-products
GET    /sales/reports/aging
```

### Purchases

```text
GET    /purchases/suppliers
GET    /purchases/suppliers/search
GET    /purchases/suppliers/{id}
GET    /purchases/suppliers/{id}/balance
GET    /purchases/suppliers/{id}/statement
POST   /purchases/suppliers
PUT    /purchases/suppliers/{id}
DELETE /purchases/suppliers/{id}

GET    /purchases/documents
GET    /purchases/documents/{id}
POST   /purchases/documents
PUT    /purchases/documents/{id}
DELETE /purchases/documents/{id}
POST   /purchases/documents/{id}/confirm
POST   /purchases/documents/{id}/void
POST   /purchases/documents/{id}/convert-to-invoice
POST   /purchases/documents/{id}/duplicate

GET    /purchases/payments
GET    /purchases/payments/{id}
POST   /purchases/payments
POST   /purchases/payments/{id}/void

GET    /purchases/settings
PUT    /purchases/settings
GET    /purchases/reports/summary
GET    /purchases/reports/by-period
GET    /purchases/reports/top-suppliers
GET    /purchases/reports/top-products
GET    /purchases/reports/aging
```

### Treasury

```text
GET    /treasury/cash-boxes
GET    /treasury/cash-boxes/{id}
POST   /treasury/cash-boxes
PUT    /treasury/cash-boxes/{id}
DELETE /treasury/cash-boxes/{id}

GET    /treasury/banks
GET    /treasury/banks/{id}
POST   /treasury/banks
PUT    /treasury/banks/{id}
DELETE /treasury/banks/{id}

GET    /treasury/cheque-books
POST   /treasury/cheque-books
DELETE /treasury/cheque-books/{id}

GET    /treasury/cheques
GET    /treasury/cheques/{id}
POST   /treasury/cheques
DELETE /treasury/cheques/{id}
POST   /treasury/cheques/{id}/deposit
POST   /treasury/cheques/{id}/clear
POST   /treasury/cheques/{id}/bounce
POST   /treasury/cheques/{id}/return-to-payer
POST   /treasury/cheques/{id}/issue
POST   /treasury/cheques/{id}/pay
POST   /treasury/cheques/{id}/bounce-issued
POST   /treasury/cheques/{id}/cancel

GET    /treasury/transactions
GET    /treasury/transactions/{id}
POST   /treasury/transactions
POST   /treasury/transactions/{id}/void
POST   /treasury/transactions/{id}/reconcile
POST   /treasury/transactions/{id}/unreconcile

GET    /treasury/transfers
GET    /treasury/transfers/{id}
POST   /treasury/transfers
POST   /treasury/transfers/{id}/void

GET    /treasury/statements
GET    /treasury/statements/{id}
POST   /treasury/statements
DELETE /treasury/statements/{id}
POST   /treasury/statements/{id}/suggest-matches
POST   /treasury/statement-lines/{lineId}/match
POST   /treasury/statement-lines/{lineId}/unmatch

GET    /treasury/settings
PUT    /treasury/settings
```

---

## فرآیند احراز هویت

ثبت‌نام در رکار phone-first است.

```text
1. POST /auth/register
   - کاربر با وضعیت تایید نشده ساخته می‌شود.
   - کد OTP ارسال می‌شود.
   - در این مرحله token صادر نمی‌شود.

2. POST /auth/verify-otp
   - کد OTP تایید می‌شود.
   - شماره موبایل کاربر verified می‌شود.
   - access token و refresh token صادر می‌شود.

3. POST /tenants
   - نیازمند authentication است.
   - فقط کاربر verified می‌تواند tenant بسازد.
   - سازنده tenant نقش owner می‌گیرد.
```

درخواست‌های محافظت‌شده:

```text
Authorization: Bearer <access_token>
```

درخواست‌های وابسته به tenant:

```text
X-Tenant-ID: <tenant_uuid>
```

---

## کنترل دسترسی

سیستم دسترسی بر پایه RBAC پیاده‌سازی شده است. دسترسی‌ها tenant-scoped هستند و به نقش‌ها یا مستقیم به اعضا اختصاص داده می‌شوند.

الگوی نام‌گذاری permissionها:

```text
<module>:<resource>:<action>
```

نمونه‌ها:

```text
acc:journal:create
inv:product:read
sales:invoice:confirm
purchases:supplier:update
treasury:cheque:change_status
```

نقش‌ها و permissionهای سیستمی از طریق migrationها seed می‌شوند. هر tenant می‌تواند نقش‌های سفارشی خودش را نیز تعریف کند.

---

## دستورهای Make

```text
make help             نمایش دستورهای موجود
make run              اجرای سرور local
make build            ساخت binary در bin/server
make tidy             اجرای go mod tidy
make fmt              فرمت کدهای Go
make test             اجرای تست‌ها با race detector
make test-cover       ساخت گزارش coverage
make lint             اجرای golangci-lint
make migrate-up       اجرای migrationها
make migrate-down     برگشت یک migration
make migrate-create   ساخت migration جدید: make migrate-create NAME=add_table
make migrate-status   نمایش نسخه فعلی migration
make docker-up        اجرای PostgreSQL و Redis
make docker-down      توقف سرویس‌های Docker Compose
make docker-build     build image
make docker-migrate   اجرای migration در Docker
make docker-all       اجرای کل stack
```

---

## نکات Production

- فایل `.env` نباید وارد Git شود.
- مقدار `JWT_SECRET` باید امن، طولانی و تصادفی باشد.
- برای production از `SMS_PROVIDER=smsir` با credential معتبر استفاده کنید.
- مقدار `CORS_ALLOWED_ORIGINS` را فقط به دامنه‌های قابل اعتماد محدود کنید.
- قبل از deploy نسخه جدید، migrationها را اجرا کنید.
- برنامه را پشت reverse proxy مثل Nginx یا Caddy قرار دهید.
- TLS را در reverse proxy یا load balancer terminate کنید.
- وضعیت PostgreSQL، Redis، logهای برنامه و خطاهای migration را مانیتور کنید.
- backup دیتابیس و فرآیند restore را به صورت دوره‌ای تست کنید.

---

## License

Private project. All rights reserved.

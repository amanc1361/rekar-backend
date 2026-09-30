# رکار — بکند نرم‌افزار حسابداری SaaS

> نسخه `1.2.0` — Auth با OTP موبایل + Tenant + RBAC

سیستم حسابداری چند-شرکته (multi-tenant) با Go، PostgreSQL، Redis. معماری Clean Architecture، احراز هویت با OTP پیامکی (sms.ir)، و سیستم نقش/دسترسی کامل.

---

## فهرست

- [معماری](#معماری)
- [ماژول‌ها](#ماژول‌ها)
- [Quick Start](#quick-start)
- [فلو ثبت‌نام](#فلو-ثبت‌نام)
- [API کامل](#api-کامل)
- [SMS و OTP](#sms-و-otp)
- [نقش‌های پیش‌فرض](#نقش‌های-پیش‌فرض)
- [Deploy روی سرور](#deploy-روی-سرور)
- [Tech Stack](#tech-stack)

---

## معماری

پیاده‌سازی Clean Architecture. هر ماژول چهار لایه دارد:

```
internal/<module>/
├── domain/       # entity + repository interfaces — صفر وابستگی خارجی
├── usecase/      # business logic — یک فایل = یک use case
├── repository/   # پیاده‌سازی domain interfaces (postgres / redis)
└── delivery/
    ├── http/     # handler + routes
    └── dto/      # request + response models
```

**اصل وابستگی:** فقط از بیرون به داخل. `delivery → usecase → domain ← repository`.
دامنه (`domain`) به هیچ پکیج بیرونی وابسته نیست.

---

## ماژول‌ها

| ماژول    | وضعیت     | توضیح                                                |
|----------|-----------|------------------------------------------------------|
| `auth`   | ✅ کامل   | register با OTP، verify، login، refresh، change-pwd  |
| `tenant` | ✅ کامل   | create (verified-only)، settings، fiscal-year، invite |
| `rbac`   | ✅ کامل   | roles، permissions، member-roles                     |
| `acc`    | ⏳ بعدی   | حسابداری — نقشه حساب، سند، دفتر کل                  |

---

## Quick Start

### Local Development

```bash
# ۱. کپی env
cp .env.example .env
# ⚠️ JWT_SECRET را عوض کنید

# ۲. اجرای postgres + redis
make docker-up

# ۳. اجرای migration ها
# migrationها را خود برنامه هنگام شروع اجرا می‌کند (schema پایه: migrations/sql/000001_schema.up.sql)

# ۴. اجرای سرور
make run
```

سرور روی `http://localhost:8080` بالا می‌آید. در dev از `SMS_PROVIDER=mock` استفاده می‌شود — کد OTP در لاگ چاپ می‌شود:

```
INFO  📱 [MOCK SMS] OTP sent  mobile=09120000000  code=482910
```

---

## فلو ثبت‌نام

سیستم phone-first است: موبایل اجباری، ایمیل اختیاری.

```
1. POST /auth/register {phone, password, full_name, email?}
   ↓ کاربر ساخته می‌شود (is_verified=false)
   ↓ OTP به موبایل ارسال می‌شود
   ← پاسخ: { user_id, otp_expires_in_sec, resend_cooldown_sec }
   ❌ توکن صادر نمی‌شود

2. POST /auth/verify-otp {phone, code}
   ↓ کد چک می‌شود (constant-time compare)
   ↓ is_verified=true، phone_verified_at=NOW()
   ← پاسخ: { access_token, refresh_token, user }

3. ← کاربر می‌تواند tenant بسازد ✅
```

اگر OTP فراموش شد، `POST /auth/resend-otp {phone}` (با cooldown ۶۰ ثانیه و حداکثر ۵ بار در ساعت).

---

## API کامل

تمام endpoint ها زیر `/api/v1` هستند.

### Auth — Public

| Method | Path | Body | توضیح |
|--------|------|------|-------|
| `POST` | `/auth/register` | `{phone, password, full_name, email?}` | ثبت‌نام، OTP می‌فرستد |
| `POST` | `/auth/verify-otp` | `{phone, code}` | تایید OTP و دریافت توکن |
| `POST` | `/auth/resend-otp` | `{phone}` | ارسال مجدد با rate limit |
| `POST` | `/auth/login` | `{phone, password}` | ورود — اگر verify نشده، 403 |
| `POST` | `/auth/refresh` | `{refresh_token}` | تجدید توکن |
| `POST` | `/auth/forgot-password` | `{phone}` | درخواست reset، OTP می‌فرستد |
| `POST` | `/auth/forgot-password/verify` | `{phone, code}` | تایید OTP و دریافت reset_token |
| `POST` | `/auth/reset-password` | `{reset_token, new_password}` | تغییر رمز با reset_token |

### Auth — Protected (نیاز به `Authorization: Bearer <token>`)

| Method | Path | توضیح |
|--------|------|-------|
| `GET` | `/auth/me` | اطلاعات کاربر |
| `POST` | `/auth/logout` | خروج (blacklist توکن) |
| `PUT` | `/auth/change-password` | تغییر رمز |

### Tenant — نیاز به Auth (و Verified برای create)

| Method | Path | توضیح |
|--------|------|-------|
| `POST` | `/tenants` | ⚠️ نیاز به موبایل verified — ایجاد شرکت، کاربر سازنده owner می‌شود |
| `GET` | `/tenants` | لیست شرکت‌های کاربر |
| `GET` | `/tenants/{id}` | جزئیات شرکت + سال مالی فعال |
| `PUT` | `/tenants/{id}/settings` | به‌روزرسانی تنظیمات (currency، language، …) |
| `POST` | `/tenants/{id}/fiscal-years` | ایجاد سال مالی |
| `GET` | `/tenants/{id}/fiscal-years` | لیست سال‌های مالی |
| `POST` | `/tenants/{id}/fiscal-years/{fyID}/close` | بستن سال مالی |
| `POST` | `/tenants/{id}/members/invite` | دعوت کاربر با ایمیل |
| `GET` | `/tenants/{id}/members` | لیست اعضا (paginated) |
| `DELETE` | `/tenants/{id}/members/{memberID}` | حذف عضو (فقط owner) |

### RBAC — نیاز به Auth + Tenant header

| Method | Path | توضیح |
|--------|------|-------|
| `GET` | `/permissions?module=ACC` | لیست همه دسترسی‌ها (با فیلتر ماژول) |
| `GET` | `/tenants/{id}/roles` | لیست نقش‌های شرکت (system + custom) |
| `POST` | `/tenants/{id}/roles` | ایجاد نقش جدید |
| `GET` | `/tenants/{id}/roles/{roleID}` | جزئیات نقش + permissions |
| `DELETE` | `/tenants/{id}/roles/{roleID}` | حذف نقش (فقط custom) |
| `PUT` | `/tenants/{id}/roles/{roleID}/permissions` | تنظیم permissions نقش |
| `GET` | `/tenants/{id}/members/{memberID}/roles` | نقش‌ها + دسترسی‌های عضو |
| `PUT` | `/tenants/{id}/members/{memberID}/roles` | اختصاص نقش به عضو |

### Headers مهم
- `Authorization: Bearer <access_token>` — برای endpoint های protected
- `X-Tenant-ID: <uuid>` — برای endpoint های tenant-scoped (tenant + RBAC)

### ساختار Response

```json
// موفق
{
  "success": true,
  "data": { ... },
  "meta": { "page": 1, "per_page": 20, "total": 100 }
}

// خطا
{
  "success": false,
  "error": {
    "code": "PHONE_NOT_VERIFIED",
    "message": "phone number not verified — please verify with OTP first"
  }
}
```

---

## SMS و OTP

### Provider انتخابی

| Provider | کاربرد |
|----------|--------|
| `mock` | برای dev — کد را در لاگ چاپ می‌کند، SMS واقعی نمی‌فرستد |
| `smsir` | برای production — استفاده از API.sms.ir |

### راه‌اندازی sms.ir

1. در [panel.sms.ir](https://panel.sms.ir) ثبت‌نام کنید
2. یک خط سرویسی فعال کنید (هزینه شارژ)
3. در «وب‌سرویس > سرویس API»، کلید API را بگیرید (`SMS_API_KEY`)
4. در «ارسال سریع > قالب»، قالب OTP بسازید با متن:
   ```
   کد تایید رکار: %Code%
   از این کد برای ورود به حساب خود استفاده کنید.
   ```
5. شناسه قالب را در `SMS_TEMPLATE_ID` و کلید API را در `SMS_API_KEY` قرار دهید
6. در `.env`:
   ```
   SMS_PROVIDER=smsir
   SMS_API_KEY=<your-api-key>
   SMS_TEMPLATE_ID=<your-template-id>
   SMS_PARAM_NAME=Code
   ```

### تنظیمات OTP

| متغیر | پیش‌فرض | توضیح |
|-------|---------|-------|
| `OTP_CODE_TTL` | `2m` | اعتبار کد |
| `OTP_RESEND_COOLDOWN` | `60s` | فاصله بین درخواست‌های ارسال |
| `OTP_HOURLY_LIMIT` | `5` | حداکثر OTP در ساعت برای هر شماره |

### امنیت

- **constant-time compare** برای جلوگیری از timing attack
- **rate limit چندلایه:** cooldown 60s + hourly limit + max 5 attempts
- **enumeration protection:** `resend-otp` برای شماره ناموجود همان پاسخ موفق می‌دهد
- **OTP 6 رقمی** با `crypto/rand` — نه `math/rand`
- **بعد از verify، OTP حذف می‌شود** و قابل استفاده مجدد نیست

---

## نقش‌های پیش‌فرض

پس از migration، این نقش‌های سیستمی ساخته می‌شوند (`tenant_id = NULL`):

| نقش | توضیح |
|-----|-------|
| `owner` | همه permissions — به سازنده tenant داده می‌شود |
| `admin` | همه به‌جز delete و approve |
| `accountant` | حسابداری + صندوق + read-only بقیه |
| `viewer` | فقط read و view |
| `member` | بدون دسترسی پیش‌فرض — owner اضافه می‌کند (پیش‌فرض هنگام invite) |

نقش‌های سیستمی **قابل ویرایش/حذف نیستند**. هر شرکت می‌تواند نقش‌های سفارشی (`is_system=false`) بسازد.

---

## Deploy روی سرور

```bash
# روی سرور
git clone <repo>
cd rekar-backend

# تنظیم env با مقادیر production
cp .env.example .env
# ⚠️ این مقادیر را عوض کنید:
#   - JWT_SECRET (تصادفی، حداقل ۳۲ کاراکتر)
#   - DB_PASSWORD
#   - CORS_ALLOWED_ORIGINS (دامنه فرانت)
#   - SMS_PROVIDER=smsir + SMS_API_KEY + SMS_TEMPLATE_ID

# اجرای کامل (postgres + redis + app)
make docker-all

# یکبار migration
# migrationها را خود برنامه هنگام شروع اجرا می‌کند
```

سرور روی پورت `8080` بالا می‌آید. حتماً پشت reverse proxy (nginx/caddy) با SSL بگذارید.

---

## Tech Stack

- **Go 1.25+**
- **PostgreSQL 16** — `pgx/v5` (نه ORM)
- **Redis 7** — برای OTP، blacklist توکن، refresh tokens
- **chi** — router
- **zap** — structured logging
- **validator/v10** — validation
- **bcrypt** — password hashing
- **JWT (HS256)** — `github.com/golang-jwt/jwt/v5`
- **crypto/rand** — تولید OTP و JWT secret
- **sms.ir** — SMS provider برای production

---

## Make Targets

```
make help            # نمایش راهنما
make run             # اجرای local
make build           # build باینری
make test            # اجرای تست‌ها
make tidy            # مرتب کردن go.mod
make new-migration NAME=add_xyz  # فایل migration تازه؛ برنامه هنگام شروع اجرایش می‌کند
make docker-up       # postgres + redis
make docker-all      # کل stack
# migrationها خودکار هنگام شروع برنامه اجرا می‌شوند  # migration در docker
```

---

## ماژول حسابداری (فاز ۱)

این نسخه شامل فاز ۱ ماژول حسابداری است:

### قابلیت‌ها
- ✅ نقشه حساب درختی نامحدود با ۲۱۲ سرفصل پیش‌فرض ایرانی
- ✅ تفصیلی شناور چند-بعدی (۰، ۱، ۲، ۳ یا بیشتر بُعد روی هر ردیف)
- ✅ ۸ نوع تفصیلی پیش‌فرض: مشتری، تأمین‌کننده، پرسنل، حساب بانکی، مرکز هزینه، پروژه، سهامدار، انبار
- ✅ ثبت سند با چرخه پیش‌نویس → موقت → قطعی
- ✅ شماره‌گذاری gap-free (document_number + journal_number) — atomic با SELECT FOR UPDATE
- ✅ ارز خارجی روی هر ردیف با نرخ تبدیل
- ✅ Audit log برای همه تغییرات

### راه‌اندازی فاز ۱

```bash
# ۱. اجرای migration های جدید
# migrationها خودکار هنگام شروع برنامه اجرا می‌شوند

# ۲. اضافه کردن dependency جدید (shopspring/decimal)
go mod tidy

# ۳. اجرا
make run
```

### Endpoint های جدید (همه protected با authMW + tenantMW)

```
# نقشه حساب
GET    /api/v1/accounting/accounts            — لیست
GET    /api/v1/accounting/accounts/tree       — درختی
GET    /api/v1/accounting/accounts/search     — autocomplete
POST   /api/v1/accounting/accounts            — ساخت
POST   /api/v1/accounting/accounts/seed-default  — افزودن ۲۱۲ سرفصل پیش‌فرض
PUT    /api/v1/accounting/accounts/:id        — ویرایش
DELETE /api/v1/accounting/accounts/:id        — حذف

# تفصیلی شناور
GET    /api/v1/accounting/floating-subs       — لیست
POST   /api/v1/accounting/floating-subs       — ساخت
PUT    /api/v1/accounting/floating-subs/:id   — ویرایش
DELETE /api/v1/accounting/floating-subs/:id   — حذف

# انواع تفصیلی
GET    /api/v1/accounting/dimension-types     — لیست

# اسناد
GET    /api/v1/accounting/journal             — لیست با فیلتر
GET    /api/v1/accounting/journal/:id         — جزئیات
POST   /api/v1/accounting/journal             — ساخت (draft)
PUT    /api/v1/accounting/journal/:id         — ویرایش (فقط draft و temp)
DELETE /api/v1/accounting/journal/:id         — حذف (فقط draft)
POST   /api/v1/accounting/journal/:id/promote-temp     — draft → temp
POST   /api/v1/accounting/journal/:id/post-final       — temp → final (lock)
POST   /api/v1/accounting/journal/:id/downgrade-draft  — temp → draft
POST   /api/v1/accounting/journal/:id/void             — باطل کردن

# سال مالی
GET    /api/v1/accounting/fiscal-years        — لیست
GET    /api/v1/accounting/fiscal-years/active — سال فعال
POST   /api/v1/accounting/fiscal-years        — ساخت
```

### نمونه workflow

```bash
# ۱. ساخت سال مالی
curl -X POST http://localhost:8080/api/v1/accounting/fiscal-years \
  -H "Authorization: Bearer $TOKEN" -H "X-Tenant-ID: $TENANT" \
  -d '{"name":"۱۴۰۳","start_date":"2024-03-21","end_date":"2025-03-20"}'

# ۲. seed سرفصل‌های پیش‌فرض (یکبار برای هر شرکت)
curl -X POST http://localhost:8080/api/v1/accounting/accounts/seed-default \
  -H "Authorization: Bearer $TOKEN" -H "X-Tenant-ID: $TENANT"

# ۳. ساخت تفصیلی شناور (مثلاً مشتری)
curl -X POST http://localhost:8080/api/v1/accounting/floating-subs \
  -d '{"dimension_type_id":"...","code":"C001","name":"شرکت آلفا"}'

# ۴. ساخت سند
curl -X POST http://localhost:8080/api/v1/accounting/journal \
  -d '{
    "fiscal_year_id":"...",
    "entry_date":"2024-04-15",
    "description":"فروش نقدی",
    "lines":[
      {"account_id":"<صندوق>","debit":"1000000","credit":"0"},
      {"account_id":"<درآمد فروش>","debit":"0","credit":"1000000"}
    ]
  }'

# ۵. ارتقا به موقت
curl -X POST http://localhost:8080/api/v1/accounting/journal/<id>/promote-temp

# ۶. ثبت قطعی
curl -X POST http://localhost:8080/api/v1/accounting/journal/<id>/post-final
```

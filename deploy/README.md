# استقرار rekar روی سرور مشترک (87.107.129.23)

این سرور از قبل اپ `leksuu` را اجرا می‌کند. `rekar` کنار آن می‌نشیند و
**postgres و redis مشترک** را با آن شریک می‌شود، ولی دیتابیس، کاربر دیتابیس،
شماره‌ی redis DB و باکت S3ِ جدا دارد.

```
┌─ platform-infra (compose) ──────────────────────────────┐
│  platform-postgres   platform-redis                     │
└─────────────────────────────────────────────────────────┘
┌─ platform-edge (compose) ───────────────────────────────┐
│  platform-caddy      ← تنها صاحب پورت ۸۰/۴۴۳            │
│    conf.d/leksuu.caddy  →  api:8080 / frontend:3000     │
│    conf.d/rekar.caddy   →  rekar-api / rekar-frontend   │
└─────────────────────────────────────────────────────────┘
┌─ leksuu (compose) ─┐  ┌─ rekar (compose) ───────────────┐
│  api  frontend     │  │  rekar-api  rekar-frontend      │
│                    │  │  rekar-chrome (تولید PDF)       │
└────────────────────┘  └─────────────────────────────────┘
        همه روی شبکه‌ی داکرِ مشترک `platform`
```

## چرا نام سرویس‌ها پیشوند `rekar-` دارند

شبکه‌ی `platform` بین همه‌ی اپ‌ها مشترک است و Compose نام هر سرویس را
به‌عنوان DNS alias ثبت می‌کند. `leksuu` از قبل سرویس‌هایی به نام `api` و
`frontend` دارد؛ اگر `rekar` هم همان نام‌ها را می‌گرفت، DNS بین دو اپ
round-robin می‌شد و بخشی از ترافیک `leksuu` به بک‌اند `rekar` می‌رسید.

## مسیرهای روی سرور

| مسیر | محتوا |
|---|---|
| `/opt/platform/edge/` | compose و Caddyfile مشترک |
| `/opt/platform/secrets/rekar.env` | تنظیمات بک‌اند (۶۴۰، گروه `rekar-deploy`) |
| `/opt/platform/secrets/rekar-frontend.env` | تنظیمات runtimeِ فرانت‌اند |
| `/opt/rekar/deploy/rekar.compose.yml` | compose اپ |
| `/opt/rekar/deploy/deploy.sh` | اسکریپت استقرار |
| `/opt/rekar/deploy/.env` | تگ ایمیج فعلیِ هر کامپوننت (خودکار) |

## خط لوله‌ی CI/CD

هر push روی `main`:

1. **build** روی رانر رایگان GitHub → ایمیج به `ghcr.io` پوش می‌شود.
2. **deploy** روی رانر self-hosted سرور → فقط `pull` و `up -d`.

سرور ۳ هسته و ۶ گیگ رم دارد و `leksuu` هم رویش است، پس build (به‌خصوص
`next build`) عمداً آنجا انجام نمی‌شود.

`deploy.sh` بعد از بالا آوردن کانتینر منتظر سبز شدن healthcheck می‌ماند؛
اگر سالم نشد، خودکار به تگ قبلی برمی‌گردد. یعنی یک build خراب سایت را
پایین نمی‌آورد.

رانرهای فرانت‌اند و بک‌اند با یک کاربر اجرا می‌شوند. هر job باید برای ورود،
اجرای `deploy.sh` و خروج از رجیستری یک `DOCKER_CONFIG` موقت و مستقل داشته باشد.
قفل داخل `deploy.sh` فقط عملیات استقرار را نوبتی می‌کند؛ ورود و خروج از یک
فایل Docker مشترک، هنگام انتظار پشت قفل باعث خطای `unauthorized` می‌شود.
workflowها پس از پایان کار، حتی در حالت خطا، اطلاعات ورود موقت خودشان را پاک
می‌کنند و به تنظیمات Docker مشترک دست نمی‌زنند.

تست اجرای هم‌زمان و پاک‌سازی اطلاعات ورود با Docker شبیه‌سازی‌شده:

```bash
python3 deploy/tests/test_registry_credentials.py
```

## راه‌اندازی اولیه (یک‌بار)

### ۱. دیتابیس

```bash
# کاربر و دیتابیس rekar روی postgres مشترک ساخته می‌شود
bash create-db.sh
```
Migration ها لازم نیست دستی اجرا شوند: `cmd/server/main.go` هنگام بالا آمدن
خودش migration های embed شده را اجرا می‌کند (مگر `SKIP_MIGRATIONS=true`).

### ۲. فایل‌های راز

از روی `rekar.env.example` و `rekar-frontend.env.example` ساخته می‌شوند.
هر `CHANGE_ME` باید پر شود:

- `FRONTEND_URL` و `CORS_ALLOWED_ORIGINS` — دامنه‌ی rekar
- `STORAGE_S3_*` — اطلاعات باکت
- `SMS_API_KEY` / `SMS_TEMPLATE_ID` / `SMS_LINE_NUMBER` — از پنل sms.ir
- `REKAR_ENCRYPTION_KEY` — کلید رمزگذاری کلید خصوصی سامانه مودیان در دیتابیس
- `MOADIAN_V1_BASE_URL` — آدرس self-tsp API v1 (پیش‌فرض هر شرکت)؛ مقدار رسمی `https://tp.tax.gov.ir/req/`
- `MOADIAN_V2_BASE_URL` — آدرس API v2 گواهی‌محور؛ مقدار رسمی `https://tp.tax.gov.ir/requestsmanager/`

`DB_PASSWORD`، `JWT_SECRET` و `NEXT_SERVER_ACTIONS_ENCRYPTION_KEY` خودکار
تولید شده‌اند.

### ۳. Caddy مشترک

```bash
echo "REKAR_DOMAIN=<دامنه>" > /opt/platform/edge/.env
docker compose -f /opt/leksuu/deploy/leksuu.compose.yml stop caddy
docker compose -f /opt/leksuu/deploy/leksuu.compose.yml rm -f caddy
docker compose -f /opt/platform/edge/docker-compose.yml up -d
```
volume های `leksuu_caddy-data` / `leksuu_caddy-config` عمداً دوباره استفاده
می‌شوند تا گواهی‌های Let's Encryptِ `leksuu.ir` صادرشده باقی بمانند.
سرویس `caddy` باید از `leksuu.compose.yml` هم حذف شود وگرنه `up -d` بعدیِ
leksuu دوباره پورت ۸۰ را می‌خواهد.

### ۴. رانرهای self-hosted

چون `amanc1361` یک User است و نه Organization، رانر فقط در سطح مخزن ثبت
می‌شود — پس برای هر دو مخزن جدا:

```bash
bash setup-runner.sh amanc1361/rekar-backend  <registration-token>
bash setup-runner.sh amanc1361/rekar-frontend <registration-token>
```

### ۵. Secrets مخزن‌ها

`GITHUB_TOKEN` خودکار است. تنها Secret دستی روی مخزن **frontend**:

| نام | مقدار |
|---|---|
| `NEXT_PUBLIC_API_URL` | `https://<دامنه>/api/v1` |

این مقدار در زمان build داخل باندل inline می‌شود؛ عوض کردنش یعنی build دوباره.

## بکاپ دیتابیس

ماژول `backup` خودِ برنامه per-tenant و دستی است (خروجی zip یک شرکت) —
یک قابلیت محصول است و نه بازیابی از فاجعه. برای همین یک بکاپ سطح سرور هم
هست:

```
/opt/platform/backup/pg-backup.sh          اسکریپت
platform-pg-backup.timer                    هر شب ۳:۳۰
/var/backups/postgres/                      نسخه‌های محلی (۱۴ روز)
s3://<bucket>/platform-backups/YYYY/MM/     نسخه‌ی خارج از سرور
```

همه‌ی دیتابیس‌های postgres مشترک (هم rekar هم leksuu) گرفته می‌شوند.
بکاپی که فقط روی دیسک خود سرور باشد، دقیقاً در سناریویی که برایش ساخته
شده بی‌فایده است، پس نسخه‌ی S3 مهم‌تر از نسخه‌ی محلی است.

```bash
# اجرای دستی
/opt/platform/backup/pg-backup.sh

# وضعیت و لاگ
systemctl list-timers platform-pg-backup.timer
journalctl -u platform-pg-backup -n 50

# بازیابی در یک دیتابیس تازه (هیچ‌وقت مستقیم روی دیتابیس زنده نریزید)
docker exec platform-postgres psql -U platform_admin -d postgres \
  -c "CREATE DATABASE rekar_restore"
gunzip -c /var/backups/postgres/rekar-<stamp>.sql.gz \
  | docker exec -i platform-postgres psql -U platform_admin -d rekar_restore
```

بکاپ ۲۰۲۶-۰۹-۱۸ با بازیابی واقعی تست شد: ۱۶۴ جدول، ۵۸۳ ایندکس و ۸۲
مایگریشن دقیقاً برابر با اصل بازگشتند.

## کارهای روزمره

```bash
# وضعیت
docker compose -f /opt/rekar/deploy/rekar.compose.yml ps

# لاگ
docker logs -f rekar-api

# برگشت دستی به یک تگ قبلی
/opt/rekar/deploy/deploy.sh api <tag>

# بعد از تغییر فایل راز، فقط ری‌استارت لازم است (نه build)
docker compose -f /opt/rekar/deploy/rekar.compose.yml up -d --force-recreate rekar-api
```

## استقرار دستی بک‌اند بدون GitHub Actions

از checkout بک‌اند، اسکریپت زیر کد محلی را برای `linux/amd64` می‌سازد، با تگ یکتا به GHCR می‌فرستد و از طریق SSH فقط `rekar-api` را به‌روزرسانی می‌کند. فایل‌های compose و استقرار هم از checkout فعلی به `/opt/rekar/deploy/` همگام می‌شوند. استقرار از قفل و بازگشت خودکار healthcheck در `deploy.sh` استفاده می‌کند.

پیش‌نیازها: Docker با Buildx، دسترسی SSH با کلید و `known_hosts` معتبر، و یک PAT برای `ghcr.io` با مجوزهای `read:packages` و `write:packages`. اسکریپت PAT را مخفیانه می‌پرسد و فایل اعتبارسنجی موقت و جداگانه برای کامپیوتر و سرور می‌سازد؛ Docker config مشترک را تغییر نمی‌دهد.

```bash
cd /path/to/rekar-backend
REKAR_DEPLOY_TARGET=github-runner@87.107.129.23 ./deploy/manual-deploy.sh
```

برای انتخاب تگ دستی:

```bash
REKAR_DEPLOY_TARGET=github-runner@87.107.129.23 ./deploy/manual-deploy.sh fix-moadian-signature-1
```

اگر SSH کاربر دیگری دارد، مقدار `REKAR_DEPLOY_TARGET` را به `user@87.107.129.23` تغییر دهید. اجرای اسکریپت قبل از build تأیید می‌خواهد و تغییرات محلی checkout را هم داخل image می‌گیرد. نتیجه را با این دستور ببینید:

```bash
ssh github-runner@87.107.129.23 'docker inspect -f "{{.Config.Image}} {{.State.Health.Status}}" rekar-api'
```

## نکته‌های ریز که بعداً گاز می‌گیرند

- **redis DB**: `leksuu` روی `0` است، `rekar` روی `1`. اگر روزی اپ سومی اضافه
  شد، شماره‌ی بعدی را بردارید.
- **`STORAGE_S3_PREFIX`**: اگر باکت با اپ دیگری مشترک است حتماً پرش کنید؛
  `s3Storage.ownsKey` جلوی دسترسی به namespace بقیه را می‌گیرد.
- **`STORAGE_PUBLIC_URL`**: آدرسی که در دیتابیس ذخیره می‌شود دقیقاً
  `STORAGE_PUBLIC_URL + "/" + key` است.
  باکت مشترک این سرور (`share-data` روی `hs3.ir`) خواندن ناشناس را اجازه
  نمی‌دهد — تست شد و ۴۰۳ می‌دهد. پس `STORAGE_S3_PUBLIC_READ=false` است و
  بک‌اند خودش فایل‌ها را روی `/static/uploads/<key>` استریم می‌کند؛
  یعنی `STORAGE_PUBLIC_URL=https://rekar.ir/static/uploads`.
  برای اسناد حسابداری این حالت مطلوب‌تر هم هست: فایل با داشتن URL لو نمی‌رود.
- **`SMS_PARAM_NAME`**: باید دقیقاً همان نامی باشد که در متن قالب sms.ir
  بین دو `#` آمده (مثلاً برای «کد تأیید شما: `#VERIFICATIONCODE#`» مقدارش
  `VERIFICATIONCODE` است). اگر اشتباه باشد sms.ir «موفق» برمی‌گرداند و
  پیامک هم می‌رسد، ولی جای کد همان `#VERIFICATIONCODE#` می‌ماند.
- **`BUILD_ID`**: مقدارش در Dockerfile فرانت‌اند و در
  `rekar-frontend.env` باید یکی باشد، وگرنه بعد از ری‌استارت خطای
  «Server Action was not found» می‌گیرید.

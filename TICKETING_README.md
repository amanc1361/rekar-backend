# ماژول پشتیبانی و تیکت (`TICKET`)

تاریخ: ۱۴۰۵/۰۷/۰۱ · مهاجرت: `000091_ticketing`

## هدف

یک ماژول واحد برای همه‌ی گفتگوهای ثبت‌شده و قابل پیگیری در نرم‌افزار مالی:

| کاربرد | `ticket_type` | پیش‌فرض محرمانگی |
|---|---|---|
| پشتیبانی کاربر | `support` | عمومی (برای مدیران) |
| درخواست داخلی از یک واحد | `internal_request` | عمومی |
| اعتراض و شکایت | `complaint` | **محرمانه، اجباری** |
| گزارش تخلف | `violation_report` | **محرمانه، اجباری** |
| گفتگوی کنترل‌شده با یک همکار مشخص | `user_message` | محرمانه |

و دو **گستره** (`scope`):

- `internal` — تیکت داخل یک شرکت؛ کارشناسانِ خود شرکت پاسخ می‌دهند.
- `platform` — تیکت شرکت به **پشتیبانی خود ریکار**؛ در پنل ادمین پلتفرم صف می‌شود.

چرا یک جدول و نه چند ماژول: چرخه‌ی همه یکی است (ثبت ← ارجاع ← پاسخ ← حل ← بستن) و فقط
سیاست دسترسی فرق می‌کند. یک جدول یعنی SLA، تاریخچه و گزارش یک‌بار نوشته می‌شوند.

> پروژه مفهوم «شعبه» ندارد؛ سازمان = شرکت + اعضا + نقش‌ها. ساختار پاسخ‌گویی با
> **واحد (Department)** خودِ ماژول ساخته می‌شود که اعضای شرکت را به آن وصل می‌کنید.

## معماری

همان چهار لایه‌ی بقیه‌ی ماژول‌ها (`internal/ticketing/`):

```
domain/        موجودیت‌ها + قواعد خالص (گذار وضعیت، تطبیق SLA، CanUserView) + اینترفیس مخزن
usecase/       ثبت، پاسخ، ارجاع، تغییر وضعیت، امتیاز، پیوست، تنظیمات، گزارش
repository/    pgx خام — tenant_id در همه‌ی کوئری‌ها
delivery/      dto + هندلرها + routes.go (شرکت) + RegisterAdminRoutes (پنل ادمین)
```

اتصال‌ها:

- `internal/container/container.go` — بلوک `Ticketing / Support` (بعد از Notification، چون اعلان لازم دارد)
- `internal/container/ticketing_adapter.go` — آداپتور اعلان؛ ticketing به notification وابسته نیست
- `internal/router/router.go` — `RegisterRoutes` (شرکت) و `RegisterAdminRoutes` (پشت `AdminMW`)
- `internal/activity/delivery/http/middleware.go` — قواعد لاگ فعالیت برای `/support/*`
- `internal/notification/domain` — دسته‌ی جدید `CategoryTicket`

## مدل داده

| جدول | نقش |
|---|---|
| `tickets` | تیکت؛ شماره‌ی بدون حفره در هر شرکت، SLA، اتصال به رکورد مالی (`related_type/id/label`) |
| `ticket_sequences` | شماره‌گذاری بدون حفره (همان الگوی `journal_sequences`: upsert + قفل ردیف) |
| `ticket_messages` | پیام‌ها؛ `visibility = public \| internal` (یادداشت کارشناسان) |
| `ticket_attachments` | پیوست‌ها (`pkg/storage`؛ local یا S3/آروان) |
| `ticket_participants` | پایه‌ی «ارتباط کنترل‌شده»: چه کسانی تیکت محرمانه را می‌بینند |
| `ticket_events` | **تاریخچه‌ی کامل و پاک‌نشدنی**: ثبت، تغییر وضعیت، تخصیص، ارجاع، اولویت، امتیاز… |
| `ticket_departments` + `ticket_department_members` | واحدها و کارشناسان آن‌ها؛ مسئول واحد = کارشناس پیش‌فرض |
| `ticket_categories` | دسته‌ی موضوعی با واحد پیش‌فرض |
| `ticket_sla_policies` | زمان پاسخ اول و حل (دقیقه) |

قیدهای پایگاه داده جلوی داده‌ی نامعتبر را می‌گیرند (وضعیت، نوع، اولویت، امتیاز ۱ تا ۵،
یکتایی شماره). حذف شرکت همه‌ی داده‌ی تیکت را آبشاری حذف می‌کند.

**داده‌ی اولیه:** هر شرکت (موجود یا جدید — از طریق تریگر `trg_seed_ticketing`) یک واحد
«پشتیبانی»، چهار دسته (عمومی، مالی، فنی، شکایت) و چهار سیاست SLA بر اساس اولویت می‌گیرد.

## قواعد کسب‌وکار

**گذار وضعیت** (`domain.CanTransition`، در UI هم آینه شده):

```
new ──► open / pending_requester / answered / resolved / closed
open ◄─► pending_requester / answered
answered ──► resolved ──► closed
resolved / closed ──► open   (= بازگشایی؛ reopened_count++ و رویداد «reopened»)
```

- پاسخِ کارشناس ← `answered` و اگر اولین پاسخ است `first_response_at` ثبت می‌شود.
- پاسخِ درخواست‌دهنده ← `open` (دوباره در صف کارشناس).
- یادداشت داخلی نه وضعیت را عوض می‌کند و نه SLA را می‌بندد.
- به تیکت بسته نمی‌شود پاسخ داد (۴۰۹)؛ باید بازگشایی شود.

**SLA:** دقیق‌ترین تطابق برنده است — (دسته + اولویت) ← دسته ← اولویت ← عمومی. سررسید در
**لحظه‌ی ثبت** ثابت می‌شود تا تغییر بعدی سیاست، گزارش گذشته را بی‌معنا نکند. فقط تغییر
اولویت، سررسید را دوباره محاسبه می‌کند.

**ارجاع:** تیکت بدون کارشناس به مسئول واحد می‌رود. ارجاع به واحد دیگر رویداد `referred`
و تخصیص به فرد رویداد `assigned` می‌سازد؛ یادداشت ارجاع در تاریخچه می‌ماند. کارشناس جدید
خودکار شرکت‌کننده می‌شود تا تیکت محرمانه را ببیند.

## امنیت و دسترسی

دو لایه:

1. **مسیر** — `RequireModule("TICKET")` + `RequirePermission(...)` روی هر مسیر.
2. **داده** — در usecase:
   - `Ticket.CanUserView`: ثبت‌کننده، کارشناس، گیرنده و شرکت‌کنندگان همیشه؛ دارنده‌ی
     `ticketing:ticket:manage` فقط تیکت‌های **غیرمحرمانه**. شکایت و گزارش تخلف حتی از مدیران
     پنهان‌اند مگر اینکه به آن اضافه شوند.
   - فهرست تیکت برای کاربر بدون مجوز مدیریت، اجباراً به تیکت‌های مرتبط با خودش محدود می‌شود.
   - `isStaffFor`: در تیکت `platform` فقط ادمین سامانه «کارشناس» است. در نتیجه مدیر شرکت
     یادداشت‌های داخلی پشتیبانی ریکار را **نمی‌بیند** و پاسخ خودش SLA را جعلی نمی‌بندد.
   - امتیازدهی فقط برای ثبت‌کننده و فقط پس از حل/بسته‌شدن.
   - ادمین پلتفرم فقط تیکت‌های `scope=platform` را باز می‌کند.
   - پیوست‌ها: نوع فایل محدود (تصویر، PDF، آفیس، ZIP، متن)، حداکثر ۲۰ مگابایت؛ فهرست پیوست
     پس از بررسی دسترسی به خود تیکت برمی‌گردد.

### مجوزها

| کد | نقش پیش‌فرض |
|---|---|
| `ticketing:ticket:read` | همه‌ی نقش‌های سیستمی |
| `ticketing:ticket:create` | همه‌ی نقش‌های سیستمی |
| `ticketing:ticket:reply` | همه‌ی نقش‌های سیستمی |
| `ticketing:ticket:assign` | مدیر |
| `ticketing:ticket:close` | مدیر (ثبت‌کننده تیکت خودش را بدون این مجوز هم می‌بندد) |
| `ticketing:ticket:manage` | مدیر — دیدن همه‌ی تیکت‌های غیرمحرمانه + یادداشت داخلی |
| `ticketing:report:read` | مدیر |
| `ticketing:settings:read` / `:update` | مدیر |

مالک شرکت همه را دارد. بقیه را از «نقش‌ها» یا «ماتریس دسترسی» تنظیم کنید.

## API

همه زیر `/api/v1`، با `Authorization` و `X-Tenant-ID`:

```
GET    /support/tickets                 ?status=a,b &priority= &category_id= &department_id=
                                        &assignee_id= &mine=true &unassigned=true &overdue=true
                                        &search= &from=YYYY-MM-DD &to=YYYY-MM-DD &page= &per_page=
POST   /support/tickets
GET    /support/tickets/my-open-count
GET    /support/tickets/{id}
GET    /support/tickets/{id}/thread     تیکت + پیام‌ها + تاریخچه + شرکت‌کنندگان + پیوست‌ها
PUT    /support/tickets/{id}
DELETE /support/tickets/{id}
POST   /support/tickets/{id}/reply      {body, is_internal}
POST   /support/tickets/{id}/status     {status, note}
POST   /support/tickets/{id}/assign     {assignee_id, department_id, note}
POST   /support/tickets/{id}/participants        {user_id}
DELETE /support/tickets/{id}/participants/{userId}
POST   /support/tickets/{id}/rate       {rating 1..5, comment}
GET    /support/tickets/{id}/attachments
POST   /support/tickets/{id}/attachments          multipart: file
DELETE /support/attachments/{attId}
GET    /support/reports/stats           ?from&to
GET    /support/reports/agents          ?from&to
GET|POST|PUT|DELETE /support/departments[/{id}]   (+ /members)
GET|POST|PUT|DELETE /support/categories[/{id}]
GET|POST|PUT|DELETE /support/sla-policies[/{id}]
```

پنل ادمین پلتفرم (پشت `AdminMW`، بدون `X-Tenant-ID`):

```
GET  /platform-admin/support/tickets
GET  /platform-admin/support/tickets/{id}
POST /platform-admin/support/tickets/{id}/reply
POST /platform-admin/support/tickets/{id}/status
```

## فرانت‌اند

- `src/features/ticketing/` — `types`، `api`، `actions`، `helpers`، `server.ts`، کامپوننت‌ها
  (`TicketThreadView` مشترک بین شرکت و ادمین، `TicketForm`، `TicketsListClient`، نشان‌ها)
- صفحات: `/tenants/[id]/ticketing` (هاب)، `/tickets`، `/tickets/new`، `/tickets/[ticketId]`،
  `/reports`، `/settings` و در پنل ادمین `/platform-admin/support`
- ثبت در منو (`constants/app.ts`)، بردکرامب، برچسب‌های RBAC و متغیر رنگ `--module-ticketing`.
- **اتصال از هر رکورد مالی:** لینک
  `/tenants/{id}/ticketing/tickets/new?related_type=sales_document&related_id=…&related_label=…`
  فرم را با رکورد پر می‌کند.

## تست

- **واحد** (`go test ./internal/ticketing/...`): گذار وضعیت، بازگشایی، تطبیق SLA و اولویت آن،
  محاسبه‌ی سررسید، نقض SLA، `CanUserView`، و `isStaffFor` (جداسازی پشتیبانی سامانه).
- **مهاجرت:** کل زنجیره‌ی ۹۱ مهاجرت روی پستگرس ۱۶ خالی، up/down/up دوباره، قیدها و حذف آبشاری.
- **یکپارچه‌ی API** (بک‌اند واقعی + پستگرس + ردیس): ۶۵ سناریو — ثبت، شماره‌گذاری، SLA،
  محرمانگی، پیام کنترل‌شده، یادداشت داخلی، ارجاع، گذارها، امتیاز، بازگشایی، تاریخچه،
  پشتیبانی سامانه، گزارش، تنظیمات، اعلان، و صف ادمین.
- **رابط کاربری** (Chrome headless متصل به همان بک‌اند): ۲۸ سناریو شامل پاسخ واقعی با
  Ctrl+Enter، تغییر وضعیت با دکمه، ثبت تیکت از فرم، گزارش، تنظیمات و صف ادمین — بدون خطای JS.

## محدودیت‌ها و گام‌های بعد

- **اعلان برای عضو عادی:** اعلان‌های تیکت ساخته می‌شوند ولی نقش سیستمی «عضو» مجوز
  `notif:read` ندارد (فقط «مدیر» دارد) — این رفتار از قبل در کل سیستم وجود دارد. برای اینکه
  کارمندان زنگ اعلان را ببینند، این مجوز را به نقش‌شان بدهید.
- ایمیل ارسال نمی‌شود (پروژه سرویس ایمیل ندارد)؛ پیامک هم برای تیکت فعال نشده.
- هشدار خودکار نقض SLA (قاعده‌ی زمان‌بندی‌شده در موتور اعلان) هنوز نوشته نشده؛ نقض‌ها در
  فهرست، هاب و گزارش نمایش داده می‌شوند.
- ادمین پلتفرم اعلان درون‌برنامه‌ای برای تیکت جدید نمی‌گیرد؛ صف را باید باز کند.

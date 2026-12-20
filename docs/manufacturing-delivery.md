# گزارش تحویل بازطراحی تولید — وضعیت جاری

این تحویل، کل مأموریت عمومی تولید را تکمیل نمی‌کند. زیرساخت صحت، چرخه دستور، نسخه‌های BOM/Routing، عملیات، ردیابی، کنترل کیفیت، دریافت معیوب، دوباره‌کاری و بهای استاندارد مستقل در همان ماژول موجود اجرا و آزموده شده‌اند. در ادامه این تحویل، پنج بخش چندخروجی، تقاضای چندبه‌چند، پیمانکاری، سربار نسخه‌دار و WIP تاریخ‌دار نیز پیاده و آزموده شده‌اند. وضعیت محدودیت‌های باقی‌مانده در پایان آمده است.

## امکانات اجراشده

- انتشار immutable و نسخه‌سازی BOM و Routing؛ تثبیت نسخه، گونه و واحدهای مواد/محصول در تأیید دستور. منشأ نسخه‌های مهاجرتی نامعلوم صریحاً legacy_current است.
- چرخه draft/approved/released/in_progress/on_hold/completed/closed/cancelled با مجوز مستقل اقدام، علت، Audit و تاریخچه. Completed با نهایی‌شدن بها یکی نیست. بستن با پیش‌نویس باز، عملیات ناقص، خروجی صفر، هزینه جذب‌نشده، QC تعیین‌تکلیف‌نشده یا WIP غیرصفر مسدود است.
- تولید ساده بدون Routing؛ مسیر اختیاری چندمرحله‌ای، وابسته و مستقل، مرکز کاری، ماشین/تجهیزات/خط/گروه کاری، ظرفیت اسمی و زمان استاندارد. هیچ ماژول پرسنلی ساخته نشده است.
- ثبت عملیات، توقف/ادامه، مقدار سالم/معیوب/ضایعات و زمان کار/ماشین؛ گیت پیش‌نیاز و سقف رسید بر مبنای گزارش مراحل نهایی. این گزارش موجودی یا هزینه جدید نمی‌سازد.
- انتساب مصرف و هزینه به کل دستور یا یک عملیات، روی همان دفتر قبلی؛ جلوگیری از دوباره‌شماری، برگشت جدا و مرتبط با مصرف اصلی.
- اسناد مصرف/برگشت/رسید اتمیک با Inventory و موتور مرکزی Accounting؛ مسیرهای fallback غیراتمیک مسدود شده‌اند. تکرار روی سند قطعی اثر دوباره ندارد. pool تک‌اتصال و cache سرد نیز آزموده شده‌اند.
- نیاز مواد از نسخه ثابت و مصرف خالص رسمی به واحد اصلی؛ Variant صریح در BOM و اسناد. آزادسازی در صورت کمبود مواد پس از کسر رزروهای موجود فروشگاه رد می‌شود. مصرف تولید نمی‌تواند موجودی رزروشده سفارش‌های آنلاین را بردارد؛ رزرو جدید تولید ساخته نشده است.
- Batch/Serial رسمی انبار در حواله، برگشت و رسید، تاریخ تولید/انقضا، انتخاب بچ موجود و برگشت سریال‌های مصرف اصلی. گزارش ردیابی دوطرفه بچ/سریال، بدون مبالغ، از اسناد قطعی Inventory و در سطح دستور/عملیات است.
- QC نسخه‌دار و مستقل با معیار عددی/متنی/انتخابی/قبول‌رد؛ نتیجه سمت سرور، بازرس/زمان، تأیید مجزا، snapshot مرجع، اصلاح با ارجاع به اصل و حفظ سابقه. مرحله دارای QC تا نتیجه منطبق قبول/تأییدشده کامل نمی‌شود؛ تغییر داده مرجع نتیجه قبلی را نامعتبر می‌کند.
- رسید مستقل سالم یا معیوب، معیوب قابل اصلاح/غیرقابل اصلاح، علت و انبار مقصد صریح، مجوز جدا و تفکیک مقدارها. موجودی معیوب با سند رسمی و بهای واقعی ثبت می‌شود. رد QC فقط با تعیین تکلیف منطبق می‌تواند به موجودی معیوب وارد شود، نه سالم.
- دوباره‌کاری به صورت دستور مرتبط با رسید معیوب اصلی؛ کنترل ظرفیت تخصیص مبدأ، ممنوعیت حلقه، حفاظت رسید اصلی، نیاز مواد مجزای ثابت برای ورودی معیوب و فرمول مواد تکمیلی تعمیر. مصرف بچ/سریال اصلی و QC خروجی سالم کنترل می‌شوند؛ مقدار/انبار مواد دستور مرتبط قابل تغییر نیستند.
- حفظ سریال در خروجی اصلاحی و در ابطال رسید/برگشت. سابقه بازفعال‌سازی در جدول رسمی Inventory ذخیره می‌شود تا ابطال، سریال اصلی را حذف نکند.
- دستمزد/سربار دستی با مبلغ مستقیم یا ساعت/تعداد ضرب‌در فی، محاسبه decimal در سرور، شرح اختیاری نیروی اجرایی/گروه و انتساب عملیات. کلید درخواست فرم هنگام retry ثابت است. هیچ وابستگی اجرایی به payroll ایجاد نشده است؛ قرارداد اختیاری آینده موجود است.
- بهای استاندارد مستقل مواد/دستمزد/سربار، نسخه و تاریخ اعتبار، انتشار مجزا، تثبیت روی دستور و مقایسه بودجه/خروجی با واقعی و WIP جدا؛ استاندارد هیچ اثر ارزش‌گذاری روی موجودی ندارد.
- هزینه قبلی حسابداری فقط با منبع معتبر WIP و سقف مانده تخصیص می‌یابد؛ سند هزینه دوم ایجاد نمی‌شود. منابع برگشت‌خورده هنگام محاسبه/بستن کنترل می‌شوند.
- مجوز مستقل هزینه در backend، حذف فیلدهای مالی از JSON عملیاتی و حفاظت Excel و UI/چاپ؛ کنترل tenant و مراجع رسمی انبار، کالا، گونه، سال مالی، مرکز هزینه و فروش.

- طرح چندخروجی اصلی/مشترک/فرعی با پنج روش مقدار، ارزش فروش، NRV، ضریب و مبلغ مستقیم؛ تخصیص جزئی از هزینه واقعی، اعتبار فرعی و snapshot قابل حسابرسی، بدون جمع‌زدن مقدار کالاهای متفاوت در پیشرفت دستور.
- تقاضای چندبه‌چند از سفارش‌های واقعی فروش و فروشگاه، اولویت تخصیص، مانده برای موجودی، ظرفیت مشترک بین دستورها با قفل تراکنشی و نمایش تغییر منبع/تحویل رسمی. طرف حساب سفارش قدیمی از parties جاری خوانده می‌شود.
- پیمانکاری تأمین مواد شرکت/پیمانکار با طرف حساب موجود، انتقال رسمی انبار، تطبیق گونه، مصرف و رسید پیوندشده، هزینه خدمت از منبع معتبر قبلی، کنترل بستن و برگشت دارای سابقه. هیچ سند مصرف/هزینه دو بار ساخته نمی‌شود.
- قواعد سربار منتشرشده نسخه‌دار با گروه و مرکز اختیاری، اولویت نرخ، هشت مبنا، snapshot و درخواست تکرارپذیر. هر مرکز تخصیص مستقل دارد؛ عمومی با تخصیص مرکز همان گروه هم‌زمان مجاز نیست.
- گزارش WIP به تاریخ مؤثر با رویدادهای غیرحذفی، زمان ثبت، برگشت و منشأ بازسازی؛ تاریخ شروع سابقه قابل اتکا و هشدار محدودیت داده‌های پیشین.
- فرم‌های اختیاری فارسی این پنج بخش، صفحه قواعد سربار و انتخابگر سند/ردیف رسمی حسابداری در فرم هزینه.

## Migration، API و راهنمای کاربر

Migrationهای افزایشی `000230` تا `000250` همراه down ثبت شده‌اند. تاریخچه موجود حفظ شده است؛ rollback مخرب در حضور سابقه مربوط خطا می‌دهد. migrationها فقط روی دیتابیس موقت آزمون اجرا شده‌اند. Migration 242 تغییر ضروری محدود Inventory برای سابقه بازفعال‌سازی سریال است؛ backfill فقط موارد قابل اثبات با ردیف مبدأ را علامت می‌زند، نه تاریخچه نامعلوم انبارگردانی قدیمی.

[قرارداد یکپارچه‌سازی](manufacturing-integration.md) شامل مسیرها، مجوزها، بدنه‌های API، مرز انبار/حسابداری/فروش و تغییر رفتار مصرف‌کنندگان است. [راهنمای کاربر](manufacturing-user-guide.fa.md) گردش ساده، مسیر، QC، ردیابی، دوباره‌کاری و هر پنج بخش جدید را شرح می‌دهد. [Gap Analysis و نقشه اجرا](manufacturing-redesign.md) مرجع دامنه کل مأموریت است.

مجوزهای جدید به نقش‌های سفارشی خودکار اعطا نشده‌اند و باید از ماتریس موجود اختصاص داده شوند. پیش‌شرط /start اکنون released است؛ Completed نهایی‌بودن بها نیست. produced_quantity برای سازگاری مجموع سالم و معیوب محصول اصلی دریافتی است؛ در چندخروجی مقدار محصولات مشترک/فرعی به آن افزوده نمی‌شود؛ endpoint outputs تفکیک سالم/معیوب/ضایعات را می‌دهد. این تعریف در UI و چاپ معیوب مشخص شده است.

## اعتبارسنجی محلی

- `make test-manufacturing` روی PostgreSQL موقت تازه و همه migrationها تا 250 اجرا شد. تمام بسته‌های manufacturing، posting، inventory transactions و migrate با race detector موفق بودند؛ آزمون هدفمند رعایت رزرو سفارش آنلاین در store/sale نیز موفق بود. کانتینر مختص اسکریپت خودکار حذف شد.
- تولید ۶۲ آزمون سطح تابع، همراه زیرسناریوها، دارد: چرخه ساده API، دو رسید جزئی، شکست پس از نوشتن واقعی انبار و rollback، pool تک‌اتصال، مجوز/IDOR، نسخه ثابت، عملیات و وابستگی، مصرف مرحله‌ای، گونه/بچ/سریال، ردیابی دوطرفه، QC و اصلاح، سالم/معیوب، دوباره‌کاری واقعی و سریالی، ابطال سریال و محاسبه/جذب هزینه ساعتی، تثبیت استاندارد، اعتبار تاریخ و عدم بازقیمت‌گذاری موجودی با استاندارد. سناریوهای جدید شامل هر پنج روش تخصیص چندخروجی، تقاضای چندمنبع و رقابت ظرفیت، خواندن فروش قدیمی از طرح واقعی دیتابیس، انتقال/تطبیق واقعی پیمانکاری، rollback پس از اثر واقعی انتقال، خدمت با منبع قبلی بدون هزینه تکراری، سربار چندمرکز و منع هم‌پوشانی عمومی، و WIP تاریخی با برگشت هزینه هستند.
- ۲۶ آزمون React موفق بودند؛ نمایش مجوزها، تاریخچه، انتشار، عملیات، tracking، QC، دوباره‌کاری، retry هزینه و ارسال مبنای ساعت/فی و دسترسی/انتخاب استاندارد را پوشش می‌دهند. TypeScript موفق بود.
- ساخت کامل Next.js شامل پنج بخش جدید موفق شد. TypeScript و ۲۶ آزمون UI آخرین تغییرات نیز موفق بودند. ساخت کامل نهایی پس از آخرین اصلاح فرم نیز با خروج موفق پایان یافت؛ کامپایل، TypeScript، تولید صفحات و بهینه‌سازی انجام شد.
- ساخت Go آخرین نسخه شامل پنج بخش جدید موفق شد. diff backend و frontend با تنظیم CRLF موجود پاک بودند.
- یک اجرای وسیع‌تر کل بسته store/sale، آزمون موجود TestSurfaceUnitQuantity را با اختلاف انتظار 416 و مقدار واقعی 416.3 شکست داد؛ این بخش به migration موجود مبالغ کسری فروش مربوط است و تغییر داده نشد. موفقیت آزمون هدفمند رزرو به معنی موفقیت همه آزمون‌های فروش نیست.
- آزمون API تولید، context کاربر معتبر را جایگزین مرز JWT می‌کند؛ آزمون مرورگر با ورود واقعی یا همه چهارده سناریوی پذیرش محسوب نمی‌شود. UI روی دستگاه واقعی تأیید نشده است.

فرمان تکرار backend از `rekar-backend`:

```bash
make test-manufacturing
```

برای image/پورت متفاوت از `MFG_TEST_POSTGRES_IMAGE` و `MFG_TEST_PORT` استفاده کنید. اسکریپت فقط محیط موقت مختص همین اجرا را می‌سازد و حذف می‌کند.

## باقیمانده‌ها و محدودیت‌های واقعی

- دسته‌بندی قابل تنظیم ضایعات/عیوب و رسید رسمی ضایعات قابل بازیافت یا فروش، گردش خودکار قرنطینه و وضعیت مستقل موجودی معیوب پیاده نشده‌اند؛ مقصد معیوب انبار انتخابی جداست.
- اصلاح تخصیص هزینه جذب‌شده، تسویه دیرهنگام بها و تجزیه انحراف مقدار/فی مواد و بهره‌وری زمان تکمیل نشده‌اند. برگشت منبع حسابداری هنگام محاسبه/بستن کنترل می‌شود، اما این کنترل جای گردش اصلاح مالی نیست.
- چندخروجی تا مقدار برنامه هر خروجی دریافت می‌شود؛ مجوز مازاد عمومی سقف آن را عوض نمی‌کند. روش مستقیم به نهایی شدن هزینه پیش از رسید نیاز دارد. receipt صفرارزش همچنان تابع قاعده سند خالی موتور موجود است؛ ضایعات بدون محصول سالم در CreateReceipt مجاز نیست.
- فقط مبنای زمانی سربار بر مرکز فیلتر می‌شود؛ مقدار/ارزش مواد و دستمزد مبنای کل دستورند. نتیجه نرخ و مبنا در snapshot محفوظ است.
- دریافت پیمانکاری به خروجی اصلی محدود است. رزرو اختصاصی تولید/پیمانکاری ساخته نشده؛ انبار و رزروهای فروش موجود در ثبت رسمی دوباره کنترل می‌شوند.
- مقدار تحویل فروشگاه بر مبنای وضعیت رسمی کل سفارش است؛ انتساب تحویل یک بچ به سفارش را اثبات نمی‌کند. سفارش فروش قدیمی داده تحویل/گونه ندارد؛ محصول متغیر بدون گونه قابل تخصیص نیست. MTO خودکار فعال نشده است.
- دفتر WIP گزارش عملیاتی به تاریخ مؤثر است، نه دفترکل حسابداری جدید. ثبت دیرهنگام می‌تواند گزارش گذشته را تغییر دهد. سوابق پیش از migration از داده موجود بازسازی شده‌اند؛ هزینه‌های حذف‌شده قدیمی قابل بازیابی نیستند. هشدار محدودیت و تاریخ شروع سابقه نمایش داده می‌شود.
- همه ایجادهای پیش‌نویس هنوز request_key ندارند. ثبت قطعی اسناد و رویدادهای جدید کلیددار ایمن‌اند. ذخیره چند نرخ پیش‌فرض یک batch تراکنشی واحد نیست.
- پیوست همه رویدادها، نمونه‌برداری آماری، همه گزارش‌های پیشرفته و کل چهارده سناریوی مرورگر اجرا نشده‌اند. آزمون API با context معتبر جای تست ورود واقعی و مرورگر روی دستگاه را نمی‌گیرد.

## استقرار

تمام تغییرات محلی و بازبینی‌پذیرند. commit، push، deploy و migration روی دیتابیس عملیاتی انجام نشده است. سرویس‌های قبلی میزبان دست‌کاری نشده‌اند.

## فایل‌های تغییرکرده

این فهرست کل تغییرات محلی این مأموریت در دو مخزن، شامل فایل‌های جدید ثبت‌نشده در git، است.

### rekar-backend

- `rekar-backend/Makefile`
- `rekar-backend/dev/manufacturing-test/main.go`
- `rekar-backend/dev/manufacturing-test/run.sh`
- `rekar-backend/docs/manufacturing-delivery.md`
- `rekar-backend/docs/manufacturing-integration.md`
- `rekar-backend/docs/manufacturing-redesign.md`
- `rekar-backend/docs/manufacturing-user-guide.fa.md`
- `rekar-backend/internal/accounting/posting/engine.go`
- `rekar-backend/internal/accounting/repository/posting_repo.go`
- `rekar-backend/internal/container/container.go`
- `rekar-backend/internal/container/manufacturing_adapter.go`
- `rekar-backend/internal/container/mto_adapter.go`
- `rekar-backend/internal/inventory/usecase/transactions/availability.go`
- `rekar-backend/internal/inventory/usecase/transactions/service.go`
- `rekar-backend/internal/manufacturing/delivery/dto/dto.go`
- `rekar-backend/internal/manufacturing/delivery/http/availability_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/costflow_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/costing_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/explode_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/quality_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/routes.go`
- `rekar-backend/internal/manufacturing/delivery/http/routing_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/security_test.go`
- `rekar-backend/internal/manufacturing/delivery/http/standard_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/variance_handler.go`
- `rekar-backend/internal/manufacturing/delivery/http/visibility.go`
- `rekar-backend/internal/manufacturing/delivery/http/workflow_handler.go`
- `rekar-backend/internal/manufacturing/domain/cost_basis.go`
- `rekar-backend/internal/manufacturing/domain/entity.go`
- `rekar-backend/internal/manufacturing/domain/labor_source.go`
- `rekar-backend/internal/manufacturing/domain/quality.go`
- `rekar-backend/internal/manufacturing/domain/routing.go`
- `rekar-backend/internal/manufacturing/domain/standard.go`
- `rekar-backend/internal/manufacturing/repository/bom_repo.go`
- `rekar-backend/internal/manufacturing/repository/costing_repo.go`
- `rekar-backend/internal/manufacturing/repository/issue_receipt_repo.go`
- `rekar-backend/internal/manufacturing/repository/order_repo.go`
- `rekar-backend/internal/manufacturing/repository/references.go`
- `rekar-backend/internal/manufacturing/repository/reports_repo.go`
- `rekar-backend/internal/manufacturing/usecase/advanced_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/api_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/bom.go`
- `rekar-backend/internal/manufacturing/usecase/cost_basis_test.go`
- `rekar-backend/internal/manufacturing/usecase/cost_source_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/costflow.go`
- `rekar-backend/internal/manufacturing/usecase/costflow_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/costing.go`
- `rekar-backend/internal/manufacturing/usecase/defect_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/demand.go`
- `rekar-backend/internal/manufacturing/usecase/genealogy.go`
- `rekar-backend/internal/manufacturing/usecase/issue.go`
- `rekar-backend/internal/manufacturing/usecase/material_actuals.go`
- `rekar-backend/internal/manufacturing/usecase/material_plan.go`
- `rekar-backend/internal/manufacturing/usecase/multi_output.go`
- `rekar-backend/internal/manufacturing/usecase/multi_output_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/operations.go`
- `rekar-backend/internal/manufacturing/usecase/order.go`
- `rekar-backend/internal/manufacturing/usecase/overhead.go`
- `rekar-backend/internal/manufacturing/usecase/publication.go`
- `rekar-backend/internal/manufacturing/usecase/quality.go`
- `rekar-backend/internal/manufacturing/usecase/quality_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/quality_test.go`
- `rekar-backend/internal/manufacturing/usecase/receipt.go`
- `rekar-backend/internal/manufacturing/usecase/resources.go`
- `rekar-backend/internal/manufacturing/usecase/rework.go`
- `rekar-backend/internal/manufacturing/usecase/rework_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/routing.go`
- `rekar-backend/internal/manufacturing/usecase/routing_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/routing_test.go`
- `rekar-backend/internal/manufacturing/usecase/standard.go`
- `rekar-backend/internal/manufacturing/usecase/standard_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/subcontract.go`
- `rekar-backend/internal/manufacturing/usecase/tracking_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/variance.go`
- `rekar-backend/internal/manufacturing/usecase/wip.go`
- `rekar-backend/internal/manufacturing/usecase/workflow.go`
- `rekar-backend/internal/manufacturing/usecase/workflow_integration_test.go`
- `rekar-backend/internal/manufacturing/usecase/workflow_test.go`
- `rekar-backend/internal/sales/usecase/documents/production_demand.go`
- `rekar-backend/internal/store/party/production.go`
- `rekar-backend/internal/store/sale/production_demand.go`
- `rekar-backend/internal/store/sale/reservations.go`
- `rekar-backend/migrations/sql/000230_manufacturing_workflow_states.down.sql`
- `rekar-backend/migrations/sql/000230_manufacturing_workflow_states.up.sql`
- `rekar-backend/migrations/sql/000231_manufacturing_integrity.down.sql`
- `rekar-backend/migrations/sql/000231_manufacturing_integrity.up.sql`
- `rekar-backend/migrations/sql/000232_manufacturing_bom_publication.down.sql`
- `rekar-backend/migrations/sql/000232_manufacturing_bom_publication.up.sql`
- `rekar-backend/migrations/sql/000233_manufacturing_cost_sources.down.sql`
- `rekar-backend/migrations/sql/000233_manufacturing_cost_sources.up.sql`
- `rekar-backend/migrations/sql/000234_manufacturing_overproduction_reason.down.sql`
- `rekar-backend/migrations/sql/000234_manufacturing_overproduction_reason.up.sql`
- `rekar-backend/migrations/sql/000235_manufacturing_corrections.down.sql`
- `rekar-backend/migrations/sql/000235_manufacturing_corrections.up.sql`
- `rekar-backend/migrations/sql/000236_manufacturing_routing_operations.down.sql`
- `rekar-backend/migrations/sql/000236_manufacturing_routing_operations.up.sql`
- `rekar-backend/migrations/sql/000237_manufacturing_inventory_tracking.down.sql`
- `rekar-backend/migrations/sql/000237_manufacturing_inventory_tracking.up.sql`
- `rekar-backend/migrations/sql/000238_manufacturing_bom_variants.down.sql`
- `rekar-backend/migrations/sql/000238_manufacturing_bom_variants.up.sql`
- `rekar-backend/migrations/sql/000239_manufacturing_quality.down.sql`
- `rekar-backend/migrations/sql/000239_manufacturing_quality.up.sql`
- `rekar-backend/migrations/sql/000240_manufacturing_defective_outputs.down.sql`
- `rekar-backend/migrations/sql/000240_manufacturing_defective_outputs.up.sql`
- `rekar-backend/migrations/sql/000241_manufacturing_rework_links.down.sql`
- `rekar-backend/migrations/sql/000241_manufacturing_rework_links.up.sql`
- `rekar-backend/migrations/sql/000242_inventory_serial_reactivation_history.down.sql`
- `rekar-backend/migrations/sql/000242_inventory_serial_reactivation_history.up.sql`
- `rekar-backend/migrations/sql/000243_manufacturing_rework_recipes.down.sql`
- `rekar-backend/migrations/sql/000243_manufacturing_rework_recipes.up.sql`
- `rekar-backend/migrations/sql/000244_manufacturing_cost_basis.down.sql`
- `rekar-backend/migrations/sql/000244_manufacturing_cost_basis.up.sql`
- `rekar-backend/migrations/sql/000245_manufacturing_standard_costs.down.sql`
- `rekar-backend/migrations/sql/000245_manufacturing_standard_costs.up.sql`
- `rekar-backend/migrations/sql/000246_manufacturing_multi_outputs.down.sql`
- `rekar-backend/migrations/sql/000246_manufacturing_multi_outputs.up.sql`
- `rekar-backend/migrations/sql/000247_manufacturing_demands.down.sql`
- `rekar-backend/migrations/sql/000247_manufacturing_demands.up.sql`
- `rekar-backend/migrations/sql/000248_manufacturing_subcontracts.down.sql`
- `rekar-backend/migrations/sql/000248_manufacturing_subcontracts.up.sql`
- `rekar-backend/migrations/sql/000249_manufacturing_wip_history.down.sql`
- `rekar-backend/migrations/sql/000249_manufacturing_wip_history.up.sql`
- `rekar-backend/migrations/sql/000250_manufacturing_overhead_rules.down.sql`
- `rekar-backend/migrations/sql/000250_manufacturing_overhead_rules.up.sql`

### rekar-frontend

- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/boms/[id]/DeleteBOMButton.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/boms/[id]/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/boms/new/CreateBOMForm.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/material-issues/[id]/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/material-issues/[id]/print/MaterialIssuePrintView.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/orders/[id]/OrderDetailClient.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/orders/[id]/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/orders/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/overhead-rules/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/quality/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/receipts/[id]/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/receipts/[id]/print/ProductionReceiptPrintView.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/reports/genealogy/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/routings/page.tsx`
- `rekar-frontend/src/app/(dashboard)/tenants/[tenantId]/manufacturing/standard-costs/page.tsx`
- `rekar-frontend/src/features/manufacturing/actions/index.ts`
- `rekar-frontend/src/features/manufacturing/api/advanced-costs.ts`
- `rekar-frontend/src/features/manufacturing/api/demands.ts`
- `rekar-frontend/src/features/manufacturing/api/index.ts`
- `rekar-frontend/src/features/manufacturing/api/outputs.ts`
- `rekar-frontend/src/features/manufacturing/api/quality.ts`
- `rekar-frontend/src/features/manufacturing/api/routing.ts`
- `rekar-frontend/src/features/manufacturing/api/standard.ts`
- `rekar-frontend/src/features/manufacturing/api/subcontracts.ts`
- `rekar-frontend/src/features/manufacturing/components/AccountingCostSourcePicker.tsx`
- `rekar-frontend/src/features/manufacturing/components/AdvancedPanels.test.tsx`
- `rekar-frontend/src/features/manufacturing/components/BOMPublicationPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/ManufacturingTrackingFields.tsx`
- `rekar-frontend/src/features/manufacturing/components/MaterialReturnsPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderAdvancedCostPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderCostingPanel.test.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderCostingPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderDemandsPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderMaterialAvailabilityPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderOperationsPanel.test.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderOperationsPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderOutputPlanPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderOutputSummary.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderQualityPanel.test.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderQualityPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderReworkPanel.test.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderReworkPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderStandardCostPanel.test.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderStandardCostPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderSubcontractsPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderWorkflowPanel.test.tsx`
- `rekar-frontend/src/features/manufacturing/components/OrderWorkflowPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/OverheadRulesManager.tsx`
- `rekar-frontend/src/features/manufacturing/components/ProductionDashboardSummary.tsx`
- `rekar-frontend/src/features/manufacturing/components/ProductionGenealogy.tsx`
- `rekar-frontend/src/features/manufacturing/components/ProductionResourcesPanel.tsx`
- `rekar-frontend/src/features/manufacturing/components/QualityTemplateManager.tsx`
- `rekar-frontend/src/features/manufacturing/components/RoutingManager.tsx`
- `rekar-frontend/src/features/manufacturing/components/StandardCostManager.tsx`
- `rekar-frontend/src/features/manufacturing/types/index.ts`
- `rekar-frontend/src/features/manufacturing/types/quality.ts`
- `rekar-frontend/src/features/manufacturing/types/routing.ts`


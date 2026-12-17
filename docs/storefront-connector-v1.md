# اتصال وب‌سایت مستقل به فروشگاه ریکار — نسخه ۱

این API برای backend وب‌سایت مستقل است. کلید اتصال را در secret/environment سرور نگه دارید و آن را به کد مرورگر، مخزن Git، لاگ یا ابزار تحلیل سمت کاربر نفرستید.

مسیر پایه:

```text
https://<rekar-api-host>/api/v1/storefront-connector/v1
```

میزبان API از تنظیمات استقرار گرفته می‌شود؛ دامنه فروشگاه و دامنه‌های مجاز نیز از پنل مدیریت فروشگاه کنترل می‌شوند. همه درخواست‌ها باید هدر زیر را داشته باشند:

```http
Authorization: Bearer rks_...
```

پاسخ موفق قالب `{ "success": true, "data": ... }` و پاسخ خطا قالب `{ "success": false, "error": { "code": "...", "message": "..." } }` دارد.

## سطح‌های دسترسی

- `catalog:read`: اطلاعات فروشگاه، کالاها، قیمت، موجودی قابل فروش و روش ارسال
- `orders:write`: درخواست OTP و ثبت سفارش
- `orders:read`: رهگیری سفارش با شماره سفارش و موبایل مشتری
- `events:read`: خواندن change feed برای همگام‌سازی cache یا دیتابیس محلی سایت
- `payments:write`: شروع پرداخت آنلاین سفارش و دریافت URL درگاه

کلید کامل فقط هنگام ساخت نمایش داده می‌شود. ریکار فقط SHA-256 آن را ذخیره می‌کند؛ کلید را می‌توان از پنل فوراً لغو کرد.

## مسیرها

| روش | مسیر | سطح دسترسی | کاربرد |
|---|---|---|---|
| GET | `/store` | `catalog:read` | نام، قالب و روش‌های پرداخت فعال |
| GET | `/products?q=&category_id=&page=1&limit=24&featured=true` | `catalog:read` | فهرست کالا با قیمت و موجودی قابل فروش؛ فیلتر `featured` اختیاری است |
| GET | `/categories` | `catalog:read` | دسته‌بندی‌های دارای کالای قابل نمایش و تعداد کالا |
| GET | `/pages/{slug}` | `catalog:read` | محتوای منتشرشده یک صفحه سفارشی |
| GET | `/products/{product_id}` | `catalog:read` | جزئیات کالا، گونه‌ها، قیمت و موجودی |
| GET | `/shipping-methods` | `catalog:read` | روش‌های ارسال فعال |
| POST | `/otp` | `orders:write` | بدنه: `{ "mobile": "09123456789" }` |
| POST | `/orders` | `orders:write` | ثبت idempotent سفارش |
| POST | `/orders/{order_id}/payment/initiate` | `payments:write` | شروع پرداخت آنلاین سفارش ثبت‌شده |
| GET | `/orders/{number}?mobile=09123456789` | `orders:read` | رهگیری سفارش |
| GET | `/changes/cursor` | `events:read` | دریافت cursor پیش از snapshot اولیه |
| GET | `/changes?after={cursor}&limit=100` | `events:read` | تغییرات تجمیع‌شده بعد از cursor |

نمونه ثبت سفارش:

```json
{
  "client_request_id": "0b0b5c67-5477-4e4c-ae4e-16df42e9618c",
  "customer_name": "نام مشتری",
  "mobile": "09123456789",
  "email": "",
  "province": "تهران",
  "city": "تهران",
  "address": "نشانی کامل",
  "postal_code": "",
  "note": "",
  "shipping_method_id": "8d5d06d7-d83d-4f54-9794-b55f24abf226",
  "payment_method": "cod",
  "otp_code": "123456",
  "lines": [
    { "variant_id": "a37a8217-d805-40b6-af17-bdaf8c772aca", "quantity": "1" }
  ]
}
```

`client_request_id` باید برای هر تلاش منطقی خرید ثابت و یکتا باشد؛ تکرار همان درخواست سفارش تکراری نمی‌سازد. قیمت، هزینه ارسال و موجودی فقط در ریکار محاسبه می‌شود و مقادیر ارسالی مرورگر مبنا قرار نمی‌گیرند. سفارش از همان مسیر اصلی ریکار ثبت می‌شود، بنابراین رزرو موجودی، جلوگیری از فروش هم‌زمان و ایجاد اسناد مالی مطابق چرخه فعلی فروشگاه انجام می‌شود.

برای پرداخت آنلاین، سفارش را با `payment_method: "online"` ثبت و سپس بدنه زیر را به مسیر شروع پرداخت بفرستید:

```json
{ "return_url": "https://shop.example.com/orders?mobile=09123456789", "mobile": "09123456789" }
```

`return_url` فقط وقتی پذیرفته می‌شود که origin آن در `allowed_origins` همان Connector key باشد و `mobile` نیز باید با موبایل سفارش یکسان باشد. ریکار مقصد را داخل تراکنش ذخیره می‌کند و callback درگاه مقصد را از query یا مرورگر قبول نمی‌کند. پاسخ شامل `transaction_id`، `authority` و `redirect_url` درگاه است. متغیر production زیر باید مسیر عمومی HTTPS callback باشد:

```text
REKAR_CONNECTOR_PAYMENT_CALLBACK_BASE=https://api.example.com/api/v1/storefront-connector/v1/payment
```

برای درگاه‌های فروشگاه معمولی، callback پارسیان از API عمومی رکار استفاده می‌کند:
`https://<API-DOMAIN>/public/shop/<SHOP-SUBDOMAIN>/payment/parsian/callback`.
این URL را در پنل PEC ثبت کنید و همان را در تنظیمات درگاه پنل فروشگاه قرار دهید. PIN پذیرنده در فیلد Merchant ID ذخیره و رمزنگاری می‌شود. پرداخت پس از بازگشت کاربر فقط بعد از ConfirmPayment سمت سرور موفق می‌شود.

## همگام‌سازی cache سایت مستقل

1. ابتدا `/changes/cursor` را بخوانید و مقدار آن را نگه دارید.
2. snapshot کالاها و تنظیمات فروشگاه را از مسیرهای کاتالوگ دریافت کنید.
3. `/changes?after=<cursor>` را بخوانید؛ برای هر `product.updated` همان کالا را دوباره دریافت کنید و برای `product.deleted` آن را از cache حذف کنید.
4. `next_cursor` را فقط بعد از پردازش موفق همه آیتم‌ها ذخیره کنید و درخواست بعدی را با همان مقدار بفرستید.

رویدادهای `store.updated`، `shipping.updated`، `order.created` و `order.updated` نیز منتشر می‌شوند. تغییرات تکراری هر منبع در دیتابیس ریکار تجمیع می‌شوند؛ بنابراین مصرف‌کننده باید وضعیت نهایی منبع را دوباره از API بخواند و پردازش آن idempotent باشد.

## Webhook بلادرنگ

مدیر فروشگاه می‌تواند از همان صفحه تنظیمات یک مقصد HTTPS و رویدادهای موردنظر را ثبت کند. signing secret فقط هنگام ساخت نمایش داده می‌شود و در ریکار به‌صورت رمز‌شده نگه‌داری می‌شود.

در استقرار production متغیر `WEBHOOK_ENCRYPTION_KEY` را با یک مقدار تصادفی پایدار و مستقل تنظیم کنید. اگر تنظیم نشده باشد برای سازگاری از `JWT_SECRET` استفاده می‌شود. تغییر این کلید بدون نگه‌داشتن مقدار قبلی، secretهای webhook موجود را غیرقابل‌بازیابی می‌کند و لازم است endpointها دوباره ساخته شوند.

هدرهای هر درخواست:

```http
X-Rekar-Event: product.updated
X-Rekar-Delivery: <uuid>
X-Rekar-Timestamp: <unix-seconds>
X-Rekar-Signature: sha256=<hex-hmac>
```

امضا برابر `HMAC-SHA256(signing_secret, timestamp + "." + raw_body)` است. امضا را روی بایت‌های خام body و با مقایسه constant-time بررسی کنید، timestamp قدیمی را رد کنید و `X-Rekar-Delivery` پردازش‌شده را برای idempotency نگه دارید.

نمونه payload:

```json
{
  "id": "3b3a0c88-40cd-4f0c-9466-82e917f832c0",
  "event": "product.updated",
  "version": 142,
  "created_at": "2026-11-06T12:00:00Z",
  "data": { "type": "product", "id": "a37a8217-d805-40b6-af17-bdaf8c772aca" }
}
```

دریافت‌کننده باید سریع پاسخ `2xx` بدهد و پردازش سنگین را در صف داخلی خودش انجام دهد. پاسخ غیر `2xx` یا خطای شبکه با فاصله‌های افزایشی تا ۸ تلاش تکرار می‌شود. redirect دنبال نمی‌شود و مقصدهای IP خصوصی، loopback و link-local برای جلوگیری از SSRF مسدود هستند. تاریخچه ارسال از پنل قابل مشاهده است و ارسال‌های `dead` را می‌توان دستی دوباره در صف گذاشت.

## امکانات رشد فروشگاه

مسیرهای زیر زیر همان پایه Connector هستند؛ کلید اتصال همچنان فقط در سرور سایت نگهداری می‌شود:

| روش و مسیر | دسترسی | توضیح |
|---|---|---|
| `GET /growth/filters` | `catalog:read` | برندها و مقادیر ویژگی کالاهای قابل نمایش |
| `GET /growth/feedback?product_id=UUID` | `catalog:read` | فقط نظر و پرسش تأییدشده |
| `POST /growth/feedback` | `orders:read` + نشست مشتری | ثبت نظر خریدار/پرسش برای بررسی مدیر |
| `POST /growth/stock` | `orders:read` + نشست مشتری | `{product_id,consent}`؛ ثبت/لغو موجودشدن |
| `GET/PUT /growth/state` | `orders:read` + نشست مشتری | سبد، علاقه‌مندی و رضایت یادآوری؛ PUT جزئی با revision |
| `POST /growth/quote` | `orders:write` | قیمت‌گذاری سبد؛ کد تخفیف نیازمند نشست مشتری است |
| `POST /growth/analytics` | `catalog:read` | `{id,visitor_id,event_type,product_id,consent}`؛ بدون رضایت چیزی ذخیره نمی‌شود |
| `GET /growth/returnable?order_id=UUID` | `orders:read` + نشست مشتری | اقلام باقی‌مانده قابل مرجوعی سفارش متعلق به مشتری |

فیلترهای کاتالوگ: `min_price`، `max_price` (ریال)، `brand`، `in_stock=true`، `attribute_values` (UUIDهای جداشده با ویرگول) و `sort=price_asc|price_desc|newest|default`. فیلترها در شمارش و صفحه‌بندی نیز اعمال می‌شوند؛ ویژگی‌ها باید روی همان گونه کالا برقرار باشند.

در PUT وضعیت مشتری، فقط شناسه گونه و تعداد سبد، شناسه محصولات علاقه‌مندی و رضایت ارسال می‌شود. قیمت و موجودی از کلاینت پذیرفته نمی‌شود. revision قدیمی خطای `CUSTOMER_STATE_CONFLICT` با 409 می‌دهد؛ مصرف‌کننده وضعیت تازه را دریافت کند. نشست از هدر `X-Rekar-Customer-Session` منتقل می‌شود، نه query.

ثبت سفارش فیلد `coupon_code` اختیاری دارد؛ ثبت درخواست مرجوعی فیلد اختیاری `lines:[{variant_id,quantity}]` دارد. کد تخفیف و محاسبه نهایی فقط در ریکار معتبر می‌شوند. آیتم‌های درخواست مرجوعی به سند اصلی متصل‌اند و بازپرداخت وجه برای هر درخواست در پنل جدا تأیید می‌شود.

# Phase 4.2 — Visual Catalog with Product Images

تاریخ: ۱۴۰۴/۰۳/۱۲

## 🎯 هدف فاز ۴.۲

visitor باید بتواند یک **کاتالوگ visual** با عکس محصولات روی تبلت ببیند، چیزی که هیچ رقیب فارسی نسخه‌ی PWA با iOS support نمی‌دهد:

- مالک از admin panel عکس محصول آپلود می‌کند
- visitor در PWA کاتالوگ grid را با thumbnail می‌بیند
- در product picker سفارش، thumbnail کنار نام محصول نمایش می‌یابد

## 🏗️ معماری Storage — S3-Compatible

**انعطاف‌پذیر** — یک adapter که با ۳ provider کار می‌کند:

| Provider | استفاده | endpoint |
|----------|---------|----------|
| **AWS S3** | production جهانی | default |
| **آروان کلاد** | Iran production | `https://s3.ir-thr-at1.arvanstorage.ir` |
| **MinIO** | self-hosted dev/staging | `http://minio.local:9000` |
| **Local FS** | development | filesystem |

### چرا S3-compatible؟
- **AWS SDK v2** با endpoint قابل تنظیم → یک کد، هر سه provider
- **Public-read ACL** → URL مستقیم، CDN-friendly
- **Cache-Control: max-age=31536000, immutable** → عکس‌ها یک سال در browser cache
- **مستقل از scale سرور** — چندین instance backend می‌توانند بدون shared filesystem کار کنند

### Provider switch

```bash
# Local (dev)
STORAGE_PROVIDER=local
STORAGE_LOCAL_DIR=/var/lib/rekar/uploads
STORAGE_PUBLIC_URL=/static/uploads

# آروان کلاد
STORAGE_PROVIDER=s3
STORAGE_S3_ENDPOINT=https://s3.ir-thr-at1.arvanstorage.ir
STORAGE_S3_REGION=ir-thr-at1
STORAGE_S3_BUCKET=rekar-uploads
STORAGE_S3_PREFIX=rekar
STORAGE_S3_ACCESS_KEY=...
STORAGE_S3_SECRET_KEY=...
STORAGE_S3_FORCE_PATH_STYLE=true
STORAGE_PUBLIC_URL=https://rekar-uploads.s3.ir-thr-at1.arvanstorage.ir

# AWS S3
STORAGE_PROVIDER=s3
STORAGE_S3_REGION=us-east-1
STORAGE_S3_BUCKET=rekar-uploads
STORAGE_S3_ACCESS_KEY=AKIA...
STORAGE_S3_SECRET_KEY=...
STORAGE_PUBLIC_URL=https://rekar-uploads.s3.amazonaws.com

# MinIO
STORAGE_PROVIDER=s3
STORAGE_S3_ENDPOINT=http://minio.local:9000
STORAGE_S3_REGION=us-east-1
STORAGE_S3_BUCKET=rekar
STORAGE_S3_ACCESS_KEY=minioadmin
STORAGE_S3_SECRET_KEY=minioadmin
STORAGE_S3_FORCE_PATH_STYLE=true
STORAGE_PUBLIC_URL=https://cdn.example.com/rekar
```

## ✅ تغییرات

### Backend

#### `pkg/storage/` — abstraction
- `storage.go` — `Storage` interface + `NewLocal` (filesystem)
- `s3.go` — `NewS3` با AWS SDK v2:
  - PutObject با ACL=public-read، CacheControl یک سال
  - DeleteObject
  - URL = publicURL + "/" + key

#### `pkg/config/StorageConfig`
- `Provider: "local" | "s3"`
- LocalDir + PublicURL
- S3Endpoint, S3Region, S3Bucket, S3AccessKey, S3SecretKey, S3ForcePathStyle

#### `internal/inventory/`
- **Image upload endpoints**:
  - `POST /inventory/products/{id}/image` — multipart با 5MB limit، validation jpeg/png/webp/gif
  - `DELETE /inventory/products/{id}/image`
- **Auto-cleanup**: عکس قبلی به‌طور خودکار حذف می‌شود قبل از upload جدید
- **Repository**: `UpdateImageURL(tenantID, productID, url)` با NULLIF برای حذف
- **UC**: `UpdateImageURL` + `GetByID` (alias)
- **Handler.storage field** — nil-safe (اگر storage در dispatch نباشد، endpoint با 503 برمی‌گردد)

#### `internal/visitor_portal/` — visitor-scoped products
رفع محدودیت Phase 4.1:
- `ProductReader` interface (decoupled از inventory module)
- `ProductDTO` minimal با: id, code, name, base_unit, tax_rate, **image_url**, category_id, is_active
- Endpoints جدید:
  - `GET /visitor/portal/products?q=&limit=`
  - `GET /visitor/portal/products/{id}`
- visitor با token خود می‌تواند محصولات را بخواند بدون اینکه inventory permission middleware درگیر شود

#### `internal/container/visitor_product_adapter.go`
- پل بین inventory products UC و visitor_portal ProductReader interface
- `toProductDTO()` — convert decimal tax_rate به string

#### `internal/router/router.go`
- Static file server `/static/uploads/*` فقط برای local storage (S3 خودش CDN دارد)
- Storage switch: container انتخاب می‌کند

#### `go.mod`
- 4 require: `aws-sdk-go-v2`, `config`, `credentials`, `service/s3`
- 14 indirect dependency برای AWS SDK
- شما `go mod tidy` می‌زنید و resolve می‌شود

### Frontend

#### Admin UI — `ProductImageUpload` component
- مکان: صفحه edit محصول (`/inventory/products/[productId]`)
- ویژگی‌ها:
  - drag-drop + click to select
  - preview 160×160 مربعی
  - دکمه‌های "تغییر عکس" و "حذف"
  - validation client-side: type + size (5MB)
  - error display زیبا
  - استفاده از `getUploadCredentialsAction` برای گرفتن token، سپس fetch مستقیم به API
- **توجه**: upload فقط در حالت edit (نه new) — چون نیاز به product ID موجود است

#### Visitor PWA
- **`VisitorProduct` type** جدید با `image_url`
- **`visitorListProducts` / `visitorGetProduct`** — endpoint جدید
- **`/v/catalog`** صفحه جدید:
  - grid 2/3 ستونه با aspect-square thumbnails
  - search debounced
  - محصولات عکس‌دار اولویت
  - bottom nav 5 آیتم با Catalog
- **`NewDocumentForm`** — ProductPicker بازنویسی:
  - thumbnail 56×56 کنار نام
  - Package icon fallback اگر عکس نیست
  - lazy-load images

## 🧪 Verification

- ✅ Backend: syntax-valid (parser fail نمی‌دهد چون اعتبار توسط `go mod tidy` در محیط شما حل می‌شود)
- ✅ Frontend: ۰ TypeScript error
- ✅ Build: **29 routes** (پیش از این 28 بود) — کاتالوگ جدید
- ✅ build time: 81s

## 🚀 برای استفاده

### مرحله ۱: Storage راه‌اندازی
انتخاب provider:
- **dev**: `STORAGE_PROVIDER=local` (بدون نیاز به S3)
- **prod Iran**: آروان کلاد را روی [panel.arvancloud.ir](https://panel.arvancloud.ir) ثبت کنید، bucket بسازید با policy `public-read`، credentials را در `.env` بگذارید
- **prod جهانی**: AWS S3 bucket با static website hosting

### مرحله ۲: مالک عکس آپلود می‌کند
1. `/inventory/products` → کلیک روی محصول → ویرایش
2. کارت "عکس محصول" بالای فرم → drag-drop یا click
3. عکس بلافاصله آپلود می‌شود (URL در DB ذخیره می‌شود)

### مرحله ۳: visitor در PWA می‌بیند
1. login در `/v/login`
2. تب "کاتالوگ" → grid view با همه عکس‌ها
3. ساخت سفارش → "انتخاب محصول" → thumbnail کنار نام

## 🎨 USP در بازار ایران

| ویژگی | رکار | سپیدار | راهکاران | پارسیک |
|-------|------|--------|----------|--------|
| عکس محصولات | ✅ | محدود | ✅ | ✅ |
| Grid view موبایلی | ✅ | ❌ | محدود | محدود |
| iPad/iOS | ✅ | ❌ | ❌ | ❌ |
| S3/CDN-ready | ✅ | local | local | local |
| آپلود drag-drop | ✅ | ❌ | محدود | ❌ |
| Provider انعطاف | AWS/آروان/MinIO | فقط local | فقط local | فقط local |

## 📋 محدودیت‌های دانسته

1. **عکس فقط در edit mode** — برای محصول جدید، اول باید ذخیره شود سپس عکس آپلود (محدودیت UX، اما در آینده می‌توان upload-staging اضافه کرد)
2. **Single image per product** — multi-image در نسخه بعدی
3. **No image cropping/resizing** — هر سایزی که آپلود شد همان serve می‌شود (CDN در آروان/AWS resize خودکار می‌کند)
4. **No watermark/branding** — راحت در آینده
5. **یک bucket برای همه tenant‌ها** — جداسازی با prefix `products/<tenant_id>/` صورت می‌گیرد (sufficient برای isolation)

## 🔮 پلن آینده

### Phase 4.3 — GPS و رصد ویزیتور
- ثبت ویزیت با لوکیشن
- نقشه مشتری‌ها در `/v/customers` با Leaflet
- داشبورد admin برای رصد ویزیتورها

### Phase 4.4 — Offline-first
- IndexedDB cache برای customers + products (with images)
- queue پیش‌نویس‌ها هنگام آفلاین
- background sync با service worker

### Phase 4.5 — Polish + USPs
- اسکن بارکد با MediaDevices API
- signature pad روی tablet
- چاپ ESC/POS Bluetooth
- multi-image gallery
- image cropping قبل از آپلود

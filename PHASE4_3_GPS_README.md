# Phase 4.3 — GPS Tracking & Visit Map

تاریخ: ۱۴۰۴/۰۳/۱۲

## 🎯 هدف فاز ۴.۳

ویزیتور موقعیت GPS را در ویزیت‌ها ثبت می‌کند، مالک از طریق داشبورد admin مسیر روزانه را روی نقشه می‌بیند — یک قابلیت enterprise که در سپیدار، راهکاران، و پارسیک با هزینه بسیار بالا فروخته می‌شود.

## 🏗️ معماری

```
Visitor PWA (browser GPS API)
   │
   ├─→ POST /visitor/portal/visits (with lat/lng)
   ├─→ PUT  /visitor/portal/customers/{id}/location
   ↓
Backend (visit_logs table)
   │
   ├─ tenant_id (isolation)
   ├─ agent_id (proof-of-presence)
   ├─ latitude/longitude DECIMAL(10,7)
   ├─ accuracy_meters (دقت GPS)
   └─ location_recorded_at
   ↓
Admin Dashboard
   │
   └─→ GET /sales/visits?agent_id=X&from_date=Y&to_date=Z
       └─ Leaflet + OSM
           └─ Markers, path drawing, daily filter
```

### Stack تکنولوژی
- **Leaflet 1.9** (29KB gzipped) — open-source، MIT
- **OpenStreetMap tiles** — رایگان، در ایران بدون فیلتر
- **Browser Geolocation API** — built-in، با permission مستقیم از user
- **`useGeolocation` hook** — wrap navigator.geolocation با timeout 15s

### نکات طراحی

**1. Privacy-first**
- GPS فقط با کلیک user فعال می‌شود (نه silent tracking)
- در صفحه ثبت visit: card "GPS وضعیت" نمایش می‌دهد
- ویزیت بدون GPS هم قابل ثبت است (graceful degradation)

**2. دو نوع GPS data:**
- **visit GPS**: موقعیت visitor در زمان ثبت visit (proof-of-presence)
- **customer GPS**: موقعیت ثابت مشتری (دفتر/فروشگاه) که visitor یک‌بار ست می‌کند

**3. دقت GPS (accuracy_meters):**
- < 20m: GPS واقعی (outdoor، روشن)
- 20-100m: GPS با dampening (indoor، wifi-assist)
- > 100m: cell-tower based — نمایش با هشدار

## ✅ تغییرات

### Backend

**Migration 042** — GPS columns:
- `visit_logs.latitude / longitude / accuracy_meters / location_recorded_at`
- `floating_subs.latitude / longitude` (موقعیت ثابت مشتری)
- `sales_documents.creation_latitude / creation_longitude`
- Index جزئی: `idx_visit_logs_location WHERE latitude IS NOT NULL`

**Domain & Repository:**
- `VisitLog.Latitude/Longitude/AccuracyMeters/LocationRecordedAt` (*decimal.Decimal)
- `Customer.Latitude/Longitude` (*decimal.Decimal)
- `VisitFilters.Limit` (برای visitor list)
- `CustomerRepository.UpdateLocation()` method جدید
- `scanVisit` + `CreateVisit` repo به‌روزرسانی شد
- `ListVisits` با `LIMIT` قابل تنظیم

**UseCases:**
- `visit.Create` — permission gate تغییر کرد: marketer ها نمی‌توانند ویزیت ثبت کنند (به جای only-visitor، چون sales_rep هم visit ثبت می‌کند)
- `customers.UpdateLocation()` method جدید

**DTOs:**
- `VisitResponse` + `CreateVisitRequest` با GPS fields
- `CustomerResponse` با `latitude/longitude`
- decimal parsing → `LocationRecordedAt` auto-set می‌شود

**Visitor Portal Handler:**
- `VisitWriter` interface + `VisitInput/VisitDTO` types
- Endpoints جدید:
  - `POST /visitor/portal/visits` — ثبت ویزیت با GPS
  - `GET /visitor/portal/visits` — لیست ویزیت‌های خود visitor (با date range filter)
  - `PUT /visitor/portal/customers/{id}/location` — ست‌کردن موقعیت مشتری
- `agent_id` خودکار از token (proof-of-presence — visitor نمی‌تواند برای دیگری ثبت کند)

**Container:**
- `visitor_visit_adapter` — pivot بین agents visit UC و visitor_portal VisitWriter

### Frontend — Visitor PWA

**Dependencies:**
- `leaflet@1.9.4` + `@types/leaflet`
- `react-leaflet` نصب نشد (بجای آن از Leaflet مستقیم با dynamic import)

**Hooks:**
- `useGeolocation(autoRequest?)` — مدیریت کامل GPS:
  - permission state tracking
  - error handling (denied, unavailable, timeout)
  - high-accuracy mode
  - hasGeoConsent helpers برای رضایت‌نامه

**Components:**
- `MapView` — Leaflet wrapper:
  - dynamic import (client-side only)
  - markers با CSS divIcon (بدون فایل تصویری)
  - رنگ‌بندی per outcome (success/warning/danger)
  - auto-fit bounds برای markers
  - optional path drawing بین markers
  - onMarkerClick callback

**صفحات جدید:**
- `/v/visits/new?customer=X` — ثبت ویزیت با GPS opt-in:
  - GpsStatusCard (granted/loading/error)
  - outcome picker با 5 گزینه
  - duration و notes اختیاری
  - submit با همه meta data شامل GPS

**صفحات بازنویسی‌شده:**
- `/v/customers/[id]` — حالا شامل:
  - نمایش نقشه اگر customer موقعیت دارد
  - دکمه "ثبت موقعیت فعلی" اگر ندارد
  - دکمه "ثبت ویزیت" در bottom action grid (3-column)

### Frontend — Admin Dashboard

**صفحه جدید:**
- `/sales/agents/[agentId]/visits-map` — داشبورد نقشه:
  - Date range filter (default: 7 روز اخیر)
  - 4 آمار card: کل visit، orders placed، conversion rate، without GPS
  - نقشه Leaflet با همه visits → numbered markers
  - مسیر زمانی (toggle on/off)
  - Sidebar: grouping by date، expandable
  - کلیک marker → scroll به visit مرتبط در sidebar
  - رنگ‌بندی marker per outcome

**Layout integration:**
- لینک "نقشه ویزیت" در صفحه‌ی لیست agents (فقط non-marketer)

## 🧪 Verification

- ✅ Backend: همه‌ی پکیج‌ها Go syntax-valid
- ✅ Frontend: ۰ TypeScript error
- ✅ Build: **30 routes** (پیش از این 29 بود)
- ✅ Bundle size impact: Leaflet 29KB → minimal

## 🚀 برای استفاده

### مرحله ۱: Migration
```bash
goose -dir migrations/sql postgres "..." up
```

### مرحله ۲: Visitor در PWA
1. login → home → customer → "ثبت ویزیت"
2. مرورگر اجازه‌ی GPS می‌خواهد → allow
3. coords ست می‌شود (5-15 ثانیه)
4. outcome انتخاب → submit
5. ویزیت با lat/lng ذخیره می‌شود

### مرحله ۳: مالک نتایج را می‌بیند
1. `/sales/agents` → برای agent مورد نظر "نقشه ویزیت"
2. Date range انتخاب → نقشه با همه markers
3. مسیر زمانی toggle
4. کلیک date در sidebar → visits آن روز
5. کلیک marker → scroll به visit row

## 🎨 USP در بازار ایران

| ویژگی | رکار | سپیدار | راهکاران | پارسیک |
|-------|------|--------|----------|--------|
| GPS tracking visitor | ✅ | ✅ enterprise | ✅ enterprise | ✅ |
| نقشه روزانه admin | ✅ | محدود | ✅ | ✅ |
| رصد real-time | 📋 4.4 | محدود | ✅ | ✅ |
| Open-source maps (free tiles) | ✅ | ❌ pricing | ❌ pricing | ❌ pricing |
| Privacy-first (opt-in) | ✅ | ❌ silent | ❌ silent | ❌ silent |
| Conversion analytics | ✅ | ✅ | ✅ | ❌ |

## 📋 محدودیت‌های دانسته

1. **No real-time tracking** — visitor فقط در زمان ثبت visit موقعیت می‌دهد، نه continuous (4.4)
2. **No geofencing** — هشدار "visitor خارج از منطقه" هنوز نیست
3. **No route optimization** — صرفاً نمایش، نه پیشنهاد مسیر بهینه
4. **OSM tiles internet-dependent** — در آفلاین نقشه load نمی‌شود (4.4 با cached tiles)
5. **No mobile native** — Leaflet در browser است، native APIs مانند background location ندارد

## 🔮 پلن آینده

### Phase 4.4 — Offline-first (اولویت 4 از 4)
- IndexedDB cache برای customers + products + tiles
- queue ویزیت‌های آفلاین
- Service worker با background sync
- Continuous GPS با throttling

### Phase 4.5 — Polish (USPs)
- Geofencing با radius alarms
- Real-time tracker (admin می‌بیند که visitor الان کجاست)
- Route optimization
- Distance & time analytics
- Heat map of visited areas

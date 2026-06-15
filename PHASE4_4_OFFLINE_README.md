# Phase 4.4 — Offline-First Architecture

تاریخ: ۱۴۰۴/۰۳/۱۲

## 🎯 هدف فاز ۴.۴

PWA visitor در شرایط آفلاین (روستا، wifi ضعیف، تونل، آسانسور) همچنان کار کند. وقتی متصل شد، خودکار sync اجرا شود. این **مهم‌ترین USP** در بازار ایران است — هیچ رقیب فارسی این قابلیت را با PWA ارائه نمی‌دهد.

## 🏗️ معماری Offline-First

```
┌─────────────────────────────────────────────────────┐
│              Visitor PWA (browser)                    │
├─────────────────────────────────────────────────────┤
│                                                       │
│   Component                                          │
│      ↓                                                │
│   offlineRepo (lib/offlineRepo.ts)                   │
│      ↓                                                │
│   ┌──────────┐         ┌──────────┐                  │
│   │ Read     │←──────┤ IndexedDB │ ←┐                │
│   │ cache    │         │  (Dexie)  │   │                │
│   └──────────┘         └──────────┘   │                │
│        ↓                                  │            │
│   background fetch ──→ ────────────────┘            │
│                                                       │
│   ┌──────────┐         ┌──────────┐                  │
│   │ Write    │────────→│ Outbox    │ ←─────┐         │
│   │ mutations│         │ (Dexie)   │           │         │
│   └──────────┘         └──────────┘           │         │
│                              ↑                     │         │
│                       online event             │         │
│                              │                     │         │
│                       useAutoSync ─→ syncOutbox ──┘     │
└─────────────────────────────────────────────────────┘
                              ↓ (online)
                         Backend API
```

### Strategy

**Read** — Stale-while-revalidate:
1. UI کاربر فوراً از IndexedDB cache نمایش داده می‌شود
2. در background، API call برای داده‌ی تازه
3. UI با callback `onUpdate` به‌روز می‌شود
4. cache replace می‌شود

**Write** — Outbox pattern:
1. اگر آنلاین: مستقیم به API، سپس cache update
2. اگر آفلاین: یک placeholder در cache با id="local:cid-XXX"
3. operation در outbox queue با client_id
4. هنگام reconnect، outbox flushed FIFO

**Sync**:
- خودکار با `online` event
- manual با دکمه در `/v/me`
- نمایش وضعیت در SyncStatusBar (sticky top bar)

## ✅ تغییرات

### Dependencies
- **dexie@4.0.10** — IndexedDB wrapper، 18KB

### Files جدید

**`lib/db.ts`** — Dexie schema:
- 5 tables: `customers`, `products`, `visits`, `outbox`, `meta`
- `getDB()` singleton
- `setMeta/getMeta` helpers
- `generateClientId()` با crypto.randomUUID fallback

**`lib/offlineRepo.ts`** — repository layer:
- `getCustomersOffline / getProductsOffline / getVisitsOffline` — stale-while-revalidate
- `createCustomerOffline / createVisitOffline` — optimistic + outbox
- `syncOutbox()` — flush همه‌ی pending با FIFO order
- `getPendingCount() / clearAllCache()` helpers
- Placeholder customers با id `local:cid-XXX`

**`lib/useOffline.ts`** — React hooks:
- `useNetworkStatus()` — boolean آنلاین/آفلاین
- `useAutoSync()` — pending count، manual trigger، auto on reconnect

**`components/SyncStatusBar.tsx`** — sticky bar بالای page:
- آفلاین: بنر زرد با تعداد آیتم‌های محلی
- در حال sync: بنر آبی با spinner
- pending: بنر زرد با دکمه retry
- موفق: بنر سبز کوتاه‌مدت (با dismiss)

**`components/ServiceWorkerRegister.tsx`** — register `/visitor-sw.js` (فقط production)

**`public/visitor-sw.js`** — service worker:
- precache: `/v/login`, manifest
- runtime: network-first با cache fallback
- scope: `/v/`
- API requests نادیده گرفته می‌شوند (client خودش handle می‌کند)

### Files به‌روز شده

**Layout (`app/(visitor)/layout.tsx`)**:
- import SyncStatusBar در بالا
- import ServiceWorkerRegister
- import dexie indirectly از طریق lib

**Pages refactored to use offlineRepo:**
- `/v/customers` → `getCustomersOffline`
- `/v/catalog` → `getProductsOffline`
- `/v/customers/new` → `createCustomerOffline`
- `/v/visits/new` → `createVisitOffline`
- `/v/me` → showing sync status + clear cache on logout

## 🧪 Verification

- ✅ Frontend: ۰ TypeScript error
- ✅ Build: **30 routes** (همان قبل، چون فقط behavior تغییر کرد)
- ✅ Bundle: Dexie 18KB، service worker جدا
- ✅ بدون regression

## 🚀 برای تست

### حالت آنلاین (default)
1. login → customers → جدید: مشتری ایجاد می‌شود
2. سپس لیست بازنشانی می‌شود ← stale-while-revalidate کار می‌کند
3. cache در IndexedDB ذخیره می‌شود (Chrome DevTools → Application → IndexedDB → rekar_visitor_db)

### حالت آفلاین
1. Chrome DevTools → Network tab → "Offline" toggle
2. customers page: همان لیست cache نمایش می‌دهد
3. ساخت مشتری جدید: placeholder با `id="local:..."` ساخته می‌شود
4. SyncStatusBar زرد می‌شود: "آفلاین · 1 آیتم محلی"
5. ساخت visit جدید: همان رفتار

### Reconnect
1. Network tab → "Online" toggle
2. SyncStatusBar آبی: "در حال همگام‌سازی..."
3. SyncStatusBar سبز: "1 آیتم همگام‌سازی شد"
4. placeholder در cache با real server data جایگزین می‌شود
5. outbox خالی می‌شود

### Manual sync
1. `/v/me` → کارت "همگام‌سازی"
2. اگر pending > 0 و online: دکمه "همگام‌سازی الان"

## 🎨 USP در بازار ایران

| ویژگی | رکار | سپیدار | راهکاران | پارسیک |
|-------|------|--------|----------|--------|
| Offline-first PWA | ✅ | ❌ | محدود (فقط Android) | ❌ |
| یک کد iOS+Android+Windows | ✅ | ❌ | ❌ | ❌ |
| Auto-sync on reconnect | ✅ | محدود | ✅ Android | محدود |
| Outbox pattern (no data loss) | ✅ | ❌ | ❌ | ❌ |
| Optimistic UI | ✅ | ❌ | محدود | ❌ |

## 📋 محدودیت‌های دانسته

1. **No conflict resolution UI** — server-wins فعلاً. اگر visitor آفلاین یک customer ساخت و کاربر دیگری online با همان `national_id` ساخت، در sync نسخه‌ی local به‌عنوان duplicate error می‌خورد. در نسخه 4.5 می‌توان dialog "merge?" اضافه کرد
2. **document creation هنوز offline نیست** — فقط customer و visit. document پیچیده‌تر است چون نیاز به product + customer + warehouse و ... دارد که local references را resolve کند
3. **Service worker در dev mode غیرفعال است** — فقط production
4. **No background sync API** — sync فقط در foreground اجرا می‌شود (وقتی tab باز است). Background Sync API توسط iOS Safari support نمی‌شود
5. **Map tiles offline نیست** — Leaflet هر بار از OSM می‌خواهد. در نسخه‌ی بعدی می‌توان tiles را در cache نگه داشت

## 🔮 پلن آینده

### Phase 4.5 — Final Polish
- **Conflict resolution UI** برای duplicates
- **Document creation offline** با local references
- **Map tiles caching** برای offline navigation
- **Barcode scanner** با MediaDevices API
- **Signature pad** روی tablet
- **ESC/POS Bluetooth printing**
- **Permanent failure flag** برای outbox items که 10 بار شکست خوردند
- **Sync settings** در `/v/me`: choose what to sync, throttle

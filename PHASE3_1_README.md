# Phase 3.1 — Integration Hardening

تاریخ: ۱۴۰۴/۰۳/۱۲

## 🎯 هدف فاز ۳.۱

تکمیل قسمت‌های زیربنایی فاز ۳:

1. **A1**: Split commission persistence (جدول `sales_document_agents`)
2. **A2**: Auto-approve وقتی فاکتور fully paid می‌شود
3. **A3**: Journal entries خودکار برای approve/pay commission
4. **A4**: UI تنظیمات حساب‌های کمیسیون

## ✅ تغییرات

### A1 — Split Commission Persistence
- Migration 039: جدول `sales_document_agents` با CHECK روی share_percent
- Domain `SalesDocumentAgent` با AgentName/Code/Type
- Repository: `ReplaceDocumentAgents` (TX) + `ListDocumentAgents` (JOIN)
- UseCase `persistShares` با validation مجموع =100±0.01
- Create + Update هر دو persistShares صدا می‌زنند
- `resolveAgentShares` — اولویت: split persistent → primary → marketer
- API جدید: `GET /sales/documents/{id}/agents`

### A2 — Auto-approve با fully paid
- `payments.CommissionIntegration` interface
- Hook در payment Create: `OnPaymentReceived(paidAmount, totalAmount)`
- Commission `OnPaymentReceived`: همه pending → approved اگر fully paid
- `commissionAdapter.OnPaymentReceived` در container

### A3 — Journal Entries
- `commission.PostingIntegration` interface
- `commission.UseCase`: + field `posting` + `SetPosting()` method
- `Approve`: + ساخت journal (Dr هزینه / Cr قابل پرداخت)
- `MarkPaidWithCashAccount`: ساخت journal (Dr قابل پرداخت / Cr cash)
- `MarkPaid`: backward compat
- `commissionPostingAdapter`:
  - چک `CommissionExpenseAccountID` + `CommissionPayableAccountID`
  - `FiscalYearRepository.GetActive` با clamp تاریخ
  - pattern: createDraft → promoteTemp → postFinal
  - gate روی `AutoPostJournal`
- Handler `MarkCommissionPaid`: routes by `cash_account_id`

### A4 — UI Settings
- Domain SalesSettings + UpdateSalesSettingsInput با دو فیلد commission_*_account_id
- Repository: settingsCols + Get + Upsert به‌روز
- DTO request + response به‌روز
- Frontend types + actions
- `SettingsClient`: Card جدید با دو AccountSelect
- `PayCommissionDialog`: کامپوننت برای پرداخت با AccountPicker

## 🧪 Verification
- ✅ Backend Go parser: **همه پکیج‌ها valid**
- ✅ Frontend TypeScript: **۰ error**
- ✅ Next.js build: **successful** (~74s, 22 pages)

## 🔄 جریان end-to-end

```
1. Create فاکتور با primary + split → persistShares
2. Update → persistShares
3. Confirm → resolveAgentShares (DB-first) → CreateForDocument
4. Payment Create → OnPaymentReceived → pending→approved + journal
5. /sales/commissions → "پرداخت" → MarkPaidWithCashAccount → journal
6. Void → cancel pending/approved (paid حفظ)
```

## ⚠️ نکات

- **base در commission persist نشده**: همه pending ها وقتی fully paid → approved
- **AutoPostJournal=false**: journal به draft می‌ماند
- **Migration order**: 037 → 038 → 039
- **Cash account اختیاری**: بدون آن، فقط status به paid تغییر می‌کند

## 📊 وضعیت پروژه

| فاز | Backend | Frontend | Integration | Journal |
|---|---|---|---|---|
| ۱ — Pricing | ✅ | ✅ | ✅ | — |
| ۲ — Returns | ✅ | ✅ | ✅ | ✅ |
| ۳ — Agents | ✅ | ✅ | ✅ | — |
| ۳.۱ — Hardening | ✅ | ✅ | ✅ | ✅ |
| ۴ — Email/SMS | 📋 | 📋 | — | — |

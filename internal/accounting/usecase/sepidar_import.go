package usecase

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ─── ورودی‌های ایمپورت سپیدار ────────────────────────────────────

// SepidarAccountRow — یک ردیف سرفصل از خروجی Excel سپیدار
type SepidarAccountRow struct {
	Code           string // کد حساب (در سطح خودش)
	FullCode       string // کد کامل (کل+معین+تفصیلی)
	Title          string // عنوان حساب
	Type           int    // 1=کل، 2=معین، 3=تفصیلی (در سپیدار)
	ParentFullCode string // کد کامل والد (برای اتصال سلسله‌مراتب)
	BalanceType    int    // 0=نامشخص، 1=بدهکار، 2=بستانکار
	OpeningBalance string // مانده‌ی افتتاحیه (اختیاری)
}

// SepidarImportResult — نتیجه‌ی ایمپورت
type SepidarImportResult struct {
	TotalRows   int               `json:"total_rows"`
	Created     int               `json:"created"`
	Skipped     int               `json:"skipped"` // از قبل موجود بود
	Failed      int               `json:"failed"`
	Errors      []ImportRowError  `json:"errors"`
	CodeMapping map[string]string `json:"-"` // fullCode → rekar account_id (برای ایمپورت اسناد)
}

type ImportRowError struct {
	Code    string `json:"code"`
	Title   string `json:"title"`
	Message string `json:"message"`
}

// SepidarImportUseCase — ایمپورت داده‌های سپیدار به Rekar
type SepidarImportUseCase struct {
	accounts      domain.AccountRepository
	floatingSubs  domain.FloatingSubRepository
	dimensionType domain.DimensionTypeRepository
	journals      domain.JournalRepository
	fiscalYears   domain.FiscalYearRepository
	audit         domain.AuditLogRepository
}

func NewSepidarImportUseCase(
	accounts domain.AccountRepository,
	floatingSubs domain.FloatingSubRepository,
	dimensionType domain.DimensionTypeRepository,
	journals domain.JournalRepository,
	fiscalYears domain.FiscalYearRepository,
	audit domain.AuditLogRepository,
) *SepidarImportUseCase {
	return &SepidarImportUseCase{
		accounts:      accounts,
		floatingSubs:  floatingSubs,
		dimensionType: dimensionType,
		journals:      journals,
		fiscalYears:   fiscalYears,
		audit:         audit,
	}
}

// ImportAccounts — سرفصل‌های سپیدار را به Rekar ایمپورت می‌کند.
// ترتیب: ابتدا کل (Type 1)، سپس معین (Type 2)، سپس تفصیلی (Type 3)
// تا هر فرزند بتواند به والدش متصل شود.
func (uc *SepidarImportUseCase) ImportAccounts(
	ctx context.Context,
	tenantID uuid.UUID,
	rows []SepidarAccountRow,
	dryRun bool,
) (*SepidarImportResult, error) {
	result := &SepidarImportResult{
		TotalRows:   len(rows),
		Errors:      []ImportRowError{},
		CodeMapping: map[string]string{},
	}

	// نرمال‌سازی کدها (ارقام فارسی/عربی → انگلیسی، حذف فاصله) تا تطبیق والد،
	// یکتایی و تطبیق بعدیِ اسناد درست کار کند — چه مسیر خودکار و چه دستی.
	sorted := make([]SepidarAccountRow, len(rows))
	copy(sorted, rows)
	for i := range sorted {
		sorted[i].FullCode = normalizeCode(sorted[i].FullCode)
		sorted[i].ParentFullCode = normalizeCode(sorted[i].ParentFullCode)
	}

	// مجموعه‌ی کدهایی که والدِ کسی هستند → غیربرگ.
	// «قابل ثبت بودن» را از برگ‌بودن تعیین می‌کنیم، نه از شماره‌ی سطح؛ این با
	// استاندارد سازگار است: هر حسابِ انتهایی (بدون فرزند) قابل ثبت سند است.
	nonLeaf := map[string]bool{}
	for _, r := range sorted {
		if r.ParentFullCode != "" {
			nonLeaf[r.ParentFullCode] = true
		}
	}

	// مرتب‌سازی بر اساس Type (عمق) تا والدها قبل از فرزندان ساخته شوند
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Type < sorted[j].Type
	})

	// نگاشت fullCode → account_id برای یافتن والد
	codeToID := map[string]uuid.UUID{}

	for _, row := range sorted {
		if row.FullCode == "" || row.Title == "" {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: row.FullCode, Title: row.Title,
				Message: "کد یا عنوان خالی است",
			})
			continue
		}

		// آیا از قبل در Rekar وجود دارد؟
		existing, _ := uc.accounts.GetByCode(ctx, tenantID, row.FullCode)
		if existing != nil {
			result.Skipped++
			codeToID[row.FullCode] = existing.ID
			result.CodeMapping[row.FullCode] = existing.ID.String()
			continue
		}

		// یافتن والد
		var parentID *uuid.UUID
		if row.Type > 1 && row.ParentFullCode != "" {
			if pid, ok := codeToID[row.ParentFullCode]; ok {
				parentID = &pid
			} else {
				// تلاش از طریق DB (شاید قبلاً وجود داشته)
				if p, _ := uc.accounts.GetByCode(ctx, tenantID, row.ParentFullCode); p != nil {
					parentID = &p.ID
					codeToID[row.ParentFullCode] = p.ID
				}
			}
			if parentID == nil {
				result.Failed++
				result.Errors = append(result.Errors, ImportRowError{
					Code: row.FullCode, Title: row.Title,
					Message: fmt.Sprintf("والد با کد %s یافت نشد", row.ParentFullCode),
				})
				continue
			}
		}

		// نگاشت نوع و ماهیت حساب
		accType := inferAccountType(row.FullCode, row.BalanceType)
		nature := inferNature(row.BalanceType, accType)
		isPostable := !nonLeaf[row.FullCode] // حسابِ برگ (بدون فرزند) قابل ثبت است

		if dryRun {
			result.Created++
			// در dry-run یک شناسه‌ی موقت می‌سازیم تا فرزندان اعتبارسنجی شوند
			tmpID := uuid.New()
			codeToID[row.FullCode] = tmpID
			continue
		}

		in := &domain.CreateAccountInput{
			TenantID:    tenantID,
			ParentID:    parentID,
			Code:        row.FullCode,
			Name:        normalizePersian(strings.TrimSpace(row.Title)),
			AccountType: accType,
			Nature:      nature,
			IsPostable:  isPostable,
		}
		acc, err := uc.accounts.Create(ctx, in)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: row.FullCode, Title: row.Title,
				Message: err.Error(),
			})
			continue
		}
		result.Created++
		codeToID[row.FullCode] = acc.ID
		result.CodeMapping[row.FullCode] = acc.ID.String()
	}

	return result, nil
}

// inferAccountType — نوع حساب را از اولین رقم کد و نوع مانده حدس می‌زند.
// کدینگ استاندارد ایرانی: 1=دارایی، 2=بدهی، 3=حقوق صاحبان سهام،
// 4=درآمد، 5=هزینه/بهای تمام‌شده، 8=اختتامیه/افتتاحیه، 9=انتظامی
func inferAccountType(fullCode string, balanceType int) domain.AccountType {
	if fullCode == "" {
		return domain.AccountTypeAsset
	}
	switch fullCode[0] {
	case '1':
		return domain.AccountTypeAsset
	case '2':
		return domain.AccountTypeLiability
	case '3':
		return domain.AccountTypeEquity
	case '4':
		return domain.AccountTypeRevenue
	case '5', '6', '7':
		return domain.AccountTypeExpense
	case '8':
		return domain.AccountTypeEquity // حساب‌های اختتامیه/افتتاحیه
	case '9':
		return domain.AccountTypeMemorandum // حساب‌های انتظامی
	default:
		// از روی نوع مانده حدس بزن
		if balanceType == 2 {
			return domain.AccountTypeLiability
		}
		return domain.AccountTypeAsset
	}
}

// inferNature — ماهیت حساب (بدهکار/بستانکار)
func inferNature(balanceType int, accType domain.AccountType) domain.AccountNature {
	// سپیدار: 1=بدهکار، 2=بستانکار
	if balanceType == 1 {
		return domain.NatureDebit
	}
	if balanceType == 2 {
		return domain.NatureCredit
	}
	// پیش‌فرض بر اساس نوع حساب
	switch accType {
	case domain.AccountTypeAsset, domain.AccountTypeExpense, domain.AccountTypeContraRevenue:
		return domain.NatureDebit
	default:
		return domain.NatureCredit
	}
}

// ─── ایمپورت اسناد ───────────────────────────────────────────────

// SepidarVoucherRow — یک ردیف سند از خروجی Excel سپیدار
type SepidarVoucherRow struct {
	VoucherNumber string // شماره سند
	Date          string // تاریخ (جلالی yyyy/mm/dd یا میلادی)
	Description   string // شرح سند
	RowNumber     int    // شماره ردیف در سند
	AccountCode   string // کد کامل حساب (SLCode)
	LineDesc      string // شرح ردیف
	Debit         string // بدهکار
	Credit        string // بستانکار
}

// helper برای پارس مبلغ
func parseAmount(s string) decimal.Decimal {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	// تبدیل ارقام فارسی به انگلیسی
	s = faToEnDigits(s)
	if s == "" {
		return decimal.Zero
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero
	}
	return d
}

// faToEnDigits — ارقام فارسی/عربی را به انگلیسی تبدیل می‌کند
func faToEnDigits(s string) string {
	repl := map[rune]rune{
		'۰': '0', '۱': '1', '۲': '2', '۳': '3', '۴': '4',
		'۵': '5', '۶': '6', '۷': '7', '۸': '8', '۹': '9',
		'٠': '0', '١': '1', '٢': '2', '٣': '3', '٤': '4',
		'٥': '5', '٦': '6', '٧': '7', '٨': '8', '٩': '9',
	}
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if e, ok := repl[r]; ok {
			out = append(out, e)
		} else {
			out = append(out, r)
		}
	}
	return string(out)
}

// ParseFlexibleDate — تاریخ را از فرمت‌های جلالی یا میلادی پارس می‌کند
// و همیشه time.Time میلادی برمی‌گرداند.
func ParseFlexibleDate(s string) (time.Time, error) {
	s = strings.TrimSpace(faToEnDigits(s))
	s = strings.ReplaceAll(s, "-", "/")
	s = strings.ReplaceAll(s, ".", "/")
	parts := strings.Split(s, "/")
	if len(parts) != 3 {
		return time.Time{}, fmt.Errorf("فرمت تاریخ نامعتبر: %s", s)
	}
	y, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	d, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return time.Time{}, fmt.Errorf("تاریخ نامعتبر: %s", s)
	}
	// اگر سال < ۱۷۰۰ باشد، جلالی است → تبدیل به میلادی
	if y < 1700 {
		gy, gm, gd := jalaliToGregorian(y, m, d)
		return time.Date(gy, time.Month(gm), gd, 0, 0, 0, 0, time.UTC), nil
	}
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC), nil
}

// jalaliToGregorian — تبدیل تاریخ جلالی به میلادی (الگوریتم استاندارد)
func jalaliToGregorian(jy, jm, jd int) (int, int, int) {
	jy += 1595
	days := -355668 + (365 * jy) + ((jy / 33) * 8) + (((jy % 33) + 3) / 4) + jd
	if jm < 7 {
		days += (jm - 1) * 31
	} else {
		days += ((jm - 7) * 30) + 186
	}
	gy := 400 * (days / 146097)
	days %= 146097
	if days > 36524 {
		days--
		gy += 100 * (days / 36524)
		days %= 36524
		if days >= 365 {
			days++
		}
	}
	gy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		gy += (days - 1) / 365
		days = (days - 1) % 365
	}
	gd := days + 1
	sal_a := []int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}
	if (gy%4 == 0 && gy%100 != 0) || gy%400 == 0 {
		sal_a[2] = 29
	}
	gm := 0
	for gm = 1; gm <= 12; gm++ {
		if gd <= sal_a[gm] {
			break
		}
		gd -= sal_a[gm]
	}
	return gy, gm, gd
}

// ─── ایمپورت اسناد ───────────────────────────────────────────────

// JournalCreator — اینترفیس برای ساخت سند (تزریق CreateDraftUseCase)
type JournalCreator interface {
	Execute(ctx context.Context, in *domain.CreateJournalInput, userID uuid.UUID) (*domain.JournalEntry, error)
}

// JournalPromoter — اینترفیس اختیاری برای ارتقای وضعیت سند پس از ساخت
// (برای ایمپورت با وضعیت نهایی/موقت به‌جای پیش‌نویس)
type JournalPromoter interface {
	PromoteToTemp(ctx context.Context, tenantID, entryID, userID uuid.UUID) error
	PostFinal(ctx context.Context, tenantID, entryID, userID uuid.UUID) error
}

// VoucherImportResult — نتیجه‌ی ایمپورت اسناد
type VoucherImportResult struct {
	TotalVouchers int              `json:"total_vouchers"`
	TotalRows     int              `json:"total_rows"`
	Created       int              `json:"created"`
	Skipped       int              `json:"skipped"`
	Failed        int              `json:"failed"`
	Errors        []ImportRowError `json:"errors"`
	// ImportBatchID — شناسه‌ی دسته‌ی ایمپورت (برای حذف گروهی در صورت نیاز).
	// فقط در حالت واقعی (نه dry-run) و وقتی حداقل یک سند ساخته شده مقدار می‌گیرد.
	ImportBatchID string `json:"import_batch_id,omitempty"`
}

// ImportVouchers — ردیف‌های flat سند را بر اساس شماره سند گروه‌بندی
// و هر گروه را به یک سند draft تبدیل می‌کند.
func (uc *SepidarImportUseCase) ImportVouchers(
	ctx context.Context,
	tenantID, fiscalYearID, userID uuid.UUID,
	rows []SepidarVoucherRow,
	creator JournalCreator,
	promoter JournalPromoter,
	targetStatus domain.JournalStatus,
	dryRun bool,
) (*VoucherImportResult, error) {
	result := &VoucherImportResult{
		TotalRows: len(rows),
		Errors:    []ImportRowError{},
	}

	// گروه‌بندی ردیف‌ها بر اساس شماره سند (با حفظ ترتیب)
	order := []string{}
	groups := map[string][]SepidarVoucherRow{}
	for _, r := range rows {
		key := r.VoucherNumber
		if key == "" {
			continue
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}
	result.TotalVouchers = len(order)

	// کش نگاشت کد حساب → account_id
	codeCache := map[string]uuid.UUID{}
	resolveAccount := func(code string) (uuid.UUID, error) {
		code = normalizeCode(code)
		if id, ok := codeCache[code]; ok {
			return id, nil
		}
		acc, err := uc.accounts.GetByCode(ctx, tenantID, code)
		if err != nil || acc == nil {
			return uuid.Nil, fmt.Errorf("حساب با کد %s یافت نشد", code)
		}
		codeCache[code] = acc.ID
		return acc.ID, nil
	}

	for _, vnum := range order {
		voucherRows := groups[vnum]
		first := voucherRows[0]

		// تاریخ سند
		entryDate, err := ParseFlexibleDate(first.Date)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: vnum, Title: first.Description,
				Message: "تاریخ نامعتبر: " + first.Date,
			})
			continue
		}

		// ساخت خطوط سند
		lines := []domain.CreateLineInput{}
		lineErr := ""
		for _, vr := range voucherRows {
			accID, err := resolveAccount(vr.AccountCode)
			if err != nil {
				lineErr = err.Error()
				break
			}
			lines = append(lines, domain.CreateLineInput{
				AccountID:   accID,
				Description: normalizePersian(vr.LineDesc),
				Debit:       parseAmount(vr.Debit),
				Credit:      parseAmount(vr.Credit),
			})
		}
		if lineErr != "" {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: vnum, Title: first.Description, Message: lineErr,
			})
			continue
		}
		if len(lines) == 0 {
			result.Skipped++
			continue
		}

		if dryRun {
			result.Created++
			continue
		}

		in := &domain.CreateJournalInput{
			TenantID:        tenantID,
			FiscalYearID:    fiscalYearID,
			EntryDate:       entryDate,
			Description:     normalizePersian(first.Description),
			ReferenceNumber: vnum,
			Source:          domain.SourceManual,
			Lines:           lines,
		}
		created, err := creator.Execute(ctx, in, userID)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: vnum, Title: first.Description, Message: err.Error(),
			})
			continue
		}
		// ارتقای وضعیت در صورت درخواست (موقت یا نهایی)
		if promoter != nil && created != nil && (targetStatus == domain.StatusTemp || targetStatus == domain.StatusFinal) {
			if err := promoter.PromoteToTemp(ctx, tenantID, created.ID, userID); err != nil {
				result.Failed++
				result.Errors = append(result.Errors, ImportRowError{
					Code: vnum, Title: first.Description,
					Message: "سند ساخته شد ولی به موقت تبدیل نشد: " + err.Error(),
				})
				continue
			}
			if targetStatus == domain.StatusFinal {
				if err := promoter.PostFinal(ctx, tenantID, created.ID, userID); err != nil {
					result.Failed++
					result.Errors = append(result.Errors, ImportRowError{
						Code: vnum, Title: first.Description,
						Message: "سند به موقت تبدیل شد ولی نهایی نشد: " + err.Error(),
					})
					continue
				}
			}
		}
		result.Created++
	}

	return result, nil
}

// voucherImportChunkSize — تعداد سند در هر transaction (commit تکه‌ای).
// هر تکه atomic است: یا کامل ذخیره می‌شود یا هیچ. اگر وسط کار timeout بخورد،
// تکه‌های کامل‌شده باقی می‌مانند ولی همه با import_batch_id برچسب خورده‌اند و
// از طریق «حذف دسته‌ی ایمپورت» یکجا قابل حذف‌اند.
const voucherImportChunkSize = 200

// ImportVouchersBulk نسخه‌ی بهینه‌ی ایمپورت اسناد:
//   - سال مالی و همه‌ی حساب‌ها یک‌بار پیش‌بارگذاری می‌شوند (نه per-سند)
//   - همه‌ی اسناد در حافظه اعتبارسنجی می‌شوند و خطاها جمع‌آوری می‌شوند
//   - اسناد معتبر در تکه‌های ~۲۰۰تایی با یک قفلِ رزرو بلوک و pgx.Batch درج می‌شوند
//
// خروجی دوم، import_batch_id است که روی همه‌ی سندهای ساخته‌شده حک می‌شود.
func (uc *SepidarImportUseCase) ImportVouchersBulk(
	ctx context.Context,
	tenantID, fiscalYearID, userID uuid.UUID,
	rows []SepidarVoucherRow,
	targetStatus domain.JournalStatus,
	dryRun bool,
) (*VoucherImportResult, uuid.UUID, error) {
	result := &VoucherImportResult{
		TotalRows: len(rows),
		Errors:    []ImportRowError{},
	}

	// گروه‌بندی ردیف‌ها بر اساس شماره سند (با حفظ ترتیب)
	order := []string{}
	groups := map[string][]SepidarVoucherRow{}
	for _, r := range rows {
		key := strings.TrimSpace(r.VoucherNumber)
		if key == "" {
			continue
		}
		if _, ok := groups[key]; !ok {
			order = append(order, key)
		}
		groups[key] = append(groups[key], r)
	}
	result.TotalVouchers = len(order)

	// سال مالی را یک‌بار بخوان و باز بودن آن را چک کن
	fy, err := uc.fiscalYears.GetByID(ctx, tenantID, fiscalYearID)
	if err != nil {
		return nil, uuid.Nil, apperror.New("FISCAL_YEAR_NOT_FOUND", "سال مالی یافت نشد", 400)
	}
	if !fy.IsOpen() {
		return nil, uuid.Nil, apperror.New("FISCAL_YEAR_CLOSED",
			"سال مالی باز نیست — امکان ایمپورت سند وجود ندارد", 400)
	}

	// همه‌ی حساب‌ها را یک‌بار پیش‌بارگذاری کن: code → account
	allAccounts, err := uc.accounts.List(ctx, tenantID, domain.AccountFilter{})
	if err != nil {
		return nil, uuid.Nil, err
	}
	accByCode := make(map[string]*domain.LedgerAccount, len(allAccounts))
	for _, a := range allAccounts {
		accByCode[normalizeCode(a.Code)] = a
	}

	// آیا برای وضعیت مقصد باید توازن اجباری باشد؟ (temp/final نیاز به توازن دارند)
	requireBalanced := targetStatus == domain.StatusTemp || targetStatus == domain.StatusFinal

	batchID := uuid.New()
	validEntries := make([]*domain.CreateJournalInput, 0, len(order))

	for _, vnum := range order {
		voucherRows := groups[vnum]
		first := voucherRows[0]

		entryDate, derr := ParseFlexibleDate(first.Date)
		if derr != nil {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: vnum, Title: first.Description, Message: "تاریخ نامعتبر: " + first.Date,
			})
			continue
		}
		if entryDate.Before(fy.StartDate) || entryDate.After(fy.EndDate) {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: vnum, Title: first.Description, Message: "تاریخ سند خارج از بازه‌ی سال مالی است: " + first.Date,
			})
			continue
		}

		lines := make([]domain.CreateLineInput, 0, len(voucherRows))
		lineErr := ""
		totalDebit := decimal.Zero
		totalCredit := decimal.Zero
		for _, vr := range voucherRows {
			code := normalizeCode(vr.AccountCode)
			acc, ok := accByCode[code]
			if !ok {
				lineErr = fmt.Sprintf("حساب با کد %s یافت نشد", code)
				break
			}
			if !acc.IsPostable {
				lineErr = fmt.Sprintf("حساب %s قابل ثبت سند نیست (باید حساب انتهایی/معین باشد)", code)
				break
			}
			if !acc.IsActive {
				lineErr = fmt.Sprintf("حساب %s غیرفعال است", code)
				break
			}
			if len(acc.RequiredDimensions) > 0 {
				lineErr = fmt.Sprintf("حساب %s نیازمند تفصیلی است و از طریق ایمپورت اکسل قابل ثبت نیست", code)
				break
			}
			debit := parseAmount(vr.Debit)
			credit := parseAmount(vr.Credit)
			if debit.IsZero() && credit.IsZero() {
				lineErr = "ردیف بدون مبلغ (هم بدهکار هم بستانکار صفر است)"
				break
			}
			if !debit.IsZero() && !credit.IsZero() {
				lineErr = "هر ردیف باید فقط بدهکار یا فقط بستانکار باشد"
				break
			}
			totalDebit = totalDebit.Add(debit)
			totalCredit = totalCredit.Add(credit)
			lines = append(lines, domain.CreateLineInput{
				AccountID:   acc.ID,
				Description: normalizePersian(vr.LineDesc),
				Debit:       debit,
				Credit:      credit,
			})
		}
		if lineErr != "" {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{Code: vnum, Title: first.Description, Message: lineErr})
			continue
		}
		if len(lines) < 2 {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: vnum, Title: first.Description, Message: "سند باید حداقل ۲ ردیف داشته باشد",
			})
			continue
		}
		if requireBalanced && !totalDebit.Equal(totalCredit) {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: vnum, Title: first.Description,
				Message: fmt.Sprintf("سند متوازن نیست (بدهکار %s ≠ بستانکار %s)", totalDebit.String(), totalCredit.String()),
			})
			continue
		}

		bID := batchID
		validEntries = append(validEntries, &domain.CreateJournalInput{
			TenantID:        tenantID,
			FiscalYearID:    fiscalYearID,
			EntryDate:       entryDate,
			Description:     normalizePersian(first.Description),
			ReferenceNumber: vnum,
			Source:          domain.SourceManual,
			ImportBatchID:   &bID,
			Lines:           lines,
		})
	}

	// dry-run: فقط اعتبارسنجی، بدون درج
	if dryRun {
		result.Created = len(validEntries)
		return result, uuid.Nil, nil
	}

	// درج تکه‌ای (هر تکه atomic)
	for start := 0; start < len(validEntries); start += voucherImportChunkSize {
		end := start + voucherImportChunkSize
		if end > len(validEntries) {
			end = len(validEntries)
		}
		chunk := validEntries[start:end]
		ids, cerr := uc.journals.BulkCreateVouchers(ctx, tenantID, fiscalYearID, batchID, chunk, targetStatus, userID)
		if cerr != nil {
			// این تکه ذخیره نشد — به‌عنوان خطا گزارش کن ولی ادامه بده
			for _, e := range chunk {
				result.Failed++
				result.Errors = append(result.Errors, ImportRowError{
					Code: e.ReferenceNumber, Title: e.Description, Message: "خطا در ذخیره‌سازی: " + cerr.Error(),
				})
			}
			continue
		}
		result.Created += len(ids)
	}

	if result.Created > 0 {
		result.ImportBatchID = batchID.String()
		_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
			TenantID:   tenantID,
			EntityType: "journal_import",
			EntityID:   batchID,
			Action:     "import",
			UserID:     userID,
			After: map[string]any{
				"created":       result.Created,
				"failed":        result.Failed,
				"target_status": string(targetStatus),
			},
		})
	}

	return result, batchID, nil
}

// ListImportBatches خلاصه‌ی دسته‌های ایمپورت را برمی‌گرداند
func (uc *SepidarImportUseCase) ListImportBatches(
	ctx context.Context, tenantID uuid.UUID, fyID *uuid.UUID,
) ([]domain.ImportBatchSummary, error) {
	return uc.journals.ListImportBatches(ctx, tenantID, fyID)
}

// DeleteImportBatch سندهای draft/temp یک دسته‌ی ایمپورت را نرم‌حذف می‌کند
func (uc *SepidarImportUseCase) DeleteImportBatch(
	ctx context.Context, tenantID, batchID, userID uuid.UUID,
) (deleted int, skippedFinal int, err error) {
	deleted, skippedFinal, err = uc.journals.SoftDeleteBatch(ctx, tenantID, batchID, userID, "حذف دسته‌جمعی ایمپورت اسناد")
	if err != nil {
		return 0, 0, err
	}
	if deleted > 0 {
		_ = uc.audit.Log(ctx, &domain.AuditLogEntry{
			TenantID:   tenantID,
			EntityType: "journal_import",
			EntityID:   batchID,
			Action:     "delete_batch",
			UserID:     userID,
			After:      map[string]any{"deleted": deleted, "skipped_final": skippedFinal},
		})
	}
	return deleted, skippedFinal, nil
}

// ─── ایمپورت طرف‌حساب‌ها (تفصیلی شناور: مشتری/تامین‌کننده/...) ─────

// FloatingSubRow — یک ردیف طرف‌حساب از خروجی Excel
type FloatingSubRow struct {
	Code        string // کد طرف‌حساب (اختیاری — اگر خالی، خودکار)
	Name        string // نام طرف‌حساب (ضروری)
	Description string // توضیحات (اختیاری)
}

// FloatingSubImportResult — نتیجه‌ی ایمپورت طرف‌حساب‌ها
type FloatingSubImportResult struct {
	TotalRows int              `json:"total_rows"`
	Created   int              `json:"created"`
	Skipped   int              `json:"skipped"`
	Failed    int              `json:"failed"`
	Errors    []ImportRowError `json:"errors"`
}

// ImportFloatingSubs — طرف‌حساب‌ها را به یک نوع تفصیلی (مشتری/تامین‌کننده) ایمپورت می‌کند
func (uc *SepidarImportUseCase) ImportFloatingSubs(
	ctx context.Context,
	tenantID, dimensionTypeID uuid.UUID,
	rows []FloatingSubRow,
	dryRun bool,
) (*FloatingSubImportResult, error) {
	result := &FloatingSubImportResult{
		TotalRows: len(rows),
		Errors:    []ImportRowError{},
	}

	// لیست موجود برای تشخیص تکراری (بر اساس کد یا نام)
	existing, _, err := uc.floatingSubs.List(ctx, tenantID, dimensionTypeID, 1, 100000, "")
	if err != nil {
		return nil, err
	}
	byCode := map[string]bool{}
	byName := map[string]bool{}
	for _, e := range existing {
		if e.Code != "" {
			byCode[e.Code] = true
		}
		byName[strings.TrimSpace(e.Name)] = true
	}

	for _, row := range rows {
		name := normalizePersian(strings.TrimSpace(row.Name))
		if name == "" {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: row.Code, Title: row.Name, Message: "نام طرف‌حساب خالی است",
			})
			continue
		}
		rowCode := normalizeCode(row.Code)
		// تکراری؟ (کد موجود یا نام موجود)
		if (rowCode != "" && byCode[rowCode]) || byName[name] {
			result.Skipped++
			continue
		}

		if dryRun {
			result.Created++
			byName[name] = true
			if rowCode != "" {
				byCode[rowCode] = true
			}
			continue
		}

		in := &domain.CreateFloatingSubInput{
			TenantID:        tenantID,
			DimensionTypeID: dimensionTypeID,
			Code:            rowCode,
			Name:            name,
			Description:     normalizePersian(strings.TrimSpace(row.Description)),
		}
		_, err := uc.floatingSubs.Create(ctx, in)
		if err != nil {
			result.Failed++
			result.Errors = append(result.Errors, ImportRowError{
				Code: row.Code, Title: row.Name, Message: err.Error(),
			})
			continue
		}
		result.Created++
		byName[name] = true
		if row.Code != "" {
			byCode[row.Code] = true
		}
	}

	return result, nil
}

// ListDimensionTypes — نوع‌های تفصیلی موجود (برای انتخاب در UI ایمپورت)
func (uc *SepidarImportUseCase) ListDimensionTypes(
	ctx context.Context, tenantID uuid.UUID,
) ([]*domain.DimensionType, error) {
	return uc.dimensionType.List(ctx, tenantID)
}

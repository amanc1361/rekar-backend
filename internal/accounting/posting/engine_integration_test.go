package posting

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/accounting/repository"
	"github.com/saas-accounting/backend/internal/accounting/usecase/journal"
	"github.com/shopspring/decimal"
)

// آزمون‌های یکپارچه روی PostgreSQL. فقط با REKAR_TEST_DB اجرا می‌شوند:
//
//	REKAR_TEST_DB='postgres:///fresh?host=/tmp&port=5433&user=postgres' go test ./internal/accounting/posting/
type itest struct {
	ctx    context.Context
	db     *pgxpool.Pool
	repo   domain.PostingRepository
	eng    *Engine
	doc    *domain.PostingDocumentType
	suffix string
	user   uuid.UUID
}

func setup(t *testing.T) *itest {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip("اتصال به دیتابیس آزمون:", err)
	}
	t.Cleanup(db.Close)
	it := &itest{ctx: ctx, db: db, repo: repository.NewPostingRepo(db), suffix: fmt.Sprintf("T%06X", rand.Intn(1<<24))}
	it.eng = NewEngine(it.repo)
	_ = db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&it.user)

	// قالب «فاکتور فروش» — دقیقاً از همان مسیر مدیریت پلتفرم
	field := func(key string, ft domain.PostingFieldType) *domain.PostingField {
		f, err := it.repo.CreateField(ctx, &domain.PostingField{Key: key + "_" + it.suffix, FieldType: ft, Title: key, IsActive: true})
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	total, net, vat := field("TOTAL", domain.PostingFieldAmount), field("NET", domain.PostingFieldAmount), field("VAT", domain.PostingFieldAmount)
	cust := field("CUSTOMER", domain.PostingFieldDetail)
	it.doc, err = it.repo.CreateDocumentType(ctx, &domain.PostingDocumentType{Code: "SALE_" + it.suffix, Title: "فاکتور فروش",
		DescriptionTemplate: "بابت {Title} شماره {DocumentNumber}"})
	if err != nil {
		t.Fatal(err)
	}
	if err := it.repo.ReplaceContract(ctx, it.doc.ID, []*domain.PostingContractField{
		{FieldID: total.ID, IsRequired: true}, {FieldID: net.ID, IsRequired: true},
		{FieldID: vat.ID, IsRequired: true}, {FieldID: cust.ID, IsRequired: true},
	}); err != nil {
		t.Fatal(err)
	}
	var vatTafsili uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM coa_default_tafsilis WHERE moen_code = '30207' AND code = '0000001'`).Scan(&vatTafsili)
	str := func(s string) *string { return &s }
	for _, l := range []*domain.PostingTemplateLine{
		{Sequence: 1, Title: "بدهکاران", AmountFieldID: total.ID, PostingSide: domain.PostingDebit, DefaultMoenCode: str("10301"),
			DetailSource: domain.DetailSourceFromRequest, DetailFieldID: &cust.ID},
		{Sequence: 2, Title: "فروش", AmountFieldID: net.ID, PostingSide: domain.PostingCredit, DefaultMoenCode: str("60101"),
			DetailSource: domain.DetailSourceNone},
		{Sequence: 3, Title: "ارزش افزوده", AmountFieldID: vat.ID, PostingSide: domain.PostingCredit, DefaultMoenCode: str("30207"),
			DetailSource: domain.DetailSourceFixed, DefaultTafsiliID: &vatTafsili},
	} {
		l.DocumentTypeID, l.IsActive = it.doc.ID, true
		if _, err := it.repo.CreateTemplateLine(ctx, l); err != nil {
			t.Fatal(err)
		}
	}
	if err := it.repo.SetDocumentTypeStatus(ctx, it.doc.ID, domain.PostingStatusActive); err != nil {
		t.Fatal(err)
	}
	return it
}

// شرکت تازه با کدینگ پیش‌فرض و یک دوره‌ی باز
func (it *itest) company(t *testing.T) uuid.UUID {
	var id uuid.UUID
	if err := it.db.QueryRow(it.ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('آزمون موتور', $1, $2) RETURNING id`,
		"pe-"+strings.ToLower(uuid.NewString()[:8]), it.user).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := it.db.Exec(it.ctx, `INSERT INTO fiscal_years (tenant_id, name, start_date, end_date) VALUES ($1, '۱۴۰۵', '2026-03-21', '2027-03-20')`, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (it *itest) customer(t *testing.T, tenant uuid.UUID) uuid.UUID {
	var id uuid.UUID
	if err := it.db.QueryRow(it.ctx, `SELECT id FROM tafsili_accounts WHERE tenant_id = $1 AND code = '1100001'`, tenant).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (it *itest) req(customer uuid.UUID, sourceID string, total, net, vat int64, rev int64) *pc.Request {
	s := it.suffix
	return &pc.Request{
		DocumentTypeCode: "SALE_" + s, DocumentDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		SourceModule: "sales", SourceDocumentType: "SALE_INVOICE", SourceDocumentID: sourceID, SourceDocumentNumber: "INV-" + sourceID,
		SourceRevision: rev,
		Amounts:        map[string]decimal.Decimal{"TOTAL_" + s: decimal.NewFromInt(total), "NET_" + s: decimal.NewFromInt(net), "VAT_" + s: decimal.NewFromInt(vat)},
		Details:        map[string]uuid.UUID{"CUSTOMER_" + s: customer},
	}
}

func (it *itest) voucherCount(t *testing.T, tenant uuid.UUID, sourceID string) int {
	var n int
	_ = it.db.QueryRow(it.ctx, `SELECT count(*) FROM journal_entries WHERE tenant_id = $1 AND source_document_id = $2 AND deleted_at IS NULL`,
		tenant, sourceID).Scan(&n)
	return n
}

func TestEngine_CreateUpdateIdempotent(t *testing.T) {
	it := setup(t)
	tn := it.company(t)
	c := it.customer(t, tn)

	r, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "A1", 1090, 1000, 90, 1))
	if err != nil {
		t.Fatal(err)
	}
	if r.Operation != pc.OperationCreated || len(r.Lines) != 3 {
		t.Fatalf("اولین درخواست باید سند بسازد: %+v", r)
	}
	var status string
	_ = it.db.QueryRow(it.ctx, `SELECT status FROM journal_entries WHERE id = $1`, r.VoucherID).Scan(&status)
	if status != "temp" {
		t.Errorf("سند موتور باید موقت باشد: %s", status)
	}
	// همان مدرک دوباره: سند تکراری نه
	r2, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "A1", 1090, 1000, 90, 1))
	if err != nil || r2.VoucherID != r.VoucherID || it.voucherCount(t, tn, "A1") != 1 {
		t.Fatalf("درخواست تکراری نباید سند دوم بسازد: %v", err)
	}
	// ویرایش مدرک (نسخه‌ی ۲، بدون ارزش افزوده): همان سند به‌روز شود
	r3, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "A1", 500, 500, 0, 2))
	if err != nil || r3.Operation != pc.OperationUpdated || r3.VoucherID != r.VoucherID || len(r3.Lines) != 2 {
		t.Fatalf("ویرایش مدرک باید همان سند را به‌روز کند: %v %+v", err, r3)
	}
	var lines int
	var total decimal.Decimal
	_ = it.db.QueryRow(it.ctx, `SELECT count(*), sum(debit) FROM journal_lines WHERE entry_id = $1`, r.VoucherID).Scan(&lines, &total)
	if lines != 2 || !total.Equal(decimal.NewFromInt(500)) {
		t.Errorf("ردیف‌ها جایگزین نشدند: %d ردیف، جمع %s", lines, total)
	}
	// درخواست کهنه (نسخه‌ی ۱) نسخه‌ی تازه را بازنویسی نکند
	if _, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "A1", 1090, 1000, 90, 1)); code(err) != pc.ErrStaleSourceRevision {
		t.Errorf("درخواست کهنه باید رد شود: %v", err)
	}
	// سند دائم بی‌صدا تغییر نکند
	if err := repository.NewJournalRepo(it.db).PostFinal(it.ctx, tn, r.VoucherID, it.user); err != nil {
		t.Fatal(err)
	}
	if _, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "A1", 800, 800, 0, 3)); code(err) != pc.ErrVoucherLockedNeedReversal {
		t.Errorf("سند دائم باید معکوس بخواهد: %v", err)
	}
}

func TestEngine_ConcurrentDuplicatesCreateOne(t *testing.T) {
	it := setup(t)
	tn := it.company(t)
	c := it.customer(t, tn)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "C1", 1090, 1000, 90, 0))
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("درخواست هم‌زمان: %v", err)
		}
	}
	if n := it.voucherCount(t, tn, "C1"); n != 1 {
		t.Errorf("۸ درخواست هم‌زمان باید دقیقاً یک سند بسازند: %d", n)
	}
}

func TestEngine_AtomicWithCallerTransaction(t *testing.T) {
	it := setup(t)
	tn := it.company(t)
	c := it.customer(t, tn)
	// فراخوان (مثلاً تأیید فاکتور) تراکنش دارد و در پایان rollback می‌کند:
	// سند حسابداری هم نباید بماند.
	tx, err := it.db.Begin(it.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := it.eng.Post(it.ctx, tx, tn, it.user, it.req(c, "T1", 1090, 1000, 90, 0)); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(it.ctx)
	if n := it.voucherCount(t, tn, "T1"); n != 0 {
		t.Errorf("rollback فراخوان باید سند را هم برگرداند: %d سند", n)
	}
	// و با commit فراخوان، سند می‌ماند
	tx, _ = it.db.Begin(it.ctx)
	if _, err := it.eng.Post(it.ctx, tx, tn, it.user, it.req(c, "T1", 1090, 1000, 90, 0)); err != nil {
		t.Fatal(err)
	}
	if n := it.voucherCount(t, tn, "T1"); n != 0 {
		t.Errorf("پیش از commit فراخوان، سند نباید بیرون از تراکنش دیده شود: %d", n)
	}
	_ = tx.Commit(it.ctx)
	if n := it.voucherCount(t, tn, "T1"); n != 1 {
		t.Errorf("پس از commit فراخوان باید یک سند باشد: %d", n)
	}
}

func TestEngine_PeriodAndTemplateStatus(t *testing.T) {
	it := setup(t)
	tn := it.company(t)
	c := it.customer(t, tn)
	r := it.req(c, "P1", 1090, 1000, 90, 0)
	r.DocumentDate = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := it.eng.Post(it.ctx, nil, tn, it.user, r); code(err) != pc.ErrAccountingPeriodNotFound {
		t.Errorf("تاریخ بیرون از همه‌ی دوره‌ها: %v", err)
	}
	if _, err := it.db.Exec(it.ctx, `UPDATE fiscal_years SET status = 'closed' WHERE tenant_id = $1`, tn); err != nil {
		t.Fatal(err)
	}
	if _, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "P2", 1090, 1000, 90, 0)); code(err) != pc.ErrAccountingPeriodClosed {
		t.Errorf("دوره‌ی بسته: %v", err)
	}
	_ = it.repo.SetDocumentTypeStatus(it.ctx, it.doc.ID, domain.PostingStatusInactive)
	it.eng.InvalidateTemplate(it.doc.Code)
	if _, err := it.eng.Preview(it.ctx, tn, it.req(c, "P3", 1090, 1000, 90, 0)); code(err) != pc.ErrTemplateNotActive {
		t.Errorf("قالب غیرفعال: %v", err)
	}
	if _, err := it.eng.Preview(it.ctx, tn, &pc.Request{DocumentTypeCode: "NO_SUCH_" + it.suffix}); code(err) != pc.ErrDocumentTypeNotFound {
		t.Errorf("نوع سند ناشناخته: %v", err)
	}
}

func TestEngine_OverrideMultiCompanyAndGlobal(t *testing.T) {
	it := setup(t)
	a, b := it.company(t), it.company(t)
	ca, cb := it.customer(t, a), it.customer(t, b)
	lines, _ := it.repo.ListTemplateLines(it.ctx, it.doc.ID, false)
	var salesLine uuid.UUID
	for _, l := range lines {
		if l.Title == "فروش" {
			salesLine = l.ID
		}
	}
	// شرکت B درآمد فروش را به «۶۰۱۰۲» می‌برد
	var bAlt uuid.UUID
	_ = it.db.QueryRow(it.ctx, `SELECT id FROM ledger_accounts WHERE tenant_id = $1 AND code = '60102'`, b).Scan(&bAlt)
	if err := it.repo.UpsertOverride(it.ctx, &domain.CompanyPostingOverride{TenantID: b, TemplateLineID: salesLine, MoenID: bAlt}); err != nil {
		t.Fatal(err)
	}
	it.eng.InvalidateCompany(b)

	moenOf := func(tn uuid.UUID, c uuid.UUID, src string) string {
		r, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, src, 1090, 1000, 90, 0))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range r.Lines {
			if l.TemplateLineID == salesLine {
				return l.MoenCode
			}
		}
		return ""
	}
	if got := moenOf(a, ca, "M1"); got != "60101" {
		t.Errorf("شرکت A بدون override باید پیش‌فرض بگیرد: %s", got)
	}
	if got := moenOf(b, cb, "M1"); got != "60102" {
		t.Errorf("شرکت B باید override خودش را بگیرد: %s", got)
	}
	// بازگشت به پیش‌فرض
	_ = it.repo.DeleteOverride(it.ctx, b, salesLine)
	it.eng.InvalidateCompany(b)
	if got := moenOf(b, cb, "M2"); got != "60101" {
		t.Errorf("پس از reset باید پیش‌فرض برگردد: %s", got)
	}
	// تفصیلی شرکت دیگر پذیرفته نشود
	if _, err := it.eng.Post(it.ctx, nil, a, it.user, it.req(cb, "X1", 1090, 1000, 90, 0)); code(err) != pc.ErrInvalidDetail {
		t.Errorf("تفصیلی شرکت B در سند شرکت A: %v", err)
	}
	// قالب سراسری: هیچ کپی قالبی برای شرکت‌ها ساخته نشده
	var copies int
	_ = it.db.QueryRow(it.ctx, `SELECT count(*) FROM posting_document_types WHERE code = $1`, it.doc.Code).Scan(&copies)
	if copies != 1 {
		t.Errorf("قالب باید فقط یک‌بار (سراسری) وجود داشته باشد: %d", copies)
	}
}

func TestDetailProvisioning_AtomicWithEntity(t *testing.T) {
	it := setup(t)
	tn := it.company(t)
	prov := NewDetailProvisioning(repository.NewTafsiliRepo(it.db))
	count := func() int {
		var n int
		_ = it.db.QueryRow(it.ctx, `SELECT count(*) FROM tafsili_accounts WHERE tenant_id = $1 AND type_id = 11 AND name = 'مشتری آزمون'`, tn).Scan(&n)
		return n
	}
	// ساخت مشتری شکست خورد (rollback): تفصیلی هم نماند
	tx, _ := it.db.Begin(it.ctx)
	if _, err := prov.Provision(it.ctx, tx, tn, EntityBuyerSeller, "مشتری آزمون"); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(it.ctx)
	if count() != 0 {
		t.Error("rollback ساخت موجودیت باید تفصیلی را هم برگرداند")
	}
	// ساخت موفق: تفصیلی با کد خودکار، وصل به مشتری با FK
	tx, _ = it.db.Begin(it.ctx)
	defer func() { _ = tx.Rollback(it.ctx) }() // اگر آزمون وسط راه متوقف شد، اتصال آزاد شود
	detailID, err := prov.Provision(it.ctx, tx, tn, EntityBuyerSeller, "مشتری آزمون")
	if err != nil {
		t.Fatal(err)
	}
	var custID uuid.UUID
	if err := tx.QueryRow(it.ctx, `INSERT INTO parties (tenant_id, code, name, party_type, accounting_detail_id) VALUES ($1, 'C-1', 'مشتری آزمون', 'buyer_seller', $2) RETURNING id`,
		tn, detailID).Scan(&custID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(it.ctx); err != nil {
		t.Fatal(err)
	}
	var code string
	_ = it.db.QueryRow(it.ctx, `SELECT code FROM tafsili_accounts WHERE id = $1`, detailID).Scan(&code)
	if count() != 1 || code != "1100003" {
		t.Errorf("تفصیلی با کد خودکار بعدی (۱۱۰۰۰۰۳) انتظار می‌رفت: %d تفصیلی، کد %s", count(), code)
	}
	// تفصیلیِ وصل به موجودیت حذف نمی‌شود
	if _, err := it.db.Exec(it.ctx, `DELETE FROM tafsili_accounts WHERE id = $1`, detailID); err == nil {
		t.Error("تفصیلی متصل به مشتری نباید حذف شود")
	}
	// یک تفصیلی به دو موجودیت وصل نمی‌شود
	if _, err := it.db.Exec(it.ctx, `INSERT INTO customers (tenant_id, code, name, accounting_detail_id) VALUES ($1, 'C-2', 'دوم', $2)`, tn, detailID); err == nil {
		t.Error("یک تفصیلی نباید به دو مشتری وصل شود")
	}
	// و مستقیم در درخواست موتور قابل استفاده است
	if _, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(detailID, "D1", 1090, 1000, 90, 0)); err != nil {
		t.Errorf("تفصیلی ساخته‌شده باید در سند قابل استفاده باشد: %v", err)
	}
}

func TestFiscalYearOverlap_FriendlyError(t *testing.T) {
	it := setup(t)
	tn := it.company(t) // دوره‌ی ۲۰۲۶-۰۳-۲۱ تا ۲۰۲۷-۰۳-۲۰
	fyRepo := repository.NewFiscalYearRepo(it.db)
	_, err := fyRepo.Create(it.ctx, &domain.CreateFiscalYearInput{TenantID: tn, Name: "هم‌پوشان",
		StartDate: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)})
	if code(err) != "FISCAL_YEAR_DATE_CONFLICT" {
		t.Errorf("دوره‌ی هم‌پوشان باید پیام خوانا بدهد: %v", err)
	}
	if _, err := fyRepo.Create(it.ctx, &domain.CreateFiscalYearInput{TenantID: tn, Name: "۱۴۰۶ کوتاه",
		StartDate: time.Date(2027, 3, 21, 0, 0, 0, 0, time.UTC), EndDate: time.Date(2027, 9, 20, 0, 0, 0, 0, time.UTC)}); err != nil {
		t.Errorf("دوره‌ی ۶ ماهه‌ی پیوسته باید مجاز باشد: %v", err)
	}
}

func TestEngineVoucher_LockedAndTraceable(t *testing.T) {
	it := setup(t)
	tn := it.company(t)
	c := it.customer(t, tn)
	res, err := it.eng.Post(it.ctx, nil, tn, it.user, it.req(c, "L1", 1090, 1000, 90, 1))
	if err != nil {
		t.Fatal(err)
	}
	jr, acc, taf := repository.NewJournalRepo(it.db), repository.NewAccountRepo(it.db), repository.NewTafsiliRepo(it.db)
	fyr, au := repository.NewFiscalYearRepo(it.db), repository.NewAuditLogRepo(it.db)

	// ردیابی: مبدأ در خواندن سند
	e, err := jr.GetByID(it.ctx, tn, res.VoucherID)
	if err != nil || !e.IsEngineGenerated() || e.SourceDocumentNumber != "INV-L1" || e.PostingDocumentTypeTitle != "فاکتور فروش" || e.SourceRevision != 1 {
		t.Fatalf("مبدأ سند باید خوانده شود: %v %+v", err, e)
	}
	// و ماژول سندش را پیدا می‌کند
	if v, err := it.eng.FindVoucher(it.ctx, tn, "sales", "SALE_INVOICE", "L1"); err != nil || v == nil || v.VoucherID != res.VoucherID {
		t.Errorf("FindVoucher: %v %+v", err, v)
	}
	if v, _ := it.eng.FindVoucher(it.ctx, tn, "sales", "SALE_INVOICE", "no-such"); v != nil {
		t.Error("مدرک بدون سند باید nil بدهد")
	}

	// قفل: ویرایش، حذف پیش‌نویس و حذف نرم از مسیرهای واقعی
	upd := journal.NewUpdateDraftUseCase(jr, acc, taf, fyr, au)
	_, err = upd.Execute(it.ctx, tn, res.VoucherID, &domain.CreateJournalInput{TenantID: tn, EntryDate: e.EntryDate, Description: "دستکاری", Source: domain.SourceManual}, it.user)
	if code(err) != "AUTO_VOUCHER_CONFIRM_REQUIRED" {
		t.Errorf("ویرایش دستی سند خودکار باید رد شود: %v", err)
	}
	if err := journal.NewDeleteDraftUseCase(jr, au).Execute(it.ctx, tn, res.VoucherID, it.user); code(err) != "AUTO_VOUCHER_CONFIRM_REQUIRED" {
		t.Errorf("حذف سند خودکار باید رد شود: %v", err)
	}
	if err := journal.NewSoftDeleteUseCase(jr, fyr, au).Execute(it.ctx, journal.SoftDeleteInput{TenantID: tn, EntryID: res.VoucherID, UserID: it.user, Reason: "حذف آزمایشی"}); code(err) != "AUTO_VOUCHER_CONFIRM_REQUIRED" {
		t.Errorf("حذف نرم سند خودکار باید رد شود: %v", err)
	}
	if err := journal.NewVoidUseCase(jr, au).Execute(it.ctx, tn, res.VoucherID, it.user, "ابطال آزمایشی"); code(err) != "AUTO_VOUCHER_CONFIRM_REQUIRED" {
		t.Errorf("ابطال دستی سند خودکار باید رد شود: %v", err)
	}
	// ولی روند عادی حسابداری مجاز است: دائم کردن و سند معکوس
	if err := jr.PostFinal(it.ctx, tn, res.VoucherID, it.user); err != nil {
		t.Errorf("دائم کردن سند خودکار باید مجاز باشد: %v", err)
	}
	rev, err := journal.NewReverseEntryUseCase(jr, acc, taf, fyr, au).Execute(it.ctx, tn,
		&journal.ReverseEntryInput{SourceEntryID: res.VoucherID, ReversalDate: e.EntryDate, Reason: "ابطال فاکتور"}, it.user)
	if err != nil || rev == nil {
		t.Errorf("سند معکوس سند خودکار باید مجاز باشد: %v", err)
	}
	// سند معکوس خودش دستی است و قفل نیست
	if rev != nil && rev.IsEngineGenerated() {
		t.Error("سند معکوس نباید به‌عنوان سند خودکار موتور قفل شود")
	}
}

func TestCacheInvalidation_ThroughRealPaths(t *testing.T) {
	it := setup(t)
	a, b := it.company(t), it.company(t)
	ca, cb := it.customer(t, a), it.customer(t, b)
	admin := NewAdmin(it.repo, it.eng)
	company := NewCompany(it.repo, it.eng, repository.NewAuditLogRepo(it.db))

	if _, err := it.eng.Preview(it.ctx, a, it.req(ca, "X", 1090, 1000, 90, 0)); err != nil {
		t.Fatal(err) // قالب و نگاشت A در کش
	}
	// غیرفعال‌سازی از راه usecase مدیر پلتفرم: بلافاصله اثر کند، بدون باطل‌سازی دستی
	if err := admin.Deactivate(it.ctx, it.user, it.doc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := it.eng.Preview(it.ctx, a, it.req(ca, "X", 1090, 1000, 90, 0)); code(err) != pc.ErrTemplateNotActive {
		t.Errorf("پس از غیرفعال‌سازی از پنل، کش کهنه نباید ثبت را ممکن کند: %v", err)
	}
	if issues, err := admin.Activate(it.ctx, it.user, it.doc.ID); err != nil {
		t.Fatalf("فعال‌سازی دوباره: %v %+v", err, issues)
	}
	salesMoen := func(tn, c uuid.UUID) string {
		r, err := it.eng.Preview(it.ctx, tn, it.req(c, "X", 1090, 1000, 90, 0))
		if err != nil {
			t.Fatal(err)
		}
		return r.Lines[1].MoenCode
	}
	if salesMoen(a, ca) != "60101" || salesMoen(b, cb) != "60101" {
		t.Fatal("پیش‌فرض هر دو شرکت باید ۶۰۱۰۱ باشد")
	}
	// override شرکت B از راه usecase شرکت: فقط B عوض شود
	lines, _ := it.repo.ListTemplateLines(it.ctx, it.doc.ID, false)
	var alt uuid.UUID
	_ = it.db.QueryRow(it.ctx, `SELECT id FROM ledger_accounts WHERE tenant_id = $1 AND code = '60102'`, b).Scan(&alt)
	if err := company.SetOverride(it.ctx, b, it.user, lines[1].ID, alt, nil); err != nil {
		t.Fatal(err)
	}
	if got := salesMoen(b, cb); got != "60102" {
		t.Errorf("override شرکت B باید بلافاصله اثر کند: %s", got)
	}
	if got := salesMoen(a, ca); got != "60101" {
		t.Errorf("override شرکت B نباید روی A اثر کند: %s", got)
	}
	// override با معین شرکت دیگر رد شود
	var aMoen uuid.UUID
	_ = it.db.QueryRow(it.ctx, `SELECT id FROM ledger_accounts WHERE tenant_id = $1 AND code = '60102'`, a).Scan(&aMoen)
	if err := company.SetOverride(it.ctx, b, it.user, lines[1].ID, aMoen, nil); code(err) != "ACCOUNT_NOT_FOUND" {
		t.Errorf("معین شرکت A در override شرکت B باید رد شود: %v", err)
	}
	if err := company.ResetOverride(it.ctx, b, it.user, lines[1].ID); err != nil {
		t.Fatal(err)
	}
	if got := salesMoen(b, cb); got != "60101" {
		t.Errorf("بازگشت به پیش‌فرض باید بلافاصله اثر کند: %s", got)
	}
}

package posting

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// Engine — موتور ثبت سند حسابداری
//
// مسیر ثبت:
//  1. قالب کامپایل‌شده از کش (در hit: صفر کوئری قالب)
//  2. اعتبارسنجی قرارداد و ساخت سند در حافظه (build، بدون دیتابیس)
//  3. نگاشت حساب شرکت از کش (در hit: صفر کوئری نگاشت)
//  4. یک کوئری دسته‌ای برای وضعیت همه‌ی معین‌ها + یک کوئری برای تفصیلی‌ها
//  5. دوره‌ی مالی باز شامل تاریخ (یک کوئری)
//  6. ذخیره در تراکنش فراخوان: قفل مبدأ، درج/به‌روزرسانی سند موقت،
//     ردیف‌ها با یک batch
//
// موتور هرگز خودش تراکنش فراخوان را commit نمی‌کند؛ عملیات مالی مبدأ و
// سند حسابداری با هم commit یا با هم rollback می‌شوند.
// ════════════════════════════════════════════════════════════════════

type Engine struct {
	repo  domain.PostingRepository
	cache *cache
}

func NewEngine(repo domain.PostingRepository) *Engine {
	return &Engine{repo: repo, cache: newCache(5 * time.Minute)}
}

// Post — ساخت یا به‌روزرسانی سند موقت مدرک مبدأ.
//
// tx: تراکنش جاری فراخوان (مثلاً تأیید فاکتور). موتور داخل آن کار می‌کند و
// commit نمی‌کند. اگر nil باشد، موتور تراکنش خودش را باز و commit می‌کند.
func (e *Engine) Post(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, req *pc.Request) (*pc.Result, error) {
	if req.SourceModule == "" || req.SourceDocumentType == "" || req.SourceDocumentID == "" {
		return nil, postingErr(pc.ErrInvalidSource, "هویت مدرک مبدأ (ماژول، نوع، شناسه) الزامی است")
	}
	p, err := e.prepare(ctx, tx, tenantID, req)
	if err != nil {
		return nil, err
	}

	own := tx == nil
	if own {
		if tx, err = e.repo.Begin(ctx); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
	}
	lines := make([]*domain.PostingVoucherLine, len(p.lines))
	for i, l := range p.lines {
		lines[i] = &domain.PostingVoucherLine{
			TemplateLineID: l.line.ID, MoenID: l.moenID, TafsiliID: l.tafsiliID,
			Debit: l.debit, Credit: l.credit, Description: l.desc,
		}
	}
	res, err := e.repo.PersistVoucher(ctx, tx, &domain.PostingVoucherHeader{
		TenantID: tenantID, FiscalYearID: p.periodID, EntryDate: req.DocumentDate, Description: p.description,
		DocumentTypeID: p.compiled.DocType.ID, SourceModule: req.SourceModule, SourceDocumentType: req.SourceDocumentType,
		SourceDocumentID: req.SourceDocumentID, SourceDocumentNumber: req.SourceDocumentNumber, SourceRevision: req.SourceRevision,
		TotalDebit: p.totalDebit, TotalCredit: p.totalCredit, CreatedBy: userID,
	}, lines)
	if err != nil {
		return nil, err
	}
	if own {
		if err := tx.Commit(ctx); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
	}
	out := p.result()
	out.VoucherID, out.DocumentNumber = res.VoucherID, res.DocumentNumber
	out.Operation = pc.OperationUpdated
	if res.Created {
		out.Operation = pc.OperationCreated
	}
	return out, nil
}

// Preview — همان مسیر ثبت بدون ذخیره: سندی که زده خواهد شد، یا خطای دقیقِ
// اینکه چرا زده نمی‌شود. برای آزمون قالب و نمایش پیش از تأیید.
func (e *Engine) Preview(ctx context.Context, tenantID uuid.UUID, req *pc.Request) (*pc.Result, error) {
	p, err := e.prepare(ctx, nil, tenantID, req)
	if err != nil {
		return nil, err
	}
	out := p.result()
	out.Operation = pc.OperationPreview
	return out, nil
}

// ContractView — قرارداد یک نوع سند برای توسعه‌دهنده‌ی ماژول
type ContractView struct {
	Code   string              `json:"code"`
	Title  string              `json:"title"`
	Status string              `json:"status"`
	Fields []ContractFieldView `json:"fields"`
}

type ContractFieldView struct {
	Key         string `json:"key"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Required    bool   `json:"required"`
}

// Contract — Contract Discovery: چه فیلدهایی باید ارسال شود
func (e *Engine) Contract(ctx context.Context, code string) (*ContractView, error) {
	d, contract, _, err := e.repo.LoadTemplate(ctx, code)
	if err != nil {
		return nil, err
	}
	v := &ContractView{Code: d.Code, Title: d.Title, Status: string(d.Status), Fields: []ContractFieldView{}}
	for _, f := range contract {
		v.Fields = append(v.Fields, ContractFieldView{Key: f.FieldKey, Type: string(f.FieldType), Title: f.FieldTitle,
			Description: f.FieldDescription, Required: f.IsRequired})
	}
	return v, nil
}

// Discard — حذف کامل سند مدرک مبدأیی که پیش از اثر ماندگار حذف یا صفر شده
// (مثلاً وضعیت قبلی طرف حساب به «بی‌حساب» برگشت یا طرف حساب حذف شد)، در تراکنش
// فراخوان. برخلاف Unpost سند باطل‌شده‌ای نمی‌ماند تا تفصیلی هم حذف‌پذیر بماند.
// سند قطعی‌شده دست نمی‌خورد (ErrVoucherFinal). مدرکی که سند ندارد خطا نیست.
func (e *Engine) Discard(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, module, documentType, documentID string) error {
	if module == "" || documentType == "" || documentID == "" {
		return postingErr(pc.ErrInvalidSource, "هویت مدرک مبدأ (ماژول، نوع، شناسه) الزامی است")
	}
	status, err := e.repo.DiscardSourceVoucher(ctx, tx, tenantID, module, documentType, documentID)
	if err != nil {
		return err
	}
	if status == "final" {
		return apperror.New(pc.ErrVoucherFinal, "سند حسابداری این مدرک قطعی شده است؛ حذف ممکن نیست — برای اصلاح، سند اصلاحی ثبت کنید", 409)
	}
	return nil
}

// Unpost — لغو ثبت مدرک مبدأ هنگام ابطالش، در تراکنش فراخوان (اتمی با
// ابطال مدرک). سند موقت باطل می‌شود؛ سند قطعی‌شده دست نمی‌خورد و خطای
// ErrVoucherFinal برمی‌گردد — اصلاح آن با سند اصلاحی است، نه لغو ماژول دیگر.
// مدرکی که سند ندارد خطا نیست.
func (e *Engine) Unpost(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID, reason string) error {
	if module == "" || documentType == "" || documentID == "" {
		return postingErr(pc.ErrInvalidSource, "هویت مدرک مبدأ (ماژول، نوع، شناسه) الزامی است")
	}
	status, err := e.repo.VoidSourceVoucher(ctx, tx, tenantID, userID, module, documentType, documentID, reason)
	if err != nil {
		return err
	}
	if status == "final" {
		return apperror.New(pc.ErrVoucherFinal, "سند حسابداری این مدرک قطعی شده است؛ ابطال ممکن نیست — برای اصلاح، سند اصلاحی ثبت کنید", 409)
	}
	return nil
}

// Reverse — ابطال اثر حسابداری مدرک مبدأ در تراکنش فراخوان (اتمی با ابطال مدرک): سند موقت باطل می‌شود
// و سند قطعی دست نمی‌خورد و سند معکوس آن (سازوکار «سند معکوس» حسابداری) در تاریخ ابطال ثبت می‌شود.
// حالت: none (مدرک سند نداشت) | voided | reversed.
func (e *Engine) Reverse(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, module, documentType, documentID string, date time.Time, reason string) (string, *uuid.UUID, error) {
	if module == "" || documentType == "" || documentID == "" {
		return "", nil, postingErr(pc.ErrInvalidSource, "هویت مدرک مبدأ (ماژول، نوع، شناسه) الزامی است")
	}
	return e.repo.ReverseSourceVoucher(ctx, tx, tenantID, userID, module, documentType, documentID, date, reason)
}

// FindVoucher — سند خودکار یک مدرک مبدأ؛ ماژول‌ها برای پیدا کردن سند
// مدرک خودشان (مثلاً نمایش «سند حسابداری» روی فاکتور). nil اگر ندارد.
func (e *Engine) FindVoucher(ctx context.Context, tenantID uuid.UUID, module, documentType, documentID string) (*domain.PostingVoucherRef, error) {
	return e.repo.FindVoucherBySource(ctx, nil, tenantID, module, documentType, documentID)
}

// InvalidateTemplate — پس از هر تغییر مدیر پلتفرم در نوع سند
func (e *Engine) InvalidateTemplate(code string) { e.cache.dropTemplate(code) }

// InvalidateCompany — پس از تغییر override یک شرکت؛ فقط همان شرکت
func (e *Engine) InvalidateCompany(tenantID uuid.UUID) { e.cache.dropCompany(tenantID) }

// ── آماده‌سازی مشترک ثبت و پیش‌نمایش ─────────────────────────────────

type prepared struct {
	compiled    *Compiled
	lines       []*proposedLine
	totalDebit  decimal.Decimal
	totalCredit decimal.Decimal
	periodID    uuid.UUID
	description string
}

func (p *prepared) result() *pc.Result {
	r := &pc.Result{
		DocumentTypeCode: p.compiled.DocType.Code, Description: p.description,
		TotalDebit: p.totalDebit, TotalCredit: p.totalCredit, Lines: []pc.ProposedLine{}, Warnings: []string{},
	}
	for _, l := range p.lines {
		r.Lines = append(r.Lines, pc.ProposedLine{
			TemplateLineID: l.line.ID, Title: l.line.Title, MoenID: l.moenID, MoenCode: l.moenCode, MoenName: l.moenName,
			TafsiliID: l.tafsiliID, Debit: l.debit, Credit: l.credit, Description: l.desc,
		})
	}
	return r
}

// prepare — tx فراخوان (اگر هست) برای خواندن داده‌ی شرکت؛ پیش‌نمایش بدون تراکنش (nil)
func (e *Engine) prepare(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, req *pc.Request) (*prepared, error) {
	c, err := e.templateForTransaction(ctx, tx, req.DocumentTypeCode)
	if err != nil {
		return nil, err
	}
	if c.DocType.Status != domain.PostingStatusActive {
		return nil, postingErr(pc.ErrTemplateNotActive, "قالب سند «"+c.DocType.Title+"» فعال نیست")
	}
	mapping, err := e.mappingForTransaction(ctx, tx, tenantID, c)
	if err != nil {
		return nil, err
	}
	lines, td, tc, err := build(c, mapping, req)
	if err != nil {
		return nil, err
	}

	// وضعیت همه‌ی معین‌ها و تفصیلی‌ها: دو کوئری دسته‌ای، نه یکی برای هر ردیف
	moenIDs := make([]uuid.UUID, 0, len(lines))
	tafIDs := []uuid.UUID{}
	for _, l := range lines {
		moenIDs = append(moenIDs, l.moenID)
		if l.tafsiliID != nil {
			tafIDs = append(tafIDs, *l.tafsiliID)
		}
	}
	accounts, tafsilis, err := e.repo.LoadAccountsAndTafsilis(ctx, tx, tenantID, moenIDs, tafIDs)
	if err != nil {
		return nil, err
	}
	if err := validateAccounts(lines, accounts, tafsilis); err != nil {
		return nil, err
	}

	period, err := e.repo.FindPeriod(ctx, tx, tenantID, req.DocumentDate)
	if err != nil {
		return nil, err
	}
	if period == nil {
		return nil, postingErr(pc.ErrAccountingPeriodNotFound, "برای تاریخ "+req.DocumentDate.Format("2006-01-02")+" دوره‌ی مالی تعریف نشده است")
	}
	if period.Status != domain.FYOpen {
		return nil, postingErr(pc.ErrAccountingPeriodClosed, "دوره‌ی مالی این تاریخ بسته است")
	}
	return &prepared{
		compiled: c, lines: lines, totalDebit: td, totalCredit: tc, periodID: period.ID,
		description: renderDescription(c.DocType.DescriptionTemplate, c.DocType, &domain.PostingTemplateLine{}, req),
	}, nil
}

// Transaction-aware runtime reads avoid acquiring a second pool connection
// while a source transaction holds row locks. Do not cache uncommitted reads.
type transactionTemplateReader interface {
	LoadTemplateInTx(context.Context, pgx.Tx, string) (*domain.PostingDocumentType, []*domain.PostingContractField, []*domain.PostingTemplateLine, error)
	LoadCompanyMappingInTx(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) (map[uuid.UUID]*domain.ResolvedLineAccount, error)
}

func (e *Engine) templateForTransaction(ctx context.Context, tx pgx.Tx, code string) (*Compiled, error) {
	if r, ok := e.repo.(transactionTemplateReader); ok && tx != nil {
		d, fields, lines, err := r.LoadTemplateInTx(ctx, tx, code)
		if err != nil {
			return nil, err
		}
		return compile(d, fields, lines), nil
	}
	return e.template(ctx, code)
}
func (e *Engine) mappingForTransaction(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, c *Compiled) (map[uuid.UUID]*domain.ResolvedLineAccount, error) {
	if r, ok := e.repo.(transactionTemplateReader); ok && tx != nil {
		return r.LoadCompanyMappingInTx(ctx, tx, tenantID, c.DocType.ID)
	}
	return e.mapping(ctx, tenantID, c)
}

// PreviewInTx resolves the same centrally configured accounts using the caller
// transaction, without writing a voucher or opening another connection.
func (e *Engine) PreviewInTx(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, req *pc.Request) (*pc.Result, error) {
	p, err := e.prepare(ctx, tx, tenantID, req)
	if err != nil {
		return nil, err
	}
	r := p.result()
	r.Operation = pc.OperationPreview
	return r, nil
}

func (e *Engine) template(ctx context.Context, code string) (*Compiled, error) {
	if c := e.cache.getTemplate(code); c != nil {
		return c, nil
	}
	d, contract, lines, err := e.repo.LoadTemplate(ctx, code)
	if err != nil {
		return nil, err
	}
	c := compile(d, contract, lines)
	e.cache.putTemplate(code, c)
	return c, nil
}

func (e *Engine) mapping(ctx context.Context, tenantID uuid.UUID, c *Compiled) (map[uuid.UUID]*domain.ResolvedLineAccount, error) {
	if m := e.cache.getMapping(tenantID, c.DocType.ID, c.DocType.Revision); m != nil {
		return m, nil
	}
	m, err := e.repo.LoadCompanyMapping(ctx, tenantID, c.DocType.ID)
	if err != nil {
		return nil, err
	}
	e.cache.putMapping(tenantID, c.DocType.ID, c.DocType.Revision, m)
	return m, nil
}

// ── کش درون‌برنامه‌ای ──────────────────────────────────────────────
//
// سرور یک نمونه‌ی API دارد؛ کش درون‌حافظه با invalidation صریح کافی است.
// نگاشت شرکت به revision نوع سند گره خورده: هر تغییر ساختاری قالب، نگاشت‌های
// کش‌شده‌ی همه‌ی شرکت‌ها را خودکار کهنه می‌کند. TTL کوتاه نگاشت هم تغییر
// کدینگ خود شرکت (مثلاً حذف و بازسازی یک معین) را خودکار ترمیم می‌کند.

type mappingKey struct {
	tenant, docType uuid.UUID
}

type mappingEntry struct {
	revision int
	at       time.Time
	m        map[uuid.UUID]*domain.ResolvedLineAccount
}

type cache struct {
	mu        sync.RWMutex
	ttl       time.Duration
	templates map[string]*Compiled
	mappings  map[mappingKey]*mappingEntry
}

func newCache(ttl time.Duration) *cache {
	return &cache{ttl: ttl, templates: map[string]*Compiled{}, mappings: map[mappingKey]*mappingEntry{}}
}

func (c *cache) getTemplate(code string) *Compiled {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.templates[code]
}

func (c *cache) putTemplate(code string, t *Compiled) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.templates[code] = t
}

func (c *cache) dropTemplate(code string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if code == "" {
		c.templates = map[string]*Compiled{}
		return
	}
	delete(c.templates, code)
}

func (c *cache) getMapping(tenant, docType uuid.UUID, revision int) map[uuid.UUID]*domain.ResolvedLineAccount {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e := c.mappings[mappingKey{tenant, docType}]
	if e == nil || e.revision != revision || time.Since(e.at) > c.ttl {
		return nil
	}
	return e.m
}

func (c *cache) putMapping(tenant, docType uuid.UUID, revision int, m map[uuid.UUID]*domain.ResolvedLineAccount) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mappings[mappingKey{tenant, docType}] = &mappingEntry{revision: revision, at: time.Now(), m: m}
}

// dropCompany — فقط نگاشت‌های همین شرکت؛ شرکت‌های دیگر دست نمی‌خورند
func (c *cache) dropCompany(tenant uuid.UUID) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k := range c.mappings {
		if k.tenant == tenant {
			delete(c.mappings, k)
		}
	}
}

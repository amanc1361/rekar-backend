package posting

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// ════════════════════════════════════════════════════════════════════
// Admin — مدیریت قالب‌ها توسط مدیر پلتفرم
//
// قواعد:
//   - کلید فیلد و کد نوع سند نرمال (حروف بزرگ، A-Z0-9_) و پس از استفاده
//     تغییرناپذیرند؛ حذفِ استفاده‌شده ممنوع (غیرفعال کنید)
//   - تغییر ساختاری قالب فعال (قرارداد، ردیف‌ها) ممنوع است: اول غیرفعال،
//     بعد ویرایش، بعد فعال‌سازی دوباره با اعتبارسنجی — تا هیچ‌وقت قالب
//     نیمه‌کاره در حال استفاده نباشد
//   - فعال‌سازی فقط پس از همه‌ی بررسی‌های ساختاری؛ تراز واقعی در زمان ثبت
// ════════════════════════════════════════════════════════════════════

type Admin struct {
	repo domain.PostingRepository
	eng  *Engine
}

func NewAdmin(repo domain.PostingRepository, eng *Engine) *Admin { return &Admin{repo: repo, eng: eng} }

var keyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{1,63}$`)

// NormalizeKey — کلید/کد قراردادی: حروف بزرگ، فاصله و خط تیره ← زیرخط
func NormalizeKey(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	return strings.NewReplacer(" ", "_", "-", "_").Replace(s)
}

func badRequest(code, msg string) error { return apperror.New(code, msg, 400) }

// ── فیلدهای ثبت ─────────────────────────────────────────────────────

func (a *Admin) ListFields(ctx context.Context) ([]*domain.PostingField, error) {
	return a.repo.ListFields(ctx)
}

func (a *Admin) CreateField(ctx context.Context, adminID uuid.UUID, f *domain.PostingField) (*domain.PostingField, error) {
	f.Key = NormalizeKey(f.Key)
	if err := validateField(f); err != nil {
		return nil, err
	}
	out, err := a.repo.CreateField(ctx, f)
	if err == nil {
		a.repo.LogAdmin(ctx, adminID, "posting_field", out.ID, "create", map[string]any{"key": out.Key, "type": out.FieldType})
	}
	return out, err
}

func (a *Admin) UpdateField(ctx context.Context, adminID uuid.UUID, f *domain.PostingField) (*domain.PostingField, error) {
	cur, err := a.repo.GetField(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	f.Key = NormalizeKey(f.Key)
	if cur.InUse && (f.Key != cur.Key || f.FieldType != cur.FieldType) {
		return nil, badRequest("POSTING_FIELD_IMMUTABLE", "این فیلد در قرارداد یا قالبی استفاده شده؛ کلید و نوعش تغییر نمی‌کند")
	}
	if err := validateField(f); err != nil {
		return nil, err
	}
	out, err := a.repo.UpdateField(ctx, f)
	if err == nil {
		a.eng.InvalidateTemplate("") // عنوان و وضعیت فیلد در قالب‌های کامپایل‌شده
		a.repo.LogAdmin(ctx, adminID, "posting_field", f.ID, "update", map[string]any{"key": f.Key, "active": f.IsActive})
	}
	return out, err
}

func (a *Admin) DeleteField(ctx context.Context, adminID uuid.UUID, id uuid.UUID) error {
	cur, err := a.repo.GetField(ctx, id)
	if err != nil {
		return err
	}
	if cur.InUse {
		return apperror.New("POSTING_FIELD_IN_USE", "این فیلد استفاده شده و حذف نمی‌شود؛ غیرفعالش کنید", 409)
	}
	if err := a.repo.DeleteField(ctx, id); err != nil {
		return err
	}
	a.repo.LogAdmin(ctx, adminID, "posting_field", id, "delete", map[string]any{"key": cur.Key})
	return nil
}

func validateField(f *domain.PostingField) error {
	if !keyRe.MatchString(f.Key) {
		return badRequest("INVALID_POSTING_KEY", "کلید باید با حرف لاتین شروع شود و فقط حروف بزرگ، رقم و _ داشته باشد (مثل VAT_AMOUNT)")
	}
	if f.FieldType != domain.PostingFieldAmount && f.FieldType != domain.PostingFieldDetail {
		return badRequest("INVALID_FIELD_TYPE", "نوع فیلد باید «مبلغ» یا «تفصیلی» باشد")
	}
	if strings.TrimSpace(f.Title) == "" {
		return badRequest("TITLE_REQUIRED", "عنوان فیلد الزامی است")
	}
	return nil
}

// ── نوع سند ─────────────────────────────────────────────────────────

func (a *Admin) ListDocumentTypes(ctx context.Context) ([]*domain.PostingDocumentType, error) {
	return a.repo.ListDocumentTypes(ctx)
}

func (a *Admin) GetDocumentType(ctx context.Context, id uuid.UUID) (*domain.PostingDocumentType, error) {
	return a.repo.GetDocumentType(ctx, id)
}

func (a *Admin) CreateDocumentType(ctx context.Context, adminID uuid.UUID, d *domain.PostingDocumentType) (*domain.PostingDocumentType, error) {
	d.Code = NormalizeKey(d.Code)
	if !keyRe.MatchString(d.Code) {
		return nil, badRequest("INVALID_POSTING_CODE", "کد باید با حرف لاتین شروع شود و فقط حروف بزرگ، رقم و _ داشته باشد (مثل SALE_INVOICE)")
	}
	if strings.TrimSpace(d.Title) == "" {
		return nil, badRequest("TITLE_REQUIRED", "عنوان نوع سند الزامی است")
	}
	out, err := a.repo.CreateDocumentType(ctx, d)
	if err == nil {
		a.repo.LogAdmin(ctx, adminID, "posting_document_type", out.ID, "create", map[string]any{"code": out.Code})
	}
	return out, err
}

func (a *Admin) UpdateDocumentType(ctx context.Context, adminID uuid.UUID, d *domain.PostingDocumentType) (*domain.PostingDocumentType, error) {
	cur, err := a.repo.GetDocumentType(ctx, d.ID)
	if err != nil {
		return nil, err
	}
	d.Code = NormalizeKey(d.Code)
	if d.Code != cur.Code && (cur.InUse || cur.Status != domain.PostingStatusDraft) {
		return nil, badRequest("POSTING_CODE_IMMUTABLE", "کد این نوع سند پس از فعال‌سازی یا استفاده تغییر نمی‌کند")
	}
	if !keyRe.MatchString(d.Code) || strings.TrimSpace(d.Title) == "" {
		return nil, badRequest("INVALID_POSTING_CODE", "کد یا عنوان نامعتبر است")
	}
	out, err := a.repo.UpdateDocumentType(ctx, d)
	if err == nil {
		a.eng.InvalidateTemplate(cur.Code)
		a.repo.LogAdmin(ctx, adminID, "posting_document_type", d.ID, "update", map[string]any{"code": d.Code, "title": d.Title})
	}
	return out, err
}

func (a *Admin) DeleteDocumentType(ctx context.Context, adminID uuid.UUID, id uuid.UUID) error {
	cur, err := a.repo.GetDocumentType(ctx, id)
	if err != nil {
		return err
	}
	if cur.InUse || cur.Status != domain.PostingStatusDraft {
		return apperror.New("POSTING_TYPE_IN_USE", "فقط نوع سندِ پیش‌نویسِ استفاده‌نشده حذف می‌شود؛ بقیه را غیرفعال کنید", 409)
	}
	if err := a.repo.DeleteDocumentType(ctx, id); err != nil {
		return err
	}
	a.eng.InvalidateTemplate(cur.Code)
	a.repo.LogAdmin(ctx, adminID, "posting_document_type", id, "delete", map[string]any{"code": cur.Code})
	return nil
}

// editable — تغییر ساختاری فقط وقتی قالب فعال نیست
func (a *Admin) editable(ctx context.Context, docID uuid.UUID) (*domain.PostingDocumentType, error) {
	d, err := a.repo.GetDocumentType(ctx, docID)
	if err != nil {
		return nil, err
	}
	if d.Status == domain.PostingStatusActive {
		return nil, apperror.New("POSTING_TEMPLATE_ACTIVE", "قالب فعال است؛ برای تغییر قرارداد یا ردیف‌ها اول غیرفعالش کنید", 409)
	}
	return d, nil
}

// ── قرارداد ──────────────────────────────────────────────────────────

func (a *Admin) ListContract(ctx context.Context, docID uuid.UUID) ([]*domain.PostingContractField, error) {
	return a.repo.ListContract(ctx, docID)
}

func (a *Admin) ReplaceContract(ctx context.Context, adminID, docID uuid.UUID, fields []*domain.PostingContractField) error {
	d, err := a.editable(ctx, docID)
	if err != nil {
		return err
	}
	seen := map[uuid.UUID]bool{}
	for _, f := range fields {
		if seen[f.FieldID] {
			return badRequest("DUPLICATE_CONTRACT_FIELD", "یک فیلد دو بار در قرارداد آمده است")
		}
		seen[f.FieldID] = true
	}
	if err := a.repo.ReplaceContract(ctx, docID, fields); err != nil {
		return err
	}
	a.eng.InvalidateTemplate(d.Code)
	a.repo.LogAdmin(ctx, adminID, "posting_document_type", docID, "contract_change", map[string]any{"fields": len(fields)})
	return nil
}

// ── ردیف‌های قالب ─────────────────────────────────────────────────────

func (a *Admin) ListLines(ctx context.Context, docID uuid.UUID) ([]*domain.PostingTemplateLine, error) {
	return a.repo.ListTemplateLines(ctx, docID, true)
}

func normalizeLine(l *domain.PostingTemplateLine) error {
	l.Title = strings.TrimSpace(l.Title)
	if l.Title == "" {
		return badRequest("TITLE_REQUIRED", "عنوان ردیف الزامی است")
	}
	if l.PostingSide != domain.PostingDebit && l.PostingSide != domain.PostingCredit {
		return badRequest("INVALID_POSTING_SIDE", "طرف ردیف باید بدهکار یا بستانکار باشد")
	}
	// قاعده‌ی تفصیلی صریح: فیلدهای بی‌ربط پاک می‌شوند
	switch l.DetailSource {
	case domain.DetailSourceNone:
		l.DefaultTafsiliID, l.DetailFieldID = nil, nil
	case domain.DetailSourceFixed:
		l.DetailFieldID = nil
		if l.DefaultTafsiliID == nil {
			return badRequest("DETAIL_REQUIRED", "برای تفصیلی ثابت، تفصیلی را انتخاب کنید")
		}
	case domain.DetailSourceFromRequest:
		l.DefaultTafsiliID = nil
		if l.DetailFieldID == nil {
			return badRequest("DETAIL_FIELD_REQUIRED", "برای تفصیلی از درخواست، کلید تفصیلی (DetailKey) را انتخاب کنید")
		}
	default:
		return badRequest("INVALID_DETAIL_SOURCE", "منبع تفصیلی نامعتبر است")
	}
	return nil
}

func (a *Admin) CreateLine(ctx context.Context, adminID uuid.UUID, l *domain.PostingTemplateLine) (*domain.PostingTemplateLine, error) {
	d, err := a.editable(ctx, l.DocumentTypeID)
	if err != nil {
		return nil, err
	}
	if err := normalizeLine(l); err != nil {
		return nil, err
	}
	out, err := a.repo.CreateTemplateLine(ctx, l)
	if err == nil {
		a.eng.InvalidateTemplate(d.Code)
		a.repo.LogAdmin(ctx, adminID, "posting_template_line", out.ID, "create", map[string]any{"doc": d.Code, "title": out.Title})
	}
	return out, err
}

func (a *Admin) UpdateLine(ctx context.Context, adminID uuid.UUID, l *domain.PostingTemplateLine) (*domain.PostingTemplateLine, error) {
	cur, err := a.repo.GetTemplateLine(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	l.DocumentTypeID = cur.DocumentTypeID
	d, err := a.editable(ctx, cur.DocumentTypeID)
	if err != nil {
		return nil, err
	}
	if err := normalizeLine(l); err != nil {
		return nil, err
	}
	out, err := a.repo.UpdateTemplateLine(ctx, l)
	if err == nil {
		a.eng.InvalidateTemplate(d.Code)
		a.repo.LogAdmin(ctx, adminID, "posting_template_line", l.ID, "update", map[string]any{"doc": d.Code, "title": l.Title})
	}
	return out, err
}

func (a *Admin) DeleteLine(ctx context.Context, adminID uuid.UUID, id uuid.UUID) error {
	cur, err := a.repo.GetTemplateLine(ctx, id)
	if err != nil {
		return err
	}
	d, err := a.editable(ctx, cur.DocumentTypeID)
	if err != nil {
		return err
	}
	if cur.InUse {
		return apperror.New("TEMPLATE_LINE_IN_USE", "این ردیف در سندی استفاده شده و حذف نمی‌شود؛ غیرفعالش کنید", 409)
	}
	if err := a.repo.DeleteTemplateLine(ctx, id); err != nil {
		return err
	}
	a.eng.InvalidateTemplate(d.Code)
	a.repo.LogAdmin(ctx, adminID, "posting_template_line", id, "delete", map[string]any{"doc": d.Code, "title": cur.Title})
	return nil
}

// ── اعتبارسنجی و فعال‌سازی (بند ۴۱) ──────────────────────────────────

// ValidationIssue — یک ایراد ساختاری قالب، با ردیف مربوط اگر هست
type ValidationIssue struct {
	LineID  *uuid.UUID `json:"line_id,omitempty"`
	Message string     `json:"message"`
}

// Validate — بررسی ساختاری کامل قالب. تراز در این مرحله بررسی نمی‌شود،
// چون مبالغ در زمان ثبت معلوم‌اند.
func (a *Admin) Validate(ctx context.Context, docID uuid.UUID) ([]ValidationIssue, error) {
	d, err := a.repo.GetDocumentType(ctx, docID)
	if err != nil {
		return nil, err
	}
	contract, err := a.repo.ListContract(ctx, docID)
	if err != nil {
		return nil, err
	}
	lines, err := a.repo.ListTemplateLines(ctx, docID, false)
	if err != nil {
		return nil, err
	}
	accounts, tafsilis, err := a.repo.ListDefaultChart(ctx)
	if err != nil {
		return nil, err
	}
	issues := []ValidationIssue{}
	add := func(l *domain.PostingTemplateLine, format string, args ...any) {
		is := ValidationIssue{Message: fmt.Sprintf(format, args...)}
		if l != nil {
			id := l.ID
			is.LineID = &id
			is.Message = fmt.Sprintf("ردیف %d «%s»: %s", l.Sequence, l.Title, is.Message)
		}
		issues = append(issues, is)
	}

	if !keyRe.MatchString(d.Code) {
		add(nil, "کد نوع سند نامعتبر است")
	}
	inContract := map[uuid.UUID]*domain.PostingContractField{}
	for _, f := range contract {
		inContract[f.FieldID] = f
		if !f.FieldActive {
			add(nil, "فیلد «%s» در قرارداد غیرفعال است", f.FieldKey)
		}
	}
	if len(contract) == 0 {
		add(nil, "قرارداد تعریف نشده است")
	}
	if len(lines) == 0 {
		add(nil, "حداقل یک ردیف فعال لازم است")
	}

	moen := map[string]*domain.DefaultChartAccount{}
	for _, acc := range accounts {
		if acc.Level == 2 {
			moen[acc.Code] = acc
		}
	}
	taf := map[uuid.UUID]*domain.DefaultChartTafsili{}
	for _, t := range tafsilis {
		taf[t.ID] = t
	}
	seqs := map[int]bool{}
	hasDebit, hasCredit := false, false
	for _, l := range lines {
		if seqs[l.Sequence] {
			add(l, "شماره‌ی ترتیب تکراری است")
		}
		seqs[l.Sequence] = true
		if l.PostingSide == domain.PostingDebit {
			hasDebit = true
		} else {
			hasCredit = true
		}
		if f := inContract[l.AmountFieldID]; f == nil {
			add(l, "مبلغ «%s» عضو قرارداد این نوع سند نیست", l.AmountKey)
		} else if f.FieldType != domain.PostingFieldAmount {
			add(l, "«%s» فیلد مبلغ نیست", l.AmountKey)
		}
		if l.DefaultMoenCode == nil {
			add(l, "حساب پیش‌فرض (معین) انتخاب نشده است")
		} else if moen[*l.DefaultMoenCode] == nil {
			add(l, "معین %s در کدینگ پیش‌فرض نیست", *l.DefaultMoenCode)
		}
		switch l.DetailSource {
		case domain.DetailSourceFromRequest:
			if l.DetailFieldID == nil {
				add(l, "کلید تفصیلی انتخاب نشده است")
			} else if f := inContract[*l.DetailFieldID]; f == nil {
				add(l, "تفصیلی «%s» عضو قرارداد این نوع سند نیست", l.DetailKey)
			} else if f.FieldType != domain.PostingFieldDetail {
				add(l, "«%s» فیلد تفصیلی نیست", l.DetailKey)
			}
		case domain.DetailSourceFixed:
			t := (*domain.DefaultChartTafsili)(nil)
			if l.DefaultTafsiliID != nil {
				t = taf[*l.DefaultTafsiliID]
			}
			if t == nil {
				add(l, "تفصیلی ثابت انتخاب نشده یا در کدینگ پیش‌فرض نیست")
			} else if t.MoenCode != nil && l.DefaultMoenCode != nil && *t.MoenCode != *l.DefaultMoenCode {
				add(l, "تفصیلی ثابت %s وابسته به معین %s است، نه معین این ردیف", t.Code, *t.MoenCode)
			}
		}
	}
	if len(lines) > 0 && (!hasDebit || !hasCredit) {
		add(nil, "قالب باید دست‌کم یک ردیف بدهکار و یک ردیف بستانکار داشته باشد")
	}
	return issues, nil
}

// Activate — فقط قالب معتبر فعال می‌شود
func (a *Admin) Activate(ctx context.Context, adminID, docID uuid.UUID) ([]ValidationIssue, error) {
	issues, err := a.Validate(ctx, docID)
	if err != nil {
		return nil, err
	}
	if len(issues) > 0 {
		return issues, apperror.New(pc.ErrTemplateIncomplete, "قالب کامل نیست و فعال نشد", 422)
	}
	d, err := a.repo.GetDocumentType(ctx, docID)
	if err != nil {
		return nil, err
	}
	if err := a.repo.SetDocumentTypeStatus(ctx, docID, domain.PostingStatusActive); err != nil {
		return nil, err
	}
	a.eng.InvalidateTemplate(d.Code)
	a.repo.LogAdmin(ctx, adminID, "posting_document_type", docID, "activate", map[string]any{"code": d.Code})
	return nil, nil
}

func (a *Admin) Deactivate(ctx context.Context, adminID, docID uuid.UUID) error {
	d, err := a.repo.GetDocumentType(ctx, docID)
	if err != nil {
		return err
	}
	if err := a.repo.SetDocumentTypeStatus(ctx, docID, domain.PostingStatusInactive); err != nil {
		return err
	}
	a.eng.InvalidateTemplate(d.Code)
	a.repo.LogAdmin(ctx, adminID, "posting_document_type", docID, "deactivate", map[string]any{"code": d.Code})
	return nil
}

func (a *Admin) DefaultChart(ctx context.Context) ([]*domain.DefaultChartAccount, []*domain.DefaultChartTafsili, error) {
	return a.repo.ListDefaultChart(ctx)
}

// ExportConfig — خروجی تعریف‌ها برای تبدیل به داده‌ی پایه‌ی سیستم
func (a *Admin) ExportConfig(ctx context.Context) ([]byte, error) { return a.repo.ExportConfig(ctx) }

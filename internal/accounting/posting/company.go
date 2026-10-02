package posting

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
)

// ════════════════════════════════════════════════════════════════════
// Company — تنظیم حساب قالب‌ها برای یک شرکت
//
// مدیر شرکت فقط نگاشت حساب شرکت خودش را تغییر می‌دهد: نه ردیف، نه طرف،
// نه قرارداد. فقط تفاوت با پیش‌فرض ذخیره می‌شود؛ «بازگشت به پیش‌فرض»
// رکورد override را حذف می‌کند.
// ════════════════════════════════════════════════════════════════════

type Company struct {
	repo  domain.PostingRepository
	eng   *Engine
	audit domain.AuditLogRepository
}

func NewCompany(repo domain.PostingRepository, eng *Engine, audit domain.AuditLogRepository) *Company {
	return &Company{repo: repo, eng: eng, audit: audit}
}

// EffectiveLine — یک ردیف قالب فعال از دید شرکت
type EffectiveLine struct {
	DocumentTypeID    uuid.UUID           `json:"document_type_id"`
	DocumentTypeCode  string              `json:"document_type_code"`
	DocumentTypeTitle string              `json:"document_type_title"`
	LineID            uuid.UUID           `json:"line_id"`
	LineTitle         string              `json:"line_title"`
	Sequence          int                 `json:"sequence"`
	PostingSide       domain.PostingSide  `json:"posting_side"`
	AmountKey         string              `json:"amount_key"`
	DetailSource      domain.DetailSource `json:"detail_source"`
	DetailKey         string              `json:"detail_key,omitempty"`
	// پیش‌فرض سراسری
	DefaultMoenCode    string `json:"default_moen_code"`
	DefaultMoenName    string `json:"default_moen_name"`
	DefaultKolCode     string `json:"default_kol_code"`
	DefaultKolName     string `json:"default_kol_name"`
	DefaultTafsiliCode string `json:"default_tafsili_code,omitempty"`
	DefaultTafsiliName string `json:"default_tafsili_name,omitempty"`
	// مؤثر برای این شرکت
	EffectiveMoenID    *uuid.UUID `json:"effective_moen_id"`
	EffectiveMoenCode  string     `json:"effective_moen_code"`
	EffectiveMoenName  string     `json:"effective_moen_name"`
	EffectiveTafsiliID *uuid.UUID `json:"effective_tafsili_id,omitempty"`
	Overridden         bool       `json:"overridden"`
	// Missing — پیش‌فرض در کدینگ این شرکت نیست و override هم ندارد؛ ثبت شکست می‌خورد
	Missing bool `json:"missing"`
}

// ListEffective — همه‌ی ردیف‌های قالب‌های فعال با حساب مؤثر این شرکت
func (c *Company) ListEffective(ctx context.Context, tenantID uuid.UUID) ([]*EffectiveLine, error) {
	docs, err := c.repo.ListDocumentTypes(ctx)
	if err != nil {
		return nil, err
	}
	out := []*EffectiveLine{}
	for _, d := range docs {
		if d.Status != domain.PostingStatusActive {
			continue
		}
		lines, err := c.repo.ListTemplateLines(ctx, d.ID, false)
		if err != nil {
			return nil, err
		}
		mapping, err := c.repo.LoadCompanyMapping(ctx, tenantID, d.ID)
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			e := &EffectiveLine{
				DocumentTypeID: d.ID, DocumentTypeCode: d.Code, DocumentTypeTitle: d.Title,
				LineID: l.ID, LineTitle: l.Title, Sequence: l.Sequence, PostingSide: l.PostingSide, AmountKey: l.AmountKey,
				DetailSource: l.DetailSource, DetailKey: l.DetailKey,
				DefaultMoenName: l.DefaultMoenName, DefaultKolCode: l.DefaultKolCode, DefaultKolName: l.DefaultKolName,
				DefaultTafsiliCode: l.DefaultTafsiliCode, DefaultTafsiliName: l.DefaultTafsiliName,
			}
			if l.DefaultMoenCode != nil {
				e.DefaultMoenCode = *l.DefaultMoenCode
			}
			if m := mapping[l.ID]; m != nil {
				e.EffectiveMoenID, e.EffectiveMoenCode, e.EffectiveMoenName = m.MoenID, m.MoenCode, m.MoenName
				e.EffectiveTafsiliID, e.Overridden = m.TafsiliID, m.Overridden
			}
			e.Missing = e.EffectiveMoenID == nil || (l.DetailSource == domain.DetailSourceFixed && e.EffectiveTafsiliID == nil)
			out = append(out, e)
		}
	}
	return out, nil
}

// SetOverride — حساب این شرکت برای یک ردیف قالب. معین و تفصیلی در سرور
// بررسی می‌شوند: متعلق به همین شرکت، فعال، قابل ثبت، و تفصیلی مجاز روی معین.
func (c *Company) SetOverride(ctx context.Context, tenantID, userID, lineID, moenID uuid.UUID, tafsiliID *uuid.UUID) error {
	line, err := c.repo.GetTemplateLine(ctx, lineID)
	if err != nil {
		return err
	}
	if !line.IsActive {
		return badRequest("TEMPLATE_LINE_INACTIVE", "این ردیف قالب غیرفعال است")
	}
	if line.DetailSource != domain.DetailSourceFixed {
		tafsiliID = nil // تفصیلی فقط برای ردیف با تفصیلی ثابت قابل تنظیم است
	} else if tafsiliID == nil {
		return badRequest("DETAIL_REQUIRED", "این ردیف تفصیلی ثابت دارد؛ تفصیلی را هم انتخاب کنید")
	}
	taf := []uuid.UUID{}
	if tafsiliID != nil {
		taf = append(taf, *tafsiliID)
	}
	accounts, tafsilis, err := c.repo.LoadAccountsAndTafsilis(ctx, nil, tenantID, []uuid.UUID{moenID}, taf)
	if err != nil {
		return err
	}
	a := accounts[moenID]
	switch {
	case a == nil:
		return badRequest("ACCOUNT_NOT_FOUND", "حساب انتخاب‌شده متعلق به این شرکت نیست")
	case !a.IsActive:
		return badRequest("ACCOUNT_INACTIVE", "حساب انتخاب‌شده غیرفعال است")
	case !a.IsPostable:
		return badRequest("ACCOUNT_NOT_POSTABLE", "فقط معین قابل ثبت است")
	}
	if tafsiliID != nil {
		t := tafsilis[*tafsiliID]
		if t == nil || !t.IsActive {
			return badRequest("INVALID_DETAIL_ACCOUNT", "تفصیلی انتخاب‌شده متعلق به این شرکت نیست یا غیرفعال است")
		}
		ok := t.TypeID == domain.TafsiliTypeDependent && t.MoenID != nil && *t.MoenID == moenID
		for _, typ := range a.TafsiliTypes {
			ok = ok || typ == t.TypeID
		}
		if !ok {
			return badRequest("INVALID_DETAIL_ACCOUNT", "این تفصیلی روی معین انتخاب‌شده مجاز نیست")
		}
	}
	if err := c.repo.UpsertOverride(ctx, &domain.CompanyPostingOverride{
		TenantID: tenantID, TemplateLineID: lineID, MoenID: moenID, TafsiliID: tafsiliID, UpdatedBy: &userID,
	}); err != nil {
		return err
	}
	c.eng.InvalidateCompany(tenantID)
	_ = c.audit.Log(ctx, &domain.AuditLogEntry{TenantID: tenantID, EntityType: "posting_override", EntityID: lineID,
		Action: "override", UserID: userID, After: map[string]any{"moen": a.Code, "line": line.Title}})
	return nil
}

// ResetOverride — بازگشت به پیش‌فرض سراسری
func (c *Company) ResetOverride(ctx context.Context, tenantID, userID, lineID uuid.UUID) error {
	if err := c.repo.DeleteOverride(ctx, tenantID, lineID); err != nil {
		return err
	}
	c.eng.InvalidateCompany(tenantID)
	_ = c.audit.Log(ctx, &domain.AuditLogEntry{TenantID: tenantID, EntityType: "posting_override", EntityID: lineID,
		Action: "reset", UserID: userID})
	return nil
}

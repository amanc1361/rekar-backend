package posting

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// Compiled — قالب آماده‌ی اجرا: نوع سند، قرارداد به تفکیک نوع فیلد، و
// ردیف‌های فعال. در کش نگه داشته می‌شود؛ در مسیر ثبت هیچ کوئری قالب نیست.
type Compiled struct {
	DocType *domain.PostingDocumentType
	// AmountFields/DetailFields — کلید → اجباری بودن
	AmountFields map[string]bool
	DetailFields map[string]bool
	Lines        []*domain.PostingTemplateLine
}

func compile(d *domain.PostingDocumentType, contract []*domain.PostingContractField, lines []*domain.PostingTemplateLine) *Compiled {
	c := &Compiled{DocType: d, AmountFields: map[string]bool{}, DetailFields: map[string]bool{}, Lines: lines}
	for _, f := range contract {
		if f.FieldType == domain.PostingFieldAmount {
			c.AmountFields[f.FieldKey] = f.IsRequired
		} else {
			c.DetailFields[f.FieldKey] = f.IsRequired
		}
	}
	return c
}

func postingErr(code, msg string) *apperror.AppError { return apperror.New(code, msg, 422) }

// proposedLine — ردیف ساخته‌شده در حافظه، پیش از اعتبارسنجی حساب و ذخیره
type proposedLine struct {
	line      *domain.PostingTemplateLine
	moenID    uuid.UUID
	moenCode  string
	moenName  string
	tafsiliID *uuid.UUID
	debit     decimal.Decimal
	credit    decimal.Decimal
	desc      string
}

// validateRequest — قرارداد: کلید ناشناخته رد، مبلغ منفی رد، اجباریِ
// ارسال‌نشده رد. «صفرِ صریح» قرارداد را برآورده می‌کند.
func validateRequest(c *Compiled, req *pc.Request) error {
	if req.DocumentDate.IsZero() {
		return postingErr(pc.ErrInvalidSource, "تاریخ سند الزامی است")
	}
	for k, v := range req.Amounts {
		if _, ok := c.AmountFields[k]; !ok {
			return postingErr(pc.ErrUnknownPostingField, fmt.Sprintf("مبلغ «%s» در قرارداد «%s» نیست", k, c.DocType.Code))
		}
		if v.IsNegative() {
			return postingErr(pc.ErrInvalidPostingAmount, fmt.Sprintf("مبلغ «%s» منفی است؛ مبالغ همیشه مثبت‌اند و جهت را قالب تعیین می‌کند", k))
		}
	}
	for k := range req.Details {
		if _, ok := c.DetailFields[k]; !ok {
			return postingErr(pc.ErrUnknownPostingField, fmt.Sprintf("تفصیلی «%s» در قرارداد «%s» نیست", k, c.DocType.Code))
		}
	}
	for k, parts := range req.Splits {
		if _, ok := c.AmountFields[k]; !ok {
			return postingErr(pc.ErrUnknownPostingField, fmt.Sprintf("مبلغ «%s» در قرارداد «%s» نیست", k, c.DocType.Code))
		}
		if _, dup := req.Amounts[k]; dup {
			return postingErr(pc.ErrInvalidPostingAmount, fmt.Sprintf("مبلغ «%s» هم یکجا و هم به‌صورت اجزا آمده است", k))
		}
		for _, p := range parts {
			if p.Amount.IsNegative() {
				return postingErr(pc.ErrInvalidPostingAmount, fmt.Sprintf("جزء مبلغ «%s» منفی است", k))
			}
			for dk := range p.Details {
				if _, ok := c.DetailFields[dk]; !ok {
					return postingErr(pc.ErrUnknownPostingField, fmt.Sprintf("تفصیلی «%s» در قرارداد «%s» نیست", dk, c.DocType.Code))
				}
			}
		}
	}
	for k, required := range c.AmountFields {
		_, split := req.Splits[k]
		if _, sent := req.Amounts[k]; required && !sent && !split {
			return postingErr(pc.ErrRequiredAmountMissing, fmt.Sprintf("مبلغ الزامی «%s» ارسال نشده است", k))
		}
	}
	for k, required := range c.DetailFields {
		if id, sent := req.Details[k]; required && (!sent || id == uuid.Nil) {
			return postingErr(pc.ErrRequiredDetailMissing, fmt.Sprintf("تفصیلی الزامی «%s» ارسال نشده است", k))
		}
	}
	return nil
}

// build — ساخت سند پیشنهادی در حافظه از قالب، نگاشت حساب شرکت و درخواست.
// بدون دیتابیس؛ قلب منطق حسابداری موتور و مستقیماً قابل آزمون.
//
// قانون ثابت: ردیفی که مبلغش صفر است (یا مبلغ اختیاری‌اش ارسال نشده) ساخته
// نمی‌شود. قابل تنظیم نیست.
func build(c *Compiled, mapping map[uuid.UUID]*domain.ResolvedLineAccount, req *pc.Request) ([]*proposedLine, decimal.Decimal, decimal.Decimal, error) {
	if err := validateRequest(c, req); err != nil {
		return nil, decimal.Zero, decimal.Zero, err
	}
	var out []*proposedLine
	td, tc := decimal.Zero, decimal.Zero
	for _, l := range c.Lines {
		// اجزای ردیف: یک جزء با مبلغ یکجا، یا اجزای تقسیم‌شده با تفصیلی خودشان
		parts := req.Splits[l.AmountKey]
		if parts == nil {
			amount, ok := req.Amounts[l.AmountKey]
			if !ok {
				continue
			}
			parts = []pc.Split{{Amount: amount}}
		}
		for _, part := range parts {
			if part.Amount.IsZero() {
				continue
			}
			p, err := buildLine(c, mapping, req, l, part)
			if err != nil {
				return nil, td, tc, err
			}
			if l.PostingSide == domain.PostingDebit {
				td = td.Add(part.Amount)
			} else {
				tc = tc.Add(part.Amount)
			}
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil, td, tc, postingErr(pc.ErrEmptyVoucher, "همه‌ی مبالغ صفرند؛ سند خالی ثبت نمی‌شود")
	}
	if !td.Equal(tc) {
		return nil, td, tc, postingErr(pc.ErrUnbalancedVoucher,
			fmt.Sprintf("سند تراز نیست: بدهکار %s، بستانکار %s", td.StringFixed(0), tc.StringFixed(0)))
	}
	return out, td, tc, nil
}

// buildLine — یک ردیف سند از ردیف قالب و یک جزء مبلغ (تفصیلی جزء بر تفصیلی درخواست مقدم است)
func buildLine(c *Compiled, mapping map[uuid.UUID]*domain.ResolvedLineAccount, req *pc.Request, l *domain.PostingTemplateLine, part pc.Split) (*proposedLine, error) {
	m := mapping[l.ID]
	if m == nil || m.MoenID == nil {
		return nil, postingErr(pc.ErrAccountMappingNotFound,
			fmt.Sprintf("سرفصل حسابداری «%s» برای این عملیات تنظیم نشده است", l.Title))
	}
	p := &proposedLine{line: l, moenID: *m.MoenID, moenCode: m.MoenCode, moenName: m.MoenName}
	switch l.DetailSource {
	case domain.DetailSourceFixed:
		if m.TafsiliID == nil {
			return nil, postingErr(pc.ErrAccountMappingNotFound,
				fmt.Sprintf("تفصیلی ثابت ردیف «%s» در کدینگ این شرکت پیدا نشد", l.Title))
		}
		p.tafsiliID = m.TafsiliID
	case domain.DetailSourceFromRequest:
		id, ok := part.Details[l.DetailKey]
		if !ok {
			id, ok = req.Details[l.DetailKey]
		}
		if ok && id != uuid.Nil {
			p.tafsiliID = &id
		}
	}
	if l.PostingSide == domain.PostingDebit {
		p.debit = part.Amount
	} else {
		p.credit = part.Amount
	}
	tpl := l.DescriptionTemplate
	if tpl == "" {
		tpl = c.DocType.DescriptionTemplate
	}
	p.desc = renderDescription(tpl, c.DocType, l, req)
	return p, nil
}

// validateAccounts — هر حساب و تفصیلی نهایی: موجود در همین شرکت، فعال،
// قابل ثبت، و تفصیلی مجاز روی همان معین. اگر معین نوع تفصیلی دارد،
// تفصیلی‌ای از همان انواع الزامی است (همان قاعده‌ی اسناد دستی).
func validateAccounts(lines []*proposedLine, accounts map[uuid.UUID]*domain.PostingAccountInfo, tafsilis map[uuid.UUID]*domain.PostingTafsiliInfo) error {
	for _, p := range lines {
		a := accounts[p.moenID]
		switch {
		case a == nil:
			return postingErr(pc.ErrAccountNotFound, fmt.Sprintf("سرفصل ردیف «%s» در این شرکت وجود ندارد", p.line.Title))
		case !a.IsActive:
			return postingErr(pc.ErrAccountInactive, fmt.Sprintf("سرفصل %s %s غیرفعال است", a.Code, a.Name))
		case !a.IsPostable:
			return postingErr(pc.ErrAccountNotPostable, fmt.Sprintf("سرفصل %s %s قابل ثبت نیست (فقط معین قابل ثبت است)", a.Code, a.Name))
		}
		p.moenCode, p.moenName = a.Code, a.Name
		hasTypedDetail := false
		if p.tafsiliID != nil {
			t := tafsilis[*p.tafsiliID]
			if t == nil || !t.IsActive {
				return postingErr(pc.ErrInvalidDetail, fmt.Sprintf("تفصیلی ردیف «%s» وجود ندارد، غیرفعال است یا متعلق به این شرکت نیست", p.line.Title))
			}
			allowed := t.TypeID == domain.TafsiliTypeDependent && t.MoenID != nil && *t.MoenID == a.ID
			for _, typ := range a.TafsiliTypes {
				if typ == t.TypeID {
					allowed, hasTypedDetail = true, true
				}
			}
			if !allowed {
				return postingErr(pc.ErrInvalidDetail, fmt.Sprintf("تفصیلی %s روی سرفصل %s %s مجاز نیست", t.Code, a.Code, a.Name))
			}
		}
		if len(a.TafsiliTypes) > 0 && !hasTypedDetail {
			return postingErr(pc.ErrDetailRequiredForAccount,
				fmt.Sprintf("سرفصل %s %s تفصیلی دارد؛ ردیف «%s» باید تفصیلی مجاز داشته باشد", a.Code, a.Name, p.line.Title))
		}
	}
	return nil
}

// ── شرح سند ────────────────────────────────────────────────────────
//
// جایگزینی ساده و امن: فقط نشانگرهای شناخته‌شده. بدون eval، اسکریپت یا
// مفسر عبارت. نشانگر ناشناخته خالی می‌شود.
//
//	{Title} {DocumentNumber} {ExtraDescription} {LineTitle} {Meta:key}

var placeholderRe = regexp.MustCompile(`\{([A-Za-z]+)(?::([A-Za-z0-9_]{1,40}))?\}`)
var spacesRe = regexp.MustCompile(`\s{2,}`)

func renderDescription(tpl string, d *domain.PostingDocumentType, l *domain.PostingTemplateLine, req *pc.Request) string {
	if tpl == "" {
		tpl = "{Title} {DocumentNumber} {ExtraDescription}"
	}
	out := placeholderRe.ReplaceAllStringFunc(tpl, func(m string) string {
		g := placeholderRe.FindStringSubmatch(m)
		switch g[1] {
		case "Title":
			return d.Title
		case "DocumentNumber":
			return req.SourceDocumentNumber
		case "ExtraDescription":
			return req.ExtraDescription
		case "LineTitle":
			return l.Title
		case "Meta":
			return req.Metadata[g[2]]
		}
		return ""
	})
	out = strings.TrimSpace(spacesRe.ReplaceAllString(out, " "))
	if len([]rune(out)) > 500 {
		out = string([]rune(out)[:500])
	}
	return out
}

package posting

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

// قالب نمونه‌ی «فاکتور فروش»:
//
//	بدهکاران (TOTAL_RECEIVABLE، بدهکار، تفصیلی CUSTOMER از درخواست)
//	فروش      (NET_SALES، بستانکار، بدون تفصیلی)
//	ارزش افزوده (VAT_AMOUNT، بستانکار، تفصیلی ثابت)
type fixture struct {
	c                            *Compiled
	mapping                      map[uuid.UUID]*domain.ResolvedLineAccount
	recv, sales, vat             *domain.PostingTemplateLine
	recvMoen, salesMoen, vatMoen uuid.UUID
	vatTafsili, customer         uuid.UUID
}

func newFixture() *fixture {
	f := &fixture{recvMoen: uuid.New(), salesMoen: uuid.New(), vatMoen: uuid.New(), vatTafsili: uuid.New(), customer: uuid.New()}
	doc := &domain.PostingDocumentType{ID: uuid.New(), Code: "SALE_INVOICE", Title: "فاکتور فروش",
		DescriptionTemplate: "بابت {Title} شماره {DocumentNumber} {ExtraDescription}", Status: domain.PostingStatusActive, Revision: 1}
	f.recv = &domain.PostingTemplateLine{ID: uuid.New(), Sequence: 1, Title: "بدهکاران", AmountKey: "TOTAL_RECEIVABLE",
		PostingSide: domain.PostingDebit, DetailSource: domain.DetailSourceFromRequest, DetailKey: "CUSTOMER"}
	f.sales = &domain.PostingTemplateLine{ID: uuid.New(), Sequence: 2, Title: "فروش", AmountKey: "NET_SALES",
		PostingSide: domain.PostingCredit, DetailSource: domain.DetailSourceNone}
	f.vat = &domain.PostingTemplateLine{ID: uuid.New(), Sequence: 3, Title: "ارزش افزوده", AmountKey: "VAT_AMOUNT",
		PostingSide: domain.PostingCredit, DetailSource: domain.DetailSourceFixed}
	contract := []*domain.PostingContractField{
		{FieldKey: "TOTAL_RECEIVABLE", FieldType: domain.PostingFieldAmount, IsRequired: true},
		{FieldKey: "NET_SALES", FieldType: domain.PostingFieldAmount, IsRequired: true},
		{FieldKey: "VAT_AMOUNT", FieldType: domain.PostingFieldAmount, IsRequired: true},
		{FieldKey: "CUSTOMER", FieldType: domain.PostingFieldDetail, IsRequired: true},
	}
	f.c = compile(doc, contract, []*domain.PostingTemplateLine{f.recv, f.sales, f.vat})
	f.mapping = map[uuid.UUID]*domain.ResolvedLineAccount{
		f.recv.ID:  {TemplateLineID: f.recv.ID, MoenID: &f.recvMoen, MoenCode: "10301"},
		f.sales.ID: {TemplateLineID: f.sales.ID, MoenID: &f.salesMoen, MoenCode: "60101"},
		f.vat.ID:   {TemplateLineID: f.vat.ID, MoenID: &f.vatMoen, MoenCode: "30206", TafsiliID: &f.vatTafsili},
	}
	return f
}

func (f *fixture) request(total, net, vat int64) *pc.Request {
	return &pc.Request{
		DocumentTypeCode: "SALE_INVOICE", DocumentDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		SourceModule: "sales", SourceDocumentType: "SALE_INVOICE", SourceDocumentID: "inv-1", SourceDocumentNumber: "INV-193",
		Amounts: map[string]decimal.Decimal{"TOTAL_RECEIVABLE": decimal.NewFromInt(total), "NET_SALES": decimal.NewFromInt(net), "VAT_AMOUNT": decimal.NewFromInt(vat)},
		Details: map[string]uuid.UUID{"CUSTOMER": f.customer},
	}
}

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

func TestBuild_DebitCreditAndDetails(t *testing.T) {
	f := newFixture()
	lines, td, tc, err := build(f.c, f.mapping, f.request(1090, 1000, 90))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 || !td.Equal(decimal.NewFromInt(1090)) || !tc.Equal(td) {
		t.Fatalf("ردیف‌ها=%d بدهکار=%s بستانکار=%s", len(lines), td, tc)
	}
	if !lines[0].debit.Equal(decimal.NewFromInt(1090)) || !lines[0].credit.IsZero() {
		t.Error("ردیف بدهکاران باید بدهکار باشد")
	}
	if !lines[1].credit.Equal(decimal.NewFromInt(1000)) || !lines[1].debit.IsZero() {
		t.Error("ردیف فروش باید بستانکار باشد")
	}
	if lines[0].tafsiliID == nil || *lines[0].tafsiliID != f.customer {
		t.Error("تفصیلی از درخواست resolve نشد")
	}
	if lines[2].tafsiliID == nil || *lines[2].tafsiliID != f.vatTafsili {
		t.Error("تفصیلی ثابت resolve نشد")
	}
	if lines[1].tafsiliID != nil {
		t.Error("ردیف بدون تفصیلی نباید تفصیلی بگیرد")
	}
	if lines[0].desc != "بابت فاکتور فروش شماره INV-193" {
		t.Errorf("شرح: %q", lines[0].desc)
	}
}

func TestBuild_ExplicitZeroOmitsLine(t *testing.T) {
	f := newFixture()
	lines, _, _, err := build(f.c, f.mapping, f.request(1000, 1000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("ردیف ارزش افزوده با مبلغ صفر نباید ساخته شود: %d ردیف", len(lines))
	}
}

func TestBuild_MissingVsZero(t *testing.T) {
	f := newFixture()
	req := f.request(1000, 1000, 0)
	delete(req.Amounts, "VAT_AMOUNT")
	if _, _, _, err := build(f.c, f.mapping, req); code(err) != pc.ErrRequiredAmountMissing {
		t.Errorf("مبلغ الزامیِ ارسال‌نشده: %v", err)
	}
}

func TestBuild_Rejections(t *testing.T) {
	cases := []struct {
		name string
		mut  func(f *fixture, r *pc.Request)
		want string
	}{
		{"مبلغ منفی", func(f *fixture, r *pc.Request) { r.Amounts["VAT_AMOUNT"] = decimal.NewFromInt(-1) }, pc.ErrInvalidPostingAmount},
		{"فیلد ناشناخته", func(f *fixture, r *pc.Request) { r.Amounts["DISCOUNT"] = decimal.NewFromInt(1) }, pc.ErrUnknownPostingField},
		{"تفصیلی الزامی ارسال‌نشده", func(f *fixture, r *pc.Request) { delete(r.Details, "CUSTOMER") }, pc.ErrRequiredDetailMissing},
		{"تفصیلی خالی", func(f *fixture, r *pc.Request) { r.Details["CUSTOMER"] = uuid.Nil }, pc.ErrRequiredDetailMissing},
		{"ناتراز", func(f *fixture, r *pc.Request) { r.Amounts["NET_SALES"] = decimal.NewFromInt(999) }, pc.ErrUnbalancedVoucher},
		{"همه صفر", func(f *fixture, r *pc.Request) {
			for k := range r.Amounts {
				r.Amounts[k] = decimal.Zero
			}
		}, pc.ErrEmptyVoucher},
		{"بدون نگاشت حساب", func(f *fixture, r *pc.Request) { f.mapping[f.sales.ID].MoenID = nil }, pc.ErrAccountMappingNotFound},
		{"تفصیلی ثابت در شرکت نیست", func(f *fixture, r *pc.Request) { f.mapping[f.vat.ID].TafsiliID = nil }, pc.ErrAccountMappingNotFound},
		{"بدون تاریخ", func(f *fixture, r *pc.Request) { r.DocumentDate = time.Time{} }, pc.ErrInvalidSource},
	}
	for _, tc := range cases {
		f := newFixture()
		r := f.request(1090, 1000, 90)
		tc.mut(f, r)
		if _, _, _, err := build(f.c, f.mapping, r); code(err) != tc.want {
			t.Errorf("%s: انتظار %s، دریافت %v", tc.name, tc.want, err)
		}
	}
}

func TestValidateAccounts(t *testing.T) {
	f := newFixture()
	base := func() (map[uuid.UUID]*domain.PostingAccountInfo, map[uuid.UUID]*domain.PostingTafsiliInfo) {
		return map[uuid.UUID]*domain.PostingAccountInfo{
				f.recvMoen:  {ID: f.recvMoen, Code: "10301", IsActive: true, IsPostable: true, TafsiliTypes: []int16{11, 12}},
				f.salesMoen: {ID: f.salesMoen, Code: "60101", IsActive: true, IsPostable: true},
				f.vatMoen:   {ID: f.vatMoen, Code: "30206", IsActive: true, IsPostable: true},
			}, map[uuid.UUID]*domain.PostingTafsiliInfo{
				f.customer:   {ID: f.customer, TypeID: 11, IsActive: true},
				f.vatTafsili: {ID: f.vatTafsili, TypeID: 0, MoenID: &f.vatMoen, IsActive: true},
			}
	}
	cases := []struct {
		name string
		mut  func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo)
		want string
	}{
		{"همه معتبر", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {}, ""},
		{"معین در شرکت نیست", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			delete(a, f.salesMoen)
		}, pc.ErrAccountNotFound},
		{"معین غیرفعال", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			a[f.salesMoen].IsActive = false
		}, pc.ErrAccountInactive},
		{"غیرقابل ثبت", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			a[f.salesMoen].IsPostable = false
		}, pc.ErrAccountNotPostable},
		{"تفصیلی شرکت دیگر", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			delete(t, f.customer)
		}, pc.ErrInvalidDetail},
		{"تفصیلی غیرفعال", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			t[f.customer].IsActive = false
		}, pc.ErrInvalidDetail},
		{"نوع تفصیلی نامجاز روی معین", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			t[f.customer].TypeID = 21
		}, pc.ErrInvalidDetail},
		{"تفصیلی وابسته‌ی معین دیگر", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			t[f.vatTafsili].MoenID = &f.recvMoen
		}, pc.ErrInvalidDetail},
		{"معین نوع‌دار بدون تفصیلی", func(a map[uuid.UUID]*domain.PostingAccountInfo, t map[uuid.UUID]*domain.PostingTafsiliInfo) {
			a[f.salesMoen].TafsiliTypes = []int16{31}
		}, pc.ErrDetailRequiredForAccount},
	}
	for _, tc := range cases {
		lines, _, _, err := build(f.c, f.mapping, f.request(1090, 1000, 90))
		if err != nil {
			t.Fatal(err)
		}
		a, tf := base()
		tc.mut(a, tf)
		if got := code(validateAccounts(lines, a, tf)); got != tc.want {
			t.Errorf("%s: انتظار %q، دریافت %q", tc.name, tc.want, got)
		}
	}
}

func TestRenderDescription_Safe(t *testing.T) {
	d := &domain.PostingDocumentType{Title: "فاکتور فروش"}
	req := &pc.Request{SourceDocumentNumber: "INV-1", Metadata: map[string]string{"branch": "مرکزی"}}
	got := renderDescription("{Title} {DocumentNumber} شعبه {Meta:branch} {Unknown} {Meta:missing} ${7*7} {{Title}}", d, &domain.PostingTemplateLine{}, req)
	if strings.Contains(got, "49") || strings.Contains(got, "Unknown") {
		t.Errorf("نشانگر ناشناخته یا عبارت نباید اجرا یا نمایش داده شود: %q", got)
	}
	if !strings.HasPrefix(got, "فاکتور فروش INV-1 شعبه مرکزی") {
		t.Errorf("شرح: %q", got)
	}
}

func TestCache_CompanyIsolationAndRevision(t *testing.T) {
	c := newCache(time.Minute)
	a, b, doc := uuid.New(), uuid.New(), uuid.New()
	c.putMapping(a, doc, 1, map[uuid.UUID]*domain.ResolvedLineAccount{})
	c.putMapping(b, doc, 1, map[uuid.UUID]*domain.ResolvedLineAccount{})
	c.dropCompany(a)
	if c.getMapping(a, doc, 1) != nil {
		t.Error("نگاشت شرکت A باید باطل شود")
	}
	if c.getMapping(b, doc, 1) == nil {
		t.Error("تغییر override شرکت A نباید نگاشت شرکت B را باطل کند")
	}
	if c.getMapping(b, doc, 2) != nil {
		t.Error("تغییر revision قالب باید نگاشت همه‌ی شرکت‌ها را کهنه کند")
	}
}

// اجزای یک مبلغ با تفصیلی جدا: هر جزء یک ردیف؛ جزء صفر بی‌ردیف؛ سند تراز
func TestBuild_Splits(t *testing.T) {
	f := newFixture()
	other := uuid.New()
	req := f.request(0, 1000, 100)
	delete(req.Amounts, "TOTAL_RECEIVABLE")
	req.Splits = map[string][]pc.Split{"TOTAL_RECEIVABLE": {
		{Amount: decimal.NewFromInt(700)}, // تفصیلی درخواست (CUSTOMER)
		{Amount: decimal.NewFromInt(400), Details: map[string]uuid.UUID{"CUSTOMER": other}}, // تفصیلی خود جزء
		{Amount: decimal.Zero, Details: map[string]uuid.UUID{"CUSTOMER": other}},            // صفر ← بی‌ردیف
	}}
	lines, td, tc, err := build(f.c, f.mapping, req)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 4 || !td.Equal(decimal.NewFromInt(1100)) || !tc.Equal(td) {
		t.Fatalf("ردیف‌ها=%d بدهکار=%s بستانکار=%s", len(lines), td, tc)
	}
	if *lines[0].tafsiliID != f.customer || !lines[0].debit.Equal(decimal.NewFromInt(700)) ||
		*lines[1].tafsiliID != other || !lines[1].debit.Equal(decimal.NewFromInt(400)) {
		t.Errorf("تفصیلی/مبلغ اجزا نادرست است")
	}
	// هم یکجا و هم جزء ← رد
	req.Amounts["TOTAL_RECEIVABLE"] = decimal.NewFromInt(1100)
	if _, _, _, err := build(f.c, f.mapping, req); code(err) != pc.ErrInvalidPostingAmount {
		t.Errorf("دوبار آمدن مبلغ: %v", code(err))
	}
	// اجزای نامتوازن ← رد
	delete(req.Amounts, "TOTAL_RECEIVABLE")
	req.Splits["TOTAL_RECEIVABLE"] = []pc.Split{{Amount: decimal.NewFromInt(100)}}
	if _, _, _, err := build(f.c, f.mapping, req); code(err) != pc.ErrUnbalancedVoucher {
		t.Errorf("اجزای نامتوازن: %v", code(err))
	}
}

package usecase

import (
	"context"
	"github.com/jackc/pgx/v5"
	"testing"

	"github.com/google/uuid"

	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

// fakeAccountRepo — ریپازیتوریِ درون‌حافظه‌ای که سطح (level) را دقیقاً مثل
// ریپازیتوریِ واقعی (parent.level+1) محاسبه می‌کند تا مسیرِ کاملِ ایمپورت را
// بدون دیتابیس تست کنیم. فقط Create/GetByCode استفاده می‌شوند؛ بقیه stub اند.
type fakeAccountRepo struct {
	byID   map[uuid.UUID]*domain.LedgerAccount
	byCode map[string]*domain.LedgerAccount
}

func newFakeAccountRepo() *fakeAccountRepo {
	return &fakeAccountRepo{
		byID:   map[uuid.UUID]*domain.LedgerAccount{},
		byCode: map[string]*domain.LedgerAccount{},
	}
}

func (r *fakeAccountRepo) Create(ctx context.Context, in *domain.CreateAccountInput) (*domain.LedgerAccount, error) {
	level := 0
	if in.ParentID != nil {
		p, ok := r.byID[*in.ParentID]
		if !ok {
			return nil, apperror.New("PARENT_NOT_FOUND", "parent not found", 400)
		}
		level = p.Level + 1
	}
	if _, dup := r.byCode[in.Code]; dup {
		return nil, apperror.New("ACCOUNT_CODE_DUPLICATE", "duplicate", 409)
	}
	a := &domain.LedgerAccount{
		ID:          uuid.New(),
		TenantID:    in.TenantID,
		ParentID:    in.ParentID,
		Code:        in.Code,
		Name:        in.Name,
		AccountType: in.AccountType,
		Nature:      in.Nature,
		Level:       level,
		IsPostable:  in.IsPostable,
		IsActive:    true,
	}
	r.byID[a.ID] = a
	r.byCode[a.Code] = a
	return a, nil
}

func (r *fakeAccountRepo) GetByCode(ctx context.Context, tenantID uuid.UUID, code string) (*domain.LedgerAccount, error) {
	if a, ok := r.byCode[code]; ok {
		return a, nil
	}
	return nil, apperror.New("ACCOUNT_NOT_FOUND", "not found", 404)
}

// ─── stubهای بی‌استفاده در مسیر ایمپورت سرفصل ───────────────────────
func (r *fakeAccountRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.LedgerAccount, error) {
	if a, ok := r.byID[id]; ok {
		return a, nil
	}
	return nil, apperror.New("ACCOUNT_NOT_FOUND", "not found", 404)
}
func (r *fakeAccountRepo) Update(ctx context.Context, tenantID, id uuid.UUID, in *domain.UpdateAccountInput) (*domain.LedgerAccount, error) {
	return nil, nil
}
func (r *fakeAccountRepo) Delete(ctx context.Context, tenantID, id uuid.UUID) error { return nil }
func (r *fakeAccountRepo) List(ctx context.Context, tenantID uuid.UUID, f domain.AccountFilter) ([]*domain.LedgerAccount, error) {
	return nil, nil
}
func (r *fakeAccountRepo) GetTree(ctx context.Context, tenantID uuid.UUID) ([]*domain.LedgerAccount, error) {
	return nil, nil
}
func (r *fakeAccountRepo) Search(ctx context.Context, tenantID uuid.UUID, q string, limit int) ([]*domain.LedgerAccount, error) {
	return nil, nil
}
func (r *fakeAccountRepo) HasChildren(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	return false, nil
}
func (r *fakeAccountRepo) HasJournalLines(ctx context.Context, tenantID, id uuid.UUID) (bool, error) {
	return false, nil
}
func (r *fakeAccountRepo) NextChildCode(ctx context.Context, tenantID uuid.UUID, parentID *uuid.UUID) (string, error) {
	return "", nil
}

// TestImportAccountsAuto_SepidarStyleEndToEnd مسیرِ کاملِ ایمپورت را برای یک
// فایلِ سبکِ سپیدار (شروع از «کل»، بدون گروه) تأیید می‌کند:
//   - گروهِ یک‌رقمیِ استاندارد ساخته می‌شود (حلِ «کل→گروه»)
//   - سطح‌ها درست‌اند: گروه۰ / کل۱ / معین۲ / تفصیلی۳ (بدون «قاطی»/تخت‌شدن)
//   - «قابل ثبت» = برگ (نه شماره‌ی سطح)
func TestImportAccountsAuto_SepidarStyleEndToEnd(t *testing.T) {
	repo := newFakeAccountRepo()
	uc := NewSepidarImportUseCase(repo, nil, nil, nil, nil, nil)
	tenantID := uuid.New()

	inputs := []AutoAccountInput{
		{Code: "11", Title: "دارایی‌های جاری"},     // کل
		{Code: "1101", Title: "موجودی نقد و بانک"}, // معین
		{Code: "110101", Title: "صندوق"},           // تفصیلی/برگ
		{Code: "110102", Title: "بانک ملت"},        // تفصیلی/برگ
	}

	res, err := uc.ImportAccountsAuto(context.Background(), tenantID, inputs, true, false)
	if err != nil {
		t.Fatalf("ImportAccountsAuto خطا داد: %v", err)
	}
	if res.Failed != 0 {
		t.Fatalf("ایمپورت باید بدون خطا باشد؛ Failed=%d errors=%+v", res.Failed, res.Errors)
	}
	// ۴ ورودی + ۱ گروهِ ساخته‌شده = ۵ حساب
	if res.Created != 5 {
		t.Fatalf("انتظار ۵ حساب ساخته‌شده (۴ + گروهِ خودکار)، شد %d", res.Created)
	}

	type exp struct {
		level    int
		postable bool
		parent   string // کدِ والد ("" = ریشه)
		name     string
	}
	want := map[string]exp{
		"1":      {level: 0, postable: false, parent: "", name: "دارایی‌ها"}, // گروهِ ساخته‌شده
		"11":     {level: 1, postable: false, parent: "1"},
		"1101":   {level: 2, postable: false, parent: "11"},
		"110101": {level: 3, postable: true, parent: "1101"},
		"110102": {level: 3, postable: true, parent: "1101"},
	}
	for code, w := range want {
		a, ok := repo.byCode[code]
		if !ok {
			t.Errorf("حساب %s ساخته نشد", code)
			continue
		}
		if a.Level != w.level {
			t.Errorf("حساب %s: level=%d، انتظار %d", code, a.Level, w.level)
		}
		if a.IsPostable != w.postable {
			t.Errorf("حساب %s: postable=%v، انتظار %v", code, a.IsPostable, w.postable)
		}
		parentCode := ""
		if a.ParentID != nil {
			parentCode = repo.byID[*a.ParentID].Code
		}
		if parentCode != w.parent {
			t.Errorf("حساب %s: والد=%q، انتظار %q", code, parentCode, w.parent)
		}
		if w.name != "" && a.Name != w.name {
			t.Errorf("حساب %s: نام=%q، انتظار %q", code, a.Name, w.name)
		}
	}

	// نوعِ حساب از رقمِ گروه (۱=دارایی) درست تشخیص داده شود
	if repo.byCode["110101"].AccountType != domain.AccountTypeAsset {
		t.Errorf("نوعِ «110101» باید asset باشد، شد %q", repo.byCode["110101"].AccountType)
	}
}

// TestImportAccountsAuto_NoFlatteningWithoutSynthesis حتی بدون گروه‌سازی، درخت
// باید درست نست شود (نه تخت). این همان باگِ «قاطی» بود.
func TestImportAccountsAuto_NoFlattening(t *testing.T) {
	repo := newFakeAccountRepo()
	uc := NewSepidarImportUseCase(repo, nil, nil, nil, nil, nil)
	tenantID := uuid.New()

	inputs := []AutoAccountInput{
		{Code: "1", Title: "دارایی‌ها"},
		{Code: "10", Title: "دارایی جاری"},
		{Code: "101", Title: "نقد"},
		{Code: "1011", Title: "صندوق"},
	}
	res, err := uc.ImportAccountsAuto(context.Background(), tenantID, inputs, false, false)
	if err != nil || res.Failed != 0 {
		t.Fatalf("ایمپورت شکست خورد: err=%v failed=%d", err, res.Failed)
	}
	levels := map[string]int{"1": 0, "10": 1, "101": 2, "1011": 3}
	for code, wl := range levels {
		a := repo.byCode[code]
		if a == nil {
			t.Fatalf("%s ساخته نشد", code)
		}
		if a.Level != wl {
			t.Errorf("%s: level=%d انتظار %d (نشانه‌ی تخت‌شدن اگر همه ۰ باشند)", code, a.Level, wl)
		}
	}
	if !repo.byCode["1011"].IsPostable || repo.byCode["101"].IsPostable {
		t.Errorf("فقط برگ (1011) باید postable باشد؛ 101 نباید")
	}
}

func (r *fakeAccountRepo) SeedDefaultChart(ctx context.Context, tenantID uuid.UUID) (int, error) {
	return 0, nil
}

func (r *fakeAccountRepo) CreateTx(ctx context.Context, _ pgx.Tx, in *domain.CreateAccountInput) (*domain.LedgerAccount, error) {
	return r.Create(ctx, in)
}

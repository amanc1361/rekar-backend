package moadian_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian/official"
	"github.com/shopspring/decimal"
)

// fakeGateway — فقط آزمون: شمارش ارسال‌ها؛ می‌تواند شکست بخورد
type fakeGateway struct {
	sends atomic.Int32
	fail  bool
}

type uncertainGateway struct{ sends atomic.Int32 }

func (*uncertainGateway) Status() string { return "آزمون نتیجه نامشخص" }
func (*uncertainGateway) Check(context.Context, *moadian.Credentials) (string, error) {
	return "ok", nil
}
func (g *uncertainGateway) Send(context.Context, *moadian.Credentials, *moadian.Submission) (*moadian.SendResult, error) {
	g.sends.Add(1)
	return nil, &official.DeliveryUncertainError{Err: errors.New("connection reset")}
}
func (*uncertainGateway) Inquire(context.Context, *moadian.Credentials, string) (*moadian.InquiryResult, error) {
	return nil, errors.New("reference not available")
}
func (*uncertainGateway) InquireUID(_ context.Context, _ *moadian.Credentials, uid string) (*moadian.InquiryResult, error) {
	return &moadian.InquiryResult{Reference: "RECOVERED-REF", UID: uid, Status: moadian.StatusAccepted, OfficialStatus: "SUCCESS"}, nil
}

func (*fakeGateway) Status() string                                              { return "آزمون" }
func (*fakeGateway) Check(context.Context, *moadian.Credentials) (string, error) { return "ok", nil }
func (g *fakeGateway) Send(_ context.Context, c *moadian.Credentials, s *moadian.Submission) (*moadian.SendResult, error) {
	g.sends.Add(1)
	if c == nil || c.PrivateKey == nil {
		return nil, errors.New("بدون کلید")
	}
	if g.fail {
		return nil, errors.New("سامانه در دسترس نیست")
	}
	return &moadian.SendResult{Reference: "REF-" + s.SourceNumber, OfficialStatus: "QUEUED"}, nil
}
func (*fakeGateway) Inquire(context.Context, *moadian.Credentials, string) (*moadian.InquiryResult, error) {
	return &moadian.InquiryResult{Status: moadian.StatusAccepted, OfficialStatus: "SUCCESS"}, nil
}

func code(err error) string {
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae.Code
	}
	if err != nil {
		return "OTHER:" + err.Error()
	}
	return ""
}

func setup(t *testing.T) (context.Context, *pgxpool.Pool, uuid.UUID, uuid.UUID) {
	dsn := os.Getenv("REKAR_TEST_DB")
	if dsn == "" {
		t.Skip("REKAR_TEST_DB تنظیم نشده")
	}
	t.Setenv("REKAR_ENCRYPTION_KEY", "test-encryption-key-0123456789abcdef0123456789")
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(db.Close)
	var user, tn uuid.UUID
	if err := db.QueryRow(ctx, `SELECT id FROM users LIMIT 1`).Scan(&user); errors.Is(err, pgx.ErrNoRows) {
		phone := "09" + strings.ReplaceAll(uuid.NewString(), "-", "")[:9]
		if err := db.QueryRow(ctx, `INSERT INTO users(phone,password_hash,full_name) VALUES($1,'test-only','کاربر آزمون') RETURNING id`, phone).Scan(&user); err != nil {
			t.Fatal(err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `INSERT INTO tenants (name, subdomain, owner_id) VALUES ('مالیات', $1, $2) RETURNING id`, "tx"+uuid.NewString()[:8], user).Scan(&tn); err != nil {
		t.Fatal(err)
	}
	return ctx, db, tn, user
}

func keyPEM(t *testing.T) string {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}

// enqueue — نامزد صف (همان مسیر قرارداد که فروش استفاده می‌کند)
func enqueue(t *testing.T, ctx context.Context, db *pgxpool.Pool, tn uuid.UUID, n string, nationalID string) (uuid.UUID, uuid.UUID) {
	src, item := uuid.New(), uuid.New()
	c := &contract.Candidate{SourceType: contract.SourceSaleInvoice, SourceID: src, SourceNumber: n, SourceDate: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), SettlementType: "cash",
		Party: contract.Party{Name: "خریدار " + n, LegalKind: "individual", NationalID: nationalID},
		Lines: []contract.Line{{LineType: "service", ItemID: item, Name: "خدمت", Unit: "مورد", Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(1000), Gross: decimal.NewFromInt(1000),
			Net: decimal.NewFromInt(1000), VATRate: decimal.NewFromInt(10), VATAmount: decimal.NewFromInt(100)}},
		VAT: decimal.NewFromInt(100), Final: decimal.NewFromInt(1100)}
	if err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error { return moadian.NewRegistry().Register(ctx, tx, tn, c) }); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	_ = db.QueryRow(ctx, `SELECT id FROM tax_submissions WHERE source_id = $1`, src).Scan(&id)
	return id, item
}

func TestSettingsSecurity(t *testing.T) {
	ctx, db, tn, user := setup(t)
	s := moadian.NewSettings(db, moadian.PendingGateway{})
	key := keyPEM(t)
	if _, err := s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "A1B2C3", EconomicCode: "14001234567", PrivateKeyPEM: "not a key"}); code(err) != "TAX_KEY_INVALID" {
		t.Errorf("کلید نامعتبر: %v", code(err))
	}
	v, err := s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "A1B2C3", EconomicCode: "14001234567", PrivateKeyPEM: key, IsActive: true})
	if err != nil || !v.KeyConfigured || len(v.KeyFingerprint) != 64 {
		t.Fatalf("ذخیره: %v %+v", code(err), v)
	}
	if v.APIVersion != moadian.APIVersionV1 {
		t.Fatalf("نسخه پیش‌فرض باید v1 باشد: %q", v.APIVersion)
	}
	if _, err := s.Save(ctx, tn, user, &moadian.SettingsInput{APIVersion: moadian.APIVersionV2, MemoryID: "A1B2C3", EconomicCode: "14001234567", IsActive: true}); code(err) != "TAX_CERT_REQUIRED" {
		t.Fatalf("فعال‌سازی v2 بدون گواهی باید رد شود: %v", err)
	}
	// کلید در پاسخ نیست و در دیتابیس متن ساده نیست
	out, _ := json.Marshal(v)
	body := strings.Split(strings.TrimSpace(key), "\n")[1]
	if strings.Contains(string(out), body) || strings.Contains(string(out), "PRIVATE KEY") {
		t.Error("کلید خصوصی نباید در پاسخ API باشد")
	}
	var stored string
	_ = db.QueryRow(ctx, `SELECT private_key_enc FROM tax_moadian_settings WHERE tenant_id = $1`, tn).Scan(&stored)
	if stored == "" || strings.Contains(stored, body) || strings.Contains(stored, "PRIVATE KEY") {
		t.Error("کلید خصوصی نباید متن ساده در دیتابیس باشد")
	}
	// rotation: کلید قبلی فقط برای decrypt، ذخیره‌ی بعدی با شناسه کلید جاری بازرمزنگاری می‌کند.
	t.Setenv("REKAR_ENCRYPTION_KEY", "rotated-test-encryption-key-0123456789abcdef")
	t.Setenv("REKAR_ENCRYPTION_KEY_ID", "moadian-next")
	t.Setenv("REKAR_ENCRYPTION_KEY_PREVIOUS", "current=test-encryption-key-0123456789abcdef0123456789")
	// ذخیره‌ی بعدی بدون کلید ← کلید قبلی می‌ماند
	if v2, _ := s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "A1B2C3", EconomicCode: "14001234567", IsActive: true}); !v2.KeyConfigured || v2.KeyFingerprint != v.KeyFingerprint {
		t.Error("کلید قبلی باید بماند")
	}
	_ = db.QueryRow(ctx, `SELECT private_key_enc FROM tax_moadian_settings WHERE tenant_id = $1`, tn).Scan(&stored)
	if !strings.HasPrefix(stored, "v2:moadian-next:") {
		t.Fatalf("کلید با نسخه جاری بازرمزنگاری نشد: %q", stored)
	}
	// تست ارتباط: پیکربندی محلی سالم؛ بخش رسمی صادقانه «انجام نشد»
	if r := s.Test(ctx, tn); !r.ConfigurationOK || r.OfficialOK || !strings.Contains(r.Official, "پیاده‌سازی") {
		t.Errorf("تست ارتباط: %+v", r)
	}
	// درگاه رسمی پیاده‌نشده: ارسال جعلی نیست
	q := moadian.NewQueue(db, moadian.PendingGateway{}, s)
	id, item := enqueue(t, ctx, db, tn, "1", "0012345678")
	_ = q.SetItemCode(ctx, tn, "service", item, "1234567890123")
	_ = q.SetUnitCode(ctx, tn, "مورد", "1627")
	res, err := q.SendSelected(ctx, tn, user, []uuid.UUID{id})
	if err != nil || res[0].Outcome != "failed" || res[0].Status != moadian.StatusSendError {
		t.Errorf("درگاه پیاده‌نشده باید خطای صریح بدهد: %v %+v", err, res)
	}
	// حذف صریح credential اتصال را غیرفعال می‌کند و رویداد ممیزی بدون secret ثبت می‌شود.
	v3, err := s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "A1B2C3", EconomicCode: "14001234567", RemovePrivateKey: true})
	if err != nil || v3.KeyConfigured || v3.IsActive {
		t.Fatalf("حذف کلید: %v %+v", err, v3)
	}
	audit, err := s.Audit(ctx, tn)
	if err != nil || len(audit) < 3 || !slices.Contains(audit[0].ChangedFields, "private_key_removed") {
		t.Fatalf("ممیزی تنظیمات: %v %+v", err, audit)
	}
}

func TestGeneratedKeyMaterialCanBeRestoredSecurely(t *testing.T) {
	ctx, db, tn, user := setup(t)
	s := moadian.NewSettings(db, moadian.PendingGateway{})
	generated, err := s.GenerateAndOptionallySave(ctx, tn, user, moadian.KeyMaterialInput{CommonName: "SavedCompany", Organization: "شرکت ذخیره",
		OrganizationalUnit: "مالی", Province: "تهران", Locality: "تهران", NationalID: "14001234567", Email: "saved@example.ir", SavePrivateKey: true})
	if err != nil {
		t.Fatal(err)
	}
	view, err := s.Get(ctx, tn)
	if err != nil || !view.KeyMaterialAvailable || view.KeyMaterialProfile == nil || view.KeyMaterialProfile.CommonName != "SavedCompany" {
		t.Fatalf("saved profile unavailable: err=%v view=%+v", err, view)
	}
	restored, err := s.SavedKeyMaterial(ctx, tn)
	if err != nil || restored.PrivateKeyPEM != generated.PrivateKeyPEM || restored.PublicKeyPEM != generated.PublicKeyPEM || restored.CSRPEM != generated.CSRPEM {
		t.Fatalf("saved key material mismatch: %v", err)
	}
}

func TestPersianCodeMappingsPersistAndUnblockSend(t *testing.T) {
	ctx, db, tn, user := setup(t)
	gw := &fakeGateway{}
	s := moadian.NewSettings(db, gw)
	if _, err := s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "A1B2C3", EconomicCode: "14001234567", PrivateKeyPEM: keyPEM(t), IsActive: true}); err != nil {
		t.Fatal(err)
	}
	q := moadian.NewQueue(db, gw, s)
	id, item := enqueue(t, ctx, db, tn, "persian-mapping", "0012345678")
	if err := q.SetLineCodes(ctx, tn, "service", item, "۲۸۰۰۰۱۷۲۳۷۳۴۸", "مورد", "۱۶۱۲"); err != nil {
		t.Fatal(err)
	}
	items, err := q.ItemCodes(ctx, tn)
	if err != nil || items["service:"+item.String()] != "2800017237348" {
		t.Fatalf("item mapping was not persisted canonically: %v %#v", err, items)
	}
	units, err := q.UnitCodes(ctx, tn)
	if err != nil || units["service:"+item.String()+":مورد"] != "1612" {
		t.Fatalf("unit mapping was not persisted canonically: %v %#v", err, units)
	}
	result, err := q.SendSelected(ctx, tn, user, []uuid.UUID{id})
	if err != nil || len(result) != 1 || result[0].Outcome != "sent" || gw.sends.Load() != 1 {
		t.Fatalf("persisted mappings must unblock send: err=%v result=%+v sends=%d", err, result, gw.sends.Load())
	}
	if err := q.DeleteItemCode(ctx, tn, "service", item); err != nil {
		t.Fatalf("delete item mapping: %v", err)
	}
	items, err = q.ItemCodes(ctx, tn)
	if err != nil || items["service:"+item.String()] != "" {
		t.Fatalf("item mapping was not deleted: %v %#v", err, items)
	}
}

func TestBatchSendSelectionValidityDuplicates(t *testing.T) {
	ctx, db, tn, user := setup(t)
	s := moadian.NewSettings(db, &fakeGateway{})
	if _, err := s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "A1B2C3", EconomicCode: "14001234567", PrivateKeyPEM: keyPEM(t), IsActive: true}); err != nil {
		t.Fatal(code(err))
	}
	gw := &fakeGateway{}
	q := moadian.NewQueue(db, gw, s)
	_ = q.SetUnitCode(ctx, tn, "مورد", "1627")
	var ids []uuid.UUID
	for i, nid := range []string{"0012345678", "0012345679", "", "0012345671", "123"} { // ۳: مصرف‌کننده نهایی نوع دوم؛ ۵: کد ملی نامعتبر
		id, item := enqueue(t, ctx, db, tn, string(rune('1'+i)), nid)
		_ = q.SetItemCode(ctx, tn, "service", item, "1234567890123")
		ids = append(ids, id)
	}
	// فقط ۱، ۳ و ۵ انتخاب: ۱ و ۳ ارسال؛ ۵ نامعتبر؛ ۲ و ۴ دست‌نخورده
	res, err := q.SendSelected(ctx, tn, user, []uuid.UUID{ids[0], ids[2], ids[4]})
	if err != nil {
		t.Fatal(code(err))
	}
	if res[0].Outcome != "sent" || res[1].Outcome != "sent" || res[2].Outcome != "invalid" || gw.sends.Load() != 2 {
		t.Fatalf("انتخاب و اعتبار: %+v sends=%d", res, gw.sends.Load())
	}
	if !strings.Contains(strings.Join(res[2].Messages, " "), "صورتحساب 5") {
		t.Errorf("خطا باید صورتحساب را مشخص کند: %v", res[2].Messages)
	}
	var st2 string
	_ = db.QueryRow(ctx, `SELECT status FROM tax_submissions WHERE id = $1`, ids[1]).Scan(&st2)
	if st2 != "ready" {
		t.Errorf("انتخاب‌نشده نباید ارسال شود: %s", st2)
	}
	// ارسال دوباره‌ی موفق ← نادیده (بدون صورتحساب رسمی دوم)؛ ارسال هم‌زمان (دوبار کلیک)
	res, _ = q.SendSelected(ctx, tn, user, []uuid.UUID{ids[0], ids[0]})
	if res[0].Outcome != "skipped" || gw.sends.Load() != 2 {
		t.Errorf("ارسال تکراری: %+v sends=%d", res, gw.sends.Load())
	}
	done := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		go func() { _, _ = q.SendSelected(ctx, tn, user, []uuid.UUID{ids[1]}); done <- struct{}{} }()
	}
	<-done
	<-done
	if gw.sends.Load() != 3 {
		t.Errorf("دوبار کلیک هم‌زمان باید فقط یک ارسال داشته باشد: %d", gw.sends.Load())
	}
	// خطای سامانه ← فقط وضعیت همین رکورد خطا؛ تلاش مجدد ممکن
	gw.fail = true
	res, _ = q.SendSelected(ctx, tn, user, []uuid.UUID{ids[3]})
	if res[0].Outcome != "failed" || res[0].Status != moadian.StatusSendError {
		t.Errorf("خطای ارسال: %+v", res)
	}
	var failedUID uuid.UUID
	_ = db.QueryRow(ctx, `SELECT official_uid FROM tax_submissions WHERE id=$1`, ids[3]).Scan(&failedUID)
	gw.fail = false
	if res, _ = q.SendSelected(ctx, tn, user, []uuid.UUID{ids[3]}); res[0].Outcome != "sent" {
		t.Errorf("تلاش مجدد: %+v", res)
	}
	var retryUID uuid.UUID
	_ = db.QueryRow(ctx, `SELECT official_uid FROM tax_submissions WHERE id=$1`, ids[3]).Scan(&retryUID)
	if failedUID == uuid.Nil || retryUID == uuid.Nil || failedUID == retryUID {
		t.Errorf("هر تلاش قطعی باید requestTraceId تازه داشته باشد: failed=%s retry=%s", failedUID, retryUID)
	}
	// استعلام: وضعیت از پاسخ رسمی
	if res, err = q.Inquire(ctx, tn, user, []uuid.UUID{ids[0]}); err != nil || len(res) != 1 || res[0].Status != moadian.StatusAccepted {
		t.Errorf("استعلام: %+v", res)
	}
	if sub, _ := q.Get(ctx, tn, ids[3]); len(sub.Attempts) < 2 || sub.RetryCount != 1 || sub.OfficialReference == "" {
		t.Errorf("گزارش تلاش‌ها: %+v", sub)
	}
}

func TestAmbiguousDeliveryIsRecoveredByUIDWithoutResend(t *testing.T) {
	ctx, db, tn, user := setup(t)
	gw := &uncertainGateway{}
	s := moadian.NewSettings(db, gw)
	if _, err := s.Save(ctx, tn, user, &moadian.SettingsInput{MemoryID: "A1B2C3", EconomicCode: "14001234567", PrivateKeyPEM: keyPEM(t), IsActive: true}); err != nil {
		t.Fatal(code(err))
	}
	q := moadian.NewQueue(db, gw, s)
	id, item := enqueue(t, ctx, db, tn, "ambiguous", "0012345678")
	_ = q.SetItemCode(ctx, tn, "service", item, "1234567890123")
	_ = q.SetUnitCode(ctx, tn, "مورد", "1627")
	res, err := q.SendSelected(ctx, tn, user, []uuid.UUID{id})
	if err != nil || res[0].Outcome != "pending" || res[0].Status != moadian.StatusSubmitted {
		t.Fatalf("ambiguous send: err=%v result=%+v", err, res)
	}
	sub, err := q.Get(ctx, tn, id)
	if err != nil || sub.OfficialUID == "" || sub.OfficialReference != "" || gw.sends.Load() != 1 {
		t.Fatalf("ambiguous state: sub=%+v err=%v sends=%d", sub, err, gw.sends.Load())
	}
	res, err = q.Inquire(ctx, tn, user, []uuid.UUID{id})
	if err != nil || res[0].Status != moadian.StatusAccepted || gw.sends.Load() != 1 {
		t.Fatalf("uid recovery: err=%v cause=%v result=%+v sends=%d", err, errors.Unwrap(err), res, gw.sends.Load())
	}
	sub, _ = q.Get(ctx, tn, id)
	if sub.OfficialReference != "RECOVERED-REF" {
		t.Fatalf("recovered reference=%q", sub.OfficialReference)
	}
}

func pemOf(k *rsa.PrivateKey) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}

func TestItemUnitMappingsDoNotChangeOtherItemsOrDefaults(t *testing.T) {
	ctx, db, tenant, _ := setup(t)
	q := moadian.NewQueue(db, &fakeGateway{}, moadian.NewSettings(db, &fakeGateway{}))
	first, second, variant := uuid.New(), uuid.New(), uuid.New()
	if err := q.SetUnitCode(ctx, tenant, "عدد", "1627"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetLineCodesBulk(ctx, tenant, "goods", []uuid.UUID{first, variant}, "2902437800063", "عدد", "1613"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetLineCodes(ctx, tenant, "goods", second, "2902437800063", "عدد", "1612"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetLineCodes(ctx, tenant, "goods", first, "2902437800063", "عدد", "1631"); err != nil {
		t.Fatal(err)
	}
	if err := q.SetLineCodes(ctx, tenant, "goods", first, "2902437800063", "بسته", "1614"); err != nil {
		t.Fatal(err)
	}
	units, err := q.UnitCodes(ctx, tenant)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"عدد": "1627", "goods:" + first.String() + ":عدد": "1631", "goods:" + second.String() + ":عدد": "1612", "goods:" + variant.String() + ":عدد": "1613", "goods:" + first.String() + ":بسته": "1614"}
	for key, code := range want {
		if units[key] != code {
			t.Errorf("%s: got %s want %s", key, units[key], code)
		}
	}
}

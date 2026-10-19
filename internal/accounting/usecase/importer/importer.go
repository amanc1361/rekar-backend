// Package importer — ورود از اکسل حسابداری: کدینگ (کل و معین)، تفصیلی‌ها، اسناد.
//
// هر ورود: همه‌ی ردیف‌ها با داده‌ی پیش‌بارگذاری‌شده در حافظه اعتبارسنجی می‌شوند
// (همه‌ی خطاها با شماره‌ی ردیف، نه فقط اولی)؛ اگر خطایی بود یا آزمایشی است، هیچ
// چیز نوشته نمی‌شود؛ وگرنه همه در یک تراکنش. قواعد همان قواعد فرم‌اند:
// سرفصل از chart_of_accounts.PrepareChild، تفصیلی از TafsiliRepository.CreateTx،
// و قواعد تفصیلی ردیف سند همان قواعد اعتبارسنج سند.
package importer

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	coa "github.com/saas-accounting/backend/internal/accounting/usecase/chart_of_accounts"
	x "github.com/saas-accounting/backend/internal/shared/excelimport"
	"github.com/shopspring/decimal"
)

type accountWriter interface {
	CreateTx(ctx context.Context, tx pgx.Tx, in *domain.CreateAccountInput) (*domain.LedgerAccount, error)
}

type tafsiliWriter interface {
	CreateTx(ctx context.Context, tx pgx.Tx, in *domain.CreateTafsiliInput) (uuid.UUID, error)
	SetMoenTypesTx(ctx context.Context, tx pgx.Tx, tenantID, moenID uuid.UUID, types []int16) error
}

type journalWriter interface {
	BulkCreateVouchers(ctx context.Context, tenantID, fiscalYearID, batchID uuid.UUID, entries []*domain.CreateJournalInput,
		targetStatus domain.JournalStatus, createdBy uuid.UUID) ([]uuid.UUID, error)
}

type Service struct {
	db       *pgxpool.Pool
	accounts accountWriter
	tafsilis tafsiliWriter
	journals journalWriter
}

func NewService(db *pgxpool.Pool, accounts accountWriter, tafsilis tafsiliWriter, journals journalWriter) *Service {
	return &Service{db: db, accounts: accounts, tafsilis: tafsilis, journals: journals}
}

// ═══════════════════════════════════════════════════════════════════════
// تعریف ورودها (ستون‌ها، مترادف‌ها شامل سرستون‌های خروجی سپیدار)
// ═══════════════════════════════════════════════════════════════════════

var AccountsSpec = x.Spec{Key: "accounts", Title: "کدینگ حساب‌ها (کل و معین)",
	Description: "گروه‌ها ثابت‌اند. کل: کد ۳ رقمی (کد گروه + دو رقم) با ماهیت. معین: کد ۵ رقمی (کد کل + دو رقم) با انواع تفصیلی مجاز. حساب موجود فقط به‌روز می‌شود.",
	Fields: []x.Field{
		{Key: "code", Title: "کد", Required: true, Aliases: []string{"کد حساب", "کد کامل", "کد سرفصل"}, Example: "10101", Help: "۳ رقم = کل، ۵ رقم = معین"},
		{Key: "name", Title: "عنوان", Required: true, Aliases: []string{"نام", "نام حساب", "شرح", "عنوان حساب"}, Example: "صندوق ریالی"},
		{Key: "nature", Title: "ماهیت", Aliases: []string{"نوع مانده", "ماهیت حساب"}, Example: "بدهکار", Help: "فقط برای کل: بدهکار، بستانکار یا بدون ماهیت"},
		{Key: "tafsili_types", Title: "انواع تفصیلی", Aliases: []string{"نوع تفصیلی", "تفصیلی مجاز"}, Example: "صندوق",
			Help: "فقط برای معین: نام یا شماره‌ی انواع تفصیلی مجاز، جداشده با ویرگول (مثلاً «خریدار/فروشنده، کارکنان»)؛ خالی = بدون تفصیلی"},
		{Key: "description", Title: "توضیح", Aliases: []string{"توضیحات"}},
	}}

var TafsilisSpec = x.Spec{Key: "tafsilis", Title: "تفصیلی‌ها",
	Description: "تفصیلی‌های نوع‌دار (اشخاص، مراکز هزینه، پروژه، …) روی هر معینی که آن نوع را بپذیرد در دسترس‌اند؛ تفصیلی «وابسته به معین» فقط زیر یک معین است. کد خالی = خودکار.",
	Fields: []x.Field{
		{Key: "type", Title: "نوع تفصیلی", Required: true, Aliases: []string{"نوع"}, Example: "خریدار/فروشنده", Help: "نام یا شماره‌ی نوع؛ «وابسته به معین» یا ۰ برای تفصیلی زیر یک معین"},
		{Key: "code", Title: "کد تفصیلی", Aliases: []string{"کد"}, Example: "1100001", Help: "هفت رقم؛ خالی = شماره‌ی بعدی خودکار"},
		{Key: "name", Title: "نام", Required: true, Aliases: []string{"عنوان", "شرح", "نام تفصیلی"}, Example: "شرکت نمونه"},
		{Key: "moen", Title: "کد معین", Aliases: []string{"معین"}, Example: "", Help: "فقط برای «وابسته به معین»"},
		{Key: "active", Title: "فعال", Aliases: []string{"وضعیت"}, Example: "بله"},
	}}

var VouchersSpec = x.Spec{Key: "vouchers", Title: "اسناد حسابداری",
	Description: "هر ردیف یک ردیف سند است؛ ردیف‌های هم‌شماره یک سند می‌شوند. اگر معین نوع تفصیلی دارد، تفصیلی الزامی است (از هر نوع حداکثر یکی).",
	Fields: []x.Field{
		{Key: "number", Title: "شماره سند", Required: true, Aliases: []string{"شماره", "سند"}, Example: "1"},
		{Key: "date", Title: "تاریخ", Required: true, Aliases: []string{"تاریخ سند"}, Example: "1405/01/15"},
		{Key: "description", Title: "شرح سند", Aliases: []string{"شرح کل", "توضیح سند"}, Example: "افتتاحیه"},
		{Key: "account", Title: "کد معین", Required: true, Aliases: []string{"کد حساب", "حساب", "معین", "کد"}, Example: "10101",
			Help: "کد ۵ رقمی معین؛ یا کد ۱۲ رقمی «معین + تفصیلی»"},
		{Key: "tafsili", Title: "تفصیلی", Aliases: []string{"کد تفصیلی", "تفصیلی‌ها"}, Example: "2200001", Help: "یک یا چند کد تفصیلی، جداشده با ویرگول"},
		{Key: "line_description", Title: "شرح ردیف", Aliases: []string{"شرح", "شرح آرتیکل"}},
		{Key: "debit", Title: "بدهکار", Aliases: []string{"مبلغ بدهکار", "بدهکار (ریال)"}, Example: "1000000"},
		{Key: "credit", Title: "بستانکار", Aliases: []string{"مبلغ بستانکار", "بستانکار (ریال)"}, Example: "0"},
	}}

// ═══════════════════════════════════════════════════════════════════════
// نمای حافظه‌ای کدینگ (یک بار برای هر ورود)
// ═══════════════════════════════════════════════════════════════════════

type chart struct {
	byCode   map[string]*domain.LedgerAccount
	types    map[string]int16 // نام یکسان‌شده یا شماره ← شناسه‌ی نوع
	typeName map[int16]string
	moenType map[uuid.UUID]map[int16]bool
	typed    map[string]tafsiliRef               // کد ← تفصیلی نوع‌دار
	dep      map[uuid.UUID]map[string]tafsiliRef // معین ← کد ← تفصیلی وابسته
}

type tafsiliRef struct {
	id     uuid.UUID
	typeID int16
	active bool
	name   string
}

func (s *Service) loadChart(ctx context.Context, tenantID uuid.UUID) (*chart, error) {
	c := &chart{byCode: map[string]*domain.LedgerAccount{}, types: map[string]int16{}, typeName: map[int16]string{},
		moenType: map[uuid.UUID]map[int16]bool{}, typed: map[string]tafsiliRef{}, dep: map[uuid.UUID]map[string]tafsiliRef{}}
	rows, err := s.db.Query(ctx, `SELECT id, parent_id, code, name, account_type, nature, level, is_postable, is_active, rsv FROM ledger_accounts WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		a := &domain.LedgerAccount{}
		if err := rows.Scan(&a.ID, &a.ParentID, &a.Code, &a.Name, &a.AccountType, &a.Nature, &a.Level, &a.IsPostable, &a.IsActive, &a.Rsv); err != nil {
			rows.Close()
			return nil, err
		}
		c.byCode[a.Code] = a
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT id, name FROM tafsili_types`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int16
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, err
		}
		c.types[x.Normalize(name)] = id
		c.types[strconv.Itoa(int(id))] = id
		c.typeName[id] = name
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT moen_id, type_id FROM moen_tafsili_types WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var m uuid.UUID
		var t int16
		if err := rows.Scan(&m, &t); err != nil {
			rows.Close()
			return nil, err
		}
		if c.moenType[m] == nil {
			c.moenType[m] = map[int16]bool{}
		}
		c.moenType[m][t] = true
	}
	rows.Close()
	rows, err = s.db.Query(ctx, `SELECT id, type_id, moen_id, code, name, is_active FROM tafsili_accounts WHERE tenant_id = $1`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r tafsiliRef
		var moen *uuid.UUID
		var code string
		if err := rows.Scan(&r.id, &r.typeID, &moen, &code, &r.name, &r.active); err != nil {
			return nil, err
		}
		if moen != nil {
			if c.dep[*moen] == nil {
				c.dep[*moen] = map[string]tafsiliRef{}
			}
			c.dep[*moen][code] = r
		} else {
			c.typed[code] = r
		}
	}
	return c, rows.Err()
}

func digits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ═══════════════════════════════════════════════════════════════════════
// کدینگ
// ═══════════════════════════════════════════════════════════════════════

type accItem struct {
	row        int
	code, name string
	desc       string
	atr        *int16
	types      []int16
	typesGiven bool
}

func parseNature(s string) (*int16, bool) {
	var v int16
	switch x.Normalize(strings.ReplaceAll(s, "مانده", "")) {
	case "بدهکار", "2", "debit":
		v = 2
	case "بستانکار", "3", "credit":
		v = 3
	case "بدون ماهیت", "بی ماهیت", "ندارد", "1", "none":
		v = 1
	case "":
		return nil, true
	default:
		return nil, false
	}
	return &v, true
}

func (s *Service) ImportAccounts(ctx context.Context, tenantID uuid.UUID, rows []x.Row, dryRun bool) (*x.Result, error) {
	c, err := s.loadChart(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	res := &x.Result{DryRun: dryRun, TotalRows: len(rows), Info: map[string]any{}}
	var errs x.Errs
	items := map[string]*accItem{}
	for _, r := range rows {
		it := &accItem{row: r.No, code: r.Str("code"), name: r.Str("name"), desc: r.Str("description")}
		switch {
		case !digits(it.code):
			errs.Add(r.No, "code", "کد باید فقط رقم باشد: %q", it.code)
			continue
		case len(it.code) == 1:
			if _, ok := c.byCode[it.code]; ok {
				res.Skipped++ // گروه‌ها ثابت‌اند
			} else {
				errs.Add(r.No, "code", "گروه %s وجود ندارد؛ گروه‌ها ثابت‌اند", it.code)
			}
			continue
		case len(it.code) != 3 && len(it.code) != 5:
			errs.Add(r.No, "code", "کد باید ۳ رقم (کل) یا ۵ رقم (معین) باشد؛ تفصیلی را از ورود تفصیلی‌ها بیاورید: %s", it.code)
			continue
		case items[it.code] != nil:
			errs.Add(r.No, "code", "کد %s در فایل تکراری است (ردیف %d)", it.code, items[it.code].row)
			continue
		}
		a, ok := parseNature(r.Str("nature"))
		if !ok {
			errs.Add(r.No, "nature", "ماهیت نامعتبر: %q (بدهکار، بستانکار یا بدون ماهیت)", r.Str("nature"))
			continue
		}
		it.atr = a
		if r.Has("tafsili_types") {
			it.typesGiven = true
			for _, t := range r.List("tafsili_types") {
				id, ok := c.types[x.Normalize(t)]
				if !ok {
					errs.Add(r.No, "tafsili_types", "نوع تفصیلی ناشناخته: %q", t)
					continue
				}
				if id == domain.TafsiliTypeDependent {
					continue // وابسته به معین همیشه در دسترس است
				}
				it.types = append(it.types, id)
			}
		}
		items[it.code] = it
	}
	// والد، سطح و قواعد هر سرفصل (والد از دیتابیس یا همین فایل)
	for _, it := range items {
		existing := c.byCode[it.code]
		parentCode := it.code[:len(it.code)-2]
		_, parentInFile := items[parentCode]
		parent := c.byCode[parentCode]
		if existing == nil && parent == nil && !parentInFile {
			errs.Add(it.row, "code", "والد %s برای %s نه در کدینگ هست نه در فایل", parentCode, it.code)
			continue
		}
		if existing != nil {
			wantLevel := map[int]int{3: 1, 5: 2}[len(it.code)]
			if existing.Level != wantLevel {
				errs.Add(it.row, "code", "حساب %s در کدینگ در سطح دیگری است", it.code)
			}
			continue
		}
		if it.name == "" {
			errs.Add(it.row, "name", "عنوان سرفصل جدید الزامی است")
		}
		if len(it.code) == 3 && it.atr == nil {
			errs.Add(it.row, "nature", "ماهیت کل جدید را مشخص کنید (بدهکار، بستانکار یا بدون ماهیت)")
		}
		if len(it.code) == 5 && it.atr != nil {
			errs.Add(it.row, "nature", "معین ماهیت ندارد؛ ماهیت در سطح کل است")
		}
		if len(it.code) == 3 && it.typesGiven && len(it.types) > 0 {
			errs.Add(it.row, "tafsili_types", "کل تفصیلی نمی‌پذیرد؛ انواع تفصیلی برای معین است")
		}
	}
	res.Errors = errs.List
	if errs.Any() || dryRun {
		for _, it := range items {
			if c.byCode[it.code] == nil {
				res.Created++
			}
		}
		return res, nil
	}
	codes := make([]string, 0, len(items))
	for k := range items {
		codes = append(codes, k)
	}
	sort.Slice(codes, func(i, j int) bool {
		return len(codes[i]) < len(codes[j]) || len(codes[i]) == len(codes[j]) && codes[i] < codes[j]
	})
	rsvSkipped := 0
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, code := range codes {
			it := items[code]
			if a := c.byCode[code]; a != nil {
				changed := false
				if it.name != "" && it.name != a.Name {
					if a.Rsv {
						rsvSkipped++ // سرفصل سیستمی (rsv): نامش از ورود گروهی تغییر نمی‌کند
					} else {
						if _, err := tx.Exec(ctx, `UPDATE ledger_accounts SET name = $3, updated_at = NOW() WHERE id = $1 AND tenant_id = $2`, a.ID, tenantID, it.name); err != nil {
							return err
						}
						changed = true
					}
				}
				if it.typesGiven && a.Level == 2 {
					if err := s.tafsilis.SetMoenTypesTx(ctx, tx, tenantID, a.ID, it.types); err != nil {
						return err
					}
					changed = true
				}
				if changed {
					res.Updated++
				} else {
					res.Skipped++
				}
				continue
			}
			parent := c.byCode[code[:len(code)-2]]
			in := &domain.CreateAccountInput{TenantID: tenantID, ParentID: &parent.ID, Code: code, Name: it.name, Description: it.desc, Atr: it.atr, TafsiliTypes: it.types}
			isMoen, err := coa.PrepareChild(parent, in)
			if err != nil {
				return fmt.Errorf("ردیف %d: %w", it.row, err)
			}
			created, err := s.accounts.CreateTx(ctx, tx, in)
			if err != nil {
				return fmt.Errorf("ردیف %d: %w", it.row, err)
			}
			c.byCode[code] = created
			if isMoen && len(it.types) > 0 {
				if err := s.tafsilis.SetMoenTypesTx(ctx, tx, tenantID, created.ID, it.types); err != nil {
					return err
				}
			}
			res.Created++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rsvSkipped > 0 {
		res.Info["rsv_rename_skipped"] = rsvSkipped
	}
	return res, nil
}

// ═══════════════════════════════════════════════════════════════════════
// تفصیلی‌ها
// ═══════════════════════════════════════════════════════════════════════

func (s *Service) ImportTafsilis(ctx context.Context, tenantID uuid.UUID, rows []x.Row, dryRun bool) (*x.Result, error) {
	c, err := s.loadChart(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	res := &x.Result{DryRun: dryRun, TotalRows: len(rows)}
	var errs x.Errs
	type item struct {
		row    int
		typeID int16
		moen   *uuid.UUID
		code   string
		name   string
		active bool
		exist  *tafsiliRef
	}
	var items []item
	seenTyped, seenDep := map[string]int{}, map[string]int{}
	for _, r := range rows {
		it := item{row: r.No, code: r.Str("code"), name: r.Str("name")}
		t, ok := c.types[x.Normalize(r.Str("type"))]
		if !ok {
			if x.Normalize(r.Str("type")) == "وابسته به معین" {
				t, ok = 0, true
			}
		}
		if !ok {
			errs.Add(r.No, "type", "نوع تفصیلی ناشناخته: %q", r.Str("type"))
			continue
		}
		it.typeID = t
		if it.code != "" && (len(it.code) != 7 || !digits(it.code)) {
			errs.Add(r.No, "code", "کد تفصیلی باید هفت رقم باشد: %q", it.code)
			continue
		}
		if it.name == "" {
			errs.Add(r.No, "name", "نام الزامی است")
			continue
		}
		active, err := r.Bool("active", true)
		if err != nil {
			errs.Add(r.No, "active", "%s", err.Error())
			continue
		}
		it.active = active
		mc := r.Str("moen")
		if t == domain.TafsiliTypeDependent {
			m := c.byCode[mc]
			if m == nil || m.Level != 2 {
				errs.Add(r.No, "moen", "تفصیلی «وابسته به معین» کد معین معتبر لازم دارد: %q", mc)
				continue
			}
			it.moen = &m.ID
			if it.code != "" {
				key := mc + "/" + it.code
				if prev, dup := seenDep[key]; dup {
					errs.Add(r.No, "code", "کد %s زیر معین %s در فایل تکراری است (ردیف %d)", it.code, mc, prev)
					continue
				}
				seenDep[key] = r.No
				if ex, ok := c.dep[m.ID][it.code]; ok {
					it.exist = &ex
				}
			}
		} else {
			if mc != "" {
				errs.Add(r.No, "moen", "تفصیلی نوع‌دار معین ندارد؛ روی هر معینی که این نوع را بپذیرد در دسترس است")
				continue
			}
			if it.code != "" {
				if prev, dup := seenTyped[it.code]; dup {
					errs.Add(r.No, "code", "کد %s در فایل تکراری است (ردیف %d)", it.code, prev)
					continue
				}
				seenTyped[it.code] = r.No
				if ex, ok := c.typed[it.code]; ok {
					if ex.typeID != t {
						errs.Add(r.No, "code", "کد %s قبلاً برای نوع «%s» ثبت شده است", it.code, c.typeName[ex.typeID])
						continue
					}
					it.exist = &ex
				}
			}
		}
		items = append(items, it)
	}
	res.Errors = errs.List
	if errs.Any() || dryRun {
		for _, it := range items {
			if it.exist == nil {
				res.Created++
			}
		}
		return res, nil
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, it := range items {
			if it.exist != nil {
				if it.exist.name == it.name && it.exist.active == it.active {
					res.Skipped++
					continue
				}
				if _, err := tx.Exec(ctx, `UPDATE tafsili_accounts SET name = $3, is_active = $4, updated_at = NOW() WHERE id = $1 AND tenant_id = $2`,
					it.exist.id, tenantID, it.name, it.active); err != nil {
					return err
				}
				res.Updated++
				continue
			}
			id, err := s.tafsilis.CreateTx(ctx, tx, &domain.CreateTafsiliInput{TenantID: tenantID, TypeID: it.typeID, MoenID: it.moen, Code: it.code, Name: it.name})
			if err != nil {
				return fmt.Errorf("ردیف %d: %w", it.row, err)
			}
			if !it.active {
				if _, err := tx.Exec(ctx, `UPDATE tafsili_accounts SET is_active = FALSE WHERE id = $1`, id); err != nil {
					return err
				}
			}
			res.Created++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ═══════════════════════════════════════════════════════════════════════
// اسناد
// ═══════════════════════════════════════════════════════════════════════

// ImportVouchers — همه‌ی اسناد باید در یک سال مالیِ باز باشند (یک دسته‌ی اتمی).
// status: draft (پیش‌نویس؛ ناتراز مجاز) یا temp (موقت؛ تراز الزامی).
func (s *Service) ImportVouchers(ctx context.Context, tenantID, userID uuid.UUID, rows []x.Row, status domain.JournalStatus, dryRun bool) (*x.Result, error) {
	if status != domain.StatusDraft && status != domain.StatusTemp {
		return nil, fmt.Errorf("وضعیت سند باید پیش‌نویس یا موقت باشد")
	}
	c, err := s.loadChart(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	res := &x.Result{DryRun: dryRun, TotalRows: len(rows), Info: map[string]any{}}
	var errs x.Errs
	type voucher struct {
		row   int
		date  time.Time
		desc  string
		lines []domain.CreateLineInput
		rows  []int
	}
	vouchers := map[string]*voucher{}
	var order []string
	for _, r := range rows {
		num := r.Str("number")
		v := vouchers[num]
		if v == nil {
			d, err := r.Date("date")
			if err != nil || d == nil {
				errs.Add(r.No, "date", "تاریخ نامعتبر یا خالی: %q", r.Str("date"))
				continue
			}
			v = &voucher{row: r.No, date: *d, desc: r.Str("description")}
			vouchers[num] = v
			order = append(order, num)
		} else if d, _ := r.Date("date"); d != nil && !d.Equal(v.date) {
			errs.Add(r.No, "date", "تاریخ ردیف با تاریخ سند %s (ردیف %d) فرق دارد", num, v.row)
		}
		acc, tcodes := r.Str("account"), r.List("tafsili")
		if len(acc) == 12 && digits(acc) { // «معین + تفصیلی»
			acc, tcodes = acc[:5], append([]string{acc[5:]}, tcodes...)
		}
		a := c.byCode[acc]
		if a == nil {
			errs.Add(r.No, "account", "معین %q در کدینگ نیست", acc)
			continue
		}
		if !a.IsPostable || !a.IsActive {
			errs.Add(r.No, "account", "روی %s %s سند ثبت نمی‌شود (فقط معینِ فعال)", a.Code, a.Name)
			continue
		}
		deb, _, e1 := r.Decimal("debit")
		cred, _, e2 := r.Decimal("credit")
		if e1 != nil || e2 != nil {
			errs.Add(r.No, "debit", "مبلغ نامعتبر")
			continue
		}
		if deb.IsNegative() || cred.IsNegative() || deb.IsZero() == cred.IsZero() {
			errs.Add(r.No, "debit", "هر ردیف فقط یکی از بدهکار یا بستانکار (مثبت) را دارد")
			continue
		}
		// تفصیلی‌ها: همان قواعد اعتبارسنج سند
		var ids []uuid.UUID
		perType := map[int16]bool{}
		ok := true
		for _, tc := range tcodes {
			ref, found := c.dep[a.ID][tc]
			if !found {
				ref, found = c.typed[tc]
				if found && !c.moenType[a.ID][ref.typeID] {
					errs.Add(r.No, "tafsili", "تفصیلی %s (%s) روی معین %s مجاز نیست", tc, c.typeName[ref.typeID], a.Code)
					ok = false
					continue
				}
			}
			if !found {
				errs.Add(r.No, "tafsili", "تفصیلی %q یافت نشد", tc)
				ok = false
				continue
			}
			if !ref.active {
				errs.Add(r.No, "tafsili", "تفصیلی %s غیرفعال است", tc)
				ok = false
				continue
			}
			if perType[ref.typeID] {
				errs.Add(r.No, "tafsili", "از هر نوع تفصیلی حداکثر یکی در هر ردیف مجاز است")
				ok = false
				continue
			}
			perType[ref.typeID] = true
			ids = append(ids, ref.id)
		}
		if types := c.moenType[a.ID]; ok && len(types) > 0 {
			has := false
			for t := range types {
				if perType[t] {
					has = true
				}
			}
			if !has {
				names := make([]string, 0, len(types))
				for t := range types {
					names = append(names, c.typeName[t])
				}
				sort.Strings(names)
				errs.Add(r.No, "tafsili", "معین %s تفصیلی می‌خواهد (از نوع %s)", a.Code, strings.Join(names, "، "))
				ok = false
			}
		}
		if !ok {
			continue
		}
		v.lines = append(v.lines, domain.CreateLineInput{AccountID: a.ID, Description: r.Str("line_description"), Debit: deb, Credit: cred, TafsiliIDs: ids})
		v.rows = append(v.rows, r.No)
	}
	// سال مالی واحد و باز؛ تراز اسناد
	var fyID uuid.UUID
	var fyOpen bool
	for _, num := range order {
		v := vouchers[num]
		if len(v.lines) == 0 {
			continue
		}
		if len(v.lines) < 2 {
			errs.Add(v.row, "number", "سند %s دست‌کم دو ردیف لازم دارد", num)
		}
		var id uuid.UUID
		var open bool
		err := s.db.QueryRow(ctx, `SELECT id, status = 'open' FROM fiscal_years WHERE tenant_id = $1 AND $2::date BETWEEN start_date AND end_date`, tenantID, v.date).Scan(&id, &open)
		if err != nil {
			errs.Add(v.row, "date", "تاریخ سند %s در هیچ سال مالی‌ای نیست", num)
			continue
		}
		if fyID == uuid.Nil {
			fyID, fyOpen = id, open
		} else if id != fyID {
			errs.Add(v.row, "date", "همه‌ی اسناد یک فایل باید در یک سال مالی باشند (سند %s در سال دیگری است)", num)
		}
		if status == domain.StatusTemp {
			d, cr := decimal.Zero, decimal.Zero
			for _, l := range v.lines {
				d, cr = d.Add(l.Debit), cr.Add(l.Credit)
			}
			if !d.Equal(cr) {
				errs.Add(v.row, "debit", "سند %s تراز نیست: بدهکار %s، بستانکار %s", num, d.String(), cr.String())
			}
		}
	}
	if fyID != uuid.Nil && !fyOpen {
		errs.Add(0, "date", "سال مالی اسناد باز نیست")
	}
	res.Errors = errs.List
	res.Info["vouchers"] = len(order)
	if errs.Any() || dryRun || len(order) == 0 {
		return res, nil
	}
	batch := uuid.New()
	entries := make([]*domain.CreateJournalInput, 0, len(order))
	for _, num := range order {
		v := vouchers[num]
		entries = append(entries, &domain.CreateJournalInput{TenantID: tenantID, FiscalYearID: fyID, EntryDate: v.date, Description: v.desc,
			ReferenceNumber: num, Source: domain.SourceManual, Lines: v.lines, ImportBatchID: &batch})
	}
	// یک فراخوانی ← یک تراکنش برای همه‌ی اسناد (همه یا هیچ)
	if _, err := s.journals.BulkCreateVouchers(ctx, tenantID, fyID, batch, entries, status, userID); err != nil {
		return nil, err
	}
	res.Created = len(entries)
	res.Info["batch_id"] = batch.String()
	return res, nil
}

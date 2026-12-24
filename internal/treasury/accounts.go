package treasury

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/shopspring/decimal"
)

// AccountKind — نوع حساب نقدی
type AccountKind string

const (
	KindBank  AccountKind = "bank"
	KindCash  AccountKind = "cash"
	KindPetty AccountKind = "petty"
)

var detailKind = map[AccountKind]posting.EntityKind{KindBank: posting.EntityBankAccount, KindCash: posting.EntityCashBox, KindPetty: posting.EntityPettyCash}

var kindLabel = map[AccountKind]string{KindBank: "حساب بانکی", KindCash: "صندوق", KindPetty: "تنخواه"}

type AccountInput struct {
	Kind             AccountKind     `json:"kind"`
	Code             string          `json:"code"`
	Title            string          `json:"title"`
	BankName         string          `json:"bank_name"`
	BranchName       string          `json:"branch_name"`
	BranchCode       string          `json:"branch_code"`
	AccountNumber    string          `json:"account_number"`
	CardNumber       string          `json:"card_number"`
	IBAN             string          `json:"iban"`
	OwnerName        string          `json:"owner_name"`
	CustodianPartyID *uuid.UUID      `json:"custodian_party_id"`
	Description      string          `json:"description"`
	IsActive         *bool           `json:"is_active"`
	OpeningBalance   decimal.Decimal `json:"opening_balance"`
}

type CashAccount struct {
	ID               uuid.UUID       `json:"id"`
	Kind             AccountKind     `json:"kind"`
	Code             string          `json:"code"`
	Title            string          `json:"title"`
	BankName         string          `json:"bank_name"`
	BranchName       string          `json:"branch_name"`
	BranchCode       string          `json:"branch_code"`
	AccountNumber    string          `json:"account_number"`
	CardNumber       string          `json:"card_number"`
	IBAN             string          `json:"iban"`
	OwnerName        string          `json:"owner_name"`
	CustodianPartyID *uuid.UUID      `json:"custodian_party_id"`
	CustodianName    string          `json:"custodian_name"`
	Description      string          `json:"description"`
	DetailID         uuid.UUID       `json:"accounting_detail_id"`
	DetailCode       string          `json:"detail_code"`
	IsActive         bool            `json:"is_active"`
	Balance          decimal.Decimal `json:"balance"` // از Accounting
	OpeningBalance   decimal.Decimal `json:"opening_balance"`
	OpeningVoucherID *uuid.UUID      `json:"opening_voucher_id"`
	CreatedAt        time.Time       `json:"created_at"`
}

type Accounts struct {
	db       *pgxpool.Pool
	details  DetailProvisioner
	balances Balances
	poster   Poster
}

func NewAccounts(db *pgxpool.Pool, details DetailProvisioner, balances Balances, poster Poster) *Accounts {
	return &Accounts{db: db, details: details, balances: balances, poster: poster}
}

func clean(s string) string { return strings.TrimSpace(s) }

func (a *Accounts) validate(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *AccountInput) error {
	in.Title, in.Code = clean(in.Title), clean(in.Code)
	if _, ok := detailKind[in.Kind]; !ok {
		return ruleErr("CASH_ACCOUNT_KIND_INVALID", "نوع حساب نقدی نامعتبر است")
	}
	if in.Title == "" {
		return ruleErr("CASH_ACCOUNT_TITLE_REQUIRED", "عنوان حساب الزامی است")
	}
	if in.Kind != KindBank && (clean(in.BankName) != "" || clean(in.AccountNumber) != "" || clean(in.CardNumber) != "" || clean(in.IBAN) != "") {
		return ruleErr("CASH_ACCOUNT_BANK_FIELDS", "مشخصات بانکی فقط برای حساب بانکی است")
	}
	if iban := strings.ToUpper(strings.ReplaceAll(clean(in.IBAN), " ", "")); iban != "" {
		if len(iban) != 26 || !strings.HasPrefix(iban, "IR") {
			return ruleErr("CASH_ACCOUNT_IBAN_INVALID", "شماره‌ی شبا باید ۲۶ نویسه و با IR آغاز شود")
		}
		in.IBAN = iban
	}
	if in.Kind != KindPetty {
		in.CustodianPartyID = nil
	} else if in.CustodianPartyID != nil {
		if _, err := loadParty(ctx, tx, tenantID, *in.CustodianPartyID); err != nil {
			return err
		}
	}
	return nil
}

func nullable(s string) any {
	if s = clean(s); s == "" {
		return nil
	}
	return s
}

func (a *Accounts) Create(ctx context.Context, tenantID, userID uuid.UUID, in *AccountInput) (*CashAccount, error) {
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		if in.OpeningBalance.IsNegative() || !in.OpeningBalance.Equal(in.OpeningBalance.Round(2)) || in.OpeningBalance.GreaterThanOrEqual(decimal.New(1, 18)) {
			return ruleErr("CASH_ACCOUNT_OPENING_INVALID", "موجودی ابتدای دوره باید مبلغی نامنفی با حداکثر دو رقم اعشار و کمتر از ۱۰ به توان ۱۸ باشد")
		}
		if err := a.validate(ctx, tx, tenantID, in); err != nil {
			return err
		}
		if in.Code == "" { // کد پیش‌فرض: بیشترین کد عددی + ۱
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('cash_accounts:' || $1::text))`, tenantID); err != nil {
				return err
			}
			var n int64
			if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(code::bigint), 0) + 1 FROM cash_accounts WHERE tenant_id = $1 AND code ~ '^[0-9]{1,15}$'`, tenantID).Scan(&n); err != nil {
				return err
			}
			in.Code = strconv.FormatInt(n, 10)
		}
		detail, err := a.details.Provision(ctx, tx, tenantID, detailKind[in.Kind], in.Title)
		if err != nil {
			return err
		}
		active := in.IsActive == nil || *in.IsActive
		if err := tx.QueryRow(ctx, `INSERT INTO cash_accounts (tenant_id, kind, code, title, bank_name, branch_name, branch_code, account_number, card_number, iban,
		       owner_name, custodian_party_id, description, accounting_detail_id, is_active, created_by, updated_by)
		       VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $16) RETURNING id`,
			tenantID, in.Kind, in.Code, in.Title, nullable(in.BankName), nullable(in.BranchName), nullable(in.BranchCode), nullable(in.AccountNumber),
			nullable(in.CardNumber), nullable(in.IBAN), nullable(in.OwnerName), in.CustodianPartyID, nullable(in.Description), detail, active, userID).Scan(&id); err != nil {
			return err
		}
		if in.OpeningBalance.IsZero() {
			return nil
		}
		amounts := map[string]decimal.Decimal{
			"TR_OPEN_BANK": decimal.Zero, "TR_OPEN_CASH": decimal.Zero, "TR_OPEN_PETTY": decimal.Zero,
			"TR_OPEN_TOTAL": in.OpeningBalance,
		}
		amounts[map[AccountKind]string{KindBank: "TR_OPEN_BANK", KindCash: "TR_OPEN_CASH", KindPetty: "TR_OPEN_PETTY"}[in.Kind]] = in.OpeningBalance
		result, err := a.poster.Post(ctx, tx, tenantID, userID, &pc.Request{
			DocumentTypeCode: "TREASURY_ACCOUNT_OPENING", DocumentDate: time.Now(),
			SourceModule: SourceModule, SourceDocumentType: "TREASURY_ACCOUNT_OPENING",
			SourceDocumentID: id.String(), SourceDocumentNumber: in.Code,
			ExtraDescription: in.Title, Amounts: amounts,
			Details: map[string]uuid.UUID{"TR_ACCOUNT_TAFS": detail},
		})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE cash_accounts SET opening_balance = $3, opening_voucher_id = $4 WHERE id = $1 AND tenant_id = $2`, id, tenantID, in.OpeningBalance, result.VoucherID)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return a.Get(ctx, tenantID, id)
}

// Update — نوع حساب ثابت است؛ نام و وضعیت تفصیلی Accounting همگام می‌شود
func (a *Accounts) Update(ctx context.Context, tenantID, userID, id uuid.UUID, in *AccountInput) (*CashAccount, error) {
	err := pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		var kind AccountKind
		var detail uuid.UUID
		var code string
		var active bool
		var opening decimal.Decimal
		err := tx.QueryRow(ctx, `SELECT kind, accounting_detail_id, code, is_active, opening_balance FROM cash_accounts WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&kind, &detail, &code, &active, &opening)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("حساب نقدی یافت نشد")
		}
		if err != nil {
			return err
		}
		if !in.OpeningBalance.IsZero() && !in.OpeningBalance.Equal(opening) {
			return ruleErr("CASH_ACCOUNT_OPENING_IMMUTABLE", "موجودی ابتدای دوره فقط هنگام تعریف حساب ثبت می‌شود")
		}
		if in.Kind != "" && in.Kind != kind {
			return ruleErr("CASH_ACCOUNT_KIND_IMMUTABLE", "نوع حساب نقدی پس از ثبت تغییر نمی‌کند")
		}
		in.Kind = kind
		if err := a.validate(ctx, tx, tenantID, in); err != nil {
			return err
		}
		if in.Code == "" {
			in.Code = code
		}
		if in.IsActive != nil {
			active = *in.IsActive
		}
		if err := a.details.Update(ctx, tx, tenantID, detail, detailKind[kind], in.Title, active); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE cash_accounts SET code = $3, title = $4, bank_name = $5, branch_name = $6, branch_code = $7, account_number = $8,
		       card_number = $9, iban = $10, owner_name = $11, custodian_party_id = $12, description = $13, is_active = $14, updated_by = $15, updated_at = NOW()
		       WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, in.Code, in.Title, nullable(in.BankName), nullable(in.BranchName), nullable(in.BranchCode), nullable(in.AccountNumber),
			nullable(in.CardNumber), nullable(in.IBAN), nullable(in.OwnerName), in.CustodianPartyID, nullable(in.Description), active, userID)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return a.Get(ctx, tenantID, id)
}

// Delete — فقط حساب بی‌گردش (قبض، چک، انتقال یا سند حسابداری ندارد)؛ وگرنه غیرفعال‌سازی
func (a *Accounts) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	return wrap(pgx.BeginFunc(ctx, a.db, func(tx pgx.Tx) error {
		var detail uuid.UUID
		err := tx.QueryRow(ctx, `SELECT accounting_detail_id FROM cash_accounts WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&detail)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("حساب نقدی یافت نشد")
		}
		if err != nil {
			return err
		}
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM treasury_voucher_lines WHERE cash_account_id = $1)
		                              OR EXISTS (SELECT 1 FROM treasury_cheques WHERE cash_account_id = $1)
		                              OR EXISTS (SELECT 1 FROM journal_line_tafsilis WHERE tafsili_id = $2)`, id, detail).Scan(&used); err != nil {
			return err
		}
		if used {
			return conflict("CASH_ACCOUNT_IN_USE", "این حساب گردش دارد و حذف نمی‌شود؛ می‌توانید آن را غیرفعال کنید")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM cash_accounts WHERE id = $1`, id); err != nil {
			return err
		}
		return a.details.Remove(ctx, tx, tenantID, detail)
	}))
}

const accountCols = `c.id, c.kind, c.code, c.title, COALESCE(c.bank_name, ''), COALESCE(c.branch_name, ''), COALESCE(c.branch_code, ''), COALESCE(c.account_number, ''),
	COALESCE(c.card_number, ''), COALESCE(c.iban, ''), COALESCE(c.owner_name, ''), c.custodian_party_id, COALESCE(p.name, ''), COALESCE(c.description, ''),
	c.accounting_detail_id, t.code, c.is_active, c.created_at, c.opening_balance, c.opening_voucher_id`

const accountFrom = ` FROM cash_accounts c JOIN tafsili_accounts t ON t.id = c.accounting_detail_id LEFT JOIN parties p ON p.id = c.custodian_party_id`

func scanAccount(row pgx.Row) (*CashAccount, error) {
	v := &CashAccount{}
	err := row.Scan(&v.ID, &v.Kind, &v.Code, &v.Title, &v.BankName, &v.BranchName, &v.BranchCode, &v.AccountNumber, &v.CardNumber, &v.IBAN, &v.OwnerName,
		&v.CustodianPartyID, &v.CustodianName, &v.Description, &v.DetailID, &v.DetailCode, &v.IsActive, &v.CreatedAt, &v.OpeningBalance, &v.OpeningVoucherID)
	return v, err
}

func (a *Accounts) withBalances(ctx context.Context, tenantID uuid.UUID, list []*CashAccount) error {
	if len(list) == 0 || a.balances == nil {
		return nil
	}
	ids := make([]uuid.UUID, len(list))
	for i, v := range list {
		ids[i] = v.DetailID
	}
	m, err := a.balances.Balances(ctx, tenantID, ids)
	if err != nil {
		return err
	}
	for _, v := range list {
		v.Balance = m[v.DetailID]
	}
	return nil
}

func (a *Accounts) Get(ctx context.Context, tenantID, id uuid.UUID) (*CashAccount, error) {
	v, err := scanAccount(a.db.QueryRow(ctx, `SELECT `+accountCols+accountFrom+` WHERE c.id = $1 AND c.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("حساب نقدی یافت نشد")
	}
	if err != nil {
		return nil, wrap(err)
	}
	return v, wrap(a.withBalances(ctx, tenantID, []*CashAccount{v}))
}

// List — همه‌ی حساب‌ها (یا یک نوع)، با مانده از Accounting
func (a *Accounts) List(ctx context.Context, tenantID uuid.UUID, kind AccountKind, activeOnly bool) ([]*CashAccount, error) {
	q := `SELECT ` + accountCols + accountFrom + ` WHERE c.tenant_id = $1 AND ($2 = '' OR c.kind = $2) AND (NOT $3 OR c.is_active) ORDER BY c.kind, c.code`
	rows, err := a.db.Query(ctx, q, tenantID, string(kind), activeOnly)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	out := []*CashAccount{}
	for rows.Next() {
		v, err := scanAccount(rows)
		if err != nil {
			return nil, wrap(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	return out, wrap(a.withBalances(ctx, tenantID, out))
}

// accountRef — حساب نقدی فعال همین شرکت از نوع مجاز (در تراکنش)
type accountRef struct {
	ID, Detail uuid.UUID
	Kind       AccountKind
	Title      string
}

func loadAccount(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, allowed ...AccountKind) (*accountRef, error) {
	r := &accountRef{ID: id}
	var active bool
	err := tx.QueryRow(ctx, `SELECT kind, accounting_detail_id, title, is_active FROM cash_accounts WHERE id = $1 AND tenant_id = $2`, id, tenantID).Scan(&r.Kind, &r.Detail, &r.Title, &active)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ruleErr("CASH_ACCOUNT_INVALID", "حساب نقدی یافت نشد")
	}
	if err != nil {
		return nil, err
	}
	if !active {
		return nil, ruleErr("CASH_ACCOUNT_INACTIVE", "حساب «"+r.Title+"» غیرفعال است")
	}
	for _, k := range allowed {
		if r.Kind == k {
			return r, nil
		}
	}
	names := make([]string, len(allowed))
	for i, k := range allowed {
		names[i] = kindLabel[k]
	}
	return nil, ruleErr("CASH_ACCOUNT_KIND_MISMATCH", "حساب «"+r.Title+"» باید "+strings.Join(names, " یا ")+" باشد")
}

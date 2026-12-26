package treasury

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/numbering"
	"github.com/saas-accounting/backend/internal/store/settlement"
	"github.com/shopspring/decimal"
)

// VoucherKind — قبض دریافت یا پرداخت
type VoucherKind string

const (
	Receipt VoucherKind = "receipt"
	Payment VoucherKind = "payment"
)

// Method — روش هر ردیف
type Method string

const (
	MCash        Method = "cash"         // دریافت/پرداخت نقدی (صندوق)
	MPOS         Method = "pos"          // دستگاه کارت‌خوان (بانک)
	MTransfer    Method = "transfer"     // حواله‌ی بانکی دریافتی (بانک)
	MBank        Method = "bank"         // پرداخت بانکی
	MPetty       Method = "petty"        // پرداخت از تنخواه
	MChequeIn    Method = "cheque_in"    // دریافت چک
	MChequeOut   Method = "cheque_out"   // صدور چک
	MChequeSpend Method = "cheque_spend" // خرج چک دریافتی
)

// methods — روش‌های مجاز هر نوع قبض و نوع حساب نقدی هر روش (nil = بی‌حساب نقدی)
var methods = map[VoucherKind]map[Method][]AccountKind{
	Receipt: {MCash: {KindCash}, MPOS: {KindBank}, MTransfer: {KindBank}, MChequeIn: nil},
	Payment: {MBank: {KindBank}, MCash: {KindCash}, MPetty: {KindPetty}, MChequeOut: {KindBank}, MChequeSpend: nil},
}

var voucherTitle = map[VoucherKind]string{Receipt: "قبض دریافت", Payment: "قبض پرداخت"}
var docType = map[VoucherKind]string{Receipt: "TREASURY_RECEIPT", Payment: "TREASURY_PAYMENT"}

type LineInput struct {
	Method        Method          `json:"method"`
	CashAccountID *uuid.UUID      `json:"cash_account_id"`
	Amount        decimal.Decimal `json:"amount"`
	Reference     string          `json:"reference"`
	LineDate      string          `json:"line_date"`
	Description   string          `json:"description"`
	Cheque        *ChequeInput    `json:"cheque"`    // دریافت/صدور چک
	ChequeID      *uuid.UUID      `json:"cheque_id"` // خرج چک
}

type VoucherInput struct {
	Version         int               `json:"version,omitempty"`
	ClientRequestID *uuid.UUID        `json:"client_request_id"`
	Date            string            `json:"voucher_date"`
	PartyID         uuid.UUID         `json:"party_id"`
	Description     string            `json:"description"`
	Lines           []LineInput       `json:"lines"`
	Allocations     []AllocationInput `json:"allocations,omitempty"`
	RegisterShiftID *uuid.UUID        `json:"register_shift_id,omitempty"`
	ManageShift     bool              `json:"-"` // trusted caller authorization; never accepted from JSON
}

// Update replaces a posted voucher atomically while retaining its number and audit history.
// Final journals and POS shift vouchers require their established reversal workflows.
func (v *Vouchers) Update(ctx context.Context, tenantID, userID uuid.UUID, kind VoucherKind, id uuid.UUID, in *VoucherInput) (*Voucher, error) {
	if _, ok := methods[kind]; !ok {
		return nil, ruleErr("VOUCHER_KIND_INVALID", "نوع قبض نامعتبر است")
	}
	if in.Version < 1 {
		return nil, ruleErr("VOUCHER_VERSION_REQUIRED", "نسخه قبض الزامی است")
	}
	err := pgx.BeginFunc(ctx, v.db, func(tx pgx.Tx) error {
		var number int64
		var version int
		var status string
		var journalID *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT voucher_number, version, status, journal_voucher_id FROM treasury_vouchers
			WHERE id=$1 AND tenant_id=$2 AND kind=$3 FOR UPDATE`, id, tenantID, kind).Scan(&number, &version, &status, &journalID)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(voucherTitle[kind] + " یافت نشد")
		}
		if err != nil {
			return err
		}
		if status != "posted" {
			return conflict("VOUCHER_ALREADY_CANCELLED", "قبض ابطال‌شده قابل ویرایش نیست")
		}
		if version != in.Version {
			return conflict("VOUCHER_VERSION_CONFLICT", "این قبض توسط شخص دیگری تغییر کرده است؛ صفحه را تازه‌سازی کنید")
		}
		var linkedShift bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM treasury_shift_cash WHERE voucher_id=$1)`, id).Scan(&linkedShift); err != nil {
			return err
		}
		if linkedShift {
			return conflict("VOUCHER_SHIFT_LINKED", "قبض متصل به شیفت صندوق از این فرم قابل ویرایش نیست")
		}
		if journalID != nil {
			var journalStatus string
			if err := tx.QueryRow(ctx, `SELECT status FROM journal_entries WHERE id=$1 AND tenant_id=$2 FOR UPDATE`, *journalID, tenantID).Scan(&journalStatus); err != nil {
				return err
			}
			if journalStatus != "temp" && journalStatus != "draft" {
				return conflict("VOUCHER_JOURNAL_FINAL", "سند حسابداری این قبض قطعی شده است؛ برای اصلاح از ابطال و ثبت قبض جدید استفاده کنید")
			}
			var matched bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM treasury_statement_lines s JOIN journal_lines l ON l.id=s.journal_line_id
				WHERE l.entry_id=$1)`, *journalID).Scan(&matched); err != nil {
				return err
			}
			if matched {
				return conflict("VOUCHER_RECONCILED", "ردیف حسابداری این قبض به تطبیق بانکی متصل است؛ ابتدا اتصال را بردارید")
			}
		}
		// Release previous cheque effects before validating replacement lines. A failed
		// validation rolls back these changes together with the journal and voucher.
		rows, err := tx.Query(ctx, `SELECT method, cheque_id FROM treasury_voucher_lines WHERE voucher_id=$1 AND cheque_id IS NOT NULL ORDER BY line_no`, id)
		if err != nil {
			return err
		}
		type oldCheque struct {
			method Method
			id     uuid.UUID
		}
		var old []oldCheque
		for rows.Next() {
			var x oldCheque
			if err := rows.Scan(&x.method, &x.id); err != nil {
				rows.Close()
				return err
			}
			old = append(old, x)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, x := range old {
			c, err := lockCheque(ctx, tx, tenantID, x.id)
			if err != nil {
				return err
			}
			e := &event{Date: time.Now(), Voucher: &id, Reason: "ویرایش قبض", User: userID}
			switch x.method {
			case MChequeIn, MChequeOut:
				expected := ChqOnHand
				if x.method == MChequeOut {
					expected = ChqIssued
				}
				if c.Status != expected {
					return conflict("CHEQUE_HAS_OPERATIONS", "چک "+c.Number+" عملیات بعدی دارد؛ ابتدا آن عملیات را برگردانید")
				}
				var events int
				if err := tx.QueryRow(ctx, `SELECT count(*) FROM treasury_cheque_events WHERE cheque_id=$1`, x.id).Scan(&events); err != nil {
					return err
				}
				if events != 1 {
					return conflict("CHEQUE_HAS_OPERATIONS", "چک "+c.Number+" سابقه عملیات بعدی دارد؛ ویرایش قبض ممکن نیست")
				}
				e.Event = "cancelled"
				if err := setStatus(ctx, tx, tenantID, c, ChqCancelled, nil, nil, e); err != nil {
					return err
				}
			case MChequeSpend:
				if c.Status != ChqSpent {
					return conflict("CHEQUE_HAS_OPERATIONS", "وضعیت چک "+c.Number+" تغییر کرده است")
				}
				e.Event = "spend_reversed"
				if err := setStatus(ctx, tx, tenantID, c, ChqOnHand, nil, nil, e); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM treasury_voucher_lines WHERE voucher_id=$1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM treasury_invoice_allocations WHERE voucher_id=$1 AND tenant_id=$2`, id, tenantID); err != nil {
			return err
		}
		date, party, lines, total, err := v.resolve(ctx, tx, tenantID, kind, in)
		if err != nil {
			return err
		}
		allocations, err := v.resolveAllocations(ctx, tx, tenantID, kind, party.ID, total, in.Allocations)
		if err != nil {
			return err
		}
		for _, a := range allocations {
			query := `INSERT INTO treasury_invoice_allocations (tenant_id, voucher_id, ` + a.column + `, amount) VALUES ($1,$2,$3,$4)`
			if _, err := tx.Exec(ctx, query, tenantID, id, a.in.InvoiceID, a.in.Amount); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE treasury_vouchers SET voucher_date=$2, party_id=$3, total_amount=$4,
			description=NULLIF($5,''), version=version+1, updated_by=$6, updated_at=NOW() WHERE id=$1`,
			id, date, party.ID, total, clean(in.Description), userID); err != nil {
			return err
		}
		return v.apply(ctx, tx, tenantID, userID, kind, id, number, date, party, lines, total, clean(in.Description))
	})
	if err != nil {
		return nil, wrap(err)
	}
	return v.Get(ctx, tenantID, kind, id)
}

type AllocationInput struct {
	InvoiceID uuid.UUID       `json:"invoice_id"`
	Amount    decimal.Decimal `json:"amount"`
}

type resolvedAllocation struct {
	in     AllocationInput
	number int64
	column string
}

type Vouchers struct {
	db     *pgxpool.Pool
	poster Poster
}

func NewVouchers(db *pgxpool.Pool, poster Poster) *Vouchers { return &Vouchers{db: db, poster: poster} }

// resolved — ردیف اعتبارسنجی‌شده
type resolved struct {
	in      LineInput
	account *accountRef
	cheque  *chequeRow // خرج چک
	due     time.Time
	issue   *time.Time
	date    *time.Time
}

func (v *Vouchers) resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind VoucherKind, in *VoucherInput) (time.Time, *partyRef, []*resolved, decimal.Decimal, error) {
	total := decimal.Zero
	date, err := parseDate(in.Date, "تاریخ قبض")
	if err != nil {
		return date, nil, nil, total, err
	}
	party, err := loadParty(ctx, tx, tenantID, in.PartyID)
	if err != nil {
		return date, nil, nil, total, err
	}
	if len(in.Lines) == 0 {
		return date, nil, nil, total, ruleErr("VOUCHER_LINES_REQUIRED", "دست‌کم یک ردیف دریافت/پرداخت لازم است")
	}
	spent := map[uuid.UUID]bool{}
	out := make([]*resolved, 0, len(in.Lines))
	for i, l := range in.Lines {
		pre := fmt.Sprintf("ردیف %d: ", i+1)
		allowed, ok := methods[kind][l.Method]
		if !ok {
			return date, nil, nil, total, ruleErr("VOUCHER_METHOD_INVALID", pre+"روش برای "+voucherTitle[kind]+" مجاز نیست")
		}
		if !l.Amount.IsPositive() {
			return date, nil, nil, total, ruleErr("VOUCHER_AMOUNT_INVALID", pre+"مبلغ باید بیشتر از صفر باشد")
		}
		r := &resolved{in: l}
		if allowed != nil {
			if l.CashAccountID == nil {
				return date, nil, nil, total, ruleErr("VOUCHER_ACCOUNT_REQUIRED", pre+"حساب "+kindLabel[allowed[0]]+" را انتخاب کنید")
			}
			if r.account, err = loadAccount(ctx, tx, tenantID, *l.CashAccountID, allowed...); err != nil {
				return date, nil, nil, total, err
			}
		}
		if clean(l.LineDate) != "" {
			d, err := parseDate(l.LineDate, pre+"تاریخ")
			if err != nil {
				return date, nil, nil, total, err
			}
			r.date = &d
		}
		switch l.Method {
		case MChequeIn, MChequeOut:
			if l.Cheque == nil {
				return date, nil, nil, total, ruleErr("CHEQUE_REQUIRED", pre+"مشخصات چک الزامی است")
			}
			if r.due, r.issue, err = l.Cheque.validate(i + 1); err != nil {
				return date, nil, nil, total, err
			}
		case MChequeSpend:
			if l.ChequeID == nil {
				return date, nil, nil, total, ruleErr("CHEQUE_REQUIRED", pre+"چک دریافتی را انتخاب کنید")
			}
			if spent[*l.ChequeID] {
				return date, nil, nil, total, ruleErr("CHEQUE_DUPLICATE_LINE", pre+"این چک دو بار در قبض آمده است")
			}
			spent[*l.ChequeID] = true
			c, err := lockCheque(ctx, tx, tenantID, *l.ChequeID)
			if err != nil {
				return date, nil, nil, total, err
			}
			if c.Direction != "received" || c.Status != ChqOnHand {
				return date, nil, nil, total, conflict("CHEQUE_NOT_SPENDABLE", pre+"فقط چک دریافتیِ نزد صندوق قابل خرج است")
			}
			if c.PartyID == party.ID {
				return date, nil, nil, total, ruleErr("CHEQUE_SPEND_SAME_PARTY", pre+"خرج چک به صادرکننده‌ی خودش مجاز نیست؛ برای استرداد، قبض دریافت آن را ابطال کنید")
			}
			if !c.Amount.Equal(l.Amount) {
				return date, nil, nil, total, ruleErr("CHEQUE_AMOUNT_MISMATCH", pre+"مبلغ ردیف باید برابر مبلغ چک باشد")
			}
			r.cheque = c
		}
		total = total.Add(l.Amount)
		out = append(out, r)
	}
	return date, party, out, total, nil
}

func (v *Vouchers) resolveAllocations(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, kind VoucherKind, partyID uuid.UUID, total decimal.Decimal, inputs []AllocationInput) ([]resolvedAllocation, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	invoiceKind := settlement.Sale
	column := "sale_invoice_id"
	if kind == Payment {
		invoiceKind, column = settlement.Purchase, "purchase_invoice_id"
	}
	ordered := append([]AllocationInput(nil), inputs...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].InvoiceID.String() < ordered[j].InvoiceID.String() })
	seen := make(map[uuid.UUID]bool, len(ordered))
	sum := decimal.Zero
	out := make([]resolvedAllocation, 0, len(ordered))
	for _, a := range ordered {
		if a.InvoiceID == uuid.Nil {
			return nil, ruleErr("VOUCHER_ALLOCATION_INVOICE_REQUIRED", "فاکتور تخصیص قبض را انتخاب کنید")
		}
		if seen[a.InvoiceID] {
			return nil, ruleErr("VOUCHER_ALLOCATION_DUPLICATE", "هر فاکتور فقط یک بار در تخصیص این قبض مجاز است")
		}
		seen[a.InvoiceID] = true
		if !a.Amount.IsPositive() {
			return nil, ruleErr("VOUCHER_ALLOCATION_AMOUNT_INVALID", "مبلغ تخصیص باید بیشتر از صفر باشد")
		}
		snapshot, err := settlement.Lock(ctx, tx, tenantID, invoiceKind, a.InvoiceID)
		if errors.Is(err, settlement.ErrInvoiceNotFound) {
			return nil, ruleErr("VOUCHER_ALLOCATION_INVOICE_INVALID", "فاکتور انتخاب‌شده یافت نشد")
		}
		if err != nil {
			return nil, err
		}
		if snapshot.PartyID != partyID {
			return nil, ruleErr("VOUCHER_ALLOCATION_PARTY_MISMATCH", fmt.Sprintf("طرف حساب فاکتور شماره %d با قبض یکسان نیست", snapshot.Number))
		}
		if a.Amount.GreaterThan(snapshot.Outstanding) {
			return nil, conflict("VOUCHER_ALLOCATION_EXCEEDS_OUTSTANDING", fmt.Sprintf("مبلغ تخصیص فاکتور شماره %d از مانده آن (%s ریال) بیشتر است", snapshot.Number, snapshot.Outstanding.StringFixed(0)))
		}
		sum = sum.Add(a.Amount)
		out = append(out, resolvedAllocation{in: a, number: snapshot.Number, column: column})
	}
	if sum.GreaterThan(total) {
		return nil, ruleErr("VOUCHER_ALLOCATION_EXCEEDS_TOTAL", "جمع تخصیص فاکتورها از مبلغ قبض بیشتر است")
	}
	return out, nil
}

// Create — ثبت قبض در یک تراکنش: شماره، ردیف‌ها، چک‌ها (دریافت/صدور/خرج)، یک سند حسابداری و تاریخچه‌ی چک
func (v *Vouchers) Create(ctx context.Context, tenantID, userID uuid.UUID, kind VoucherKind, in *VoucherInput) (*Voucher, error) {
	if _, ok := methods[kind]; !ok {
		return nil, ruleErr("VOUCHER_KIND_INVALID", "نوع قبض نامعتبر است")
	}
	if in.ClientRequestID != nil { // درخواست تکراری ← همان قبض
		var existing uuid.UUID
		if v.db.QueryRow(ctx, `SELECT id FROM treasury_vouchers WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
			return v.Get(ctx, tenantID, kind, existing)
		}
	}
	var id uuid.UUID
	replayed := false
	err := pgx.BeginFunc(ctx, v.db, func(tx pgx.Tx) error {
		if in.ClientRequestID != nil {
			// درخواست های هم زمان با همان شناسه باید پیش از کنترل مانده سری شوند؛
			// وگرنه درخواست دوم ممکن است تخصیص درخواست اول را ببیند و به جای replay رد شود.
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, tenantID.String()+":"+in.ClientRequestID.String()); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT id FROM treasury_vouchers WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&id); err == nil {
				replayed = true
				return nil
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		date, party, lines, total, err := v.resolve(ctx, tx, tenantID, kind, in)
		if err != nil {
			return err
		}
		allocations, err := v.resolveAllocations(ctx, tx, tenantID, kind, party.ID, total, in.Allocations)
		if err != nil {
			return err
		}
		cash, account, err := prepareShiftCash(ctx, tx, tenantID, userID, in)
		if err != nil {
			return err
		}
		number, err := numbering.Next(ctx, tx, tenantID, "treasury_vouchers", "voucher_number", "kind", string(kind))
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO treasury_vouchers (tenant_id, kind, voucher_number, voucher_date, party_id, total_amount, description,
		       client_request_id, created_by, updated_by) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, $9, $9) RETURNING id`,
			tenantID, kind, number, date, party.ID, total, clean(in.Description), in.ClientRequestID, userID).Scan(&id); err != nil {
			return err
		}
		if in.RegisterShiftID != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO treasury_shift_cash (voucher_id, tenant_id, shift_id, cash_account_id, cash_amount) VALUES ($1,$2,$3,$4,$5)`,
				id, tenantID, *in.RegisterShiftID, account, cash); err != nil {
				return err
			}
		}
		for _, a := range allocations {
			query := `INSERT INTO treasury_invoice_allocations (tenant_id, voucher_id, ` + a.column + `, amount) VALUES ($1,$2,$3,$4)`
			if _, err := tx.Exec(ctx, query, tenantID, id, a.in.InvoiceID, a.in.Amount); err != nil {
				return err
			}
		}
		return v.apply(ctx, tx, tenantID, userID, kind, id, number, date, party, lines, total, clean(in.Description))
	})
	if err != nil {
		var pe *pgconn.PgError
		if in.ClientRequestID != nil && errors.As(err, &pe) && pe.ConstraintName == "treasury_vouchers_request_unique" {
			var existing uuid.UUID
			if v.db.QueryRow(ctx, `SELECT id FROM treasury_vouchers WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
				return v.Get(ctx, tenantID, kind, existing)
			}
		}
		return nil, wrap(err)
	}
	if replayed {
		return v.Get(ctx, tenantID, kind, id)
	}
	return v.Get(ctx, tenantID, kind, id)
}

// apply — ردیف‌ها و چک‌ها، سپس سند حسابداری (یک سند با اجزای تفکیکی) و پیوند سند به رویدادهای چک
func (v *Vouchers) apply(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, kind VoucherKind, id uuid.UUID, number int64,
	date time.Time, party *partyRef, lines []*resolved, total decimal.Decimal, desc string) error {
	req := &pc.Request{DocumentTypeCode: docType[kind], DocumentDate: date, SourceModule: SourceModule, SourceDocumentType: strings.ToUpper(string(kind)),
		SourceDocumentID: id.String(), SourceDocumentNumber: fmt.Sprint(number), ExtraDescription: desc,
		Amounts: map[string]decimal.Decimal{}, Details: map[string]uuid.UUID{"TR_PARTY_TAFS": party.Detail}, Splits: map[string][]pc.Split{}}
	split := func(key string, amount decimal.Decimal, detailKey string, detail uuid.UUID) {
		req.Splits[key] = append(req.Splits[key], pc.Split{Amount: amount, Details: map[string]uuid.UUID{detailKey: detail}})
	}
	add := func(key string, amount decimal.Decimal) { req.Amounts[key] = req.Amounts[key].Add(amount) }
	var chequeEvents []*event
	for i, r := range lines {
		var accountID, chequeID *uuid.UUID
		if r.account != nil {
			accountID = &r.account.ID
		}
		switch r.in.Method {
		case MCash:
			if kind == Receipt {
				split("TR_RCPT_CASH", r.in.Amount, "TR_ACCOUNT_TAFS", r.account.Detail)
			} else {
				split("TR_PAY_CASH", r.in.Amount, "TR_ACCOUNT_TAFS", r.account.Detail)
			}
		case MPOS, MTransfer:
			split("TR_RCPT_BANK", r.in.Amount, "TR_ACCOUNT_TAFS", r.account.Detail)
		case MBank:
			split("TR_PAY_BANK", r.in.Amount, "TR_ACCOUNT_TAFS", r.account.Detail)
		case MPetty:
			split("TR_PAY_PETTY", r.in.Amount, "TR_ACCOUNT_TAFS", r.account.Detail)
		case MChequeIn, MChequeOut:
			c := r.in.Cheque
			dir, status, ev := "received", ChqOnHand, "received"
			if r.in.Method == MChequeOut {
				dir, status, ev = "issued", ChqIssued, "issued"
				add("TR_PAY_CHEQUE_ISSUED", r.in.Amount)
			} else {
				add("TR_RCPT_CHEQUE", r.in.Amount)
			}
			var cid uuid.UUID
			if err := tx.QueryRow(ctx, `INSERT INTO treasury_cheques (tenant_id, direction, cheque_number, sayad_id, amount, issue_date, due_date, bank_name,
			       branch_name, account_number, drawer_name, party_id, phone, cash_account_id, status, origin_voucher_id, description, created_by, updated_by)
			       VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''), $12, NULLIF($13, ''),
			               $14, $15, $16, NULLIF($17, ''), $18, $18) RETURNING id`,
				tenantID, dir, c.Number, c.SayadID, r.in.Amount, r.issue, r.due, clean(c.BankName), clean(c.BranchName), clean(c.AccountNumber),
				clean(c.DrawerName), party.ID, clean(c.Phone), accountID, status, id, clean(c.Description), userID).Scan(&cid); err != nil {
				return err
			}
			chequeID = &cid
			chequeEvents = append(chequeEvents, &event{Cheque: cid, Event: ev, To: status, Date: date, Party: &party.ID, Account: accountID, Voucher: &id, User: userID})
		case MChequeSpend:
			split("TR_PAY_CHEQUE_SPENT", r.in.Amount, "TR_PARTY_TAFS", r.cheque.PartyDetail) // به تفصیلی صادرکننده‌ی چک
			chequeID = &r.cheque.ID
			e := &event{Event: "spent", Date: date, Party: &party.ID, Voucher: &id, User: userID}
			if err := setStatus(ctx, tx, tenantID, r.cheque, ChqSpent, &party.ID, nil, e); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO treasury_voucher_lines (voucher_id, line_no, method, cash_account_id, cheque_id, amount, reference, line_date, description)
		       VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), $8, NULLIF($9, ''))`,
			id, i+1, r.in.Method, accountID, chequeID, r.in.Amount, clean(r.in.Reference), r.date, clean(r.in.Description)); err != nil {
			return err
		}
	}
	if kind == Receipt {
		req.Amounts["TR_RCPT_TOTAL"] = total
	} else {
		req.Amounts["TR_PAY_TOTAL"] = total
	}
	res, err := v.poster.Post(ctx, tx, tenantID, userID, req)
	if err != nil {
		return err
	}
	for _, e := range chequeEvents {
		e.Journal = &res.VoucherID
		if err := logEvent(ctx, tx, tenantID, e); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE treasury_vouchers SET journal_voucher_id = $2 WHERE id = $1`, id, res.VoucherID)
	return err
}

// Cancel — ابطال قبض: چک‌های قبض نباید عملیات بعدی داشته باشند؛ چک دریافتی/صادره ابطال، چک خرج‌شده نزد صندوق
// برمی‌گردد؛ اثر حسابداری با موتور سند باطل (سند موقت) یا معکوس (سند قطعی) می‌شود. قبض حذف نمی‌شود.
func (v *Vouchers) Cancel(ctx context.Context, tenantID, userID uuid.UUID, kind VoucherKind, id uuid.UUID, reason string) (*Voucher, error) {
	reason = clean(reason)
	if reason == "" {
		return nil, ruleErr("VOUCHER_CANCEL_REASON_REQUIRED", "دلیل ابطال را بنویسید")
	}
	err := pgx.BeginFunc(ctx, v.db, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM treasury_vouchers WHERE id = $1 AND tenant_id = $2 AND kind = $3 FOR UPDATE`, id, tenantID, kind).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(voucherTitle[kind] + " یافت نشد")
		}
		if err != nil {
			return err
		}
		if status == "cancelled" {
			return conflict("VOUCHER_ALREADY_CANCELLED", "این قبض قبلاً ابطال شده است")
		}
		if err := lockLinkedShiftForCancel(ctx, tx, tenantID, id); err != nil {
			return err
		}
		today := time.Now()
		rows, err := tx.Query(ctx, `SELECT method, cheque_id FROM treasury_voucher_lines WHERE voucher_id = $1 AND cheque_id IS NOT NULL ORDER BY line_no`, id)
		if err != nil {
			return err
		}
		type cl struct {
			m  Method
			id uuid.UUID
		}
		var cls []cl
		for rows.Next() {
			var x cl
			if err := rows.Scan(&x.m, &x.id); err != nil {
				rows.Close()
				return err
			}
			cls = append(cls, x)
		}
		rows.Close()
		for _, x := range cls {
			c, err := lockCheque(ctx, tx, tenantID, x.id)
			if err != nil {
				return err
			}
			e := &event{Date: today, Voucher: &id, Reason: reason, User: userID}
			switch x.m {
			case MChequeIn:
				if c.Status != ChqOnHand {
					return conflict("CHEQUE_HAS_OPERATIONS", "چک "+c.Number+" پس از دریافت عملیات دیگری داشته است؛ ابتدا آن عملیات را برگردانید")
				}
				e.Event = "cancelled"
				if err := setStatus(ctx, tx, tenantID, c, ChqCancelled, nil, nil, e); err != nil {
					return err
				}
			case MChequeOut:
				if c.Status != ChqIssued {
					return conflict("CHEQUE_HAS_OPERATIONS", "چک صادره‌ی "+c.Number+" وصول یا برگشت شده است و ابطال قبض ممکن نیست")
				}
				e.Event = "cancelled"
				if err := setStatus(ctx, tx, tenantID, c, ChqCancelled, nil, nil, e); err != nil {
					return err
				}
			case MChequeSpend:
				if c.Status != ChqSpent {
					return conflict("CHEQUE_HAS_OPERATIONS", "وضعیت چک "+c.Number+" تغییر کرده است")
				}
				e.Event = "spend_reversed"
				if err := setStatus(ctx, tx, tenantID, c, ChqOnHand, nil, nil, e); err != nil {
					return err
				}
			}
		}
		if _, _, err := v.poster.Reverse(ctx, tx, tenantID, userID, SourceModule, strings.ToUpper(string(kind)), id.String(), today, reason); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE treasury_vouchers SET status = 'cancelled', cancelled_by = $2, cancelled_at = NOW(), cancel_reason = $3,
		       version = version + 1, updated_by = $2, updated_at = NOW() WHERE id = $1`, id, userID, reason)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return v.Get(ctx, tenantID, kind, id)
}

package treasury

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/shopspring/decimal"
)

// عملیات چک — هر عملیات یک گذار ماشین حالت با سند خودکار خودش و رویداد تاریخچه (مدرک مبدأ سند = رویداد)
const (
	OpDeposit = "deposit" // واگذاری به بانک (دریافتی)
	OpCollect = "collect" // وصول (دریافتی)
	OpBounce  = "bounce"  // برگشت (دریافتی یا صادره)
	OpClear   = "clear"   // وصول چک صادره از حساب ما
)

// opRule — گذار مجاز: وضعیت‌های مبدأ، وضعیت مقصد، نوع سند
type opRule struct {
	from    []string
	to, doc string
}

var chequeOps = map[string]map[string]opRule{
	"received": {
		OpDeposit: {[]string{ChqOnHand}, ChqDeposited, "TREASURY_CHEQUE_DEPOSIT"},
		OpCollect: {[]string{ChqOnHand, ChqDeposited}, ChqCollected, "TREASURY_CHEQUE_COLLECT"},
		OpBounce:  {[]string{ChqOnHand, ChqDeposited}, ChqBounced, "TREASURY_CHEQUE_BOUNCE"},
	},
	"issued": {
		OpClear:  {[]string{ChqIssued}, ChqCleared, "TREASURY_CHEQUE_ISSUED_CLEAR"},
		OpBounce: {[]string{ChqIssued}, ChqBounced, "TREASURY_CHEQUE_ISSUED_BOUNCE"},
	},
}

var opTitle = map[string]string{OpDeposit: "واگذاری به بانک", OpCollect: "وصول", OpBounce: "برگشت", OpClear: "وصول"}

// OpInput — ورودی عملیات چک
type OpInput struct {
	Date          string     `json:"date"`
	CashAccountID *uuid.UUID `json:"cash_account_id"` // واگذاری/وصول دریافتی: حساب بانکی
	Reason        string     `json:"reason"`          // برگشت: الزامی
	Description   string     `json:"description"`
	Version       *int       `json:"version"` // اختیاری: جلوگیری از تغییر هم‌زمان
}

type ChequeOps struct {
	db     *pgxpool.Pool
	poster Poster
	read   *Cheques
}

func NewChequeOps(db *pgxpool.Pool, poster Poster) *ChequeOps {
	return &ChequeOps{db: db, poster: poster, read: &Cheques{db: db}}
}

func (o *ChequeOps) lockVersion(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, direction string, version *int) (*chequeRow, error) {
	c, err := lockCheque(ctx, tx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if c.Direction != direction {
		return nil, notFound("چک یافت نشد")
	}
	if version != nil {
		var v int
		if err := tx.QueryRow(ctx, `SELECT version FROM treasury_cheques WHERE id = $1`, id).Scan(&v); err != nil {
			return nil, err
		}
		if v != *version {
			return nil, conflict("CHEQUE_VERSION_CONFLICT", "این چک هم‌زمان تغییر کرده است؛ صفحه را تازه کنید")
		}
	}
	return c, nil
}

// Operate — اجرای یک عملیات روی چک در یک تراکنش: قفل، بررسی گذار، سند حسابداری، وضعیت و رویداد
func (o *ChequeOps) Operate(ctx context.Context, tenantID, userID uuid.UUID, direction string, id uuid.UUID, op string, in *OpInput) (*Cheque, error) {
	rule, ok := chequeOps[direction][op]
	if !ok {
		return nil, ruleErr("CHEQUE_OP_INVALID", "این عملیات برای این نوع چک تعریف نشده است")
	}
	date := time.Now()
	if strings.TrimSpace(in.Date) != "" {
		d, err := parseDate(in.Date, "تاریخ عملیات")
		if err != nil {
			return nil, err
		}
		date = d
	}
	in.Reason = clean(in.Reason)
	if op == OpBounce && in.Reason == "" {
		return nil, ruleErr("CHEQUE_BOUNCE_REASON_REQUIRED", "علت برگشت چک را بنویسید")
	}
	err := pgx.BeginFunc(ctx, o.db, func(tx pgx.Tx) error {
		c, err := o.lockVersion(ctx, tx, tenantID, id, direction, in.Version)
		if err != nil {
			return err
		}
		allowed := false
		for _, s := range rule.from {
			allowed = allowed || c.Status == s
		}
		if !allowed {
			return conflict("CHEQUE_TRANSITION_INVALID", "عملیات «"+opTitle[op]+"» برای چک در وضعیت «"+StatusLabel[c.Status]+"» مجاز نیست")
		}
		ev := &event{ID: uuid.New(), Event: op, Date: date, Party: &c.PartyID, Reason: in.Reason, Description: clean(in.Description), User: userID}
		req := &pc.Request{DocumentTypeCode: rule.doc, DocumentDate: date, SourceModule: SourceModule, SourceDocumentType: "CHEQUE_" + strings.ToUpper(op),
			SourceDocumentID: ev.ID.String(), SourceDocumentNumber: "چک " + c.Number, ExtraDescription: clean(in.Description),
			Amounts: map[string]decimal.Decimal{}, Details: map[string]uuid.UUID{"TR_PARTY_TAFS": c.PartyDetail}}
		fromKey := "TR_CHQ_FROM_HAND"
		if c.Status == ChqDeposited {
			fromKey = "TR_CHQ_FROM_COLLECTION"
		}
		var account *uuid.UUID
		switch {
		case direction == "received" && (op == OpDeposit || op == OpCollect):
			accID := in.CashAccountID
			if accID == nil {
				accID = c.CashAccountID // وصول چکِ واگذارشده: همان بانک واگذاری
			}
			if accID == nil {
				return ruleErr("CHEQUE_BANK_REQUIRED", "حساب بانکی را انتخاب کنید")
			}
			acc, err := loadAccount(ctx, tx, tenantID, *accID, KindBank)
			if err != nil {
				return err
			}
			account = &acc.ID
			if op == OpDeposit {
				req.Amounts["TR_CHQ_AMOUNT"] = c.Amount
			} else {
				req.Details["TR_ACCOUNT_TAFS"] = acc.Detail
				req.Amounts["TR_CHQ_TO_BANK"] = c.Amount
				req.Amounts[fromKey] = c.Amount
			}
		case direction == "received" && op == OpBounce:
			req.Amounts["TR_CHQ_AMOUNT"] = c.Amount
			req.Amounts[fromKey] = c.Amount
		case op == OpClear:
			acc, err := loadAccount(ctx, tx, tenantID, *c.CashAccountID, KindBank)
			if err != nil {
				return err
			}
			req.Details["TR_ACCOUNT_TAFS"] = acc.Detail
			req.Amounts["TR_CHQ_AMOUNT"] = c.Amount
			req.Amounts["TR_CHQ_FROM_BANK"] = c.Amount
		default: // برگشت چک صادره: بدهی به طرف حساب برمی‌گردد
			req.Amounts["TR_CHQ_AMOUNT"] = c.Amount
			req.Amounts["TR_CHQ_PAYABLE_RESTORED"] = c.Amount
		}
		res, err := o.poster.Post(ctx, tx, tenantID, userID, req)
		if err != nil {
			return err
		}
		ev.Journal, ev.Account = &res.VoucherID, account
		return setStatus(ctx, tx, tenantID, c, rule.to, c.HolderPartyID, account, ev)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return o.read.Get(ctx, tenantID, id)
}

// Revert — برگشت آخرین عملیات چک (اشتباه ثبت): سند آن عملیات باطل یا معکوس و چک به وضعیت و حساب پیشین برمی‌گردد.
// فقط آخرین عملیات سنددار؛ رویداد اصلی و برگشت هر دو در تاریخچه می‌مانند.
func (o *ChequeOps) Revert(ctx context.Context, tenantID, userID uuid.UUID, direction string, id uuid.UUID, reason string) (*Cheque, error) {
	reason = clean(reason)
	if reason == "" {
		return nil, ruleErr("CHEQUE_REVERT_REASON_REQUIRED", "دلیل برگشت عملیات را بنویسید")
	}
	err := pgx.BeginFunc(ctx, o.db, func(tx pgx.Tx) error {
		c, err := o.lockVersion(ctx, tx, tenantID, id, direction, nil)
		if err != nil {
			return err
		}
		var evID uuid.UUID
		var evName, from string
		err = tx.QueryRow(ctx, `SELECT id, event, COALESCE(from_status, '') FROM treasury_cheque_events
		                        WHERE cheque_id = $1 AND event NOT IN ('reminder') ORDER BY created_at DESC, id DESC LIMIT 1`, id).Scan(&evID, &evName, &from)
		if errors.Is(err, pgx.ErrNoRows) {
			return conflict("CHEQUE_NOTHING_TO_REVERT", "عملیاتی برای برگشت وجود ندارد")
		}
		if err != nil {
			return err
		}
		if _, ok := chequeOps[direction][evName]; !ok {
			return conflict("CHEQUE_NOTHING_TO_REVERT", "آخرین رویداد این چک عملیات قابل برگشت نیست؛ برای دریافت/صدور/خرج، قبض مربوط را ابطال کنید")
		}
		_, rev, err := o.poster.Reverse(ctx, tx, tenantID, userID, SourceModule, "CHEQUE_"+strings.ToUpper(evName), evID.String(), time.Now(), reason)
		if err != nil {
			return err
		}
		// حساب پیشین: چک دریافتیِ واگذارشده ← بانک واگذاری؛ نزد صندوق ← بی‌حساب؛ صادره ← همان حساب
		var prevAccount *uuid.UUID
		if direction == "issued" {
			prevAccount = c.CashAccountID
		} else if from == ChqDeposited {
			_ = tx.QueryRow(ctx, `SELECT cash_account_id FROM treasury_cheque_events WHERE cheque_id = $1 AND event = 'deposit' AND created_at <
			                      (SELECT created_at FROM treasury_cheque_events WHERE id = $2) ORDER BY created_at DESC LIMIT 1`, id, evID).Scan(&prevAccount)
		}
		if _, err := tx.Exec(ctx, `UPDATE treasury_cheques SET status = $2, cash_account_id = $3, version = version + 1, updated_by = $4, updated_at = NOW() WHERE id = $1`,
			id, from, prevAccount, userID); err != nil {
			return err
		}
		return logEvent(ctx, tx, tenantID, &event{Cheque: id, Event: "reverted", Date: time.Now(), From: c.Status, To: from, Party: &c.PartyID,
			Account: prevAccount, Journal: rev, Reason: reason, Description: "برگشت عملیات «" + opTitle[evName] + "»", User: userID})
	})
	if err != nil {
		return nil, wrap(err)
	}
	return o.read.Get(ctx, tenantID, id)
}

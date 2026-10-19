package treasury

import (
	"context"
	"errors"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// وضعیت‌های چک
const (
	ChqOnHand    = "on_hand"   // دریافتی: نزد صندوق
	ChqDeposited = "deposited" // واگذارشده به بانک (در جریان وصول)
	ChqCollected = "collected" // وصول‌شده
	ChqBounced   = "bounced"   // برگشتی
	ChqSpent     = "spent"     // خرج‌شده
	ChqCancelled = "cancelled" // ابطال‌شده
	ChqIssued    = "issued"    // صادره: صادر و تحویل‌شده
	ChqCleared   = "cleared"   // صادره: وصول‌شده از حساب ما
)

// ChequeInput — مشخصات چک در ردیف قبض
type ChequeInput struct {
	Number        string `json:"cheque_number"`
	SayadID       string `json:"sayad_id"`
	IssueDate     string `json:"issue_date"`
	DueDate       string `json:"due_date"`
	BankName      string `json:"bank_name"`
	BranchName    string `json:"branch_name"`
	AccountNumber string `json:"account_number"`
	DrawerName    string `json:"drawer_name"`
	Phone         string `json:"phone"`
	Description   string `json:"description"`
}

var (
	digits = regexp.MustCompile(`^[0-9]{1,30}$`)
	sayad  = regexp.MustCompile(`^[0-9]{16}$`)
)

func (c *ChequeInput) validate(lineNo int) (due time.Time, issue *time.Time, err error) {
	c.Number, c.SayadID = clean(c.Number), clean(c.SayadID)
	pre := "ردیف " + itoa(lineNo) + ": "
	if !digits.MatchString(c.Number) {
		return due, nil, ruleErr("CHEQUE_NUMBER_INVALID", pre+"شماره‌ی چک باید عدد باشد")
	}
	if c.SayadID != "" && !sayad.MatchString(c.SayadID) {
		return due, nil, ruleErr("CHEQUE_SAYAD_INVALID", pre+"شناسه‌ی صیادی باید ۱۶ رقم باشد")
	}
	if due, err = parseDate(c.DueDate, pre+"تاریخ سررسید چک"); err != nil {
		return due, nil, err
	}
	if clean(c.IssueDate) != "" {
		d, err := parseDate(c.IssueDate, pre+"تاریخ صدور چک")
		if err != nil {
			return due, nil, err
		}
		issue = &d
	}
	return due, issue, nil
}

// chequeRow — چک قفل‌شده در تراکنش
type chequeRow struct {
	ID, PartyID, PartyDetail uuid.UUID
	Direction, Status        string
	Number                   string
	Amount                   decimal.Decimal
	CashAccountID            *uuid.UUID
	HolderPartyID            *uuid.UUID
}

func lockCheque(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) (*chequeRow, error) {
	c := &chequeRow{ID: id}
	err := tx.QueryRow(ctx, `SELECT c.direction, c.status, c.cheque_number, c.amount, c.party_id, p.accounting_detail_id, c.cash_account_id, c.holder_party_id
	                         FROM treasury_cheques c JOIN parties p ON p.id = c.party_id
	                        WHERE c.id = $1 AND c.tenant_id = $2 FOR UPDATE OF c`, id, tenantID).
		Scan(&c.Direction, &c.Status, &c.Number, &c.Amount, &c.PartyID, &c.PartyDetail, &c.CashAccountID, &c.HolderPartyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("چک یافت نشد")
	}
	return c, err
}

// event — یک رویداد تاریخچه‌ی چک
type event struct {
	ID                  uuid.UUID // اختیاری: شناسه‌ی از پیش ساخته (مدرک مبدأ سند عملیات چک)
	Cheque              uuid.UUID
	Event, From, To     string
	Date                time.Time
	Party, Account      *uuid.UUID
	Voucher, Journal    *uuid.UUID
	Reason, Description string
	User                uuid.UUID
}

func logEvent(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, e *event) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	_, err := tx.Exec(ctx, `INSERT INTO treasury_cheque_events (id, tenant_id, cheque_id, event, event_date, from_status, to_status, party_id, cash_account_id,
	       treasury_voucher_id, journal_voucher_id, reason, description, user_id)
	       VALUES ($14, $1, $2, $3, $4, NULLIF($5, ''), $6, $7, $8, $9, $10, NULLIF($11, ''), NULLIF($12, ''), $13)`,
		tenantID, e.Cheque, e.Event, e.Date, e.From, e.To, e.Party, e.Account, e.Voucher, e.Journal, e.Reason, e.Description, e.User, e.ID)
	return err
}

// setStatus — تغییر وضعیت چک قفل‌شده (+ دارنده) و ثبت رویداد
func setStatus(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, c *chequeRow, to string, holder, account *uuid.UUID, e *event) error {
	if _, err := tx.Exec(ctx, `UPDATE treasury_cheques SET status = $2, holder_party_id = $3, cash_account_id = COALESCE($4, cash_account_id),
	       version = version + 1, updated_by = $5, updated_at = NOW() WHERE id = $1`, c.ID, to, holder, account, e.User); err != nil {
		return err
	}
	e.Cheque, e.From, e.To = c.ID, c.Status, to
	c.Status = to
	return logEvent(ctx, tx, tenantID, e)
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

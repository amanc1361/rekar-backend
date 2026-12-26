package treasury

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/shopspring/decimal"
)

type VoucherLine struct {
	LineNo            int             `json:"line_no"`
	Method            Method          `json:"method"`
	CashAccountID     *uuid.UUID      `json:"cash_account_id"`
	AccountTitle      string          `json:"account_title"`
	ChequeID          *uuid.UUID      `json:"cheque_id"`
	ChequeNumber      string          `json:"cheque_number"`
	ChequeDue         *time.Time      `json:"cheque_due_date"`
	ChequeStatus      string          `json:"cheque_status"`
	ChequeBank        string          `json:"cheque_bank"`
	SayadID           string          `json:"sayad_id"`
	ChequeIssue       *time.Time      `json:"cheque_issue_date"`
	ChequeBranch      string          `json:"cheque_branch_name"`
	ChequeAccount     string          `json:"cheque_account_number"`
	ChequeDrawer      string          `json:"cheque_drawer_name"`
	ChequePhone       string          `json:"cheque_phone"`
	ChequeDescription string          `json:"cheque_description"`
	Amount            decimal.Decimal `json:"amount"`
	Reference         string          `json:"reference"`
	LineDate          *time.Time      `json:"line_date"`
	Description       string          `json:"description"`
}

type InvoiceAllocation struct {
	InvoiceID     uuid.UUID       `json:"invoice_id"`
	InvoiceKind   string          `json:"invoice_kind"`
	InvoiceNumber int64           `json:"invoice_number"`
	Amount        decimal.Decimal `json:"amount"`
}

type Voucher struct {
	ID               uuid.UUID           `json:"id"`
	Kind             VoucherKind         `json:"kind"`
	Number           int64               `json:"voucher_number"`
	Date             time.Time           `json:"voucher_date"`
	PartyID          uuid.UUID           `json:"party_id"`
	PartyCode        string              `json:"party_code"`
	PartyName        string              `json:"party_name"`
	Total            decimal.Decimal     `json:"total_amount"`
	Description      string              `json:"description"`
	Status           string              `json:"status"`
	JournalVoucherID *uuid.UUID          `json:"journal_voucher_id"`
	JournalNumber    *int64              `json:"journal_number"`
	JournalStatus    string              `json:"journal_status"`
	Methods          string              `json:"methods"` // خلاصه‌ی روش‌ها در فهرست
	Version          int                 `json:"version"`
	CreatedAt        time.Time           `json:"created_at"`
	CancelledAt      *time.Time          `json:"cancelled_at"`
	CancelReason     string              `json:"cancel_reason"`
	Lines            []VoucherLine       `json:"lines,omitempty"`
	Allocations      []InvoiceAllocation `json:"allocations,omitempty"`
	RegisterShiftID  *uuid.UUID          `json:"register_shift_id,omitempty"`
	RegisterName     string              `json:"register_name,omitempty"`
	ShiftCashAmount  *decimal.Decimal    `json:"shift_cash_amount,omitempty"`
}

const voucherCols = `v.id, v.kind, v.voucher_number, v.voucher_date, v.party_id, p.code, p.name, v.total_amount, COALESCE(v.description, ''), v.status,
	v.journal_voucher_id, j.document_number, COALESCE(j.status::text, ''),
	COALESCE((SELECT string_agg(DISTINCT l.method, ',') FROM treasury_voucher_lines l WHERE l.voucher_id = v.id), ''),
	v.version, v.created_at, v.cancelled_at, COALESCE(v.cancel_reason, '')`

const voucherFrom = ` FROM treasury_vouchers v JOIN parties p ON p.id = v.party_id
	LEFT JOIN journal_entries j ON j.id = (SELECT id FROM journal_entries WHERE source_module = 'TREASURY' AND source_document_id = v.id::text
	                                         AND source_document_type = UPPER(v.kind) AND deleted_at IS NULL ORDER BY (status <> 'voided') DESC, created_at DESC LIMIT 1)`

func scanVoucher(row pgx.Row) (*Voucher, error) {
	v := &Voucher{}
	var num *int
	err := row.Scan(&v.ID, &v.Kind, &v.Number, &v.Date, &v.PartyID, &v.PartyCode, &v.PartyName, &v.Total, &v.Description, &v.Status,
		&v.JournalVoucherID, &num, &v.JournalStatus, &v.Methods, &v.Version, &v.CreatedAt, &v.CancelledAt, &v.CancelReason)
	if num != nil {
		n := int64(*num)
		v.JournalNumber = &n
	}
	return v, err
}

func (v *Vouchers) Get(ctx context.Context, tenantID uuid.UUID, kind VoucherKind, id uuid.UUID) (*Voucher, error) {
	out, err := scanVoucher(v.db.QueryRow(ctx, `SELECT `+voucherCols+voucherFrom+` WHERE v.id = $1 AND v.tenant_id = $2 AND v.kind = $3`, id, tenantID, kind))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound(voucherTitle[kind] + " یافت نشد")
	}
	if err != nil {
		return nil, wrap(err)
	}
	var shiftID uuid.UUID
	var cash decimal.Decimal
	err = v.db.QueryRow(ctx, `SELECT c.shift_id, c.cash_amount, r.name FROM treasury_shift_cash c
		JOIN register_shifts s ON s.id=c.shift_id AND s.tenant_id=c.tenant_id
		JOIN cash_registers r ON r.id=s.register_id AND r.tenant_id=s.tenant_id
		WHERE c.voucher_id=$1 AND c.tenant_id=$2`, id, tenantID).Scan(&shiftID, &cash, &out.RegisterName)
	if err == nil {
		out.RegisterShiftID, out.ShiftCashAmount = &shiftID, &cash
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, wrap(err)
	}
	rows, err := v.db.Query(ctx, `SELECT l.line_no, l.method, l.cash_account_id, COALESCE(a.title, ''), l.cheque_id, COALESCE(c.cheque_number, ''), c.due_date,
	       COALESCE(c.status, ''), COALESCE(c.bank_name, ''), COALESCE(c.sayad_id, ''), c.issue_date,
	       COALESCE(c.branch_name, ''), COALESCE(c.account_number, ''), COALESCE(c.drawer_name, ''), COALESCE(c.phone, ''), COALESCE(c.description, ''),
	       l.amount, COALESCE(l.reference, ''), l.line_date, COALESCE(l.description, '')
	  FROM treasury_voucher_lines l LEFT JOIN cash_accounts a ON a.id = COALESCE(l.cash_account_id, (SELECT cash_account_id FROM treasury_cheques WHERE id = l.cheque_id))
	  LEFT JOIN treasury_cheques c ON c.id = l.cheque_id WHERE l.voucher_id = $1 ORDER BY l.line_no`, id)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var l VoucherLine
		if err := rows.Scan(&l.LineNo, &l.Method, &l.CashAccountID, &l.AccountTitle, &l.ChequeID, &l.ChequeNumber, &l.ChequeDue, &l.ChequeStatus,
			&l.ChequeBank, &l.SayadID, &l.ChequeIssue, &l.ChequeBranch, &l.ChequeAccount, &l.ChequeDrawer, &l.ChequePhone, &l.ChequeDescription,
			&l.Amount, &l.Reference, &l.LineDate, &l.Description); err != nil {
			return nil, wrap(err)
		}
		out.Lines = append(out.Lines, l)
	}
	if err := rows.Err(); err != nil {
		return nil, wrap(err)
	}
	rows.Close()
	rows, err = v.db.Query(ctx, `SELECT COALESCE(a.sale_invoice_id, a.purchase_invoice_id),
	       CASE WHEN a.sale_invoice_id IS NOT NULL THEN 'sale' ELSE 'purchase' END,
	       COALESCE(s.invoice_number, p.invoice_number), a.amount
	  FROM treasury_invoice_allocations a
	  LEFT JOIN sale_invoices s ON s.id = a.sale_invoice_id
	  LEFT JOIN purchase_invoices p ON p.id = a.purchase_invoice_id
	 WHERE a.voucher_id = $1 AND a.tenant_id = $2 ORDER BY a.created_at, a.id`, id, tenantID)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var a InvoiceAllocation
		if err := rows.Scan(&a.InvoiceID, &a.InvoiceKind, &a.InvoiceNumber, &a.Amount); err != nil {
			return nil, wrap(err)
		}
		out.Allocations = append(out.Allocations, a)
	}
	return out, wrap(rows.Err())
}

var VoucherListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"voucher_number": {SQL: "v.voucher_number", Kind: listquery.Number},
		"voucher_date":   {SQL: "v.voucher_date", Kind: listquery.Date},
		"party_name":     {SQL: "p.name", Kind: listquery.Text},
		"total_amount":   {SQL: "v.total_amount", Kind: listquery.Number},
		"status":         {SQL: "v.status", Kind: listquery.Enum},
	},
	DefaultSort: "voucher_number",
	TieBreaker:  "v.id",
}

// List — جست‌وجو: شماره، نام/کد طرف حساب، شرح؛ فیلتر طرف حساب
func (v *Vouchers) List(ctx context.Context, tenantID uuid.UUID, kind VoucherKind, q *listquery.Query, search string, partyID *uuid.UUID) ([]*Voucher, int64, error) {
	conds, args := q.Where(3)
	args = append([]any{tenantID, kind}, args...)
	where := ` WHERE v.tenant_id = $1 AND v.kind = $2`
	for _, c := range conds {
		where += " AND " + c
	}
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (v.voucher_number::text ILIKE $%[1]d OR p.name ILIKE $%[1]d OR p.code ILIKE $%[1]d OR v.description ILIKE $%[1]d)`, len(args))
	}
	if partyID != nil {
		args = append(args, *partyID)
		where += fmt.Sprintf(` AND v.party_id = $%d`, len(args))
	}
	var total int64
	if err := v.db.QueryRow(ctx, `SELECT count(*) FROM treasury_vouchers v JOIN parties p ON p.id = v.party_id`+where, args...).Scan(&total); err != nil {
		return nil, 0, wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := v.db.Query(ctx, `SELECT `+voucherCols+voucherFrom+where+q.OrderBy()+` `+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*Voucher{}
	for rows.Next() {
		x, err := scanVoucher(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, x)
	}
	return out, total, wrap(rows.Err())
}

// Cheque — چک با تاریخچه
type Cheque struct {
	ID            uuid.UUID       `json:"id"`
	Direction     string          `json:"direction"`
	Number        string          `json:"cheque_number"`
	SayadID       string          `json:"sayad_id"`
	Amount        decimal.Decimal `json:"amount"`
	IssueDate     *time.Time      `json:"issue_date"`
	DueDate       time.Time       `json:"due_date"`
	BankName      string          `json:"bank_name"`
	BranchName    string          `json:"branch_name"`
	AccountNumber string          `json:"account_number"`
	DrawerName    string          `json:"drawer_name"`
	PartyID       uuid.UUID       `json:"party_id"`
	PartyName     string          `json:"party_name"`
	Phone         string          `json:"phone"`
	CashAccountID *uuid.UUID      `json:"cash_account_id"`
	AccountTitle  string          `json:"account_title"`
	HolderPartyID *uuid.UUID      `json:"holder_party_id"`
	HolderName    string          `json:"holder_name"`
	Status        string          `json:"status"`
	OriginVoucher *uuid.UUID      `json:"origin_voucher_id"`
	Description   string          `json:"description"`
	Version       int             `json:"version"`
	Events        []ChequeEvent   `json:"events,omitempty"`
}

type ChequeEvent struct {
	Event       string     `json:"event"`
	Date        time.Time  `json:"event_date"`
	From        string     `json:"from_status"`
	To          string     `json:"to_status"`
	PartyName   string     `json:"party_name"`
	Account     string     `json:"account_title"`
	VoucherID   *uuid.UUID `json:"treasury_voucher_id"`
	JournalID   *uuid.UUID `json:"journal_voucher_id"`
	Reason      string     `json:"reason"`
	Description string     `json:"description"`
	UserName    string     `json:"user_name"`
	CreatedAt   time.Time  `json:"created_at"`
}

const chequeCols = `c.id, c.direction, c.cheque_number, COALESCE(c.sayad_id, ''), c.amount, c.issue_date, c.due_date, COALESCE(c.bank_name, ''),
	COALESCE(c.branch_name, ''), COALESCE(c.account_number, ''), COALESCE(c.drawer_name, ''), c.party_id, p.name, COALESCE(c.phone, ''), c.cash_account_id,
	COALESCE(a.title, ''), c.holder_party_id, COALESCE(h.name, ''), c.status, c.origin_voucher_id, COALESCE(c.description, ''), c.version`

const chequeFrom = ` FROM treasury_cheques c JOIN parties p ON p.id = c.party_id LEFT JOIN cash_accounts a ON a.id = c.cash_account_id
	LEFT JOIN parties h ON h.id = c.holder_party_id`

func scanCheque(row pgx.Row) (*Cheque, error) {
	c := &Cheque{}
	err := row.Scan(&c.ID, &c.Direction, &c.Number, &c.SayadID, &c.Amount, &c.IssueDate, &c.DueDate, &c.BankName, &c.BranchName, &c.AccountNumber,
		&c.DrawerName, &c.PartyID, &c.PartyName, &c.Phone, &c.CashAccountID, &c.AccountTitle, &c.HolderPartyID, &c.HolderName, &c.Status,
		&c.OriginVoucher, &c.Description, &c.Version)
	return c, err
}

// Cheques — خواندن چک‌ها و تاریخچه
type Cheques struct {
	db interface {
		QueryRow(context.Context, string, ...any) pgx.Row
		Query(context.Context, string, ...any) (pgx.Rows, error)
	}
}

func (s *Cheques) Get(ctx context.Context, tenantID, id uuid.UUID) (*Cheque, error) {
	c, err := scanCheque(s.db.QueryRow(ctx, `SELECT `+chequeCols+chequeFrom+` WHERE c.id = $1 AND c.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("چک یافت نشد")
	}
	if err != nil {
		return nil, wrap(err)
	}
	rows, err := s.db.Query(ctx, `SELECT e.event, e.event_date, COALESCE(e.from_status, ''), e.to_status, COALESCE(p.name, ''), COALESCE(a.title, ''),
	       e.treasury_voucher_id, e.journal_voucher_id, COALESCE(e.reason, ''), COALESCE(e.description, ''), COALESCE(u.full_name, ''), e.created_at
	  FROM treasury_cheque_events e LEFT JOIN parties p ON p.id = e.party_id LEFT JOIN cash_accounts a ON a.id = e.cash_account_id
	  LEFT JOIN users u ON u.id = e.user_id WHERE e.cheque_id = $1 ORDER BY e.created_at, e.id`, id)
	if err != nil {
		return nil, wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		var e ChequeEvent
		if err := rows.Scan(&e.Event, &e.Date, &e.From, &e.To, &e.PartyName, &e.Account, &e.VoucherID, &e.JournalID, &e.Reason, &e.Description, &e.UserName, &e.CreatedAt); err != nil {
			return nil, wrap(err)
		}
		c.Events = append(c.Events, e)
	}
	return c, wrap(rows.Err())
}

var ChequeListSpec = listquery.Spec{
	Columns: map[string]listquery.Column{
		"cheque_number": {SQL: "c.cheque_number", Kind: listquery.Text},
		"due_date":      {SQL: "c.due_date", Kind: listquery.Date},
		"amount":        {SQL: "c.amount", Kind: listquery.Number},
		"party_name":    {SQL: "p.name", Kind: listquery.Text},
		"bank_name":     {SQL: "c.bank_name", Kind: listquery.Text},
		"status":        {SQL: "c.status", Kind: listquery.Enum},
	},
	DefaultSort: "due_date",
	TieBreaker:  "c.id",
}

// List — چک‌های یک جهت (received | issued)؛ جست‌وجو: شماره، صیادی، طرف حساب، صادرکننده
func (s *Cheques) List(ctx context.Context, tenantID uuid.UUID, direction string, q *listquery.Query, search string) ([]*Cheque, int64, error) {
	conds, args := q.Where(3)
	args = append([]any{tenantID, direction}, args...)
	where := ` WHERE c.tenant_id = $1 AND c.direction = $2`
	for _, c := range conds {
		where += " AND " + c
	}
	if t := strings.TrimSpace(search); t != "" {
		args = append(args, "%"+t+"%")
		where += fmt.Sprintf(` AND (c.cheque_number ILIKE $%[1]d OR c.sayad_id ILIKE $%[1]d OR p.name ILIKE $%[1]d OR c.drawer_name ILIKE $%[1]d)`, len(args))
	}
	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*)`+chequeFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := s.db.Query(ctx, `SELECT `+chequeCols+chequeFrom+where+q.OrderBy()+` `+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*Cheque{}
	for rows.Next() {
		c, err := scanCheque(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, c)
	}
	return out, total, wrap(rows.Err())
}

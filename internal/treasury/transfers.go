package treasury

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/listquery"
	"github.com/saas-accounting/backend/internal/shared/numbering"
	"github.com/shopspring/decimal"
)

// انتقال وجه داخلی — یک عملیات واحد بین دو حساب نقدی همان شرکت، با یک سند (مقصد بدهکار، مبدأ بستانکار با
// کارمزد، کارمزد به هزینه)؛ به دو قبض دریافت و پرداخت تبدیل نمی‌شود.

var trfIn = map[AccountKind]string{KindBank: "TR_TRF_IN_BANK", KindCash: "TR_TRF_IN_CASH", KindPetty: "TR_TRF_IN_PETTY"}
var trfOut = map[AccountKind]string{KindBank: "TR_TRF_OUT_BANK", KindCash: "TR_TRF_OUT_CASH", KindPetty: "TR_TRF_OUT_PETTY"}

type TransferInput struct {
	ClientRequestID *uuid.UUID      `json:"client_request_id"`
	Date            string          `json:"transfer_date"`
	SourceAccountID uuid.UUID       `json:"source_account_id"`
	DestAccountID   uuid.UUID       `json:"dest_account_id"`
	Amount          decimal.Decimal `json:"amount"`
	Fee             decimal.Decimal `json:"fee"`
	Reference       string          `json:"reference"`
	Description     string          `json:"description"`
}

type Transfer struct {
	ID               uuid.UUID       `json:"id"`
	Number           int64           `json:"transfer_number"`
	Date             time.Time       `json:"transfer_date"`
	SourceAccountID  uuid.UUID       `json:"source_account_id"`
	SourceTitle      string          `json:"source_title"`
	SourceKind       AccountKind     `json:"source_kind"`
	DestAccountID    uuid.UUID       `json:"dest_account_id"`
	DestTitle        string          `json:"dest_title"`
	DestKind         AccountKind     `json:"dest_kind"`
	Amount           decimal.Decimal `json:"amount"`
	Fee              decimal.Decimal `json:"fee"`
	Reference        string          `json:"reference"`
	Description      string          `json:"description"`
	Status           string          `json:"status"`
	JournalVoucherID *uuid.UUID      `json:"journal_voucher_id"`
	UserName         string          `json:"user_name"`
	CreatedAt        time.Time       `json:"created_at"`
	CancelledAt      *time.Time      `json:"cancelled_at"`
	CancelReason     string          `json:"cancel_reason"`
}

type Transfers struct {
	db     *pgxpool.Pool
	poster Poster
}

func NewTransfers(db *pgxpool.Pool, poster Poster) *Transfers {
	return &Transfers{db: db, poster: poster}
}

func (t *Transfers) Create(ctx context.Context, tenantID, userID uuid.UUID, in *TransferInput) (*Transfer, error) {
	if in.ClientRequestID != nil {
		var existing uuid.UUID
		if t.db.QueryRow(ctx, `SELECT id FROM treasury_transfers WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
			return t.Get(ctx, tenantID, existing)
		}
	}
	if !in.Amount.IsPositive() {
		return nil, ruleErr("TRANSFER_AMOUNT_INVALID", "مبلغ انتقال باید بیشتر از صفر باشد")
	}
	if in.Fee.IsNegative() {
		return nil, ruleErr("TRANSFER_FEE_INVALID", "کارمزد نمی‌تواند منفی باشد")
	}
	if in.SourceAccountID == in.DestAccountID {
		return nil, ruleErr("TRANSFER_SAME_ACCOUNT", "حساب مبدأ و مقصد نباید یکسان باشند")
	}
	date, err := parseDate(in.Date, "تاریخ انتقال")
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	err = pgx.BeginFunc(ctx, t.db, func(tx pgx.Tx) error {
		all := []AccountKind{KindBank, KindCash, KindPetty}
		src, err := loadAccount(ctx, tx, tenantID, in.SourceAccountID, all...)
		if err != nil {
			return err
		}
		dst, err := loadAccount(ctx, tx, tenantID, in.DestAccountID, all...)
		if err != nil {
			return err
		}
		number, err := numbering.Next(ctx, tx, tenantID, "treasury_transfers", "transfer_number", "", "")
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO treasury_transfers (tenant_id, transfer_number, transfer_date, source_account_id, dest_account_id, amount, fee,
		       reference, description, client_request_id, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, NULLIF($8, ''), NULLIF($9, ''), $10, $11) RETURNING id`,
			tenantID, number, date, src.ID, dst.ID, in.Amount, in.Fee, clean(in.Reference), clean(in.Description), in.ClientRequestID, userID).Scan(&id); err != nil {
			return err
		}
		res, err := t.poster.Post(ctx, tx, tenantID, userID, &pc.Request{DocumentTypeCode: "TREASURY_TRANSFER", DocumentDate: date,
			SourceModule: SourceModule, SourceDocumentType: "TRANSFER", SourceDocumentID: id.String(),
			SourceDocumentNumber: fmt.Sprintf("انتقال وجه داخلی %d", number), ExtraDescription: clean(in.Description),
			Amounts: map[string]decimal.Decimal{trfIn[dst.Kind]: in.Amount, trfOut[src.Kind]: in.Amount.Add(in.Fee), "TR_TRF_FEE": in.Fee},
			Details: map[string]uuid.UUID{"TR_SRC_TAFS": src.Detail, "TR_DEST_TAFS": dst.Detail}})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE treasury_transfers SET journal_voucher_id = $2 WHERE id = $1`, id, res.VoucherID)
		return err
	})
	if err != nil {
		var pe *pgconn.PgError
		if in.ClientRequestID != nil && errors.As(err, &pe) && pe.ConstraintName == "treasury_transfers_request_unique" {
			var existing uuid.UUID
			if t.db.QueryRow(ctx, `SELECT id FROM treasury_transfers WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
				return t.Get(ctx, tenantID, existing)
			}
		}
		return nil, wrap(err)
	}
	return t.Get(ctx, tenantID, id)
}

// Cancel — ابطال: سند باطل (موقت) یا معکوس (قطعی)؛ انتقال حذف نمی‌شود
func (t *Transfers) Cancel(ctx context.Context, tenantID, userID, id uuid.UUID, reason string) (*Transfer, error) {
	reason = clean(reason)
	if reason == "" {
		return nil, ruleErr("TRANSFER_CANCEL_REASON_REQUIRED", "دلیل ابطال را بنویسید")
	}
	err := pgx.BeginFunc(ctx, t.db, func(tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `SELECT status FROM treasury_transfers WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("انتقال وجه داخلی یافت نشد")
		}
		if err != nil {
			return err
		}
		if status == "cancelled" {
			return conflict("TRANSFER_ALREADY_CANCELLED", "این انتقال قبلاً ابطال شده است")
		}
		if _, _, err := t.poster.Reverse(ctx, tx, tenantID, userID, SourceModule, "TRANSFER", id.String(), time.Now(), reason); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE treasury_transfers SET status = 'cancelled', cancelled_by = $2, cancelled_at = NOW(), cancel_reason = $3 WHERE id = $1`, id, userID, reason)
		return err
	})
	if err != nil {
		return nil, wrap(err)
	}
	return t.Get(ctx, tenantID, id)
}

const transferCols = `t.id, t.transfer_number, t.transfer_date, t.source_account_id, s.title, s.kind, t.dest_account_id, d.title, d.kind, t.amount, t.fee,
	COALESCE(t.reference, ''), COALESCE(t.description, ''), t.status, t.journal_voucher_id, COALESCE(u.full_name, ''), t.created_at, t.cancelled_at, COALESCE(t.cancel_reason, '')`

const transferFrom = ` FROM treasury_transfers t JOIN cash_accounts s ON s.id = t.source_account_id JOIN cash_accounts d ON d.id = t.dest_account_id
	LEFT JOIN users u ON u.id = t.created_by`

func scanTransfer(row pgx.Row) (*Transfer, error) {
	x := &Transfer{}
	err := row.Scan(&x.ID, &x.Number, &x.Date, &x.SourceAccountID, &x.SourceTitle, &x.SourceKind, &x.DestAccountID, &x.DestTitle, &x.DestKind,
		&x.Amount, &x.Fee, &x.Reference, &x.Description, &x.Status, &x.JournalVoucherID, &x.UserName, &x.CreatedAt, &x.CancelledAt, &x.CancelReason)
	return x, err
}

func (t *Transfers) Get(ctx context.Context, tenantID, id uuid.UUID) (*Transfer, error) {
	x, err := scanTransfer(t.db.QueryRow(ctx, `SELECT `+transferCols+transferFrom+` WHERE t.id = $1 AND t.tenant_id = $2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("انتقال وجه داخلی یافت نشد")
	}
	return x, wrap(err)
}

var TransferListSpec = listquery.Spec{Columns: map[string]listquery.Column{
	"transfer_number": {SQL: "t.transfer_number", Kind: listquery.Number}, "transfer_date": {SQL: "t.transfer_date", Kind: listquery.Date},
	"amount": {SQL: "t.amount", Kind: listquery.Number}, "status": {SQL: "t.status", Kind: listquery.Enum},
	"source_title": {SQL: "s.title", Kind: listquery.Text}, "dest_title": {SQL: "d.title", Kind: listquery.Text}},
	DefaultSort: "transfer_number", TieBreaker: "t.id"}

func (t *Transfers) List(ctx context.Context, tenantID uuid.UUID, q *listquery.Query, search string) ([]*Transfer, int64, error) {
	conds, args := q.Where(2)
	args = append([]any{tenantID}, args...)
	where := ` WHERE t.tenant_id = $1`
	for _, c := range conds {
		where += " AND " + c
	}
	if s := strings.TrimSpace(search); s != "" {
		args = append(args, "%"+s+"%")
		where += fmt.Sprintf(` AND (t.transfer_number::text ILIKE $%[1]d OR t.reference ILIKE $%[1]d OR t.description ILIKE $%[1]d)`, len(args))
	}
	var total int64
	if err := t.db.QueryRow(ctx, `SELECT count(*)`+transferFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, wrap(err)
	}
	limit, largs := q.LimitOffset(len(args) + 1)
	rows, err := t.db.Query(ctx, `SELECT `+transferCols+transferFrom+where+q.OrderBy()+` `+limit, append(args, largs...)...)
	if err != nil {
		return nil, 0, wrap(err)
	}
	defer rows.Close()
	out := []*Transfer{}
	for rows.Next() {
		x, err := scanTransfer(rows)
		if err != nil {
			return nil, 0, wrap(err)
		}
		out = append(out, x)
	}
	return out, total, wrap(rows.Err())
}

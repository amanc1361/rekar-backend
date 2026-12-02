package shop

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/shopspring/decimal"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type CustomerReturnRequest struct {
	ID              uuid.UUID            `json:"id"`
	OrderID         uuid.UUID            `json:"order_id"`
	OrderNumber     int64                `json:"order_number"`
	Reason          string               `json:"reason"`
	Status          string               `json:"status"`
	AdminNote       string               `json:"admin_note"`
	ReviewedAt      *time.Time           `json:"reviewed_at,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
	Lines           []CustomerReturnLine `json:"lines"`
	ReturnID        *uuid.UUID           `json:"return_id"`
	RefundAmount    decimal.Decimal      `json:"refund_amount"`
	RefundID        *uuid.UUID           `json:"refund_id"`
	RefundReference string               `json:"refund_reference"`
}

const customerReturnCols = `r.id,r.order_id,o.order_number,r.reason,r.status,r.admin_note,r.reviewed_at,r.created_at,r.lines,r.return_id,r.refund_amount,r.refund_id,r.refund_reference`

func scanCustomerReturn(row pgx.Row) (*CustomerReturnRequest, error) {
	var out CustomerReturnRequest
	var raw []byte
	err := row.Scan(&out.ID, &out.OrderID, &out.OrderNumber, &out.Reason, &out.Status, &out.AdminNote, &out.ReviewedAt, &out.CreatedAt, &raw, &out.ReturnID, &out.RefundAmount, &out.RefundID, &out.RefundReference)
	if err == nil {
		out.Lines, err = decodeReturnLines(raw)
	}
	return &out, err
}

func (s *Service) CreateCustomerReturnRequest(ctx context.Context, subdomain, secret string, orderID uuid.UUID, reason string, selection ...[]CustomerReturnLine) (*CustomerReturnRequest, error) {
	mobile, err := s.customerSession(ctx, subdomain, secret)
	if err != nil {
		return nil, err
	}
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 10 || len([]rune(reason)) > 1000 {
		return nil, rule("RETURN_REASON", "دلیل مرجوعی باید بین ۱۰ تا ۱۰۰۰ نویسه باشد")
	}
	var sessionID uuid.UUID
	if err := s.db.QueryRow(ctx, `SELECT id FROM storefront_customer_sessions WHERE tenant_id=$1 AND token_hash=$2 AND revoked_at IS NULL AND expires_at>NOW()`, tenantID, customerSessionHash(secret)).Scan(&sessionID); err != nil {
		return nil, apperror.New("CUSTOMER_UNAUTHORIZED", "نشست مشتری معتبر نیست", 401)
	}
	var status string
	var invoiceID *uuid.UUID
	if err := s.db.QueryRow(ctx, `SELECT status,invoice_id FROM shop_orders WHERE id=$1 AND tenant_id=$2 AND mobile=$3`, orderID, tenantID, mobile).Scan(&status, &invoiceID); errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "سفارش یافت نشد", 404)
	} else if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if invoiceID == nil || (status != "shipped" && status != "delivered") {
		return nil, rule("RETURN_NOT_ELIGIBLE", "این سفارش در حال حاضر قابل درخواست مرجوعی نیست")
	}
	lines := []CustomerReturnLine{}
	if len(selection) > 0 {
		lines = selection[0]
	}
	if lines == nil {
		lines = []CustomerReturnLine{}
	}
	if s.returns != nil {
		available, err := s.CustomerReturnable(ctx, subdomain, secret, orderID)
		if err != nil {
			return nil, err
		}
		remaining := map[uuid.UUID]decimal.Decimal{}
		for _, line := range available {
			if line.RemainingReturnable.IsPositive() {
				remaining[line.VariantID] = line.RemainingReturnable
			}
		}
		if len(lines) == 0 {
			for variant, qty := range remaining {
				lines = append(lines, CustomerReturnLine{VariantID: variant, Quantity: qty})
			}
		}
		seen := map[uuid.UUID]bool{}
		for _, line := range lines {
			qty, ok := remaining[line.VariantID]
			if !ok || seen[line.VariantID] || !line.Quantity.IsPositive() || line.Quantity.GreaterThan(qty) {
				return nil, rule("RETURN_QUANTITY", "اقلام یا مقدار مرجوعی معتبر نیست")
			}
			seen[line.VariantID] = true
		}
		if len(lines) == 0 || len(lines) > 100 {
			return nil, rule("RETURN_EMPTY", "کالای قابل برگشت وجود ندارد")
		}
	} else if len(lines) > 0 {
		return nil, rule("RETURN_DISABLED", "سرویس مرجوعی فعال نیست")
	}
	raw, err := json.Marshal(lines)
	if err != nil {
		return nil, err
	}
	var id uuid.UUID
	if err := s.db.QueryRow(ctx, `INSERT INTO storefront_return_requests (tenant_id,order_id,customer_session_id,reason,lines) SELECT $1,$2,$3,$4,$5 WHERE NOT EXISTS(SELECT 1 FROM storefront_return_requests WHERE tenant_id=$1 AND order_id=$2 AND status IN ('pending','processing')) RETURNING id`, tenantID, orderID, sessionID, reason, raw).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("RETURN_PENDING", "برای این سفارش یک درخواست در حال بررسی وجود دارد", 409)
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "storefront_return_requests_pending_uq" {
			return nil, apperror.New("RETURN_PENDING", "برای این سفارش یک درخواست در انتظار بررسی وجود دارد", 409)
		}
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return scanCustomerReturn(s.db.QueryRow(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.id=$1`, id))
}

func (s *Service) CustomerReturnRequests(ctx context.Context, subdomain, secret string) ([]CustomerReturnRequest, error) {
	mobile, err := s.customerSession(ctx, subdomain, secret)
	if err != nil {
		return nil, err
	}
	tenantID, _, err := s.shopTenant(ctx, subdomain)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.tenant_id=$1 AND o.mobile=$2 ORDER BY r.created_at DESC`, tenantID, mobile)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []CustomerReturnRequest{}
	for rows.Next() {
		item, err := scanCustomerReturn(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (s *Service) ReturnRequests(ctx context.Context, tenantID uuid.UUID, status string) ([]CustomerReturnRequest, error) {
	rows, err := s.db.Query(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.tenant_id=$1 AND ($2='' OR r.status=$2) ORDER BY r.created_at DESC LIMIT 200`, tenantID, status)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []CustomerReturnRequest{}
	for rows.Next() {
		item, err := scanCustomerReturn(rows)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, *item)
	}
	return out, rows.Err()
}

func (s *Service) ReviewReturnRequest(ctx context.Context, tenantID, userID, id uuid.UUID, approve bool, note string) (*CustomerReturnRequest, error) {
	// Serialize reviews without holding a row lock while the returns engine runs
	// its own transactions. A row lock here would deadlock with those writes.
	conn, err := s.db.Acquire(ctx)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1, 0))`, id.String()); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, id.String()) //nolint:errcheck

	item, err := scanCustomerReturn(conn.QueryRow(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.id=$1 AND r.tenant_id=$2`, id, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New("NOT_FOUND", "درخواست مرجوعی یافت نشد", 404)
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	if item.Status == "approved" || item.Status == "rejected" {
		return nil, rule("RETURN_REVIEWED", "این درخواست قبلاً بررسی شده است")
	}
	cleanNote := strings.TrimSpace(note)
	if !approve {
		if item.Status == "processing" {
			return nil, rule("RETURN_PROCESSING", "اجرای این درخواست در حال تکمیل است و دیگر قابل رد نیست")
		}
		cmd, err := conn.Exec(ctx, `UPDATE storefront_return_requests SET status='rejected',admin_note=$3,reviewed_by=$4,reviewed_at=NOW(),updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND status='pending'`, id, tenantID, cleanNote, userID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if cmd.RowsAffected() == 0 {
			return nil, rule("RETURN_REVIEWED", "این درخواست قبلاً بررسی شده است")
		}
		return scanCustomerReturn(conn.QueryRow(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.id=$1`, id))
	}

	if item.Status == "pending" {
		cmd, err := conn.Exec(ctx, `UPDATE storefront_return_requests SET status='processing',admin_note=$3,reviewed_by=$4,updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND status='pending'`, id, tenantID, cleanNote, userID)
		if err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		if cmd.RowsAffected() == 0 {
			return nil, rule("RETURN_REVIEWED", "این درخواست قبلاً بررسی شده است")
		}
	}
	var executeErr error
	if len(item.Lines) > 0 {
		executeErr = s.executeSelectedReturn(ctx, tenantID, userID, item)
	} else {
		_, executeErr = s.ReturnOrder(ctx, tenantID, userID, item.OrderID, item.ID, item.Reason)
	}
	if err := executeErr; err != nil {
		_, resetErr := conn.Exec(ctx, `UPDATE storefront_return_requests SET status='pending',reviewed_by=NULL,updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND status='processing'`, id, tenantID)
		if resetErr != nil {
			return nil, errors.Join(err, apperror.ErrInternal.Wrap(resetErr))
		}
		return nil, err
	}
	if _, err := conn.Exec(ctx, `UPDATE storefront_return_requests SET status='approved',reviewed_at=NOW(),updated_at=NOW() WHERE id=$1 AND tenant_id=$2 AND status='processing'`, id, tenantID); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return scanCustomerReturn(conn.QueryRow(ctx, `SELECT `+customerReturnCols+` FROM storefront_return_requests r JOIN shop_orders o ON o.id=r.order_id WHERE r.id=$1`, id))
}

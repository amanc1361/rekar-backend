package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/saas-accounting/backend/internal/subscription/usecase"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	catalogrepo "github.com/saas-accounting/backend/internal/platformadmin/repository"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/subscription/domain"
)

type PaymentRepo struct {
	db *pgxpool.Pool
}

func NewPaymentRepo(db *pgxpool.Pool) *PaymentRepo {
	return &PaymentRepo{db: db}
}

func (r *PaymentRepo) Create(ctx context.Context, p *domain.Payment) error {
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
	}
	if p.Gateway == "" {
		p.Gateway = "zarinpal"
	}
	_, err := r.db.Exec(ctx, `
		INSERT INTO subscription_payments (
			id, tenant_id, plan_id, amount_irr, status, gateway,
			gateway_authority, initiated_by
		) VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7,''), $8)`,
		p.ID, p.TenantID, p.PlanID, p.AmountIRR, p.Status, p.Gateway,
		p.GatewayAuthority, p.InitiatedBy,
	)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در ایجاد پرداخت")
	}
	return nil
}

func (r *PaymentRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Payment, error) {
	return r.queryOne(ctx, "WHERE id = $1", id)
}

func (r *PaymentRepo) GetByAuthority(ctx context.Context, authority string) (*domain.Payment, error) {
	return r.queryOne(ctx, "WHERE gateway_authority = $1", authority)
}

func (r *PaymentRepo) queryOne(ctx context.Context, where string, args ...any) (*domain.Payment, error) {
	p := &domain.Payment{}
	var refID, cardPAN, failureReason *string
	err := r.db.QueryRow(ctx, `
		SELECT id, tenant_id, plan_id, amount_irr, status, gateway,
		       COALESCE(gateway_authority,''), gateway_ref_id, gateway_card_pan,
		       COALESCE(gateway_response, '{}'::jsonb),
		       activated_subscription_id, initiated_at, paid_at, verified_at, failed_at,
		       failure_reason, initiated_by, created_at, updated_at
		FROM subscription_payments `+where, args...).Scan(
		&p.ID, &p.TenantID, &p.PlanID, &p.AmountIRR, &p.Status, &p.Gateway,
		&p.GatewayAuthority, &refID, &cardPAN,
		&p.GatewayResponse,
		&p.ActivatedSubscriptionID, &p.InitiatedAt, &p.PaidAt, &p.VerifiedAt, &p.FailedAt,
		&failureReason, &p.InitiatedBy, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.ErrNotFound
		}
		return nil, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن پرداخت")
	}
	if refID != nil {
		p.GatewayRefID = *refID
	}
	if cardPAN != nil {
		p.GatewayCardPAN = *cardPAN
	}
	if failureReason != nil {
		p.FailureReason = *failureReason
	}
	return p, nil
}

func (r *PaymentRepo) UpdateStatus(
	ctx context.Context, id uuid.UUID,
	status domain.PaymentStatus, fields map[string]any,
) error {
	parts := []string{"status = $2", "updated_at = NOW()"}
	args := []any{id, status}
	i := 3
	for k, v := range fields {
		parts = append(parts, fmt.Sprintf("%s = $%d", k, i))
		args = append(args, v)
		i++
	}
	q := fmt.Sprintf("UPDATE subscription_payments SET %s WHERE id = $1", strings.Join(parts, ", "))
	_, err := r.db.Exec(ctx, q, args...)
	if err != nil {
		return apperror.Wrap(err, "DB_ERROR", "خطا در به‌روزرسانی پرداخت")
	}
	return nil
}

func (r *PaymentRepo) ListByTenant(
	ctx context.Context, tenantID uuid.UUID, page, perPage int,
) ([]*domain.Payment, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 200 {
		perPage = 50
	}
	offset := (page - 1) * perPage

	var total int64
	if err := r.db.QueryRow(ctx,
		"SELECT COUNT(*) FROM subscription_payments WHERE tenant_id = $1", tenantID,
	).Scan(&total); err != nil {
		return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در شمارش")
	}

	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, plan_id, amount_irr, status, gateway,
		       COALESCE(gateway_authority,''),
		       gateway_ref_id, gateway_card_pan, gateway_response,
		       activated_subscription_id, initiated_at, paid_at, verified_at, failed_at,
		       failure_reason, initiated_by, created_at, updated_at
		FROM subscription_payments
		WHERE tenant_id = $1
		ORDER BY initiated_at DESC
		LIMIT $2 OFFSET $3`, tenantID, perPage, offset)
	if err != nil {
		return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن پرداخت‌ها")
	}
	defer rows.Close()

	return scanPayments(rows, total)
}

func (r *PaymentRepo) ListAll(
	ctx context.Context, status *domain.PaymentStatus, page, perPage int,
) ([]*domain.Payment, int64, error) {
	if page < 1 {
		page = 1
	}
	if perPage < 1 || perPage > 200 {
		perPage = 50
	}
	offset := (page - 1) * perPage

	where := "1=1"
	args := []any{}
	if status != nil {
		where = "status = $1"
		args = append(args, *status)
	}

	var total int64
	if err := r.db.QueryRow(ctx,
		"SELECT COUNT(*) FROM subscription_payments WHERE "+where, args...,
	).Scan(&total); err != nil {
		return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در شمارش")
	}

	limitOff := fmt.Sprintf("LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	args = append(args, perPage, offset)

	rows, err := r.db.Query(ctx, `
		SELECT id, tenant_id, plan_id, amount_irr, status, gateway,
		       COALESCE(gateway_authority,''),
		       gateway_ref_id, gateway_card_pan, gateway_response,
		       activated_subscription_id, initiated_at, paid_at, verified_at, failed_at,
		       failure_reason, initiated_by, created_at, updated_at
		FROM subscription_payments
		WHERE `+where+`
		ORDER BY initiated_at DESC
		`+limitOff, args...)
	if err != nil {
		return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در خواندن")
	}
	defer rows.Close()

	return scanPayments(rows, total)
}

func scanPayments(rows pgx.Rows, total int64) ([]*domain.Payment, int64, error) {
	var out []*domain.Payment
	for rows.Next() {
		p := &domain.Payment{}
		var refID, cardPAN, failureReason *string
		if err := rows.Scan(
			&p.ID, &p.TenantID, &p.PlanID, &p.AmountIRR, &p.Status, &p.Gateway,
			&p.GatewayAuthority, &refID, &cardPAN, &p.GatewayResponse,
			&p.ActivatedSubscriptionID, &p.InitiatedAt, &p.PaidAt, &p.VerifiedAt, &p.FailedAt,
			&failureReason, &p.InitiatedBy, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, 0, apperror.Wrap(err, "DB_ERROR", "خطا در scan")
		}
		if refID != nil {
			p.GatewayRefID = *refID
		}
		if cardPAN != nil {
			p.GatewayCardPAN = *cardPAN
		}
		if failureReason != nil {
			p.FailureReason = *failureReason
		}
		out = append(out, p)
	}
	return out, total, nil
}

// ── خرید ماژولی ───────────────────────────────────────────────────

// CreateModulePayment — پرداخت برای خرید ماژول.
// سبد داخل خود رکورد ذخیره می‌شود تا فعال‌سازی پس از بازگشت از درگاه
// به داده‌ی کلاینت وابسته نباشد.
func (r *PaymentRepo) CreateModulePayment(ctx context.Context, in *usecase.ModulePaymentInput) (uuid.UUID, error) {
	cart, err := json.Marshal(in.ModuleCodes)
	if len(in.Grants) > 0 {
		cart, err = json.Marshal(moduleCartEnvelope{Codes: in.ModuleCodes, Grants: in.Grants})
	}
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	id := uuid.New()
	_, err = r.db.Exec(ctx, `
		INSERT INTO subscription_payments
		  (id, tenant_id, plan_id, amount_irr, status, gateway, initiated_by,
		   module_cart, billing_type, period_months)
		VALUES ($1,$2,NULL,$3,'pending',$4,$5,$6,$7,$8)`,
		id, in.TenantID, in.AmountIRR, in.Gateway, in.InitiatedBy,
		cart, in.BillingType, in.PeriodMonths)
	if err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	return id, nil
}

type moduleCartEnvelope struct {
	Codes  []string              `json:"codes"`
	Grants []usecase.ModuleGrant `json:"grants"`
}

func decodeModuleCart(raw []byte) (moduleCartEnvelope, error) {
	var cart moduleCartEnvelope
	if len(raw) > 0 && raw[0] == '{' {
		err := json.Unmarshal(raw, &cart)
		return cart, err
	}
	err := json.Unmarshal(raw, &cart.Codes)
	return cart, err
}

// GetModuleCart — سبد و وضعیت یک پرداخت ماژولی
func (r *PaymentRepo) GetModuleCart(ctx context.Context, tenantID, paymentID uuid.UUID) (*usecase.ModuleCartData, error) {
	var (
		raw         []byte
		btype       *string
		months      *int
		amount      int64
		status      string
		gatewayName string
	)
	err := r.db.QueryRow(ctx, `
		SELECT module_cart, billing_type, period_months, amount_irr, status, gateway
		FROM subscription_payments
		WHERE id=$1 AND tenant_id=$2`, paymentID, tenantID,
	).Scan(&raw, &btype, &months, &amount, &status, &gatewayName)
	if err != nil {
		return nil, apperror.ErrNotFound
	}
	out := &usecase.ModuleCartData{AmountIRR: amount, Status: status, Gateway: gatewayName}
	if btype != nil {
		out.BillingType = *btype
	}
	if months != nil {
		out.PeriodMonths = *months
	}
	if len(raw) > 0 {
		cart, err := decodeModuleCart(raw)
		if err != nil {
			return nil, apperror.New("INVALID_PAYMENT_CART", "سبد پرداخت ثبت‌شده نامعتبر است", 400)
		}
		out.ModuleCodes, out.Grants = cart.Codes, cart.Grants
	}
	return out, nil
}

// MarkPaid — ثبت پرداخت موفق
func (r *PaymentRepo) MarkPaid(ctx context.Context, tenantID, paymentID uuid.UUID, refID string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE subscription_payments
		SET status='paid', gateway_ref_id=NULLIF($1,''), paid_at=NOW()
		WHERE id=$2 AND tenant_id=$3`, refID, paymentID, tenantID)
	if err != nil {
		return apperror.ErrInternal.Wrap(err)
	}
	return nil
}

// CompleteModulePayment commits access renewal and payment status together.
// A row lock prevents simultaneous gateway callbacks from extending access twice.
func (r *PaymentRepo) CompleteModulePayment(ctx context.Context, tenantID, paymentID uuid.UUID, refID string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var raw []byte
		var status, billingType string
		var months int
		var amount int64
		if err := tx.QueryRow(ctx, `SELECT module_cart,status,COALESCE(billing_type,''),COALESCE(period_months,0),amount_irr FROM subscription_payments WHERE id=$1 AND tenant_id=$2 FOR UPDATE`, paymentID, tenantID).Scan(&raw, &status, &billingType, &months, &amount); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperror.ErrNotFound
			}
			return apperror.ErrInternal.Wrap(err)
		}
		if status == "paid" {
			return nil
		}
		cart, err := decodeModuleCart(raw)
		if err != nil || len(cart.Codes) == 0 || months <= 0 || amount <= 0 {
			return apperror.New("INVALID_PAYMENT_CART", "سبد پرداخت ثبت‌شده نامعتبر است", 400)
		}
		// Use the immutable cart and period paid for, never today's re-priced quote.
		catalog := catalogrepo.NewCatalogRepo(r.db)
		if len(cart.Grants) > 0 {
			if err := catalog.GrantModuleExpiriesTx(ctx, tx, tenantID, cart.Grants, billingType); err != nil {
				return err
			}
		} else {
			if err := catalog.GrantModulesTx(ctx, tx, tenantID, cart.Codes, billingType, months, decimal.NewFromInt(amount)); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `UPDATE subscription_payments SET status='paid',gateway_ref_id=$3,paid_at=NOW(),verified_at=NOW(),updated_at=NOW() WHERE id=$1 AND tenant_id=$2`, paymentID, tenantID, refID)
		return err
	})
}

// CompletePlanPayment makes the legacy plan activation idempotent under
// concurrent callbacks, committing the subscription and payment together.
func (r *PaymentRepo) CompletePlanPayment(ctx context.Context, id uuid.UUID, in domain.PlanPaymentCompletion) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var tenantID, planID uuid.UUID
		var status string
		if err := tx.QueryRow(ctx, `SELECT tenant_id,plan_id,status FROM subscription_payments WHERE id=$1 FOR UPDATE`, id).Scan(&tenantID, &planID, &status); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if status == "verified" {
			return nil
		}
		if in.DurationDays <= 0 {
			return apperror.New("INVALID_DURATION", "مدت اشتراک نامعتبر است", 400)
		}
		var subscriptionID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM subscriptions WHERE tenant_id=$1 FOR UPDATE`, tenantID).Scan(&subscriptionID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if _, err := tx.Exec(ctx, `UPDATE subscriptions SET plan_id=$2,status='active',
   current_period_start=CASE WHEN status='active' AND current_period_end>NOW() THEN current_period_end ELSE NOW() END,
   current_period_end=(CASE WHEN status='active' AND current_period_end>NOW() THEN current_period_end ELSE NOW() END)+make_interval(days=>$3),
   cancelled_at=NULL,cancel_reason=NULL,updated_at=NOW() WHERE id=$1`, subscriptionID, planID, in.DurationDays); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		_, err := tx.Exec(ctx, `UPDATE subscription_payments SET status='verified',paid_at=NOW(),verified_at=NOW(),gateway_ref_id=$2,gateway_card_pan=NULLIF($3,''),gateway_response=$4::jsonb,activated_subscription_id=$5,updated_at=NOW() WHERE id=$1`, id, in.RefID, in.CardPAN, in.RawResponse, subscriptionID)
		return err
	})
}

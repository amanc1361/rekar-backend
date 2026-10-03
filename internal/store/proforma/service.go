// Package proforma — پیش‌فاکتور (ماژول فروشگاه).
//
// پیش‌فاکتور پیشنهاد تجاری است: از نظر اطلاعات مانند فاکتور فروش (طرف حساب، کالا و خدمت،
// چندانباره، تخفیف، اضافات/کسورات، مالیات پیشنهادی، تسویه، پیوست) اما بدون هیچ اثر:
//
//	نه سند حسابداری، نه رسید/حواله یا رزرو موجودی، نه بها، نه صف سامانه‌ی مودیان.
//
// فقط از لایه‌ی مشترک اعتبارسنجی و محاسبه (invoicing.Resolve) استفاده می‌کند؛ هیچ اثر عملیاتی
// (SyncStock، موتور سند، صف مالیاتی) را صدا نمی‌زند و سرویس فروش را هم برای ذخیره به کار نمی‌برد.
// تبدیل به فروش = فاکتور فروش تازه با روند عادی فروش (sale_invoices.source_proforma_id، یکتا).
package proforma

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
)

type Manager struct {
	db       *pgxpool.Pool
	balances invoicing.Balances // فقط‌خواندنی، برای نمایش مانده‌ی طرف حساب در فرم
}

func NewManager(db *pgxpool.Pool, balances invoicing.Balances) *Manager {
	return &Manager{db: db, balances: balances}
}

func wrap(err error) error {
	if err == nil {
		return nil
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23503" && pe.ConstraintName == "sale_invoices_source_proforma_id_fkey" {
		return errConverted("حذف")
	}
	var ae *apperror.AppError
	if errors.As(err, &ae) {
		return ae
	}
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "proforma_invoices_number_unique" {
		return apperror.New("PROFORMA_NUMBER_CONFLICT", "شماره‌ی پیش‌فاکتور هم‌زمان گرفته شد؛ دوباره ذخیره کنید", 409)
	}
	return apperror.ErrInternal.Wrap(err)
}

func errConverted(action string) error {
	if action == "حذف" {
		return apperror.New("PROFORMA_CONVERTED", "این پیش‌فاکتور به فاکتور فروش تبدیل شده است و امکان حذف آن وجود ندارد", 409)
	}
	return apperror.New("PROFORMA_CONVERTED", "این پیش‌فاکتور به فاکتور فروش تبدیل شده است و فقط قابل مشاهده و چاپ است", 409)
}

type Input struct {
	ClientRequestID    *uuid.UUID              `json:"client_request_id"`
	InvoiceDate        string                  `json:"invoice_date"` // تاریخ پیش‌فاکتور
	ValidUntil         string                  `json:"valid_until"`
	PartyID            uuid.UUID               `json:"party_id"`
	SettlementType     invoicing.Settlement    `json:"settlement_type"`
	DefaultWarehouseID *uuid.UUID              `json:"default_warehouse_id"`
	VATEnabled         bool                    `json:"vat_enabled"`
	Description        string                  `json:"description"`
	Lines              []invoicing.LineInput   `json:"lines"`
	Charges            []invoicing.ChargeInput `json:"charges"`
}

// resolve — همان اعتبارسنجی و محاسبه‌ی فاکتور فروش (بدون قاعده‌ی دوره‌ی مالی: سند مالی نیست)
func (m *Manager) resolve(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, in *Input) (*invoicing.Resolved, time.Time, error) {
	valid, err := time.Parse("2006-01-02", strings.TrimSpace(in.ValidUntil))
	if err != nil {
		return nil, valid, invoicing.RuleErr("PROFORMA_VALID_UNTIL_REQUIRED", "تاریخ اعتبار پیش‌فاکتور الزامی است")
	}
	if in.DefaultWarehouseID != nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id = $1 AND tenant_id = $2)`, *in.DefaultWarehouseID, tenantID).Scan(&ok); err != nil {
			return nil, valid, err
		}
		if !ok {
			return nil, valid, invoicing.RuleErr("PROFORMA_DEFAULT_WAREHOUSE_INVALID", "انبار پیش‌فرض نامعتبر است")
		}
	}
	r, err := invoicing.Resolve(ctx, tx, tenantID, &invoicing.Header{InvoiceDate: in.InvoiceDate, PartyID: in.PartyID,
		SettlementType: in.SettlementType, VATEnabled: in.VATEnabled, Lines: in.Lines, Charges: in.Charges})
	if err != nil {
		return nil, valid, err
	}
	if valid.Before(r.Date) {
		return nil, valid, invoicing.RuleErr("PROFORMA_VALID_UNTIL_BEFORE_DATE", "تاریخ اعتبار نمی‌تواند پیش از تاریخ پیش‌فاکتور باشد")
	}
	for i := range r.Lines {
		in.Lines[i] = r.Lines[i].In
	}
	return r, valid, nil
}

// converted — فاکتور فروش ساخته‌شده از این پیش‌فاکتور (منبع واحد: sale_invoices.source_proforma_id)
func converted(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sale_invoices WHERE source_proforma_id = $1)`, id).Scan(&ok)
	return ok, err
}

const insertCols = `tenant_id, invoice_number, invoice_date, valid_until, party_id, settlement_type, default_warehouse_id, vat_enabled, description,
	gross_total, line_discount_total, lines_net_total, additions_total, deductions_total, vat_total, final_amount, line_count, client_request_id, created_by, updated_by`

func (m *Manager) Create(ctx context.Context, tenantID, userID uuid.UUID, in *Input) (*Proforma, error) {
	if in.ClientRequestID != nil {
		var existing uuid.UUID
		if m.db.QueryRow(ctx, `SELECT id FROM proforma_invoices WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
			return m.Get(ctx, tenantID, existing)
		}
	}
	var id uuid.UUID
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		r, valid, err := m.resolve(ctx, tx, tenantID, in)
		if err != nil {
			return err
		}
		number, err := invoicing.NextNumber(ctx, tx, tenantID, "proforma_invoices")
		if err != nil {
			return err
		}
		t := r.Totals
		if err := tx.QueryRow(ctx, `INSERT INTO proforma_invoices (`+insertCols+`)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $19) RETURNING id`,
			tenantID, number, r.Date, valid, in.PartyID, in.SettlementType, in.DefaultWarehouseID, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines), in.ClientRequestID, userID).Scan(&id); err != nil {
			return err
		}
		return invoicing.InsertDetails(ctx, tx, "proforma_invoice_lines", "proforma_invoice_charges", id, r, in.Charges)
	})
	if err != nil {
		var pe *pgconn.PgError
		if in.ClientRequestID != nil && errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "proforma_invoices_request_unique" {
			var existing uuid.UUID
			if m.db.QueryRow(ctx, `SELECT id FROM proforma_invoices WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
				return m.Get(ctx, tenantID, existing)
			}
		}
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// Update — فقط خود پیش‌فاکتور؛ پیش‌فاکتور تبدیل‌شده فقط مشاهده/چاپ (تاریخچه با فاکتور فروش ناسازگار نشود)
func (m *Manager) Update(ctx context.Context, tenantID, userID, id uuid.UUID, in *Input) (*Proforma, error) {
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT TRUE FROM proforma_invoices WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&exists); errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("PROFORMA_NOT_FOUND", "پیش‌فاکتور یافت نشد", 404)
		} else if err != nil {
			return err
		}
		if c, err := converted(ctx, tx, id); err != nil {
			return err
		} else if c {
			return errConverted("ویرایش")
		}
		r, valid, err := m.resolve(ctx, tx, tenantID, in)
		if err != nil {
			return err
		}
		t := r.Totals
		if _, err := tx.Exec(ctx, `UPDATE proforma_invoices SET invoice_date = $3, valid_until = $4, party_id = $5, settlement_type = $6, default_warehouse_id = $7,
		       vat_enabled = $8, description = NULLIF($9, ''), gross_total = $10, line_discount_total = $11, lines_net_total = $12, additions_total = $13,
		       deductions_total = $14, vat_total = $15, final_amount = $16, line_count = $17, updated_by = $18, updated_at = NOW()
		       WHERE id = $1 AND tenant_id = $2`,
			id, tenantID, r.Date, valid, in.PartyID, in.SettlementType, in.DefaultWarehouseID, in.VATEnabled, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(r.Lines), userID); err != nil {
			return err
		}
		for _, q := range []string{`DELETE FROM proforma_invoice_lines WHERE invoice_id = $1`, `DELETE FROM proforma_invoice_charges WHERE invoice_id = $1`} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return err
			}
		}
		return invoicing.InsertDetails(ctx, tx, "proforma_invoice_lines", "proforma_invoice_charges", id, r, in.Charges)
	})
	if err != nil {
		return nil, wrap(err)
	}
	return m.Get(ctx, tenantID, id)
}

// Delete — فقط خود پیش‌فاکتور و ردیف‌هایش؛ تبدیل‌شده حذف نمی‌شود (قید محدودکننده‌ی فاکتور فروش هم پشتیبان است)
func (m *Manager) Delete(ctx context.Context, tenantID, id uuid.UUID) (string, error) {
	var attachment *string
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT attachment_key FROM proforma_invoices WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, id, tenantID).Scan(&attachment)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("PROFORMA_NOT_FOUND", "پیش‌فاکتور یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if c, err := converted(ctx, tx, id); err != nil {
			return err
		} else if c {
			return errConverted("حذف")
		}
		_, err = tx.Exec(ctx, `DELETE FROM proforma_invoices WHERE id = $1 AND tenant_id = $2`, id, tenantID)
		return err
	})
	if err != nil {
		return "", wrap(err)
	}
	if attachment != nil {
		return *attachment, nil
	}
	return "", nil
}

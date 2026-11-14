package returns

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/store/invoicing"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/shopspring/decimal"
)

func (m *Manager) insertDetails(ctx context.Context, tx pgx.Tx, rid uuid.UUID, res *resolved, charges []invoicing.ChargeInput) error {
	t := res.r.Totals
	for i, l := range res.r.Lines {
		lr, ol := t.Lines[i], res.used[i]
		if _, err := tx.Exec(ctx, `INSERT INTO `+id(m.c.lines)+` (return_id, line_no, original_line_id, variant_id, warehouse_id, unit_id, item_code, item_name, unit_name,
		       quantity, original_unit_price, unit_price, discount_percent, discount_amount, gross_amount, net_amount, allocated_charges, vat_rate, vat_amount, description)
		       VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NULLIF($20, ''))`,
			rid, i+1, ol.ID, ol.VariantID, ol.WarehouseID, ol.UnitID, l.Code, l.Name, l.Unit, l.In.Quantity, ol.UnitPrice, l.In.UnitPrice,
			lr.DiscountPercent, lr.DiscountAmount, lr.Gross, lr.Net, lr.Allocated, l.VATRate, lr.VAT, l.In.Description); err != nil {
			return err
		}
	}
	for i, c := range charges {
		pct := decimal.Zero
		if c.CalcType == invoicing.Percentage {
			pct = c.Percent
		}
		if _, err := tx.Exec(ctx, `INSERT INTO `+id(m.c.charges)+` (invoice_id, kind, line_no, description, calc_type, percent, amount) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			rid, c.Kind, i+1, c.Description, c.CalcType, pct, t.Charges[i]); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) stockSync(tenantID, userID, rid uuid.UUID, number int64, r *invoicing.Resolved, fy uuid.UUID) *invoicing.StockSync {
	return &invoicing.StockSync{TenantID: tenantID, UserID: userID, InvoiceID: rid, Number: number, Resolved: r, FiscalYearID: fy,
		TypeCode: m.c.invType, LinkTable: m.c.stock, WithCost: true, AllowNegative: m.c.allowNegative,
		Description: fmt.Sprintf("%s شماره %d", m.c.title, number)}
}

// effects — سند(های) انبار با بهای مرجع، یک سند حسابداری، صف مالیاتی (برگشت از فروش)؛ در تراکنش برگشت
func (m *Manager) effects(ctx context.Context, tx pgx.Tx, tenantID, userID, rid uuid.UUID, number int64, res *resolved, fy uuid.UUID, in *Input) error {
	cost, err := invoicing.SyncStock(ctx, tx, m.inv, m.stockSync(tenantID, userID, rid, number, res.r, fy))
	if err != nil {
		return err
	}
	cost = cost.Round(0)
	t := res.r.Totals
	amounts := map[string]decimal.Decimal{}
	if m.kind == Purchase {
		// مبلغ تجاری برگشت (با فی ویرایش‌شده) و بهای Inventory جدا؛ تفاوت را قالب ثبت می‌کند
		diff := t.GoodsAmount.Sub(cost)
		amounts["STORE_PRET_PAYABLE"], amounts["STORE_PRET_COST"], amounts["STORE_PRET_VAT"] = t.Final, cost, t.VAT
		if diff.IsPositive() {
			amounts["STORE_PRET_GAIN"] = diff
		} else {
			amounts["STORE_PRET_LOSS"] = diff.Neg()
		}
	} else {
		amounts["STORE_SRET_GOODS"], amounts["STORE_SRET_VAT"], amounts["STORE_SRET_RECEIVABLE"], amounts["STORE_SRET_COST"] = t.GoodsAmount, t.VAT, t.Final, cost
	}
	pres, err := m.poster.Post(ctx, tx, tenantID, userID, &pc.Request{
		DocumentTypeCode: m.c.postingDoc, DocumentDate: res.r.Date,
		SourceModule: "STORE", SourceDocumentType: m.c.sourceDocType, SourceDocumentID: rid.String(), SourceDocumentNumber: fmt.Sprint(number),
		ExtraDescription: fmt.Sprintf("— فاکتور %d — %s", res.orig.Number, res.orig.PartyName),
		Amounts:          amounts, Details: map[string]uuid.UUID{"STORE_PARTY_TAFS": res.orig.PartyDetail},
	})
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE `+id(m.c.returns)+` SET voucher_id = $2, cost_total = $3 WHERE id = $1`, rid, pres.VoucherID, cost); err != nil {
		return err
	}
	if m.kind != Sale {
		return nil
	}
	// بدون ماژول «سامانه مالیاتی» صورتحساب وارد صف نمی‌شود (فروش بی‌خطا ثبت می‌شود)
	if !in.SendToTaxpayerSystem || !contract.ModuleEnabled(ctx) {
		return m.tax.Withdraw(ctx, tx, tenantID, contract.SourceSaleReturn, rid)
	}
	c, err := m.candidate(ctx, tx, tenantID, rid, number, res)
	if err != nil {
		return err
	}
	return m.tax.Register(ctx, tx, tenantID, c)
}

func (m *Manager) candidate(ctx context.Context, tx pgx.Tx, tenantID, rid uuid.UUID, number int64, res *resolved) (*contract.Candidate, error) {
	orig := res.orig.ID
	var originalDocument []byte
	if err := tx.QueryRow(ctx, `SELECT document FROM tax_submissions WHERE tenant_id=$1 AND source_type=$2 AND source_id=$3`,
		tenantID, contract.SourceSaleInvoice, orig).Scan(&originalDocument); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperror.New("RETURN_TAX_ORIGINAL_REQUIRED", "برای صدور برگشت رسمی، فاکتور فروش مرجع باید ابتدا وارد صف سامانه مودیان شده باشد", 409)
		}
		return nil, err
	}
	var original contract.Candidate
	if err := json.Unmarshal(originalDocument, &original); err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	c := &contract.Candidate{SourceType: contract.SourceSaleReturn, SourceID: rid, SourceNumber: fmt.Sprint(number), SourceDate: res.r.Date, InvoiceSubject: 4,
		OriginalSourceType: contract.SourceSaleInvoice, OriginalSourceID: &orig, OriginalSourceNumber: fmt.Sprint(res.orig.Number),
		SettlementType: original.SettlementType, Party: original.Party}
	// هر TaxID فقط می‌تواند یک صورتحساب اصلاحی/برگشت فعال داشته باشد. برگشت‌های
	// متوالی به آخرین برگشت پذیرفته‌شده زنجیر می‌شوند، نه همگی به فاکتور اصلی.
	var priorID uuid.UUID
	var priorNumber, priorStatus string
	hasPriorReturn := false
	err := tx.QueryRow(ctx, `SELECT ts.source_id,ts.source_number,ts.status
		FROM tax_submissions ts JOIN sale_returns sr ON sr.id=ts.source_id
		WHERE ts.tenant_id=$1 AND ts.source_type=$2 AND sr.original_invoice_id=$3 AND ts.source_id<>$4 AND ts.status<>'withdrawn'
		ORDER BY ts.created_at DESC LIMIT 1`, tenantID, contract.SourceSaleReturn, orig, rid).Scan(&priorID, &priorNumber, &priorStatus)
	if err == nil {
		hasPriorReturn = true
		if priorStatus != "accepted" {
			return nil, apperror.New("RETURN_TAX_PREVIOUS_PENDING", "برگشت رسمی قبلی هنوز پذیرفته نشده است؛ ابتدا وضعیت آن را از سامانه مودیان پیگیری کنید", 409)
		}
		c.OriginalSourceType, c.OriginalSourceID, c.OriginalSourceNumber = contract.SourceSaleReturn, &priorID, priorNumber
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	returned := map[int]decimal.Decimal{}
	for _, line := range res.orig.Lines {
		returned[line.LineNo] = line.Returned
	}
	for i, line := range res.used {
		returned[line.LineNo] = returned[line.LineNo].Add(res.r.Lines[i].In.Quantity)
	}
	for i, line := range original.Lines {
		remaining := line.Quantity.Sub(returned[i+1])
		if !remaining.IsPositive() {
			continue
		}
		ratio := remaining.Div(line.Quantity)
		line.Quantity = remaining
		line.Gross = line.Gross.Mul(ratio)
		line.Discount = line.Discount.Mul(ratio)
		line.Net = line.Net.Mul(ratio)
		line.Allocated = line.Allocated.Mul(ratio)
		line.VATAmount = line.VATAmount.Mul(ratio)
		c.Lines = append(c.Lines, line)
		c.Gross = c.Gross.Add(line.Gross)
		c.Discount = c.Discount.Add(line.Discount)
		c.VAT = c.VAT.Add(line.VATAmount)
		c.Final = c.Final.Add(line.Net).Add(line.Allocated).Add(line.VATAmount)
	}
	if len(c.Lines) == 0 {
		if hasPriorReturn {
			return nil, apperror.New("RETURN_TAX_FULL_AFTER_PARTIAL", "پس از برگشت رسمی جزئی، برگشت نهایی همه‌ی مانده باید مطابق زنجیره صورتحساب‌های مرجع بررسی شود و خودکار ابطالی ثبت نمی‌شود", 409)
		}
		// A complete commercial return is an official cancellation (ins=3),
		// referencing the accepted original TaxID. The immutable original
		// snapshot is reused so identity, item mappings and totals stay exact.
		c.InvoiceSubject = 3
		c.Lines = append([]contract.Line(nil), original.Lines...)
		c.Gross, c.Discount, c.Additions, c.Deductions = original.Gross, original.Discount, original.Additions, original.Deductions
		c.VAT, c.Final, c.TaxData = original.VAT, original.Final, append([]byte(nil), original.TaxData...)
	}
	return c, nil
}

func (m *Manager) Create(ctx context.Context, tenantID, userID uuid.UUID, in *Input) (*Return, error) {
	if in.ClientRequestID != nil {
		var existing uuid.UUID
		if m.db.QueryRow(ctx, `SELECT id FROM `+id(m.c.returns)+` WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
			return m.Get(ctx, tenantID, existing)
		}
	}
	if m.kind != Sale {
		in.SendToTaxpayerSystem = false // برگشت از خرید وارد صف فروش مودیان نمی‌شود
	}
	var rid uuid.UUID
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		// Serialise all returns of one original invoice. Without this lock two
		// concurrent requests could both observe the same remaining quantity.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('store-return:' || $1::text))`, in.OriginalInvoiceID); err != nil {
			return err
		}
		res, err := m.resolve(ctx, tx, tenantID, in, nil)
		if err != nil {
			return err
		}
		number, err := invoicing.NextNumberOf(ctx, tx, tenantID, m.c.returns, "return_number")
		if err != nil {
			return err
		}
		t := res.r.Totals
		if err := tx.QueryRow(ctx, `INSERT INTO `+id(m.c.returns)+` (tenant_id, fiscal_year_id, return_number, return_date, original_invoice_id, party_id, vat_enabled,
		       send_to_taxpayer_system, description, gross_total, line_discount_total, lines_net_total, additions_total, deductions_total, vat_total, final_amount,
		       line_count, client_request_id, created_by, updated_by)
		       VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9, ''), $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $19) RETURNING id`,
			tenantID, in.FiscalYearID, number, res.r.Date, res.orig.ID, res.orig.PartyID, in.VATEnabled, in.SendToTaxpayerSystem, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(res.r.Lines), in.ClientRequestID, userID).Scan(&rid); err != nil {
			return err
		}
		if err := m.insertDetails(ctx, tx, rid, res, in.Charges); err != nil {
			return err
		}
		return m.effects(ctx, tx, tenantID, userID, rid, number, res, in.FiscalYearID, in)
	})
	if err != nil {
		var pe *pgconn.PgError
		if in.ClientRequestID != nil && errors.As(err, &pe) && pe.Code == "23505" && strings.HasSuffix(pe.ConstraintName, "_request_unique") {
			var existing uuid.UUID
			if m.db.QueryRow(ctx, `SELECT id FROM `+id(m.c.returns)+` WHERE tenant_id = $1 AND client_request_id = $2`, tenantID, *in.ClientRequestID).Scan(&existing) == nil {
				return m.Get(ctx, tenantID, existing)
			}
		}
		return nil, m.wrap(err)
	}
	return m.Get(ctx, tenantID, rid)
}

// guard — سند حسابداری قطعی، یا برگشت از فروشِ ارسال‌شده به سامانه‌ی مودیان ← تغییر/حذف عادی ممنوع
func (m *Manager) guard(ctx context.Context, tx pgx.Tx, tenantID, rid uuid.UUID, action string) error {
	if v, err := m.poster.FindVoucher(ctx, tenantID, "STORE", m.c.sourceDocType, rid.String()); err != nil {
		return err
	} else if v != nil && v.Status == "final" {
		return apperror.New("RETURN_VOUCHER_FINAL", "این برگشت دارای سند حسابداری قطعی است و امکان "+action+" آن وجود ندارد", 409)
	}
	if m.kind == Sale {
		locked, err := m.tax.Locked(ctx, tx, tenantID, contract.SourceSaleReturn, rid)
		if err != nil {
			return err
		}
		if locked {
			return apperror.New("RETURN_TAX_SUBMITTED", "این برگشت به سامانه مودیان ارسال شده است؛ "+action+" آن فقط با فرآیند رسمی اصلاح/ابطال ممکن است", 409)
		}
	}
	return nil
}

func (m *Manager) Update(ctx context.Context, tenantID, userID, rid uuid.UUID, in *Input) (*Return, error) {
	if m.kind != Sale {
		in.SendToTaxpayerSystem = false
	}
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var number int64
		var fy, orig uuid.UUID
		err := tx.QueryRow(ctx, `SELECT return_number, fiscal_year_id, original_invoice_id FROM `+id(m.c.returns)+` WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, rid, tenantID).
			Scan(&number, &fy, &orig)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("RETURN_NOT_FOUND", "برگشت یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if err := m.guard(ctx, tx, tenantID, rid, "ویرایش"); err != nil {
			return err
		}
		if fy != in.FiscalYearID {
			return bad("RETURN_FISCAL_YEAR_CHANGE", "برگشت فقط در دوره مالی خودش ویرایش می‌شود؛ همان دوره را در سوییچر انتخاب کنید")
		}
		if in.OriginalInvoiceID != orig {
			return bad("RETURN_ORIGINAL_CHANGE", "فاکتور اصلی برگشت تغییر نمی‌کند")
		}
		res, err := m.resolve(ctx, tx, tenantID, in, &rid) // برگشت جاری از «برگشت‌شده‌ی قبلی» کنار گذاشته می‌شود
		if err != nil {
			return err
		}
		t := res.r.Totals
		if _, err := tx.Exec(ctx, `UPDATE `+id(m.c.returns)+` SET return_date = $3, vat_enabled = $4, send_to_taxpayer_system = $5, description = NULLIF($6, ''),
		       gross_total = $7, line_discount_total = $8, lines_net_total = $9, additions_total = $10, deductions_total = $11, vat_total = $12, final_amount = $13,
		       line_count = $14, updated_by = $15, updated_at = NOW() WHERE id = $1 AND tenant_id = $2`,
			rid, tenantID, res.r.Date, in.VATEnabled, in.SendToTaxpayerSystem, strings.TrimSpace(in.Description),
			t.Gross, t.Discount, t.LinesNet, t.Additions, t.Deductions, t.VAT, t.Final, len(res.r.Lines), userID); err != nil {
			return err
		}
		for _, q := range []string{`DELETE FROM ` + id(m.c.lines) + ` WHERE return_id = $1`, `DELETE FROM ` + id(m.c.charges) + ` WHERE invoice_id = $1`} {
			if _, err := tx.Exec(ctx, q, rid); err != nil {
				return err
			}
		}
		if err := m.insertDetails(ctx, tx, rid, res, in.Charges); err != nil {
			return err
		}
		return m.effects(ctx, tx, tenantID, userID, rid, number, res, fy, in)
	})
	if err != nil {
		return nil, m.wrap(err)
	}
	return m.Get(ctx, tenantID, rid)
}

// Delete — سند(های) انبار (موتور انبار)، سند حسابداری (موتور سند) و نامزد صف مالیاتی با برگشت؛
// مقدار برگشت‌شده به «باقی‌مانده‌ی قابل برگشت» فاکتور اصلی برمی‌گردد
func (m *Manager) Delete(ctx context.Context, tenantID, userID, rid uuid.UUID) (string, error) {
	var attachment *string
	err := pgx.BeginFunc(ctx, m.db, func(tx pgx.Tx) error {
		var fy uuid.UUID
		err := tx.QueryRow(ctx, `SELECT attachment_key, fiscal_year_id FROM `+id(m.c.returns)+` WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, rid, tenantID).Scan(&attachment, &fy)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New("RETURN_NOT_FOUND", "برگشت یافت نشد", 404)
		}
		if err != nil {
			return err
		}
		if err := m.guard(ctx, tx, tenantID, rid, "حذف"); err != nil {
			return err
		}
		empty := &invoicing.Resolved{Totals: &invoicing.Totals{}}
		if _, err := invoicing.SyncStock(ctx, tx, m.inv, m.stockSync(tenantID, userID, rid, 0, empty, fy)); err != nil {
			return err
		}
		if err := m.poster.Discard(ctx, tx, tenantID, "STORE", m.c.sourceDocType, rid.String()); err != nil {
			return err
		}
		if m.kind == Sale {
			if err := m.tax.Withdraw(ctx, tx, tenantID, contract.SourceSaleReturn, rid); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `DELETE FROM `+id(m.c.returns)+` WHERE id = $1 AND tenant_id = $2`, rid, tenantID)
		return err
	})
	if err != nil {
		return "", m.wrap(err)
	}
	if attachment != nil {
		return *attachment, nil
	}
	return "", nil
}

package fixedassets

// عملیات چرخه‌ی عمر: تحصیل، افتتاحیه، مخارج سرمایه‌ای، سرمایه‌ای شدن، انتقال، تجدید ارزیابی، کاهش ارزش، فروش، اسقاط.
// هر عملیات مالی: قفل دارایی، تاریخ در سال مالی باز و پس از آخرین استهلاک ثبت‌شده، محاسبه در این ماژول، ثبت از راه موتور
// مرکزی (AmountKey/DetailKey) در همان تراکنش؛ شکست ثبت ← کل عملیات برگشت می‌خورد.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type lockedAsset struct {
	ID, CategoryDetail uuid.UUID
	Code               string
	Status             Status
	AcquisitionDate    *time.Time
	InServiceDate      *time.Time
	DepStart           *time.Time
	Through            *time.Time
	LifeMonths         int
	Method             Method
	Cost, AccDep, Imp  decimal.Decimal
	Surplus, Salvage   decimal.Decimal
	LocationID         *uuid.UUID
	CustodianID        *uuid.UUID
	CostCenter         *uuid.UUID
}

func (a *lockedAsset) nbv() decimal.Decimal { return NetBook(a.Cost, a.AccDep, a.Imp) }

func lockAsset(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) (*lockedAsset, error) {
	a := &lockedAsset{}
	err := tx.QueryRow(ctx, `SELECT a.id, c.accounting_detail_id, a.asset_code, a.status, a.acquisition_date, a.in_service_date, a.depreciation_start_date,
	       a.depreciated_through, a.useful_life_months, a.depreciation_method, a.cost, a.accumulated_depreciation, a.accumulated_impairment,
	       a.revaluation_surplus, a.salvage_value, a.location_id, a.custodian_id, a.cost_center_detail_id
	  FROM fa_assets a JOIN fa_categories c ON c.id = a.category_id WHERE a.tenant_id = $1 AND a.id = $2 FOR UPDATE OF a`, tenantID, id).Scan(
		&a.ID, &a.CategoryDetail, &a.Code, &a.Status, &a.AcquisitionDate, &a.InServiceDate, &a.DepStart, &a.Through, &a.LifeMonths, &a.Method,
		&a.Cost, &a.AccDep, &a.Imp, &a.Surplus, &a.Salvage, &a.LocationID, &a.CustodianID, &a.CostCenter)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("دارایی")
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

// checkDate — سال مالی باز؛ پس از آخرین استهلاک ثبت‌شده و نه پیش از تحصیل (دوره‌های قطعی بی‌صدا تغییر نمی‌کنند)
func checkDate(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, a *lockedAsset, date time.Time) error {
	if date.IsZero() {
		return bad("INVALID_DATE", "تاریخ الزامی است")
	}
	if _, err := openFiscalYear(ctx, tx, tenantID, date, date); err != nil {
		return err
	}
	if a != nil && a.Through != nil && !date.After(*a.Through) {
		return bad("DATE_BEFORE_DEPRECIATION", "تاریخ عملیات باید پس از آخرین استهلاک ثبت‌شده‌ی دارایی باشد")
	}
	if a != nil && a.AcquisitionDate != nil && date.Before(*a.AcquisitionDate) {
		return bad("DATE_BEFORE_ACQUISITION", "تاریخ عملیات پیش از تاریخ تحصیل دارایی است")
	}
	return nil
}

type eventRow struct {
	Type                                                string
	Date                                                time.Time
	CostDelta, AccDepDelta, ImpDelta, SurplusDelta, VAT decimal.Decimal
	Proceeds, GainLoss, BookAfter                       decimal.Decimal
	Counterparty                                        *uuid.UUID
	Reference, Reason, Description                      string
}

// postEvent — رویداد مالی + سند موتور مرکزی (مدرک مبدأ = رویداد)
func (s *Service) postEvent(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, a *lockedAsset, ev eventRow, docType string,
	amounts map[string]decimal.Decimal, details map[string]uuid.UUID) (uuid.UUID, error) {
	var evID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO fa_asset_events (tenant_id, asset_id, event_type, event_date, cost_delta, acc_dep_delta, impairment_delta,
	        surplus_delta, vat_amount, proceeds, gain_loss, book_value_after, counterparty_detail_id, reference_no, reason, description, created_by)
	      VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NULLIF($14,''),NULLIF($15,''),NULLIF($16,''),$17) RETURNING id`,
		tenantID, a.ID, ev.Type, ev.Date, ev.CostDelta, ev.AccDepDelta, ev.ImpDelta, ev.SurplusDelta, ev.VAT, ev.Proceeds, ev.GainLoss, ev.BookAfter,
		ev.Counterparty, ev.Reference, ev.Reason, ev.Description, userID).Scan(&evID); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	if docType == "" {
		return evID, nil
	}
	desc := strings.TrimSpace(a.Code + " " + ev.Description)
	res, err := s.poster.Post(ctx, tx, tenantID, userID, &pc.Request{DocumentTypeCode: docType, DocumentDate: ev.Date, SourceModule: moduleCode,
		SourceDocumentType: strings.ToUpper(ev.Type), SourceDocumentID: evID.String(), SourceDocumentNumber: a.Code,
		ExtraDescription: desc, Amounts: amounts, Details: details})
	if err != nil {
		return uuid.Nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE fa_asset_events SET journal_entry_id = $2 WHERE id = $1`, evID, res.VoucherID); err != nil {
		return uuid.Nil, apperror.ErrInternal.Wrap(err)
	}
	return evID, nil
}

func positive(v decimal.Decimal, what string) error {
	if !v.IsPositive() {
		return bad("INVALID_AMOUNT", what+" باید بزرگ‌تر از صفر باشد")
	}
	return nil
}

func round(v decimal.Decimal) decimal.Decimal { return v.Round(0) }

// ── تحصیل ──────────────────────────────────────────────────────────────────

type AcquireInput struct {
	Type              AcquisitionType `json:"acquisition_type"`
	Date              time.Time       `json:"date"`
	Cost              decimal.Decimal `json:"cost"`
	VAT               decimal.Decimal `json:"vat"`
	CounterpartyID    *uuid.UUID      `json:"counterparty_detail_id"`
	InvoiceNo         string          `json:"invoice_no"`
	InvoiceDate       *time.Time      `json:"invoice_date"`
	InServiceDate     *time.Time      `json:"in_service_date"` // خالی = در جریان تکمیل
	DepreciationStart *time.Time      `json:"depreciation_start_date"`
	Description       string          `json:"description"`
}

// Acquire — خرید/آورده/بلاعوض/انتقال/سایر روی کارت پیش‌نویس؛ پرداخت با خزانه‌داری (این ماژول وجه نقد ثبت نمی‌کند)
func (s *Service) Acquire(ctx context.Context, tenantID, userID, assetID uuid.UUID, in AcquireInput) (*Asset, error) {
	if in.Type == "" {
		in.Type = AcqPurchase
	}
	if !acquisitionTypes[in.Type] || in.Type == AcqOpening {
		return nil, bad("INVALID_ACQUISITION", "روش تحصیل نامعتبر است (برای افتتاحیه از ثبت افتتاحیه استفاده کنید)")
	}
	in.Cost, in.VAT = round(in.Cost), round(in.VAT)
	if err := positive(in.Cost, "بهای تحصیل"); err != nil {
		return nil, err
	}
	if in.VAT.IsNegative() || (in.VAT.IsPositive() && in.Type != AcqPurchase) {
		return nil, bad("INVALID_VAT", "ارزش افزوده فقط برای خرید و غیرمنفی است")
	}
	needParty := in.Type != AcqFree
	if needParty && in.CounterpartyID == nil {
		return nil, bad("COUNTERPARTY_REQUIRED", "طرف حساب (از تفصیلی‌های اشخاص) الزامی است")
	}
	date := dateOnly(in.Date)
	if in.InServiceDate != nil {
		d := dateOnly(*in.InServiceDate)
		if d.Before(date) {
			return nil, bad("INVALID_IN_SERVICE", "تاریخ بهره‌برداری نمی‌تواند پیش از تاریخ تحصیل باشد")
		}
		in.InServiceDate = &d
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status != StatusDraft {
			return apperror.New("ALREADY_ACQUIRED", "تحصیل این دارایی پیش‌تر ثبت شده است", 409)
		}
		if err := checkDate(ctx, tx, tenantID, nil, date); err != nil {
			return err
		}
		if err := checkDetail(ctx, tx, tenantID, in.CounterpartyID, personDetailTypes, "طرف حساب"); err != nil {
			return err
		}
		cip := in.InServiceDate == nil
		amounts := map[string]decimal.Decimal{}
		if cip {
			amounts["FA_ACQ_CIP_COST"] = in.Cost
		} else {
			amounts["FA_ACQ_COST"] = in.Cost
		}
		switch in.Type {
		case AcqPurchase, AcqTransferIn, AcqOther, AcqCIP:
			amounts["FA_ACQ_VAT"] = in.VAT
			amounts["FA_ACQ_PAYABLE"] = in.Cost.Add(in.VAT)
		case AcqOwnerContribution:
			amounts["FA_ACQ_CAPITAL"] = in.Cost
		case AcqFree:
			amounts["FA_ACQ_GRANT"] = in.Cost
		}
		details := map[string]uuid.UUID{"FA_CATEGORY_TAFS": a.CategoryDetail}
		if in.CounterpartyID != nil {
			details["FA_PARTY_TAFS"] = *in.CounterpartyID
		}
		status, start := StatusActive, in.InServiceDate
		if in.DepreciationStart != nil && in.InServiceDate != nil {
			ds := dateOnly(*in.DepreciationStart)
			start = &ds
		}
		if cip {
			status, start = StatusCIP, nil
		}
		ev := eventRow{Type: "acquisition", Date: date, CostDelta: in.Cost, VAT: in.VAT, BookAfter: in.Cost, Counterparty: in.CounterpartyID,
			Reference: in.InvoiceNo, Description: in.Description}
		if _, err := s.postEvent(ctx, tx, tenantID, userID, a, ev, "FA_ACQUISITION", amounts, details); err != nil {
			return err
		}
		var supplier *uuid.UUID
		if in.Type == AcqPurchase {
			supplier = in.CounterpartyID
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET acquisition_type = $2, acquisition_date = $3, in_service_date = $4, depreciation_start_date = $5,
		       cost = $6, status = $7, supplier_detail_id = $8, supplier_invoice_no = NULLIF($9,''), supplier_invoice_date = $10, updated_at = NOW() WHERE id = $1`,
			a.ID, in.Type, date, in.InServiceDate, start, in.Cost, status, supplier, in.InvoiceNo, in.InvoiceDate)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

// ── افتتاحیه ───────────────────────────────────────────────────────────────

type OpeningInput struct {
	Date                time.Time       `json:"date"` // تاریخ شروع استفاده از نرم‌افزار (آغاز استهلاک در این سیستم)
	OriginalCost        decimal.Decimal `json:"original_cost"`
	PriorAccumulatedDep decimal.Decimal `json:"prior_accumulated_depreciation"`
	RemainingLifeMonths int             `json:"remaining_life_months"`
	AcquisitionDate     *time.Time      `json:"acquisition_date"`
	InServiceDate       *time.Time      `json:"in_service_date"` // خالی = در جریان تکمیل افتتاحیه
	Description         string          `json:"description"`
}

// Opening — دارایی منتقل‌شده از سیستم قبلی: بها، استهلاک انباشته‌ی پیشین، ارزش دفتری و عمر باقی‌مانده
func (s *Service) Opening(ctx context.Context, tenantID, userID, assetID uuid.UUID, in OpeningInput) (*Asset, error) {
	in.OriginalCost, in.PriorAccumulatedDep = round(in.OriginalCost), round(in.PriorAccumulatedDep)
	if err := positive(in.OriginalCost, "بهای اولیه"); err != nil {
		return nil, err
	}
	if in.PriorAccumulatedDep.IsNegative() || in.PriorAccumulatedDep.GreaterThan(in.OriginalCost) {
		return nil, bad("INVALID_ACC_DEP", "استهلاک انباشته‌ی پیشین باید بین صفر و بهای اولیه باشد")
	}
	cip := in.InServiceDate == nil
	if cip && in.PriorAccumulatedDep.IsPositive() {
		return nil, bad("INVALID_ACC_DEP", "دارایی در جریان تکمیل استهلاک انباشته ندارد")
	}
	if !cip && in.RemainingLifeMonths <= 0 && in.PriorAccumulatedDep.LessThan(in.OriginalCost) {
		return nil, bad("INVALID_LIFE", "عمر مفید باقی‌مانده الزامی است")
	}
	date := dateOnly(in.Date)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status != StatusDraft {
			return apperror.New("ALREADY_ACQUIRED", "تحصیل یا افتتاحیه‌ی این دارایی پیش‌تر ثبت شده است", 409)
		}
		if err := checkDate(ctx, tx, tenantID, nil, date); err != nil {
			return err
		}
		nbv := in.OriginalCost.Sub(in.PriorAccumulatedDep)
		amounts := map[string]decimal.Decimal{}
		if cip {
			amounts["FA_OPEN_CIP_COST"] = in.OriginalCost
		} else {
			amounts["FA_OPEN_COST"], amounts["FA_OPEN_ACC_DEP"], amounts["FA_OPEN_NBV"] = in.OriginalCost, in.PriorAccumulatedDep, nbv
		}
		ev := eventRow{Type: "opening", Date: date, CostDelta: in.OriginalCost, AccDepDelta: in.PriorAccumulatedDep, BookAfter: nbv, Description: in.Description}
		if _, err := s.postEvent(ctx, tx, tenantID, userID, a, ev, "FA_OPENING", amounts, map[string]uuid.UUID{"FA_CATEGORY_TAFS": a.CategoryDetail}); err != nil {
			return err
		}
		acq := in.AcquisitionDate
		if acq == nil {
			acq = &date
		}
		status := StatusActive
		var start, through *time.Time
		life := a.LifeMonths
		if cip {
			status = StatusCIP
		} else {
			start = &date // استهلاک در این سیستم از تاریخ افتتاحیه، روی عمر باقی‌مانده
			prev := date.AddDate(0, 0, -1)
			through = &prev
			if in.RemainingLifeMonths > 0 {
				life = in.RemainingLifeMonths
			}
			if !nbv.Sub(a.Salvage).IsPositive() {
				status = StatusFullyDepreciated
			}
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET acquisition_type = 'opening', acquisition_date = $2, in_service_date = $3, depreciation_start_date = $4,
		       depreciated_through = $5, useful_life_months = $6, cost = $7, accumulated_depreciation = $8, status = $9, updated_at = NOW() WHERE id = $1`,
			a.ID, acq, in.InServiceDate, start, through, life, in.OriginalCost, in.PriorAccumulatedDep, status)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

// ── مخارج سرمایه‌ای / هزینه‌ی در جریان تکمیل ───────────────────────────────

type AddCostInput struct {
	Date             time.Time       `json:"date"`
	Amount           decimal.Decimal `json:"amount"`
	VAT              decimal.Decimal `json:"vat"`
	CounterpartyID   *uuid.UUID      `json:"counterparty_detail_id"`
	Reference        string          `json:"reference_no"`
	ExtendLifeMonths int             `json:"extend_life_months"` // افزایش عمر مفید (مثلاً بهسازی اساسی)
	Description      string          `json:"description"`
}

// AddCost — حمل، نصب، راه‌اندازی، بهسازی سرمایه‌ای؛ برای دارایی در جریان تکمیل به همان حساب
func (s *Service) AddCost(ctx context.Context, tenantID, userID, assetID uuid.UUID, in AddCostInput) (*Asset, error) {
	in.Amount, in.VAT = round(in.Amount), round(in.VAT)
	if err := positive(in.Amount, "مبلغ"); err != nil {
		return nil, err
	}
	if in.VAT.IsNegative() {
		return nil, bad("INVALID_VAT", "ارزش افزوده نمی‌تواند منفی باشد")
	}
	if in.CounterpartyID == nil {
		return nil, bad("COUNTERPARTY_REQUIRED", "طرف حساب (از تفصیلی‌های اشخاص) الزامی است")
	}
	date := dateOnly(in.Date)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status != StatusActive && a.Status != StatusFullyDepreciated && a.Status != StatusCIP {
			return apperror.New("INVALID_STATUS", "افزایش بها فقط برای دارایی تحصیل‌شده و واگذارنشده ممکن است", 409)
		}
		if err := checkDate(ctx, tx, tenantID, a, date); err != nil {
			return err
		}
		if err := checkDetail(ctx, tx, tenantID, in.CounterpartyID, personDetailTypes, "طرف حساب"); err != nil {
			return err
		}
		cip := a.Status == StatusCIP
		amounts := map[string]decimal.Decimal{"FA_ADD_VAT": in.VAT, "FA_ADD_PAYABLE": in.Amount.Add(in.VAT)}
		evType := "improvement"
		if cip {
			amounts["FA_ADD_CIP_COST"], evType = in.Amount, "cip_cost"
		} else {
			amounts["FA_ADD_COST"] = in.Amount
		}
		ev := eventRow{Type: evType, Date: date, CostDelta: in.Amount, VAT: in.VAT, BookAfter: a.nbv().Add(in.Amount), Counterparty: in.CounterpartyID,
			Reference: in.Reference, Description: in.Description}
		if _, err := s.postEvent(ctx, tx, tenantID, userID, a, ev, "FA_IMPROVEMENT", amounts,
			map[string]uuid.UUID{"FA_CATEGORY_TAFS": a.CategoryDetail, "FA_PARTY_TAFS": *in.CounterpartyID}); err != nil {
			return err
		}
		status := a.Status
		if status == StatusFullyDepreciated {
			status = StatusActive
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET cost = cost + $2, status = $3, useful_life_months = useful_life_months + $4, updated_at = NOW() WHERE id = $1`,
			a.ID, in.Amount, status, max(in.ExtendLifeMonths, 0))
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

// ── سرمایه‌ای شدن (در جریان تکمیل ← آماده‌ی بهره‌برداری) ─────────────────────

type CapitalizeInput struct {
	InServiceDate     time.Time  `json:"in_service_date"`
	DepreciationStart *time.Time `json:"depreciation_start_date"`
	UsefulLifeMonths  int        `json:"useful_life_months"`
	Description       string     `json:"description"`
}

func (s *Service) Capitalize(ctx context.Context, tenantID, userID, assetID uuid.UUID, in CapitalizeInput) (*Asset, error) {
	date := dateOnly(in.InServiceDate)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status != StatusCIP {
			return apperror.New("NOT_CIP", "فقط دارایی در جریان تکمیل سرمایه‌ای می‌شود", 409)
		}
		if err := checkDate(ctx, tx, tenantID, a, date); err != nil {
			return err
		}
		ev := eventRow{Type: "capitalization", Date: date, BookAfter: a.nbv(), Description: in.Description}
		if _, err := s.postEvent(ctx, tx, tenantID, userID, a, ev, "FA_CAPITALIZATION",
			map[string]decimal.Decimal{"FA_CAPITALIZE": a.Cost}, map[string]uuid.UUID{"FA_CATEGORY_TAFS": a.CategoryDetail}); err != nil {
			return err
		}
		start := date
		if in.DepreciationStart != nil && !dateOnly(*in.DepreciationStart).Before(date) {
			start = dateOnly(*in.DepreciationStart)
		}
		life := a.LifeMonths
		if in.UsefulLifeMonths > 0 {
			life = in.UsefulLifeMonths
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET in_service_date = $2, depreciation_start_date = $3, useful_life_months = $4, status = 'active', updated_at = NOW() WHERE id = $1`,
			a.ID, date, start, life)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

// ── انتقال (بدون سند حسابداری) ─────────────────────────────────────────────

type TransferInput struct {
	Date               time.Time  `json:"date"`
	LocationID         *uuid.UUID `json:"location_id"`
	CustodianID        *uuid.UUID `json:"custodian_id"`
	CostCenterDetailID *uuid.UUID `json:"cost_center_detail_id"`
	Reason             string     `json:"reason"`
}

// Transfer — محل، تحویل‌گیرنده یا مرکز هزینه؛ تاریخچه نگه داشته می‌شود. مرکز هزینه از استهلاک‌های بعدی اثر می‌گیرد.
func (s *Service) Transfer(ctx context.Context, tenantID, userID, assetID uuid.UUID, in TransferInput) (*Asset, error) {
	if in.LocationID == nil && in.CustodianID == nil && in.CostCenterDetailID == nil {
		return nil, bad("NOTHING_TO_TRANSFER", "محل، تحویل‌گیرنده یا مرکز هزینه‌ی مقصد را تعیین کنید")
	}
	if in.Date.IsZero() {
		return nil, bad("INVALID_DATE", "تاریخ انتقال الزامی است")
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status == StatusSold || a.Status == StatusDisposed {
			return apperror.New("ASSET_CLOSED", "دارایی واگذارشده قابل انتقال نیست", 409)
		}
		var ok bool
		if in.LocationID != nil {
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_locations WHERE tenant_id = $1 AND id = $2 AND is_active)`, tenantID, *in.LocationID).Scan(&ok); err != nil || !ok {
				return bad("INVALID_LOCATION", "محل مقصد یافت نشد یا غیرفعال است")
			}
		}
		if in.CustodianID != nil {
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_custodians WHERE tenant_id = $1 AND id = $2 AND is_active)`, tenantID, *in.CustodianID).Scan(&ok); err != nil || !ok {
				return bad("INVALID_CUSTODIAN", "تحویل‌گیرنده یافت نشد یا غیرفعال است")
			}
		}
		if err := checkDetail(ctx, tx, tenantID, in.CostCenterDetailID, costCenterDetailTypes, "مرکز هزینه"); err != nil {
			return err
		}
		pick := func(to, cur *uuid.UUID) (*uuid.UUID, *uuid.UUID) {
			if to == nil {
				return cur, cur
			}
			return cur, to
		}
		fl, tl := pick(in.LocationID, a.LocationID)
		fc, tc := pick(in.CustodianID, a.CustodianID)
		fcc, tcc := pick(in.CostCenterDetailID, a.CostCenter)
		if _, err := tx.Exec(ctx, `INSERT INTO fa_transfers (tenant_id, asset_id, transfer_date, from_location_id, to_location_id, from_custodian_id, to_custodian_id,
		        from_cost_center_detail_id, to_cost_center_detail_id, reason, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''),$11)`,
			tenantID, a.ID, dateOnly(in.Date), fl, tl, fc, tc, fcc, tcc, in.Reason, userID); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET location_id = $2, custodian_id = $3, cost_center_detail_id = $4, updated_at = NOW() WHERE id = $1`, a.ID, tl, tc, tcc)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

// ── تجدید ارزیابی ──────────────────────────────────────────────────────────

type RevalueInput struct {
	Date      time.Time       `json:"date"`
	FairValue decimal.Decimal `json:"fair_value"` // ارزش منصفانه = ارزش دفتری تازه
	Reason    string          `json:"reason"`
	Reference string          `json:"reference_no"`
}

// Revalue — افزایش: بهای دفتری و مازاد؛ کاهش: نخست از مازاد همان دارایی، بقیه زیان. ادامه‌ی استهلاک روی عمر باقی‌مانده.
func (s *Service) Revalue(ctx context.Context, tenantID, userID, assetID uuid.UUID, in RevalueInput) (*Asset, error) {
	in.FairValue = round(in.FairValue)
	if in.FairValue.IsNegative() {
		return nil, bad("INVALID_AMOUNT", "ارزش منصفانه نمی‌تواند منفی باشد")
	}
	if strings.TrimSpace(in.Reason) == "" {
		return nil, bad("REASON_REQUIRED", "دلیل تجدید ارزیابی الزامی است")
	}
	date := dateOnly(in.Date)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status != StatusActive && a.Status != StatusFullyDepreciated {
			return apperror.New("INVALID_STATUS", "تجدید ارزیابی فقط برای دارایی در حال بهره‌برداری ممکن است", 409)
		}
		if err := checkDate(ctx, tx, tenantID, a, date); err != nil {
			return err
		}
		delta := in.FairValue.Sub(a.nbv())
		if delta.IsZero() {
			return bad("NO_CHANGE", "ارزش منصفانه با ارزش دفتری برابر است")
		}
		amounts := map[string]decimal.Decimal{}
		surplusDelta := decimal.Zero
		var loss decimal.Decimal
		if delta.IsPositive() {
			amounts["FA_REVAL_UP"] = delta
			surplusDelta = delta
		} else {
			dec := delta.Neg()
			fromSurplus := decimal.Min(dec, a.Surplus)
			loss = dec.Sub(fromSurplus)
			amounts["FA_REVAL_DOWN"], amounts["FA_REVAL_DOWN_SURPLUS"], amounts["FA_REVAL_DOWN_LOSS"] = dec, fromSurplus, loss
			surplusDelta = fromSurplus.Neg()
		}
		ev := eventRow{Type: "revaluation", Date: date, CostDelta: delta, SurplusDelta: surplusDelta, GainLoss: loss.Neg(), BookAfter: in.FairValue,
			Reason: in.Reason, Reference: in.Reference, Description: "تجدید ارزیابی"}
		if _, err := s.postEvent(ctx, tx, tenantID, userID, a, ev, "FA_REVALUATION", amounts, map[string]uuid.UUID{"FA_CATEGORY_TAFS": a.CategoryDetail}); err != nil {
			return err
		}
		status := StatusActive
		if !in.FairValue.Sub(a.Salvage).IsPositive() {
			status = StatusFullyDepreciated
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET cost = cost + $2, revaluation_surplus = revaluation_surplus + $3, status = $4, updated_at = NOW() WHERE id = $1`,
			a.ID, delta, surplusDelta, status)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

// ── کاهش ارزش ─────────────────────────────────────────────────────────────

type ImpairInput struct {
	Date      time.Time       `json:"date"`
	Amount    decimal.Decimal `json:"amount"`
	Reason    string          `json:"reason"`
	Reference string          `json:"reference_no"`
}

func (s *Service) Impair(ctx context.Context, tenantID, userID, assetID uuid.UUID, in ImpairInput) (*Asset, error) {
	in.Amount = round(in.Amount)
	if err := positive(in.Amount, "مبلغ کاهش ارزش"); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Reason) == "" {
		return nil, bad("REASON_REQUIRED", "دلیل کاهش ارزش الزامی است")
	}
	date := dateOnly(in.Date)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status != StatusActive && a.Status != StatusFullyDepreciated {
			return apperror.New("INVALID_STATUS", "کاهش ارزش فقط برای دارایی در حال بهره‌برداری ممکن است", 409)
		}
		if err := checkDate(ctx, tx, tenantID, a, date); err != nil {
			return err
		}
		if in.Amount.GreaterThan(a.nbv()) {
			return bad("EXCEEDS_BOOK_VALUE", "کاهش ارزش از ارزش دفتری بیشتر است")
		}
		after := a.nbv().Sub(in.Amount)
		ev := eventRow{Type: "impairment", Date: date, ImpDelta: in.Amount, GainLoss: in.Amount.Neg(), BookAfter: after, Reason: in.Reason, Reference: in.Reference,
			Description: "کاهش ارزش"}
		if _, err := s.postEvent(ctx, tx, tenantID, userID, a, ev, "FA_IMPAIRMENT", map[string]decimal.Decimal{"FA_IMPAIRMENT": in.Amount},
			map[string]uuid.UUID{"FA_CATEGORY_TAFS": a.CategoryDetail}); err != nil {
			return err
		}
		status := StatusActive
		if !after.Sub(a.Salvage).IsPositive() {
			status = StatusFullyDepreciated
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET accumulated_impairment = accumulated_impairment + $2, status = $3, updated_at = NOW() WHERE id = $1`, a.ID, in.Amount, status)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

// ── فروش و اسقاط ──────────────────────────────────────────────────────────

type DisposeInput struct {
	Date           time.Time       `json:"date"`
	Proceeds       decimal.Decimal `json:"proceeds"`
	CounterpartyID *uuid.UUID      `json:"counterparty_detail_id"` // خریدار (فروش) یا گیرنده‌ی مبلغ اسقاط
	Reason         string          `json:"reason"`
	Reference      string          `json:"reference_no"`
	Description    string          `json:"description"`
}

// Sell — فروش: استهلاک تا تاریخ فروش (در صورت نیاز) ← ارزش دفتری ← سود/زیان ← سند؛ خریدار از تفصیلی‌های اشخاص
func (s *Service) Sell(ctx context.Context, tenantID, userID, assetID uuid.UUID, in DisposeInput) (*Asset, error) {
	if in.CounterpartyID == nil {
		return nil, bad("COUNTERPARTY_REQUIRED", "خریدار (از تفصیلی‌های اشخاص) الزامی است")
	}
	if err := positive(round(in.Proceeds), "مبلغ فروش"); err != nil {
		return nil, err
	}
	return s.dispose(ctx, tenantID, userID, assetID, in, true)
}

// Dispose — اسقاط/خروج؛ مبلغ دریافتی اختیاری (با طرف حساب)
func (s *Service) Dispose(ctx context.Context, tenantID, userID, assetID uuid.UUID, in DisposeInput) (*Asset, error) {
	if strings.TrimSpace(in.Reason) == "" {
		return nil, bad("REASON_REQUIRED", "دلیل اسقاط/خروج الزامی است")
	}
	if round(in.Proceeds).IsPositive() && in.CounterpartyID == nil {
		return nil, bad("COUNTERPARTY_REQUIRED", "برای مبلغ دریافتی اسقاط، طرف حساب الزامی است")
	}
	return s.dispose(ctx, tenantID, userID, assetID, in, false)
}

func (s *Service) dispose(ctx context.Context, tenantID, userID, assetID uuid.UUID, in DisposeInput, sale bool) (*Asset, error) {
	in.Proceeds = round(in.Proceeds)
	if in.Proceeds.IsNegative() {
		return nil, bad("INVALID_AMOUNT", "مبلغ نمی‌تواند منفی باشد")
	}
	date := dateOnly(in.Date)
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		a, err := lockAsset(ctx, tx, tenantID, assetID)
		if err != nil {
			return err
		}
		if a.Status == StatusDraft || a.Status == StatusSold || a.Status == StatusDisposed {
			return apperror.New("INVALID_STATUS", "این دارایی تحصیل نشده یا پیش‌تر واگذار شده است", 409)
		}
		var parts int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM fa_assets WHERE parent_asset_id = $1 AND status NOT IN ('sold', 'disposed')`, a.ID).Scan(&parts); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if parts > 0 {
			return apperror.New("ASSET_HAS_COMPONENTS", "ابتدا اجزای این دارایی را واگذار کنید", 409)
		}
		if err := checkDate(ctx, tx, tenantID, a, date); err != nil {
			return err
		}
		if err := checkDetail(ctx, tx, tenantID, in.CounterpartyID, personDetailTypes, "طرف حساب"); err != nil {
			return err
		}
		// استهلاک تا تاریخ واگذاری (سند استهلاک جدا)؛ چیزی نبود، ادامه
		if a.Status == StatusActive && a.Method != MethodNone && (a.Through == nil || a.Through.Before(date)) {
			// از روز پس از آخرین استهلاک (یا آغاز استهلاک) تا تاریخ واگذاری؛ عقب‌ماندگی از سال مالی قبل ← نخست استهلاک آن دوره‌ها
			from := date
			if a.Through != nil {
				from = a.Through.AddDate(0, 0, 1)
			} else if a.DepStart != nil && a.DepStart.Before(date) {
				from = *a.DepStart
			}
			fyFrom, err := openFiscalYear(ctx, tx, tenantID, from, from)
			fyTo, _ := openFiscalYear(ctx, tx, tenantID, date, date)
			if err != nil || fyFrom != fyTo {
				return bad("DEPRECIATION_BEHIND", "استهلاک دوره‌های پیش از سال مالی واگذاری ثبت نشده؛ ابتدا استهلاک آن دوره‌ها را ثبت کنید")
			}
			if _, err := s.postRun(ctx, tx, tenantID, userID, from, date, DepreciationFilter{AssetIDs: []uuid.UUID{a.ID}}, "استهلاک تا تاریخ واگذاری"); err != nil {
				var ae *apperror.AppError
				if !errors.As(err, &ae) || ae.Code != "NOTHING_TO_DEPRECIATE" {
					return err
				}
			}
			if a, err = lockAsset(ctx, tx, tenantID, assetID); err != nil {
				return err
			}
		}
		gl := GainLoss(in.Proceeds, a.Cost, a.AccDep, a.Imp)
		amounts := map[string]decimal.Decimal{"FA_DISP_PROCEEDS": in.Proceeds, "FA_DISP_ACC_DEP": a.AccDep, "FA_DISP_IMPAIRMENT": a.Imp,
			"FA_DISP_REVAL_SURPLUS": a.Surplus, "FA_DISP_GAIN": decimal.Max(gl, decimal.Zero), "FA_DISP_LOSS": decimal.Max(gl.Neg(), decimal.Zero)}
		if a.Status == StatusCIP {
			amounts["FA_DISP_CIP_COST"] = a.Cost
		} else {
			amounts["FA_DISP_COST"] = a.Cost
		}
		details := map[string]uuid.UUID{"FA_CATEGORY_TAFS": a.CategoryDetail}
		if in.CounterpartyID != nil {
			details["FA_PARTY_TAFS"] = *in.CounterpartyID
		}
		evType, docType, status := "disposal", "FA_DISPOSAL", StatusDisposed
		if sale {
			evType, docType, status = "sale", "FA_SALE", StatusSold
		}
		ev := eventRow{Type: evType, Date: date, CostDelta: a.Cost.Neg(), AccDepDelta: a.AccDep.Neg(), ImpDelta: a.Imp.Neg(), SurplusDelta: a.Surplus.Neg(),
			Proceeds: in.Proceeds, GainLoss: gl, Counterparty: in.CounterpartyID, Reason: in.Reason, Reference: in.Reference, Description: in.Description}
		if _, err := s.postEvent(ctx, tx, tenantID, userID, a, ev, docType, amounts, details); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET status = $2, disposed_at = $3, updated_at = NOW() WHERE id = $1`, a.ID, status, date)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, assetID)
}

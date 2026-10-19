package fixedassets

// کارت دارایی: ساخت، ویرایش، حذف (فقط بی‌رویداد مالی)، فهرست و جزئیات با تاریخچه

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"

	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Asset struct {
	ID                    uuid.UUID       `json:"id"`
	AssetCode             string          `json:"asset_code"`
	AssetTag              *string         `json:"asset_tag"`
	Title                 string          `json:"title"`
	Description           string          `json:"description"`
	CategoryID            uuid.UUID       `json:"category_id"`
	CategoryName          string          `json:"category_name"`
	ParentAssetID         *uuid.UUID      `json:"parent_asset_id"`
	AcquisitionType       AcquisitionType `json:"acquisition_type"`
	AcquisitionDate       *time.Time      `json:"acquisition_date"`
	InServiceDate         *time.Time      `json:"in_service_date"`
	DepreciationStartDate *time.Time      `json:"depreciation_start_date"`
	UsefulLifeMonths      int             `json:"useful_life_months"`
	DepreciationMethod    Method          `json:"depreciation_method"`
	DecliningRate         decimal.Decimal `json:"declining_rate"`
	SalvageValue          decimal.Decimal `json:"salvage_value"`
	LocationID            *uuid.UUID      `json:"location_id"`
	LocationName          string          `json:"location_name"`
	CustodianID           *uuid.UUID      `json:"custodian_id"`
	CustodianName         string          `json:"custodian_name"`
	CostCenterDetailID    *uuid.UUID      `json:"cost_center_detail_id"`
	CostCenterName        string          `json:"cost_center_name"`
	SupplierDetailID      *uuid.UUID      `json:"supplier_detail_id"`
	SupplierName          string          `json:"supplier_name"`
	SupplierInvoiceNo     string          `json:"supplier_invoice_no"`
	SupplierInvoiceDate   *time.Time      `json:"supplier_invoice_date"`
	SerialNo              string          `json:"serial_no"`
	Manufacturer          string          `json:"manufacturer"`
	Model                 string          `json:"model"`
	Notes                 string          `json:"notes"`
	Status                Status          `json:"status"`
	Cost                  decimal.Decimal `json:"cost"`
	AccumulatedDep        decimal.Decimal `json:"accumulated_depreciation"`
	AccumulatedImpairment decimal.Decimal `json:"accumulated_impairment"`
	RevaluationSurplus    decimal.Decimal `json:"revaluation_surplus"`
	NetBookValue          decimal.Decimal `json:"net_book_value"`
	DepreciatedThrough    *time.Time      `json:"depreciated_through"`
	DisposedAt            *time.Time      `json:"disposed_at"`
	HasFinancialEvents    bool            `json:"has_financial_events"`
	CreatedAt             time.Time       `json:"created_at"`
}

// NetBook — ارزش دفتری = بهای دفتری − استهلاک انباشته − کاهش ارزش انباشته (بهای دفتری شامل تجدید ارزیابی است)
func NetBook(cost, accDep, impairment decimal.Decimal) decimal.Decimal {
	return cost.Sub(accDep).Sub(impairment)
}

type AssetInput struct {
	AssetTag           string          `json:"asset_tag"`
	Title              string          `json:"title"`
	Description        string          `json:"description"`
	CategoryID         uuid.UUID       `json:"category_id"`
	ParentAssetID      *uuid.UUID      `json:"parent_asset_id"`
	UsefulLifeMonths   int             `json:"useful_life_months"`
	DepreciationMethod Method          `json:"depreciation_method"`
	DecliningRate      decimal.Decimal `json:"declining_rate"`
	SalvageValue       decimal.Decimal `json:"salvage_value"`
	LocationID         *uuid.UUID      `json:"location_id"`
	CustodianID        *uuid.UUID      `json:"custodian_id"`
	CostCenterDetailID *uuid.UUID      `json:"cost_center_detail_id"`
	SerialNo           string          `json:"serial_no"`
	Manufacturer       string          `json:"manufacturer"`
	Model              string          `json:"model"`
	Notes              string          `json:"notes"`
}

const assetCols = `a.id, a.asset_code, a.asset_tag, a.title, COALESCE(a.description, ''), a.category_id, c.name, a.parent_asset_id,
	a.acquisition_type, a.acquisition_date, a.in_service_date, a.depreciation_start_date, a.useful_life_months, a.depreciation_method,
	a.declining_rate, a.salvage_value, a.location_id, COALESCE(l.name, ''), a.custodian_id, COALESCE(cu.name, ''),
	a.cost_center_detail_id, COALESCE(cc.name, ''), a.supplier_detail_id, COALESCE(sp.name, ''), COALESCE(a.supplier_invoice_no, ''),
	a.supplier_invoice_date, COALESCE(a.serial_no, ''), COALESCE(a.manufacturer, ''), COALESCE(a.model, ''), COALESCE(a.notes, ''),
	a.status, a.cost, a.accumulated_depreciation, a.accumulated_impairment, a.revaluation_surplus, a.depreciated_through, a.disposed_at,
	EXISTS (SELECT 1 FROM fa_asset_events e WHERE e.asset_id = a.id), a.created_at`

const assetFrom = ` FROM fa_assets a
	JOIN fa_categories c ON c.id = a.category_id
	LEFT JOIN fa_locations l ON l.id = a.location_id
	LEFT JOIN fa_custodians cu ON cu.id = a.custodian_id
	LEFT JOIN tafsili_accounts cc ON cc.id = a.cost_center_detail_id
	LEFT JOIN tafsili_accounts sp ON sp.id = a.supplier_detail_id`

func scanAsset(row pgx.Row) (*Asset, error) {
	a := &Asset{}
	err := row.Scan(&a.ID, &a.AssetCode, &a.AssetTag, &a.Title, &a.Description, &a.CategoryID, &a.CategoryName, &a.ParentAssetID,
		&a.AcquisitionType, &a.AcquisitionDate, &a.InServiceDate, &a.DepreciationStartDate, &a.UsefulLifeMonths, &a.DepreciationMethod,
		&a.DecliningRate, &a.SalvageValue, &a.LocationID, &a.LocationName, &a.CustodianID, &a.CustodianName,
		&a.CostCenterDetailID, &a.CostCenterName, &a.SupplierDetailID, &a.SupplierName, &a.SupplierInvoiceNo,
		&a.SupplierInvoiceDate, &a.SerialNo, &a.Manufacturer, &a.Model, &a.Notes,
		&a.Status, &a.Cost, &a.AccumulatedDep, &a.AccumulatedImpairment, &a.RevaluationSurplus, &a.DepreciatedThrough, &a.DisposedAt,
		&a.HasFinancialEvents, &a.CreatedAt)
	if err != nil {
		return nil, err
	}
	a.NetBookValue = NetBook(a.Cost, a.AccumulatedDep, a.AccumulatedImpairment)
	return a, nil
}

func (s *Service) GetAsset(ctx context.Context, tenantID, id uuid.UUID) (*Asset, error) {
	a, err := scanAsset(s.db.QueryRow(ctx, `SELECT `+assetCols+assetFrom+` WHERE a.tenant_id = $1 AND a.id = $2`, tenantID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("دارایی")
	}
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	return a, nil
}

type AssetFilter struct {
	Search      string
	CategoryID  *uuid.UUID
	LocationID  *uuid.UUID
	CustodianID *uuid.UUID
	Status      string
	Limit       int
	Offset      int
}

func (s *Service) ListAssets(ctx context.Context, tenantID uuid.UUID, f AssetFilter) ([]*Asset, int64, error) {
	where := []string{"a.tenant_id = $1"}
	args := []any{tenantID}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if q := strings.TrimSpace(f.Search); q != "" {
		add("(a.asset_code ILIKE '%%' || $%[1]d || '%%' OR a.asset_tag ILIKE '%%' || $%[1]d || '%%' OR a.title ILIKE '%%' || $%[1]d || '%%' OR a.serial_no ILIKE '%%' || $%[1]d || '%%')", q)
	}
	if f.CategoryID != nil {
		add("a.category_id = $%d", *f.CategoryID)
	}
	if f.LocationID != nil {
		add("a.location_id = $%d", *f.LocationID)
	}
	if f.CustodianID != nil {
		add("a.custodian_id = $%d", *f.CustodianID)
	}
	if f.Status != "" {
		add("a.status = $%d", f.Status)
	}
	cond := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM fa_assets a`+cond, args...).Scan(&total); err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	if f.Limit <= 0 {
		f.Limit = 50
	}
	args = append(args, f.Limit, f.Offset)
	rows, err := s.db.Query(ctx, `SELECT `+assetCols+assetFrom+cond+fmt.Sprintf(` ORDER BY a.asset_code LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	out := []*Asset{}
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, 0, apperror.ErrInternal.Wrap(err)
		}
		out = append(out, a)
	}
	return out, total, rows.Err()
}

// validateRefs — همه‌ی ارجاع‌ها در همین شرکت (ارجاع میان‌شرکتی ممنوع)
func (s *Service) validateRefs(ctx context.Context, q querier, tenantID uuid.UUID, in *AssetInput, selfID *uuid.UUID) error {
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_categories WHERE tenant_id = $1 AND id = $2 AND is_active)`, tenantID, in.CategoryID).Scan(&ok); err != nil || !ok {
		return bad("INVALID_CATEGORY", "گروه دارایی یافت نشد یا غیرفعال است")
	}
	if in.LocationID != nil {
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_locations WHERE tenant_id = $1 AND id = $2 AND is_active)`, tenantID, *in.LocationID).Scan(&ok); err != nil || !ok {
			return bad("INVALID_LOCATION", "محل استقرار یافت نشد یا غیرفعال است")
		}
	}
	if in.CustodianID != nil {
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_custodians WHERE tenant_id = $1 AND id = $2 AND is_active)`, tenantID, *in.CustodianID).Scan(&ok); err != nil || !ok {
			return bad("INVALID_CUSTODIAN", "تحویل‌گیرنده یافت نشد یا غیرفعال است")
		}
	}
	if in.ParentAssetID != nil {
		if selfID != nil && *selfID == *in.ParentAssetID {
			return bad("INVALID_PARENT", "دارایی نمی‌تواند جزء خودش باشد")
		}
		if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM fa_assets WHERE tenant_id = $1 AND id = $2 AND parent_asset_id IS NULL)`, tenantID, *in.ParentAssetID).Scan(&ok); err != nil || !ok {
			return bad("INVALID_PARENT", "دارایی اصلی یافت نشد (جزء یک‌سطحی است)")
		}
	}
	return checkDetail(ctx, q, tenantID, in.CostCenterDetailID, costCenterDetailTypes, "مرکز هزینه")
}

func (in *AssetInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	in.AssetTag = strings.TrimSpace(in.AssetTag)
	if in.Title == "" {
		return bad("INVALID_INPUT", "عنوان دارایی الزامی است")
	}
	if in.CategoryID == uuid.Nil {
		return bad("INVALID_CATEGORY", "گروه دارایی الزامی است")
	}
	if in.SalvageValue.IsNegative() {
		return bad("INVALID_SALVAGE", "ارزش اسقاط نمی‌تواند منفی باشد")
	}
	if in.DepreciationMethod != "" && !in.DepreciationMethod.Valid() {
		return bad("INVALID_METHOD", "روش استهلاک نامعتبر است")
	}
	return nil
}

func nullStr(v string) *string {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	return &v
}

// CreateAsset — کارت دارایی (پیش‌نویس)؛ اثر مالی با «تحصیل» یا «افتتاحیه» ثبت می‌شود. پیش‌فرض‌ها از گروه.
func (s *Service) CreateAsset(ctx context.Context, tenantID, userID uuid.UUID, in AssetInput) (*Asset, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	var id uuid.UUID
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.validateRefs(ctx, tx, tenantID, &in, nil); err != nil {
			return err
		}
		var life int
		var method Method
		var rate decimal.Decimal
		if err := tx.QueryRow(ctx, `SELECT default_useful_life_months, default_method, default_declining_rate FROM fa_categories WHERE id = $1`, in.CategoryID).Scan(&life, &method, &rate); err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if in.UsefulLifeMonths <= 0 {
			in.UsefulLifeMonths = life
		}
		if in.DepreciationMethod == "" {
			in.DepreciationMethod = method
		}
		if in.DepreciationMethod == MethodDecliningBalance && !in.DecliningRate.IsPositive() {
			in.DecliningRate = rate
		}
		if in.DepreciationMethod == MethodDecliningBalance && !in.DecliningRate.IsPositive() {
			return bad("INVALID_RATE", "نرخ استهلاک نزولی باید بزرگ‌تر از صفر باشد")
		}
		code, err := nextAssetCode(ctx, tx, tenantID)
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `INSERT INTO fa_assets (tenant_id, asset_code, asset_tag, title, description, category_id, parent_asset_id,
		      useful_life_months, depreciation_method, declining_rate, salvage_value, location_id, custodian_id, cost_center_detail_id,
		      serial_no, manufacturer, model, notes, created_by)
		    VALUES ($1,$2,$3,$4,NULLIF($5,''),$6,$7,$8,$9,$10,$11,$12,$13,$14,NULLIF($15,''),NULLIF($16,''),NULLIF($17,''),NULLIF($18,''),$19) RETURNING id`,
			tenantID, code, nullStr(in.AssetTag), in.Title, in.Description, in.CategoryID, in.ParentAssetID,
			in.UsefulLifeMonths, in.DepreciationMethod, in.DecliningRate, in.SalvageValue, in.LocationID, in.CustodianID, in.CostCenterDetailID,
			in.SerialNo, in.Manufacturer, in.Model, in.Notes, userID).Scan(&id)
		return uniqueErr(err, "پلاک اموال تکراری است")
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, id)
}

// nextAssetCode — FA-000001 به بعد، یکتا در شرکت (قفل تراکنشی)
func nextAssetCode(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID) (string, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "fa_asset_code:"+tenantID.String()); err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	var n int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(substring(asset_code FROM 4)::bigint), 0) + 1 FROM fa_assets
	                             WHERE tenant_id = $1 AND asset_code ~ '^FA-[0-9]+$'`, tenantID).Scan(&n); err != nil {
		return "", apperror.ErrInternal.Wrap(err)
	}
	return fmt.Sprintf("FA-%06d", n), nil
}

// UpdateAsset — اطلاعات توصیفی همیشه؛ گروه پس از نخستین رویداد مالی قفل است (تفصیلی سندهای ثبت‌شده). پارامترهای
// استهلاک (عمر، روش، اسقاط) فقط تا پیش از نخستین استهلاک ثبت‌شده قابل تغییرند (محاسبه‌ی دوباره در موتور استهلاک).
func (s *Service) UpdateAsset(ctx context.Context, tenantID, id uuid.UUID, in AssetInput) (*Asset, error) {
	if err := in.normalize(); err != nil {
		return nil, err
	}
	err := s.inTx(ctx, func(tx pgx.Tx) error {
		cur, err := scanAsset(tx.QueryRow(ctx, `SELECT `+assetCols+assetFrom+` WHERE a.tenant_id = $1 AND a.id = $2 FOR UPDATE OF a`, tenantID, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("دارایی")
		}
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if cur.Status == StatusSold || cur.Status == StatusDisposed {
			return apperror.New("ASSET_CLOSED", "دارایی واگذارشده قابل ویرایش نیست", 409)
		}
		if cur.HasFinancialEvents && in.CategoryID != cur.CategoryID {
			return apperror.New("CATEGORY_LOCKED", "گروه دارایی دارای رویداد مالی قابل تغییر نیست", 409)
		}
		if in.UsefulLifeMonths <= 0 {
			in.UsefulLifeMonths = cur.UsefulLifeMonths
		}
		if in.DepreciationMethod == "" {
			in.DepreciationMethod = cur.DepreciationMethod
		}
		depChanged := in.UsefulLifeMonths != cur.UsefulLifeMonths || in.DepreciationMethod != cur.DepreciationMethod ||
			!in.DecliningRate.Equal(cur.DecliningRate) || !in.SalvageValue.Equal(cur.SalvageValue)
		if depChanged && cur.AccumulatedDep.IsPositive() && cur.DepreciatedThrough != nil {
			// پارامترها برای دوره‌های آینده تغییر می‌کنند؛ دوره‌های ثبت‌شده دست نمی‌خورند (موتور استهلاک از ارزش دفتری فعلی ادامه می‌دهد)
			if in.SalvageValue.GreaterThan(NetBook(cur.Cost, cur.AccumulatedDep, cur.AccumulatedImpairment)) {
				return bad("INVALID_SALVAGE", "ارزش اسقاط از ارزش دفتری فعلی بیشتر است")
			}
		}
		if in.DepreciationMethod == MethodDecliningBalance && !in.DecliningRate.IsPositive() {
			return bad("INVALID_RATE", "نرخ استهلاک نزولی باید بزرگ‌تر از صفر باشد")
		}
		if err := s.validateRefs(ctx, tx, tenantID, &in, &id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE fa_assets SET asset_tag = $3, title = $4, description = NULLIF($5,''), category_id = $6, parent_asset_id = $7,
		      useful_life_months = $8, depreciation_method = $9, declining_rate = $10, salvage_value = $11, location_id = $12, custodian_id = $13,
		      cost_center_detail_id = $14, serial_no = NULLIF($15,''), manufacturer = NULLIF($16,''), model = NULLIF($17,''), notes = NULLIF($18,''),
		      updated_at = NOW() WHERE tenant_id = $1 AND id = $2`,
			tenantID, id, nullStr(in.AssetTag), in.Title, in.Description, in.CategoryID, in.ParentAssetID,
			in.UsefulLifeMonths, in.DepreciationMethod, in.DecliningRate, in.SalvageValue, in.LocationID, in.CustodianID,
			in.CostCenterDetailID, in.SerialNo, in.Manufacturer, in.Model, in.Notes)
		return uniqueErr(err, "پلاک اموال تکراری است")
	})
	if err != nil {
		return nil, err
	}
	return s.GetAsset(ctx, tenantID, id)
}

// DeleteAsset — فقط کارت بی‌رویداد مالی و بی‌جزء؛ تاریخچه‌ی مالی هرگز خاموش حذف نمی‌شود
func (s *Service) DeleteAsset(ctx context.Context, tenantID, id uuid.UUID) error {
	return s.inTx(ctx, func(tx pgx.Tx) error {
		var events, parts int
		err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM fa_asset_events WHERE asset_id = $2), (SELECT count(*) FROM fa_assets WHERE parent_asset_id = $2)
		                          FROM fa_assets WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, id).Scan(&events, &parts)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("دارایی")
		}
		if err != nil {
			return apperror.ErrInternal.Wrap(err)
		}
		if events > 0 {
			return apperror.New("ASSET_HAS_HISTORY", "دارایی دارای رویداد مالی حذف‌شدنی نیست؛ از فروش یا اسقاط استفاده کنید", 409)
		}
		if parts > 0 {
			return apperror.New("ASSET_HAS_COMPONENTS", "دارایی دارای جزء حذف‌شدنی نیست", 409)
		}
		for _, q := range []string{`DELETE FROM fa_transfers WHERE asset_id = $1`, `DELETE FROM fa_attachments WHERE asset_id = $1`,
			`DELETE FROM fa_physical_count_lines WHERE asset_id = $1`, `DELETE FROM fa_assets WHERE id = $1`} {
			if _, err := tx.Exec(ctx, q, id); err != nil {
				return apperror.ErrInternal.Wrap(err)
			}
		}
		return nil
	})
}

// ── تاریخچه (کارت دارایی) ─────────────────────────────────────────────────

type Event struct {
	ID               uuid.UUID       `json:"id"`
	EventType        string          `json:"event_type"`
	EventDate        time.Time       `json:"event_date"`
	CostDelta        decimal.Decimal `json:"cost_delta"`
	AccDepDelta      decimal.Decimal `json:"acc_dep_delta"`
	ImpairmentDelta  decimal.Decimal `json:"impairment_delta"`
	SurplusDelta     decimal.Decimal `json:"surplus_delta"`
	VATAmount        decimal.Decimal `json:"vat_amount"`
	Proceeds         decimal.Decimal `json:"proceeds"`
	GainLoss         decimal.Decimal `json:"gain_loss"`
	BookValueAfter   decimal.Decimal `json:"book_value_after"`
	CounterpartyName string          `json:"counterparty_name"`
	ReferenceNo      string          `json:"reference_no"`
	Reason           string          `json:"reason"`
	Description      string          `json:"description"`
	JournalEntryID   *uuid.UUID      `json:"journal_entry_id"`
	JournalNumber    *int64          `json:"journal_number"`
	JournalStatus    string          `json:"journal_status"`
}

type Transfer struct {
	ID             uuid.UUID `json:"id"`
	TransferDate   time.Time `json:"transfer_date"`
	FromLocation   string    `json:"from_location"`
	ToLocation     string    `json:"to_location"`
	FromCustodian  string    `json:"from_custodian"`
	ToCustodian    string    `json:"to_custodian"`
	FromCostCenter string    `json:"from_cost_center"`
	ToCostCenter   string    `json:"to_cost_center"`
	Reason         string    `json:"reason"`
}

type AssetHistory struct {
	Events    []*Event    `json:"events"`
	Transfers []*Transfer `json:"transfers"`
}

func (s *Service) History(ctx context.Context, tenantID, assetID uuid.UUID) (*AssetHistory, error) {
	if _, err := s.GetAsset(ctx, tenantID, assetID); err != nil {
		return nil, err
	}
	h := &AssetHistory{Events: []*Event{}, Transfers: []*Transfer{}}
	rows, err := s.db.Query(ctx, `SELECT e.id, e.event_type, e.event_date, e.cost_delta, e.acc_dep_delta, e.impairment_delta, e.surplus_delta,
	       e.vat_amount, e.proceeds, e.gain_loss, e.book_value_after, COALESCE(t.name, ''), COALESCE(e.reference_no, ''), COALESCE(e.reason, ''),
	       COALESCE(e.description, ''), e.journal_entry_id, j.document_number::bigint, COALESCE(j.status::text, '')
	  FROM fa_asset_events e
	  LEFT JOIN tafsili_accounts t ON t.id = e.counterparty_detail_id
	  LEFT JOIN journal_entries j ON j.id = e.journal_entry_id
	 WHERE e.tenant_id = $1 AND e.asset_id = $2 ORDER BY e.event_date, e.created_at`, tenantID, assetID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer rows.Close()
	for rows.Next() {
		e := &Event{}
		if err := rows.Scan(&e.ID, &e.EventType, &e.EventDate, &e.CostDelta, &e.AccDepDelta, &e.ImpairmentDelta, &e.SurplusDelta,
			&e.VATAmount, &e.Proceeds, &e.GainLoss, &e.BookValueAfter, &e.CounterpartyName, &e.ReferenceNo, &e.Reason,
			&e.Description, &e.JournalEntryID, &e.JournalNumber, &e.JournalStatus); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		h.Events = append(h.Events, e)
	}
	trows, err := s.db.Query(ctx, `SELECT t.id, t.transfer_date, COALESCE(fl.name, ''), COALESCE(tl.name, ''), COALESCE(fc.name, ''), COALESCE(tc.name, ''),
	       COALESCE(fcc.name, ''), COALESCE(tcc.name, ''), COALESCE(t.reason, '')
	  FROM fa_transfers t
	  LEFT JOIN fa_locations fl ON fl.id = t.from_location_id LEFT JOIN fa_locations tl ON tl.id = t.to_location_id
	  LEFT JOIN fa_custodians fc ON fc.id = t.from_custodian_id LEFT JOIN fa_custodians tc ON tc.id = t.to_custodian_id
	  LEFT JOIN tafsili_accounts fcc ON fcc.id = t.from_cost_center_detail_id LEFT JOIN tafsili_accounts tcc ON tcc.id = t.to_cost_center_detail_id
	 WHERE t.tenant_id = $1 AND t.asset_id = $2 ORDER BY t.transfer_date, t.created_at`, tenantID, assetID)
	if err != nil {
		return nil, apperror.ErrInternal.Wrap(err)
	}
	defer trows.Close()
	for trows.Next() {
		t := &Transfer{}
		if err := trows.Scan(&t.ID, &t.TransferDate, &t.FromLocation, &t.ToLocation, &t.FromCustodian, &t.ToCustodian, &t.FromCostCenter, &t.ToCostCenter, &t.Reason); err != nil {
			return nil, apperror.ErrInternal.Wrap(err)
		}
		h.Transfers = append(h.Transfers, t)
	}
	return h, trows.Err()
}

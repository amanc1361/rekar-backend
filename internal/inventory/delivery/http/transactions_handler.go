package http

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/inventory/domain"
	"github.com/saas-accounting/backend/internal/inventory/usecase/transactions"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// ═══════════════════════════════════════════════════════════════════════
// API رسید و حواله. مقادیر رشته‌ی دهدهی؛ تاریخ‌ها YYYY-MM-DD. بهای ورودی
// کاربر فقط در رسید پذیرفته و در backend محاسبه می‌شود؛ جمع‌ها هرگز از کلاینت.
// ═══════════════════════════════════════════════════════════════════════

// SetTransactions — تزریق سرویس رسید و حواله
func (h *Handler) SetTransactions(s *transactions.Service) { h.transactions = s }

type txLineReq struct {
	VariantID                       uuid.UUID       `json:"variant_id"`
	UnitID                          *uuid.UUID      `json:"unit_id"`
	Quantity                        string          `json:"quantity"`
	UnitCost                        string          `json:"unit_cost"`
	BatchNumber                     string          `json:"batch_number"`
	ProductionDate                  *string         `json:"production_date"`
	ExpirationDate                  *string         `json:"expiration_date"`
	BatchID                         *uuid.UUID      `json:"batch_id"`
	Serials                         []string        `json:"serials"`
	Description                     string          `json:"description"`
	ReceiptSpecificationValues      json.RawMessage `json:"receipt_specification_values"`
	ReceiptSpecificationDefinitions json.RawMessage `json:"receipt_specification_definitions"`
}

type txReq struct {
	TypeID               uuid.UUID   `json:"transaction_type_id"`
	WarehouseID          uuid.UUID   `json:"warehouse_id"`
	DestinationID        *uuid.UUID  `json:"destination_warehouse_id"`
	DocumentDate         string      `json:"document_date"`
	FiscalYearID         uuid.UUID   `json:"fiscal_year_id"` // دوره مالی فعال (الزامی)
	Description          string      `json:"description"`
	CounterpartyDetailID *uuid.UUID  `json:"counterparty_detail_id"` // تفصیلی حسابداری طرف مقابل
	ProjectDetailID      *uuid.UUID  `json:"project_detail_id"`
	CostCenterID         *uuid.UUID  `json:"cost_center_id"`
	Lines                []txLineReq `json:"lines"`
}

func parseDate(field string, v *string) (*time.Time, error) {
	if v == nil || *v == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", *v)
	if err != nil {
		return nil, apperror.New("INVALID_DATE", "تاریخ نامعتبر در «"+field+"»: "+*v, 400)
	}
	return &t, nil
}

func parseNum(field, v string) (decimal.Decimal, error) {
	if v == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(v)
	if err != nil {
		return decimal.Zero, apperror.New("INVALID_NUMBER", "عدد نامعتبر در «"+field+"»: "+v, 400)
	}
	return d, nil
}

func (q *txReq) toInput() (*domain.SaveTransactionInput, error) {
	date, err := parseDate("تاریخ سند", &q.DocumentDate)
	if err != nil {
		return nil, err
	}
	if date == nil {
		return nil, apperror.New("DATE_REQUIRED", "تاریخ سند الزامی است", 400)
	}
	if q.FiscalYearID == uuid.Nil {
		return nil, apperror.New("FISCAL_YEAR_REQUIRED", "دوره مالی فعال مشخص نیست", 400)
	}
	in := &domain.SaveTransactionInput{TypeID: q.TypeID, WarehouseID: q.WarehouseID, DestinationWarehouseID: q.DestinationID, DocumentDate: *date, Description: q.Description, FiscalYearID: q.FiscalYearID,
		CounterpartyDetailID: q.CounterpartyDetailID, ProjectDetailID: q.ProjectDetailID, CostCenterID: q.CostCenterID}
	for _, l := range q.Lines {
		qty, err := parseNum("مقدار", l.Quantity)
		if err != nil {
			return nil, err
		}
		cost, err := parseNum("بها", l.UnitCost)
		if err != nil {
			return nil, err
		}
		pd, err := parseDate("تاریخ تولید", l.ProductionDate)
		if err != nil {
			return nil, err
		}
		ed, err := parseDate("تاریخ انقضا", l.ExpirationDate)
		if err != nil {
			return nil, err
		}
		in.Lines = append(in.Lines, domain.TransactionLineInput{VariantID: l.VariantID, UnitID: l.UnitID, Quantity: qty, UnitCost: cost,
			BatchNumber: l.BatchNumber, ProductionDate: pd, ExpirationDate: ed, BatchID: l.BatchID, Serials: l.Serials, Description: l.Description,
			ReceiptSpecificationValues: l.ReceiptSpecificationValues, ReceiptSpecificationDefinitions: l.ReceiptSpecificationDefinitions})
	}
	return in, nil
}

type txLineResp struct {
	ID                              uuid.UUID       `json:"id"`
	LineNo                          int             `json:"line_no"`
	VariantID                       uuid.UUID       `json:"variant_id"`
	ProductCode                     string          `json:"product_code"`
	ProductName                     string          `json:"product_name"`
	UnitID                          uuid.UUID       `json:"unit_id"`
	UnitName                        string          `json:"unit_name"`
	ConversionFactor                string          `json:"conversion_factor"`
	Quantity                        string          `json:"quantity"`
	BaseQuantity                    string          `json:"base_quantity"`
	UnitCost                        string          `json:"unit_cost"`
	TotalCost                       string          `json:"total_cost"`
	TrackingType                    string          `json:"tracking_type"`
	BatchNumber                     string          `json:"batch_number"`
	ProductionDate                  *string         `json:"production_date"`
	ExpirationDate                  *string         `json:"expiration_date"`
	BatchID                         *uuid.UUID      `json:"batch_id"`
	Serials                         []string        `json:"serials"`
	Description                     string          `json:"description"`
	ReceiptSpecificationValues      json.RawMessage `json:"receipt_specification_values"`
	ReceiptSpecificationDefinitions json.RawMessage `json:"receipt_specification_definitions"`
}

type txResp struct {
	ID                   uuid.UUID    `json:"id"`
	Direction            string       `json:"direction"`
	Number               int          `json:"transaction_number"`
	TypeID               uuid.UUID    `json:"transaction_type_id"`
	TypeCode             string       `json:"type_code"`
	TypeTitle            string       `json:"type_title"`
	WarehouseID          uuid.UUID    `json:"warehouse_id"`
	WarehouseName        string       `json:"warehouse_name"`
	DestinationID        *uuid.UUID   `json:"destination_warehouse_id"`
	DestinationName      string       `json:"destination_warehouse_name"`
	PairedID             *uuid.UUID   `json:"paired_transaction_id"`
	DocumentDate         string       `json:"document_date"`
	Status               string       `json:"status"`
	Description          string       `json:"description"`
	CounterpartyDetailID *uuid.UUID   `json:"counterparty_detail_id"` // تفصیلی حسابداری طرف مقابل
	CounterpartyName     string       `json:"counterparty_name"`
	ProjectDetailID      *uuid.UUID   `json:"project_detail_id"`
	ProjectName          string       `json:"project_name"`
	CostCenterID         *uuid.UUID   `json:"cost_center_id"`
	CostCenterName       string       `json:"cost_center_name"`
	TotalQuantity        string       `json:"total_quantity"`
	TotalCost            string       `json:"total_cost"`
	VoucherID            *uuid.UUID   `json:"voucher_id"`
	IsManual             bool         `json:"is_manual"`
	FinalizedAt          *time.Time   `json:"finalized_at"`
	CancelledAt          *time.Time   `json:"cancelled_at"`
	CancelReason         string       `json:"cancel_reason"`
	Lines                []txLineResp `json:"lines,omitempty"`
}

func ymdPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

func toTxResp(t *domain.Transaction, money bool) txResp {
	r := txResp{ID: t.ID, Direction: string(t.Direction), Number: t.Number, TypeID: t.TypeID, TypeCode: t.TypeCode, TypeTitle: t.TypeTitle,
		WarehouseID: t.WarehouseID, WarehouseName: t.WarehouseName, DestinationID: t.DestinationWarehouseID,
		DestinationName: t.DestinationWarehouseName, PairedID: t.PairedTransactionID, DocumentDate: t.DocumentDate.Format("2006-01-02"), Status: string(t.Status),
		Description: t.Description, CounterpartyDetailID: t.CounterpartyDetailID, CounterpartyName: t.CounterpartyName, ProjectDetailID: t.ProjectDetailID,
		ProjectName: t.ProjectName, CostCenterID: t.CostCenterID, CostCenterName: t.CostCenterName, TotalQuantity: t.TotalQuantity.String(), VoucherID: t.VoucherID, IsManual: t.IsManual, FinalizedAt: t.FinalizedAt,
		CancelledAt: t.CancelledAt, CancelReason: t.CancelReason}
	if money {
		r.TotalCost = t.TotalCost.String()
	}
	for _, l := range t.Lines {
		lr := txLineResp{ID: l.ID, LineNo: l.LineNo, VariantID: l.VariantID, ProductCode: l.ProductCode, ProductName: l.ProductName, UnitID: l.UnitID,
			UnitName: l.UnitName, ConversionFactor: l.ConversionFactor.String(), Quantity: l.Quantity.String(), BaseQuantity: l.BaseQuantity.String(),
			TrackingType: string(l.TrackingType), BatchNumber: l.BatchNumber, ProductionDate: ymdPtr(l.ProductionDate),
			ExpirationDate: ymdPtr(l.ExpirationDate), BatchID: l.BatchID, Serials: l.Serials, Description: l.Description,
			ReceiptSpecificationValues: l.ReceiptSpecificationValues, ReceiptSpecificationDefinitions: l.ReceiptSpecificationDefinitions}
		if lr.Serials == nil {
			lr.Serials = []string{}
		}
		if money {
			lr.UnitCost, lr.TotalCost = l.UnitCost.String(), l.TotalCost.String()
		}
		r.Lines = append(r.Lines, lr)
	}
	return r
}

func (h *Handler) txService() (*transactions.Service, error) {
	if h.transactions == nil {
		return nil, apperror.New("NOT_CONFIGURED", "رسید و حواله پیکربندی نشده", 503)
	}
	return h.transactions, nil
}

// ListTransactions GET /inventory/transactions?direction=&status=&warehouse_id=&from=&to=&page=&per_page=
func (h *Handler) ListTransactions(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	q := r.URL.Query()
	f := domain.TransactionFilter{}
	if v := q.Get("direction"); v != "" {
		d := domain.Direction(v)
		f.Direction = &d
	}
	if v := q.Get("status"); v != "" {
		s := domain.TxStatus(v)
		f.Status = &s
	}
	if v := q.Get("warehouse_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			f.WarehouseID = &id
		}
	}
	from, to := q.Get("from"), q.Get("to")
	if f.From, err = parseDate("از تاریخ", &from); err != nil {
		response.Error(w, err)
		return
	}
	if f.To, err = parseDate("تا تاریخ", &to); err != nil {
		response.Error(w, err)
		return
	}
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = 1
	}
	if per < 1 || per > 200 {
		per = 50
	}
	f.Limit, f.Offset = per, (page-1)*per
	list, total, err := svc.List(r.Context(), tenantOf(r), f)
	if err != nil {
		response.Error(w, err)
		return
	}
	money := !hideMoney(r)
	out := make([]txResp, 0, len(list))
	for _, t := range list {
		out = append(out, toTxResp(t, money))
	}
	response.OKWithMeta(w, out, &response.Meta{Page: page, PerPage: per, Total: total, TotalPages: int((total + int64(per) - 1) / int64(per))})
}

// GetTransaction GET /inventory/transactions/{id}
func (h *Handler) GetTransaction(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	t, err := svc.Get(r.Context(), tenantOf(r), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toTxResp(t, !hideMoney(r)))
}

func (h *Handler) respondTx(w http.ResponseWriter, r *http.Request, svc *transactions.Service, id uuid.UUID, created bool) {
	t, err := svc.Get(r.Context(), tenantOf(r), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if created {
		response.Created(w, toTxResp(t, !hideMoney(r)))
		return
	}
	response.OK(w, toTxResp(t, !hideMoney(r)))
}

// CreateTransaction POST /inventory/transactions — پیش‌نویس
func (h *Handler) CreateTransaction(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	var q txReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	in, err := q.toInput()
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := svc.CreateDraft(r.Context(), tenantOf(r), contextkey.UserID(r.Context()), in)
	if err != nil {
		response.Error(w, err)
		return
	}
	h.respondTx(w, r, svc, id, true)
}

// UpdateTransaction PUT /inventory/transactions/{id} — پیش‌نویس یا قطعی (ثبت مجدد)
func (h *Handler) UpdateTransaction(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q txReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	in, err := q.toInput()
	if err != nil {
		response.Error(w, err)
		return
	}
	// پیش‌نویس ← ویرایش ساده؛ قطعی ← ویرایش با ثبت مجدد (موجودی و سند حسابداری)
	if err := svc.Save(r.Context(), tenantOf(r), contextkey.UserID(r.Context()), id, in); err != nil {
		response.Error(w, err)
		return
	}
	h.respondTx(w, r, svc, id, false)
}

// DeleteTransaction DELETE /inventory/transactions/{id} — فقط رسید/حواله‌ی دستی
func (h *Handler) DeleteTransaction(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := svc.DeleteManual(r.Context(), tenantOf(r), contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// FinalizeTransaction POST /inventory/transactions/{id}/finalize — اتمی با سند حسابداری
func (h *Handler) FinalizeTransaction(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if _, err := svc.Finalize(r.Context(), tenantOf(r), contextkey.UserID(r.Context()), id); err != nil {
		response.Error(w, err)
		return
	}
	h.respondTx(w, r, svc, id, false)
}

// CancelTransaction POST /inventory/transactions/{id}/cancel — {"reason": "..."}
func (h *Handler) CancelTransaction(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	id, err := idParam(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	if err := svc.Cancel(r.Context(), tenantOf(r), contextkey.UserID(r.Context()), id, q.Reason); err != nil {
		response.Error(w, err)
		return
	}
	h.respondTx(w, r, svc, id, false)
}

// ListTransactionTypes GET /inventory/transaction-types?direction= — انواع فعال برای فرم
func (h *Handler) ListTransactionTypes(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	var dir *domain.Direction
	if v := r.URL.Query().Get("direction"); v != "" {
		d := domain.Direction(v)
		dir = &d
	}
	list, err := svc.ListTypes(r.Context(), dir, true)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toTypeResps(list))
}

// AvailableBatches GET /inventory/batches/available?variant_id=&warehouse_id=
func (h *Handler) AvailableBatches(w http.ResponseWriter, r *http.Request) {
	svc, err := h.txService()
	if err != nil {
		response.Error(w, err)
		return
	}
	vid, err1 := uuid.Parse(r.URL.Query().Get("variant_id"))
	wid, err2 := uuid.Parse(r.URL.Query().Get("warehouse_id"))
	if err1 != nil || err2 != nil {
		response.Error(w, apperror.ErrInvalidID)
		return
	}
	list, err := svc.AvailableBatches(r.Context(), tenantOf(r), vid, wid)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

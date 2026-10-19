// Package costreport — هسته‌ی مشترک گزارش‌های حسابداری انبار (کارت حسابداری و کاردکس) با دو روش ارزش‌گذاری.
//
// منبع: حرکت‌های قطعی انبار (stock_movements: فقط اسناد قطعی حرکت دارند؛ ابطال و اصلاح، حرکت معکوس ثبت می‌کنند).
// سند حسابداری و قیمت فروش هیچ‌کدام منبع ارزش‌گذاری نیستند. محاسبه با decimal دقیق، به واحد اصلی (base quantity).
//
//   - میانگین موزون متحرک: بها و مبلغ هر حرکت دقیقاً همانی است که موتور بهای انبار هنگام قطعی‌شدن سند ثبت کرده
//     (و به حسابداری رفته)؛ گزارش فقط به ترتیب قطعی جمع می‌زند — موتور بهای موازی ساخته نمی‌شود.
//   - FIFO: لایه‌های بهای واقعی از همان حرکت‌ها: هر ورود یک لایه، خروج از قدیمی‌ترین لایه‌ی همان انبار؛ انتقال لایه‌های
//     مصرف‌شده را به انبار مقصد می‌برد؛ ابطال خروج، مقدار را به همان لایه‌ها برمی‌گرداند؛ برگشت از خرید اول از لایه‌ی
//     رسید خودش؛ برگشت از فروش با بهای FIFO خروج اصلی. سند حسابداری انبار همچنان با میانگین موزون است.
//
// ترتیب قطعی: تاریخ سند، سپس ترتیب درج حرکت (seq).
package costreport

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/shopspring/decimal"
)

type Method string

const (
	WeightedAverage Method = "weighted-average"
	FIFO            Method = "fifo"
)

func (m Method) Valid() bool { return m == WeightedAverage || m == FIFO }

// Title — نام روش برای سربرگ و خروجی
func (m Method) Title() string {
	if m == FIFO {
		return "FIFO (اولین صادره از اولین وارده)"
	}
	return "میانگین موزون متحرک"
}

// Filter — فیلترهای مشترک چهار گزارش. تاریخ‌ها روی تاریخ سند/حرکت انبار.
type Filter struct {
	From, To     time.Time
	WarehouseIDs []uuid.UUID // خالی = همه‌ی انبارها
	VariantID    *uuid.UUID
	CategoryID   *uuid.UUID // با زیرگروه‌ها
	TypeID       *uuid.UUID // نوع عملیات انبار
	Query        string     // کد، نام، شناسه یا بارکد کالا
	ProductType  string
	TrackingType string
}

// Movement — یک حرکت قطعی با زمینه‌ی سندش
type Movement struct {
	ID, VariantID, WarehouseID uuid.UUID
	Date                       time.Time
	Seq                        int64
	Qty                        decimal.Decimal // ورود مثبت، خروج منفی (واحد اصلی)
	UnitCost, TotalCost        decimal.Decimal // ثبت‌شده توسط موتور بها (همیشه مثبت)
	TxID, LineID               uuid.UUID
	LineNo, TxNumber           int
	TxTypeID                   uuid.UUID
	TxTypeTitle, TxTypeCode    string
	DestWH, PairedTxID         *uuid.UUID
	PairedSourceWH             *uuid.UUID // انبار مبدأ وقتی این حرکت سوی رسید یک انتقال است
	CostSourceLineID           *uuid.UUID
	WarehouseName, Batch       string
}

func (m *Movement) In() bool { return m.Qty.IsPositive() }

// isTransfer — سوی خروج (با انبار مقصد) یا سوی ورود (رسید جفت) یک انتقال میان انبارها
func (m *Movement) isTransfer() bool {
	return (!m.In() && m.DestWH != nil) || (m.In() && m.PairedSourceWH != nil)
}

// Piece — مصرف یک خروج از یک لایه‌ی FIFO (برای Drill-down و حسابرسی)
type Piece struct {
	LayerDate      time.Time       `json:"layer_date"`
	SourceTxID     uuid.UUID       `json:"source_transaction_id"`
	SourceNumber   int             `json:"source_number"`
	SourceType     string          `json:"source_type"`
	WarehouseName  string          `json:"warehouse_name"`
	OriginalQty    decimal.Decimal `json:"original_qty"`
	ConsumedQty    decimal.Decimal `json:"consumed_qty"`
	RemainingAfter decimal.Decimal `json:"remaining_after"`
	UnitCost       decimal.Decimal `json:"unit_cost"`
	Amount         decimal.Decimal `json:"amount"`
	Deficit        bool            `json:"deficit"` // مقدار بیش از لایه‌ها (موجودی منفی)
	layer          *layer
}

// Valued — نتیجه‌ی ارزش‌گذاری یک حرکت با روش انتخابی
type Valued struct {
	Qty    decimal.Decimal // مقدار مثبت
	Amount decimal.Decimal // مبلغ مثبت
	Pieces []Piece         // فقط FIFO و فقط خروج
}

// UnitCost — فی (مبلغ ÷ مقدار؛ برای خروج FIFO چندلایه = فی مؤثر)
func (v *Valued) UnitCost() decimal.Decimal {
	if v.Qty.IsZero() {
		return decimal.Zero
	}
	return v.Amount.Div(v.Qty).Round(6)
}

type Core struct{ db *pgxpool.Pool }

func New(db *pgxpool.Pool) *Core { return &Core{db: db} }

func wrap(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*apperror.AppError); ok {
		return err
	}
	return apperror.ErrInternal.Wrap(err)
}

// stream — حرکت‌های قطعی گونه‌ها تا تاریخ to به ترتیب قطعی، گونه به گونه (یک Query؛ بدون N+1).
// warehouses خالی = همه؛ FIFO همیشه همه‌ی انبارها را پردازش می‌کند (انتقال و برگشت به لایه‌ی انبار دیگر وابسته‌اند).
func (c *Core) stream(ctx context.Context, tenantID uuid.UUID, variants []uuid.UUID, warehouses []uuid.UUID, to time.Time,
	fn func(variantID uuid.UUID, moves []*Movement) error) error {
	if len(variants) == 0 {
		return nil
	}
	var wh any
	if len(warehouses) > 0 {
		wh = warehouses
	}
	rows, err := c.db.Query(ctx, `
		SELECT m.id, m.variant_id, m.warehouse_id, m.movement_date, m.seq, m.quantity, m.unit_cost, m.total_cost,
		       m.transaction_id, m.transaction_line_id, COALESCE(l.line_no, 0), t.transaction_number, t.transaction_type_id, tt.title, tt.code,
		       t.destination_warehouse_id, t.paired_transaction_id, CASE WHEN pt.destination_warehouse_id = m.warehouse_id THEN pt.warehouse_id END,
		       l.cost_source_line_id, w.name, COALESCE(b.batch_number, '')
		  FROM stock_movements m
		  JOIN inventory_transactions t ON t.id = m.transaction_id
		  JOIN inventory_transaction_types tt ON tt.id = t.transaction_type_id
		  JOIN warehouses w ON w.id = m.warehouse_id
		  LEFT JOIN inventory_transaction_lines l ON l.id = m.transaction_line_id
		  LEFT JOIN inventory_transactions pt ON pt.id = t.paired_transaction_id
		  LEFT JOIN inventory_batches b ON b.id = m.batch_id
		 WHERE m.tenant_id = $1 AND m.variant_id = ANY($2) AND m.movement_date <= $3 AND ($4::uuid[] IS NULL OR m.warehouse_id = ANY($4))
		 ORDER BY m.variant_id, m.movement_date, m.seq`, tenantID, variants, to, wh)
	if err != nil {
		return wrap(err)
	}
	defer rows.Close()
	var cur uuid.UUID
	var batch []*Movement
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := fn(cur, batch)
		batch = nil
		return err
	}
	for rows.Next() {
		m := &Movement{}
		var lineID *uuid.UUID
		if err := rows.Scan(&m.ID, &m.VariantID, &m.WarehouseID, &m.Date, &m.Seq, &m.Qty, &m.UnitCost, &m.TotalCost, &m.TxID, &lineID, &m.LineNo,
			&m.TxNumber, &m.TxTypeID, &m.TxTypeTitle, &m.TxTypeCode, &m.DestWH, &m.PairedTxID, &m.PairedSourceWH, &m.CostSourceLineID,
			&m.WarehouseName, &m.Batch); err != nil {
			return wrap(err)
		}
		if lineID != nil {
			m.LineID = *lineID
		}
		if m.VariantID != cur {
			if err := flush(); err != nil {
				return err
			}
			cur = m.VariantID
		}
		batch = append(batch, m)
	}
	if err := rows.Err(); err != nil {
		return wrap(err)
	}
	return flush()
}

// ═══ ارزش‌گذاری ═══

// valuer — ارزش‌گذاری حرکت‌های یک گونه به ترتیب؛ هر روش پیاده‌سازی خودش را دارد
type valuer interface {
	value(m *Movement) *Valued
}

func newValuer(method Method) valuer {
	if method == FIFO {
		return newFifo()
	}
	return waValuer{}
}

// waValuer — میانگین موزون متحرک: بهای ثبت‌شده‌ی موتور (منبع حقیقت؛ همان بهای سند حسابداری)
type waValuer struct{}

func (waValuer) value(m *Movement) *Valued {
	return &Valued{Qty: m.Qty.Abs(), Amount: m.TotalCost}
}

// ── FIFO ──

type layer struct {
	date               time.Time
	seq                int64
	txID               uuid.UUID
	number             int
	typeTitle, whName  string
	lineID             uuid.UUID
	origQty, origValue decimal.Decimal
	remQty, remValue   decimal.Decimal
}

func (l *layer) unitCost() decimal.Decimal {
	if l.origQty.IsZero() {
		return decimal.Zero
	}
	return l.origValue.Div(l.origQty).Round(6)
}

type whState struct {
	layers               []*layer // به ترتیب ورود؛ لایه‌ی مصرف‌شده (باقی صفر) نگه داشته می‌شود تا ابطال خروج برگردد
	deficitQty, deficitV decimal.Decimal
	lastCost             decimal.Decimal
}

type fifoValuer struct {
	wh           map[uuid.UUID]*whState
	firstSign    map[uuid.UUID]bool            // ردیف سند ← نخستین جهت دیده‌شده (تشخیص حرکت معکوس ابطال/اصلاح)
	consumed     map[uuid.UUID][]Piece         // ردیف خروج ← لایه‌های مصرف‌شده
	issueByPair  map[pairKey][]Piece           // (سند خروج انتقال، شماره‌ی ردیف) ← مصرف
	layerOfLine  map[uuid.UUID]*layer          // ردیف رسید ← لایه‌اش (برای برگشت از خرید و ابطال رسید)
	lineUnitFIFO map[uuid.UUID]decimal.Decimal // ردیف خروج ← فی FIFO (برای برگشت از فروش)
}

type pairKey struct {
	tx   uuid.UUID
	line int
}

func newFifo() *fifoValuer {
	return &fifoValuer{wh: map[uuid.UUID]*whState{}, firstSign: map[uuid.UUID]bool{}, consumed: map[uuid.UUID][]Piece{},
		issueByPair: map[pairKey][]Piece{}, layerOfLine: map[uuid.UUID]*layer{}, lineUnitFIFO: map[uuid.UUID]decimal.Decimal{}}
}

func (f *fifoValuer) state(wh uuid.UUID) *whState {
	s := f.wh[wh]
	if s == nil {
		s = &whState{}
		f.wh[wh] = s
	}
	return s
}

func (f *fifoValuer) value(m *Movement) *Valued {
	s := f.state(m.WarehouseID)
	qty := m.Qty.Abs()
	reversal := false
	if m.LineID != uuid.Nil {
		if first, ok := f.firstSign[m.LineID]; ok && first != m.In() {
			reversal = true
		} else if !ok {
			f.firstSign[m.LineID] = m.In()
		}
	}
	if m.In() {
		return f.receive(s, m, qty, reversal)
	}
	return f.issue(s, m, qty, reversal)
}

// receive — ورود: لایه‌ی تازه (یا بازگرداندن لایه‌های مصرف‌شده در ابطال خروج)
func (f *fifoValuer) receive(s *whState, m *Movement, qty decimal.Decimal, reversal bool) *Valued {
	// ابطال یک خروج: همان مقدار به همان لایه‌ها برمی‌گردد (به ترتیب معکوس مصرف)
	if reversal {
		if pieces, ok := f.consumed[m.LineID]; ok {
			total := decimal.Zero
			for i := len(pieces) - 1; i >= 0; i-- {
				p := pieces[i]
				if p.layer != nil {
					p.layer.remQty, p.layer.remValue = p.layer.remQty.Add(p.ConsumedQty), p.layer.remValue.Add(p.Amount)
				} else { // بخش کسری (موجودی منفی) ← کم شدن کسری
					s.deficitQty, s.deficitV = s.deficitQty.Sub(p.ConsumedQty), s.deficitV.Sub(p.Amount)
				}
				total = total.Add(p.Amount)
			}
			delete(f.consumed, m.LineID)
			return &Valued{Qty: qty, Amount: total}
		}
	}
	// بهای ورود: انتقال ← لایه‌های مصرف‌شده‌ی مبدأ؛ برگشت از فروش ← فی FIFO خروج اصلی؛ بقیه ← بهای ثبت‌شده‌ی سند
	var parts []Piece
	if m.PairedSourceWH != nil && m.PairedTxID != nil {
		parts = f.issueByPair[pairKey{*m.PairedTxID, m.LineNo}]
	}
	if len(parts) > 0 {
		total := decimal.Zero
		for _, p := range parts {
			l := &layer{date: m.Date, seq: m.Seq, txID: p.SourceTxID, number: p.SourceNumber, typeTitle: p.SourceType, whName: m.WarehouseName,
				lineID: m.LineID, origQty: p.ConsumedQty, origValue: p.Amount}
			f.addLayer(s, l, p.ConsumedQty, p.Amount)
			total = total.Add(p.Amount)
		}
		return &Valued{Qty: qty, Amount: total}
	}
	amount := m.TotalCost
	if m.CostSourceLineID != nil {
		if u, ok := f.lineUnitFIFO[*m.CostSourceLineID]; ok {
			amount = u.Mul(qty).Round(4)
		}
	}
	l := &layer{date: m.Date, seq: m.Seq, txID: m.TxID, number: m.TxNumber, typeTitle: m.TxTypeTitle, whName: m.WarehouseName,
		lineID: m.LineID, origQty: qty, origValue: amount}
	f.addLayer(s, l, qty, amount)
	f.layerOfLine[m.LineID] = l
	return &Valued{Qty: qty, Amount: amount}
}

// addLayer — ورود qty با ارزش value؛ اگر موجودی منفی (کسری) باشد اول کسری پوشش داده می‌شود و رابطه‌ی
// «ارزش قبل + ارزش ورود = ارزش بعد» حفظ می‌شود (تفاوت بهای کسری و ورود در لایه‌ی باقی‌مانده می‌نشیند)
func (f *fifoValuer) addLayer(s *whState, l *layer, qty, value decimal.Decimal) {
	if !qty.IsZero() {
		s.lastCost = value.Div(qty)
	}
	if s.deficitQty.IsPositive() {
		if qty.LessThanOrEqual(s.deficitQty) {
			s.deficitQty, s.deficitV = s.deficitQty.Sub(qty), s.deficitV.Sub(value)
			if s.deficitQty.IsZero() && !s.deficitV.IsZero() { // پسماند ارزش بدون مقدار ← در لایه‌ی صفر نگه داشته نمی‌شود
				l.remQty, l.remValue = decimal.Zero, s.deficitV.Neg()
				s.deficitV = decimal.Zero
				s.layers = append(s.layers, l)
			}
			return
		}
		qty, value = qty.Sub(s.deficitQty), value.Sub(s.deficitV)
		s.deficitQty, s.deficitV = decimal.Zero, decimal.Zero
	}
	l.remQty, l.remValue = qty, value
	s.layers = append(s.layers, l)
}

// issue — خروج: از قدیمی‌ترین لایه‌ها (برگشت از خرید و ابطال رسید: اول لایه‌ی رسید مربوط)
func (f *fifoValuer) issue(s *whState, m *Movement, qty decimal.Decimal, reversal bool) *Valued {
	var first *layer
	if reversal {
		first = f.layerOfLine[m.LineID]
	} else if m.CostSourceLineID != nil {
		first = f.layerOfLine[*m.CostSourceLineID]
	}
	need := qty
	var pieces []Piece
	take := func(l *layer) {
		if need.IsZero() || !l.remQty.IsPositive() {
			return
		}
		q := decimal.Min(need, l.remQty)
		amt := l.remValue
		if q.LessThan(l.remQty) {
			amt = l.remValue.Mul(q).Div(l.remQty).Round(4)
		}
		l.remQty, l.remValue = l.remQty.Sub(q), l.remValue.Sub(amt)
		need = need.Sub(q)
		s.lastCost = l.unitCost()
		pieces = append(pieces, Piece{LayerDate: l.date, SourceTxID: l.txID, SourceNumber: l.number, SourceType: l.typeTitle, WarehouseName: l.whName,
			OriginalQty: l.origQty, ConsumedQty: q, RemainingAfter: l.remQty, UnitCost: l.unitCost(), Amount: amt, layer: l})
	}
	if first != nil {
		take(first)
	}
	for _, l := range s.layers {
		take(l)
	}
	if need.IsPositive() { // موجودی منفی: مازاد با آخرین فی معلوم (یا بهای ثبت‌شده‌ی موتور) کسری می‌شود
		c := s.lastCost
		if c.IsZero() {
			c = m.UnitCost
		}
		amt := c.Mul(need).Round(4)
		s.deficitQty, s.deficitV = s.deficitQty.Add(need), s.deficitV.Add(amt)
		pieces = append(pieces, Piece{LayerDate: m.Date, SourceTxID: m.TxID, SourceNumber: m.TxNumber, SourceType: "کسری موجودی (موجودی منفی)",
			WarehouseName: m.WarehouseName, ConsumedQty: need, UnitCost: c.Round(6), Amount: amt, Deficit: true})
	}
	total := decimal.Zero
	for _, p := range pieces {
		total = total.Add(p.Amount)
	}
	if m.LineID != uuid.Nil {
		f.consumed[m.LineID] = pieces
		if !qty.IsZero() {
			f.lineUnitFIFO[m.LineID] = total.Div(qty)
		}
	}
	if m.DestWH != nil {
		f.issueByPair[pairKey{m.TxID, m.LineNo}] = pieces
	}
	return &Valued{Qty: qty, Amount: total, Pieces: pieces}
}

// remaining — لایه‌های باقی‌مانده‌ی یک انبار (برای Drill-down موجودی پایان)
func (f *fifoValuer) remaining(wh uuid.UUID) ([]*layer, decimal.Decimal, decimal.Decimal) {
	s := f.wh[wh]
	if s == nil {
		return nil, decimal.Zero, decimal.Zero
	}
	var out []*layer
	for _, l := range s.layers {
		if l.remQty.IsPositive() || !l.remValue.IsZero() {
			out = append(out, l)
		}
	}
	return out, s.deficitQty, s.deficitV
}

package treasury

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/jalali"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/saas-accounting/backend/internal/shared/xlsxexport"
	"github.com/shopspring/decimal"
)

// SetReconciliations — تطبیق بانکی
func (h *Handler) SetReconciliations(s *Reconciliations) { h.rec = s }

func (h *Handler) registerReconciliation(r chi.Router) {
	if h.rec == nil {
		return
	}
	feat := middleware.RequireFeature("tre.reconcile")
	read := chi.Chain(middleware.RequirePermission("treasury:read"), feat).Handler
	m := chi.Chain(middleware.RequirePermission("treasury:reconcile:manage"), feat).Handler
	b := "/treasury/reconciliations"
	r.With(read).Get("/treasury/reconciliation-adapters", func(w http.ResponseWriter, _ *http.Request) { response.OK(w, Adapters()) })
	r.With(read).Get(b, h.listRecs)
	r.With(read).Get(b+"/{id}", h.getRec)
	r.With(m).Post(b, h.createRec)
	r.With(m).Post(b+"/{id}/lines", h.addRecLines)
	r.With(m).Post(b+"/{id}/import", h.importRec)
	r.With(m).Delete(b+"/{id}/lines/{lineId}", h.recLineAction("delete"))
	r.With(m).Post(b+"/{id}/lines/{lineId}/match", h.recLineAction("match"))
	r.With(m).Post(b+"/{id}/lines/{lineId}/unmatch", h.recLineAction("unmatch"))
	r.With(m).Post(b+"/{id}/suggest", h.recAction("suggest"))
	r.With(m).Post(b+"/{id}/confirm", h.recAction("confirm"))
	r.With(m).Post(b+"/{id}/finalize", h.recAction("finalize"))
	r.With(m).Post(b+"/{id}/reopen", h.recAction("reopen"))
	r.With(m).Post(b+"/{id}/cancel", h.recAction("cancel"))
	r.With(middleware.RequirePermission("treasury:report:read"), feat).Get("/treasury/reports/reconciliation/{id}", h.recReport)
}

func (h *Handler) listRecs(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	acc, err := uuidParam(r.URL.Query(), "account_id")
	if err != nil {
		response.Error(w, err)
		return
	}
	list, err := h.rec.List(r.Context(), tn, acc, r.URL.Query().Get("status"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *Handler) getRec(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	rec, err := h.rec.Get(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rec)
}

func (h *Handler) createRec(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	var in RecInput
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	rec, err := h.rec.Create(r.Context(), tn, user, &in)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, rec)
}

func (h *Handler) addRecLines(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	var in struct {
		Lines []StatementLineInput `json:"lines"`
	}
	if err := decode(r, &in); err != nil {
		response.Error(w, err)
		return
	}
	rec, err := h.rec.AddLines(r.Context(), tn, user, id, in.Lines)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, rec)
}

func (h *Handler) importRec(w http.ResponseWriter, r *http.Request) {
	tn, user := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		response.Error(w, apperror.New("STATEMENT_FILE_INVALID", "فایل صورتحساب (حداکثر ۲۰ مگابایت) را بفرستید", 400))
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		response.Error(w, apperror.New("STATEMENT_FILE_INVALID", "فایل صورتحساب ارسال نشده است", 400))
		return
	}
	defer f.Close()
	adapter := r.FormValue("adapter")
	if adapter == "" {
		adapter = "generic"
	}
	rec, added, err := h.rec.Import(r.Context(), tn, user, id, adapter, hdr.Filename, f)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"reconciliation": rec, "added": added})
}

func (h *Handler) recLineAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tn, user := ids(r)
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		lineID, err := uuid.Parse(chi.URLParam(r, "lineId"))
		if err != nil {
			response.Error(w, apperror.New("INVALID_ID", "شناسه‌ی ردیف نامعتبر است", 400))
			return
		}
		var rec *Reconciliation
		switch action {
		case "delete":
			rec, err = h.rec.DeleteLine(r.Context(), tn, user, id, lineID)
		case "unmatch":
			rec, err = h.rec.Unmatch(r.Context(), tn, user, id, lineID)
		default:
			var in struct {
				JournalLineID uuid.UUID `json:"journal_line_id"`
				Note          string    `json:"note"`
			}
			if err := decode(r, &in); err != nil {
				response.Error(w, err)
				return
			}
			rec, err = h.rec.Match(r.Context(), tn, user, id, lineID, in.JournalLineID, in.Note)
		}
		if err != nil {
			response.Error(w, err)
			return
		}
		response.OK(w, rec)
	}
}

func (h *Handler) recAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tn, user := ids(r)
		id, err := pathID(r)
		if err != nil {
			response.Error(w, err)
			return
		}
		var in struct {
			Reason  string      `json:"reason"`
			LineIDs []uuid.UUID `json:"line_ids"`
		}
		if r.ContentLength > 0 {
			if err := decode(r, &in); err != nil {
				response.Error(w, err)
				return
			}
		}
		var rec *Reconciliation
		extra := map[string]any{}
		switch action {
		case "suggest":
			var n int
			rec, n, err = h.rec.Suggest(r.Context(), tn, user, id)
			extra["suggested"] = n
		case "confirm":
			rec, err = h.rec.Confirm(r.Context(), tn, user, id, in.LineIDs)
		case "finalize":
			rec, err = h.rec.Finalize(r.Context(), tn, user, id)
		case "reopen":
			rec, err = h.rec.Reopen(r.Context(), tn, user, id, in.Reason)
		default:
			rec, err = h.rec.Cancel(r.Context(), tn, user, id, in.Reason)
		}
		if err != nil {
			response.Error(w, err)
			return
		}
		if len(extra) > 0 {
			extra["reconciliation"] = rec
			response.OK(w, extra)
			return
		}
		response.OK(w, rec)
	}
}

var recStatusLabel = map[string]string{"unmatched": "تطبیق‌نشده", "suggested": "پیشنهادی", "matched": "تطبیق‌شده", "discrepancy": "دارای مغایرت"}

// recReport — «گزارش تطبیق بانکی و مغایرت‌ها»: خلاصه، ردیف‌های صورتحساب با وضعیت و ردیف دفتر تطبیق‌شده، و
// عملیات داخلی بدون رکورد بانکی. JSON همان جزئیات تطبیق است؛ format=xlsx خروجی Excel.
func (h *Handler) recReport(w http.ResponseWriter, r *http.Request) {
	tn, _ := ids(r)
	id, err := pathID(r)
	if err != nil {
		response.Error(w, err)
		return
	}
	rec, err := h.rec.Get(r.Context(), tn, id)
	if err != nil {
		response.Error(w, err)
		return
	}
	if !wantsXLSX(r) {
		response.OK(w, rec)
		return
	}
	s := rec.Summary
	opt := func(d *decimal.Decimal) string {
		if d == nil {
			return "—"
		}
		return d.StringFixed(0)
	}
	dirLabel := map[string]string{"in": "واریز", "out": "برداشت"}
	sendXLSX(w, "reconciliation", &xlsxexport.Report{
		Company: h.company(r.Context(), tn), Title: "گزارش تطبیق بانکی و مغایرت‌ها — " + rec.AccountTitle,
		Lines: []string{"دوره: " + jalali.Format(rec.From) + " تا " + jalali.Format(rec.To) + " — وضعیت: " +
			map[string]string{"open": "باز", "finalized": "نهایی", "cancelled": "ابطال‌شده"}[rec.Status],
			"مانده‌ی صورتحساب: " + opt(s.StatementClosing) + " — مانده‌ی دفتر: " + s.SystemBalance.StringFixed(0) + " — اختلاف: " + opt(s.Difference),
			"ردیف‌های صورتحساب: " + itoa(s.StatementCount) + " (تطبیق‌شده " + itoa(s.Matched) + "، مغایرت " + itoa(s.Discrepancy) + "، پیشنهادی " +
				itoa(s.Suggested) + "، تطبیق‌نشده " + itoa(s.Unmatched) + ") — عملیات داخلی بی‌رکورد بانکی: " + itoa(s.InternalUnmatched)},
		Columns: []xlsxexport.Column{{Header: "بخش"}, {Header: "تاریخ", Kind: xlsxexport.Date}, {Header: "جهت"}, {Header: "مبلغ", Kind: xlsxexport.Number},
			{Header: "شرح", Width: 36}, {Header: "شماره پیگیری"}, {Header: "وضعیت"}, {Header: "سند دفتر"}, {Header: "مبلغ دفتر", Kind: xlsxexport.Number}, {Header: "مغایرت"}},
		Rows: func(emit func([]any) error) error {
			for _, l := range rec.Lines {
				doc, amt := "", any(nil)
				if l.Ledger != nil {
					doc, amt = itoa(l.Ledger.DocNumber)+" — "+l.Ledger.Operation, l.Ledger.Amount
				}
				if err := emit([]any{"صورتحساب بانک", l.Date, dirLabel[l.Direction], l.Amount, l.Description, l.Reference, recStatusLabel[l.Status], doc, amt, l.MatchNote}); err != nil {
					return err
				}
			}
			for _, l := range rec.InternalOnly {
				if err := emit([]any{"دفتر بی‌رکورد بانکی", l.Date, dirLabel[l.Direction], l.Amount, l.Description, l.Reference, "نیازمند بررسی",
					itoa(l.DocNumber) + " — " + l.Operation, l.Amount, ""}); err != nil {
					return err
				}
			}
			return nil
		},
	})
}

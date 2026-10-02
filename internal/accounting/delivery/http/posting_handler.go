package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/accounting/domain"
	"github.com/saas-accounting/backend/internal/accounting/posting"
	pc "github.com/saas-accounting/backend/internal/accounting/postingcontract"
	"github.com/saas-accounting/backend/internal/shared/apperror"
	"github.com/saas-accounting/backend/internal/shared/contextkey"
	"github.com/saas-accounting/backend/internal/shared/middleware"
	"github.com/saas-accounting/backend/internal/shared/response"
	"github.com/shopspring/decimal"
)

// ════════════════════════════════════════════════════════════════════
// PostingHandler — API موتور ثبت سند
//
//	/platform-admin/accounting-posting/...  فقط مدیر پلتفرم (AdminMW)
//	/accounting/posting/...                 شرکت جاری با مجوز acc:posting:*
// ════════════════════════════════════════════════════════════════════

type PostingHandler struct {
	admin   *posting.Admin
	company *posting.Company
	engine  *posting.Engine
}

func NewPostingHandler(admin *posting.Admin, company *posting.Company, engine *posting.Engine) *PostingHandler {
	return &PostingHandler{admin: admin, company: company, engine: engine}
}

// RegisterPlatformRoutes — داخل گروه محافظت‌شده‌ی مدیر پلتفرم
func (h *PostingHandler) RegisterPlatformRoutes(r chi.Router) {
	r.Route("/platform-admin/accounting-posting", func(r chi.Router) {
		r.Get("/default-chart", h.DefaultChart)
		r.Get("/export", h.ExportConfig)
		r.Get("/fields", h.ListFields)
		r.Post("/fields", h.CreateField)
		r.Put("/fields/{id}", h.UpdateField)
		r.Delete("/fields/{id}", h.DeleteField)
		r.Get("/document-types", h.ListDocumentTypes)
		r.Post("/document-types", h.CreateDocumentType)
		r.Get("/document-types/{id}", h.GetDocumentType)
		r.Put("/document-types/{id}", h.UpdateDocumentType)
		r.Delete("/document-types/{id}", h.DeleteDocumentType)
		r.Put("/document-types/{id}/contract", h.ReplaceContract)
		r.Post("/document-types/{id}/lines", h.CreateLine)
		r.Post("/document-types/{id}/validate", h.Validate)
		r.Post("/document-types/{id}/activate", h.Activate)
		r.Post("/document-types/{id}/deactivate", h.Deactivate)
		r.Put("/lines/{id}", h.UpdateLine)
		r.Delete("/lines/{id}", h.DeleteLine)
	})
}

// RegisterTenantRoutes — مسیرهای شرکت جاری
func (h *PostingHandler) RegisterTenantRoutes(r chi.Router) {
	r.With(middleware.RequirePermission("acc:posting:read")).Get("/accounting/posting/settings", h.ListEffective)
	r.With(middleware.RequirePermission("acc:posting:manage")).Put("/accounting/posting/settings/{lineId}", h.SetOverride)
	r.With(middleware.RequirePermission("acc:posting:manage")).Delete("/accounting/posting/settings/{lineId}", h.ResetOverride)
	r.With(middleware.RequirePermission("acc:posting:read")).Get("/accounting/posting/contracts/{code}", h.Contract)
	r.With(middleware.RequirePermission("acc:posting:read")).Post("/accounting/posting/preview", h.Preview)
	r.With(middleware.RequirePermission("acc:journal:read")).Get("/accounting/posting/source-voucher", h.SourceVoucher)
}

// SourceVoucher — سند خودکار یک مدرک مبدأ: ?module=&document_type=&document_id=
func (h *PostingHandler) SourceVoucher(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("module") == "" || q.Get("document_type") == "" || q.Get("document_id") == "" {
		response.Error(w, apperror.New("INVALID_SOURCE", "module، document_type و document_id الزامی‌اند", 400))
		return
	}
	v, err := h.engine.FindVoucher(r.Context(), contextkey.TenantID(r.Context()), q.Get("module"), q.Get("document_type"), q.Get("document_id"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"voucher": v})
}

func pathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, apperror.ErrInvalidID
	}
	return id, nil
}

func adminID(r *http.Request) uuid.UUID { return contextkey.UserID(r.Context()) }

// ── DTOها ──────────────────────────────────────────────────────────

type fieldDTO struct {
	ID          uuid.UUID `json:"id"`
	Key         string    `json:"key"`
	FieldType   string    `json:"field_type"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	IsActive    bool      `json:"is_active"`
	InUse       bool      `json:"in_use"`
}

func toFieldDTO(f *domain.PostingField) fieldDTO {
	return fieldDTO{f.ID, f.Key, string(f.FieldType), f.Title, f.Description, f.IsActive, f.InUse}
}

type docTypeDTO struct {
	ID                  uuid.UUID `json:"id"`
	Code                string    `json:"code"`
	Title               string    `json:"title"`
	DescriptionTemplate string    `json:"description_template"`
	Status              string    `json:"status"`
	InUse               bool      `json:"in_use"`
	UpdatedAt           time.Time `json:"updated_at"`
	GroupCode           string    `json:"group_code"` // انبار، فروشگاه، …
	GroupTitle          string    `json:"group_title"`
}

func toDocTypeDTO(d *domain.PostingDocumentType) docTypeDTO {
	return docTypeDTO{d.ID, d.Code, d.Title, d.DescriptionTemplate, string(d.Status), d.InUse, d.UpdatedAt, d.GroupCode, d.GroupTitle}
}

type contractFieldDTO struct {
	FieldID    uuid.UUID `json:"field_id"`
	Key        string    `json:"key"`
	FieldType  string    `json:"field_type"`
	Title      string    `json:"title"`
	IsRequired bool      `json:"is_required"`
	Sequence   int       `json:"sequence"`
}

type lineDTO struct {
	ID                  uuid.UUID  `json:"id"`
	Sequence            int        `json:"sequence"`
	Title               string     `json:"title"`
	AmountFieldID       uuid.UUID  `json:"amount_field_id"`
	AmountKey           string     `json:"amount_key"`
	PostingSide         string     `json:"posting_side"`
	DefaultMoenCode     *string    `json:"default_moen_code"`
	DefaultMoenName     string     `json:"default_moen_name"`
	DefaultKolCode      string     `json:"default_kol_code"`
	DefaultKolName      string     `json:"default_kol_name"`
	DetailSource        string     `json:"detail_source"`
	DefaultTafsiliID    *uuid.UUID `json:"default_tafsili_id"`
	DefaultTafsiliCode  string     `json:"default_tafsili_code"`
	DefaultTafsiliName  string     `json:"default_tafsili_name"`
	DetailFieldID       *uuid.UUID `json:"detail_field_id"`
	DetailKey           string     `json:"detail_key"`
	DescriptionTemplate string     `json:"description_template"`
	IsActive            bool       `json:"is_active"`
	InUse               bool       `json:"in_use"`
}

func toLineDTO(l *domain.PostingTemplateLine) lineDTO {
	return lineDTO{l.ID, l.Sequence, l.Title, l.AmountFieldID, l.AmountKey, string(l.PostingSide),
		l.DefaultMoenCode, l.DefaultMoenName, l.DefaultKolCode, l.DefaultKolName, string(l.DetailSource),
		l.DefaultTafsiliID, l.DefaultTafsiliCode, l.DefaultTafsiliName, l.DetailFieldID, l.DetailKey,
		l.DescriptionTemplate, l.IsActive, l.InUse}
}

// ── مدیر پلتفرم: کاتالوگ و فیلدها ────────────────────────────────────

func (h *PostingHandler) DefaultChart(w http.ResponseWriter, r *http.Request) {
	accounts, tafsilis, err := h.admin.DefaultChart(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"accounts": accounts, "tafsilis": tafsilis})
}

func (h *PostingHandler) ListFields(w http.ResponseWriter, r *http.Request) {
	list, err := h.admin.ListFields(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]fieldDTO, 0, len(list))
	for _, f := range list {
		out = append(out, toFieldDTO(f))
	}
	response.OK(w, out)
}

type fieldReq struct {
	Key         string `json:"key"`
	FieldType   string `json:"field_type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	IsActive    *bool  `json:"is_active"`
}

func (q fieldReq) toDomain() *domain.PostingField {
	active := true
	if q.IsActive != nil {
		active = *q.IsActive
	}
	return &domain.PostingField{Key: q.Key, FieldType: domain.PostingFieldType(q.FieldType), Title: q.Title,
		Description: q.Description, IsActive: active}
}

func (h *PostingHandler) CreateField(w http.ResponseWriter, r *http.Request) {
	var q fieldReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	f, err := h.admin.CreateField(r.Context(), adminID(r), q.toDomain())
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, toFieldDTO(f))
}

func (h *PostingHandler) UpdateField(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q fieldReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	d := q.toDomain()
	d.ID = id
	f, err := h.admin.UpdateField(r.Context(), adminID(r), d)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toFieldDTO(f))
}

func (h *PostingHandler) DeleteField(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.admin.DeleteField(r.Context(), adminID(r), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

// ── مدیر پلتفرم: نوع سند، قرارداد، ردیف‌ها ─────────────────────────────

func (h *PostingHandler) ListDocumentTypes(w http.ResponseWriter, r *http.Request) {
	list, err := h.admin.ListDocumentTypes(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	out := make([]docTypeDTO, 0, len(list))
	for _, d := range list {
		out = append(out, toDocTypeDTO(d))
	}
	response.OK(w, out)
}

// GetDocumentType — نوع سند با قرارداد و ردیف‌ها (یک درخواست برای صفحه‌ی ویرایش)
func (h *PostingHandler) GetDocumentType(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	d, err := h.admin.GetDocumentType(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	contract, err := h.admin.ListContract(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	lines, err := h.admin.ListLines(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	cf := make([]contractFieldDTO, 0, len(contract))
	for _, c := range contract {
		cf = append(cf, contractFieldDTO{c.FieldID, c.FieldKey, string(c.FieldType), c.FieldTitle, c.IsRequired, c.Sequence})
	}
	ld := make([]lineDTO, 0, len(lines))
	for _, l := range lines {
		ld = append(ld, toLineDTO(l))
	}
	response.OK(w, map[string]any{"document_type": toDocTypeDTO(d), "contract": cf, "lines": ld})
}

type docTypeReq struct {
	Code                string `json:"code"`
	Title               string `json:"title"`
	DescriptionTemplate string `json:"description_template"`
}

func (h *PostingHandler) CreateDocumentType(w http.ResponseWriter, r *http.Request) {
	var q docTypeReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	d, err := h.admin.CreateDocumentType(r.Context(), adminID(r), &domain.PostingDocumentType{Code: q.Code, Title: q.Title, DescriptionTemplate: q.DescriptionTemplate})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, toDocTypeDTO(d))
}

func (h *PostingHandler) UpdateDocumentType(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q docTypeReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	d, err := h.admin.UpdateDocumentType(r.Context(), adminID(r), &domain.PostingDocumentType{ID: id, Code: q.Code, Title: q.Title, DescriptionTemplate: q.DescriptionTemplate})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toDocTypeDTO(d))
}

func (h *PostingHandler) DeleteDocumentType(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.admin.DeleteDocumentType(r.Context(), adminID(r), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *PostingHandler) ReplaceContract(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		Fields []struct {
			FieldID    uuid.UUID `json:"field_id"`
			IsRequired bool      `json:"is_required"`
			Sequence   int       `json:"sequence"`
		} `json:"fields"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	fields := make([]*domain.PostingContractField, 0, len(q.Fields))
	for _, f := range q.Fields {
		fields = append(fields, &domain.PostingContractField{FieldID: f.FieldID, IsRequired: f.IsRequired, Sequence: f.Sequence})
	}
	if err := h.admin.ReplaceContract(r.Context(), adminID(r), id, fields); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}

type lineReq struct {
	Sequence            int        `json:"sequence"`
	Title               string     `json:"title"`
	AmountFieldID       uuid.UUID  `json:"amount_field_id"`
	PostingSide         string     `json:"posting_side"`
	DefaultMoenCode     *string    `json:"default_moen_code"`
	DetailSource        string     `json:"detail_source"`
	DefaultTafsiliID    *uuid.UUID `json:"default_tafsili_id"`
	DetailFieldID       *uuid.UUID `json:"detail_field_id"`
	DescriptionTemplate string     `json:"description_template"`
	IsActive            *bool      `json:"is_active"`
}

func (q lineReq) toDomain() *domain.PostingTemplateLine {
	active := true
	if q.IsActive != nil {
		active = *q.IsActive
	}
	return &domain.PostingTemplateLine{Sequence: q.Sequence, Title: q.Title, AmountFieldID: q.AmountFieldID,
		PostingSide: domain.PostingSide(q.PostingSide), DefaultMoenCode: q.DefaultMoenCode,
		DetailSource: domain.DetailSource(q.DetailSource), DefaultTafsiliID: q.DefaultTafsiliID, DetailFieldID: q.DetailFieldID,
		DescriptionTemplate: q.DescriptionTemplate, IsActive: active}
}

func (h *PostingHandler) CreateLine(w http.ResponseWriter, r *http.Request) {
	docID, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q lineReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	l := q.toDomain()
	l.DocumentTypeID = docID
	out, err := h.admin.CreateLine(r.Context(), adminID(r), l)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.Created(w, toLineDTO(out))
}

func (h *PostingHandler) UpdateLine(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q lineReq
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	l := q.toDomain()
	l.ID = id
	out, err := h.admin.UpdateLine(r.Context(), adminID(r), l)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, toLineDTO(out))
}

func (h *PostingHandler) DeleteLine(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.admin.DeleteLine(r.Context(), adminID(r), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deleted": true})
}

func (h *PostingHandler) Validate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	issues, err := h.admin.Validate(r.Context(), id)
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]any{"valid": len(issues) == 0, "issues": issues})
}

func (h *PostingHandler) Activate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	issues, err := h.admin.Activate(r.Context(), adminID(r), id)
	if err != nil {
		if len(issues) > 0 {
			// ۴۲۲ با فهرست ایرادها تا UI دقیق نشانشان دهد
			w.Header().Set("Content-Type", "application/json")
			response.JSON(w, http.StatusUnprocessableEntity, map[string]any{
				"error": map[string]any{"code": pc.ErrTemplateIncomplete, "message": "قالب کامل نیست و فعال نشد", "issues": issues},
			})
			return
		}
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"activated": true})
}

func (h *PostingHandler) Deactivate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.admin.Deactivate(r.Context(), adminID(r), id); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"deactivated": true})
}

// ── شرکت ─────────────────────────────────────────────────────────────

func (h *PostingHandler) ListEffective(w http.ResponseWriter, r *http.Request) {
	list, err := h.company.ListEffective(r.Context(), contextkey.TenantID(r.Context()))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, list)
}

func (h *PostingHandler) SetOverride(w http.ResponseWriter, r *http.Request) {
	lineID, err := pathID(r, "lineId")
	if err != nil {
		response.Error(w, err)
		return
	}
	var q struct {
		MoenID    uuid.UUID  `json:"moen_id"`
		TafsiliID *uuid.UUID `json:"tafsili_id"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	// شرکت از context احرازشده؛ به شناسه‌ی شرکت در بدنه اعتماد نمی‌شود
	if err := h.company.SetOverride(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()),
		lineID, q.MoenID, q.TafsiliID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"saved": true})
}

func (h *PostingHandler) ResetOverride(w http.ResponseWriter, r *http.Request) {
	lineID, err := pathID(r, "lineId")
	if err != nil {
		response.Error(w, err)
		return
	}
	if err := h.company.ResetOverride(r.Context(), contextkey.TenantID(r.Context()), contextkey.UserID(r.Context()), lineID); err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, map[string]bool{"reset": true})
}

// Contract — Contract Discovery برای توسعه‌دهنده و ابزار
func (h *PostingHandler) Contract(w http.ResponseWriter, r *http.Request) {
	v, err := h.engine.Contract(r.Context(), chi.URLParam(r, "code"))
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, v)
}

// Preview — سندی که با این درخواست زده می‌شود، بدون ذخیره
func (h *PostingHandler) Preview(w http.ResponseWriter, r *http.Request) {
	var q struct {
		DocumentTypeCode     string                     `json:"document_type_code"`
		DocumentDate         string                     `json:"document_date"`
		SourceDocumentNumber string                     `json:"source_document_number"`
		ExtraDescription     string                     `json:"extra_description"`
		Amounts              map[string]decimal.Decimal `json:"amounts"`
		Details              map[string]uuid.UUID       `json:"details"`
		Metadata             map[string]string          `json:"metadata"`
	}
	if err := decode(r, &q); err != nil {
		response.Error(w, err)
		return
	}
	date, err := time.Parse("2006-01-02", q.DocumentDate)
	if err != nil {
		response.Error(w, apperror.New("INVALID_DATE", "تاریخ سند نامعتبر است", 400))
		return
	}
	res, err := h.engine.Preview(r.Context(), contextkey.TenantID(r.Context()), &pc.Request{
		DocumentTypeCode: q.DocumentTypeCode, DocumentDate: date, SourceDocumentNumber: q.SourceDocumentNumber,
		ExtraDescription: q.ExtraDescription, Amounts: q.Amounts, Details: q.Details, Metadata: q.Metadata,
	})
	if err != nil {
		response.Error(w, err)
		return
	}
	response.OK(w, res)
}

// ExportConfig GET /platform-admin/accounting-posting/export — فایل JSON تعریف‌ها
func (h *PostingHandler) ExportConfig(w http.ResponseWriter, r *http.Request) {
	data, err := h.admin.ExportConfig(r.Context())
	if err != nil {
		response.Error(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="rekar-posting-config.json"`)
	_, _ = w.Write(data)
}

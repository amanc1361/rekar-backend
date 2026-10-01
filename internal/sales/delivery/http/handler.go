package http

import (
	"encoding/json"
	"github.com/saas-accounting/backend/internal/sales/domain"
	"github.com/saas-accounting/backend/pkg/storage"
	"net/http"

	"github.com/saas-accounting/backend/internal/sales/usecase/customers"
	"github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/saas-accounting/backend/internal/sales/usecase/payments"
	"github.com/saas-accounting/backend/internal/sales/usecase/reports"
	"github.com/saas-accounting/backend/internal/sales/usecase/settings"
	"github.com/saas-accounting/backend/internal/sales/usecase/statements"
	"github.com/saas-accounting/backend/internal/shared/apperror"
)

type Handler struct {
	customers   *customers.CRUDUseCase
	documents   *documents.CRUDUseCase
	payments    *payments.UseCase
	settings    *settings.UseCase
	reports     *reports.UseCase
	statements  *statements.UseCase
	ensureSub   *customers.EnsureSubUseCase          // اختیاری — با Setter تزریق می‌شود
	storage     storage.Storage                      // SetAttachments
	attachments domain.SalesLineAttachmentRepository // SetAttachments
}

func NewHandler(
	c *customers.CRUDUseCase,
	d *documents.CRUDUseCase,
	p *payments.UseCase,
	s *settings.UseCase,
	r *reports.UseCase,
	st *statements.UseCase,
) *Handler {
	return &Handler{customers: c, documents: d, payments: p, settings: s, reports: r, statements: st}
}

func decode(r *http.Request, target interface{}) error {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		return apperror.ErrInvalidJSON
	}
	return nil
}

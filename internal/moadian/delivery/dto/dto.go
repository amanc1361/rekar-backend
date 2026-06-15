package dto

import (
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/moadian/domain"
)

type SaveConfigRequest struct {
	EconomicCode    string `json:"economic_code"`
	TaxpayerID      string `json:"taxpayer_id"`
	MemoryID        string `json:"memory_id"`
	ClientID        string `json:"client_id"`
	PrivateKeyPEM   string `json:"private_key_pem"`
	OrgPublicKeyPEM string `json:"org_public_key_pem"`
	OrgKeyID        string `json:"org_key_id"`
	Environment     string `json:"environment"`
	BaseURL         string `json:"base_url"`
	IsActive        bool   `json:"is_active"`
}

type ConfigResponse struct {
	EconomicCode     string `json:"economic_code"`
	TaxpayerID       string `json:"taxpayer_id"`
	MemoryID         string `json:"memory_id"`
	ClientID         string `json:"client_id"`
	HasPrivateKey    bool   `json:"has_private_key"`
	HasOrgPublicKey  bool   `json:"has_org_public_key"`
	OrgKeyID         string `json:"org_key_id"`
	Environment      string `json:"environment"`
	BaseURL          string `json:"base_url"`
	IsActive         bool   `json:"is_active"`
	CachedTokenValid bool   `json:"cached_token_valid"`
}

func ConfigToResponse(c *domain.Config) *ConfigResponse {
	r := &ConfigResponse{
		EconomicCode:    c.EconomicCode,
		TaxpayerID:      c.TaxpayerID,
		MemoryID:        c.MemoryID,
		ClientID:        c.ClientID,
		HasPrivateKey:   c.PrivateKeyPEM != "",
		HasOrgPublicKey: c.OrgPublicKeyPEM != "",
		OrgKeyID:        c.OrgKeyID,
		Environment:     string(c.Environment),
		BaseURL:         c.BaseURL,
		IsActive:        c.IsActive,
	}
	if c.CachedTokenExpiresAt != nil && c.CachedTokenExpiresAt.After(time.Now()) {
		r.CachedTokenValid = true
	}
	return r
}

type SubmissionResponse struct {
	ID              string  `json:"id"`
	SalesDocumentID string  `json:"sales_document_id"`
	INO             string  `json:"ino"`
	IRTAXID         string  `json:"irtaxid,omitempty"`
	ReferenceNumber string  `json:"reference_number,omitempty"`
	Status          string  `json:"status"`
	InvoiceType     int     `json:"invoice_type"`
	InvoiceSubtype  int     `json:"invoice_subtype"`
	ErrorCode       string  `json:"error_code,omitempty"`
	ErrorMessage    string  `json:"error_message,omitempty"`
	SubmittedAt     *string `json:"submitted_at,omitempty"`
	ConfirmedAt     *string `json:"confirmed_at,omitempty"`
	CreatedAt       string  `json:"created_at"`
}

func SubmissionToResponse(s *domain.Submission) *SubmissionResponse {
	r := &SubmissionResponse{
		ID:              s.ID.String(),
		SalesDocumentID: s.SalesDocumentID.String(),
		INO:             s.INO,
		IRTAXID:         s.IRTAXID,
		ReferenceNumber: s.ReferenceNumber,
		Status:          string(s.Status),
		InvoiceType:     s.InvoiceType,
		InvoiceSubtype:  s.InvoiceSubtype,
		ErrorCode:       s.ErrorCode,
		ErrorMessage:    s.ErrorMessage,
		CreatedAt:       s.CreatedAt.Format(time.RFC3339),
	}
	if s.SubmittedAt != nil {
		v := s.SubmittedAt.Format(time.RFC3339)
		r.SubmittedAt = &v
	}
	if s.ConfirmedAt != nil {
		v := s.ConfirmedAt.Format(time.RFC3339)
		r.ConfirmedAt = &v
	}
	return r
}

type SubmitInvoiceRequest struct {
	SalesDocumentID uuid.UUID `json:"sales_document_id"`
}

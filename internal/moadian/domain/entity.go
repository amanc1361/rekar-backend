package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Environment string

const (
	EnvSandbox    Environment = "sandbox"
	EnvProduction Environment = "production"
)

type Config struct {
	TenantID             uuid.UUID
	EconomicCode         string
	TaxpayerID           string
	MemoryID             string
	ClientID             string
	PrivateKeyPEM        string // کلید خصوصی مؤدی (برای امضا)
	OrgPublicKeyPEM      string // کلید عمومی سازمان امور مالیاتی (برای رمزنگاری)
	OrgKeyID             string // شناسه‌ی کلید عمومی سازمان
	Environment          Environment
	BaseURL              string
	IsActive             bool
	CachedToken          string
	CachedTokenExpiresAt *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

type SubmissionStatus string

const (
	SubmissionPending   SubmissionStatus = "pending"
	SubmissionSubmitted SubmissionStatus = "submitted"
	SubmissionAccepted  SubmissionStatus = "accepted"
	SubmissionRejected  SubmissionStatus = "rejected"
	SubmissionError     SubmissionStatus = "error"
	SubmissionCancelled SubmissionStatus = "cancelled"
)

type Submission struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	SalesDocumentID uuid.UUID
	INO             string
	IRTAXID         string
	ReferenceNumber string
	Status          SubmissionStatus
	InvoiceType     int
	InvoiceSubtype  int
	RequestPayload  []byte
	ResponsePayload []byte
	ErrorCode       string
	ErrorMessage    string
	SubmittedAt     *time.Time
	ConfirmedAt     *time.Time
	CreatedBy       *uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

type InvoicePacket struct {
	Header   InvoiceHeader    `json:"header"`
	Body     []InvoiceLine    `json:"body"`
	Payments []InvoicePayment `json:"payments,omitempty"`
}

type InvoiceHeader struct {
	Taxid   string `json:"taxid"`
	Indati2 int64  `json:"indati2"`
	Tins    string `json:"tins"`
	Tinb    string `json:"tinb,omitempty"`
	Tob     int    `json:"tob"`
	Bid     string `json:"bid,omitempty"`
	Bno     string `json:"bno,omitempty"`
	Buynm   string `json:"buynm,omitempty"`
	Intype  int    `json:"intype"`
	Inp     int    `json:"inp"`
	Tprdis  string `json:"tprdis"`
	Tinv    string `json:"tinv"`
	Tvat    string `json:"tvat,omitempty"`
	Totprd  string `json:"totprd,omitempty"`
	Tinstot string `json:"tinstot"`
}

type InvoiceLine struct {
	Sstid   string `json:"sstid"`
	Sstt    string `json:"sstt"`
	Mu      string `json:"mu"`
	Am      string `json:"am"`
	Fee     string `json:"fee"`
	Prdis   string `json:"prdis,omitempty"`
	Dis     string `json:"dis,omitempty"`
	Vatr    string `json:"vatr,omitempty"`
	Vatamnt string `json:"vatamnt,omitempty"`
	Ts      string `json:"ts"`
}

type InvoicePayment struct {
	Iintype int    `json:"iintype"`
	Iinno   string `json:"iinno,omitempty"`
	Pcn     string `json:"pcn,omitempty"`
	Trmn    string `json:"trmn,omitempty"`
	Tracn   string `json:"tracn,omitempty"`
	Pmt     string `json:"pmt"`
}

type SubmitInvoiceInput struct {
	TenantID        uuid.UUID
	SalesDocumentID uuid.UUID
	InvoiceType     int
	InvoiceSubtype  int
	BuyerTaxID      string
	BuyerName       string
	BuyerNationalID string
	BuyerEcoCode    string
	BuyerType       int
	Lines           []InvoiceLine
	Payments        []InvoicePayment
	TotalGross      decimal.Decimal
	TotalDiscount   decimal.Decimal
	TotalVAT        decimal.Decimal
	TotalNet        decimal.Decimal
	CreatedBy       uuid.UUID
}

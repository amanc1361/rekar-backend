package moadian

import (
	"context"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
)

const (
	APIVersionV1 = "v1"
	APIVersionV2 = "v2"
)

// VersionedGateway routes every operation using the version stored with the
// tenant credentials. The queue also pins that version to each submission.
type VersionedGateway struct {
	v1 Gateway
	v2 *V2Gateway
}

func NewVersionedGateway(v1 Gateway, v2 *V2Gateway) *VersionedGateway {
	return &VersionedGateway{v1: v1, v2: v2}
}

func (g *VersionedGateway) selected(c *Credentials) Gateway {
	if c != nil && c.APIVersion == APIVersionV2 {
		return g.v2
	}
	return g.v1
}

func (g *VersionedGateway) Status() string {
	return "API v1 و API v2 مستقیم مودی فعال است؛ نسخه از تنظیمات هر شرکت انتخاب می‌شود"
}
func (g *VersionedGateway) Check(ctx context.Context, c *Credentials) (string, error) {
	return g.selected(c).Check(ctx, c)
}
func (g *VersionedGateway) Send(ctx context.Context, c *Credentials, s *Submission) (*SendResult, error) {
	return g.selected(c).Send(ctx, c, s)
}
func (g *VersionedGateway) Inquire(ctx context.Context, c *Credentials, ref string) (*InquiryResult, error) {
	return g.selected(c).Inquire(ctx, c, ref)
}
func (g *VersionedGateway) InquireUID(ctx context.Context, c *Credentials, uid string) (*InquiryResult, error) {
	if c.APIVersion != APIVersionV2 {
		return nil, bad("TAX_V2_REQUIRED", "بازیابی با UID فقط در API v2 پشتیبانی می‌شود")
	}
	return g.v2.InquireUID(ctx, c, uid)
}
func (g *VersionedGateway) InvalidateCredentials(tenantID uuid.UUID) {
	if x, ok := g.v1.(interface{ InvalidateCredentials(uuid.UUID) }); ok {
		x.InvalidateCredentials(tenantID)
	}
}
func (g *VersionedGateway) InvoiceCatalog() InvoiceCatalog { return g.v2.InvoiceCatalog() }
func (g *VersionedGateway) ClassifyInvoice(c *contract.Candidate) (InvoiceIdentity, error) {
	return g.v2.ClassifyInvoice(c)
}

func requireV2(c *Credentials) error {
	if c.APIVersion != APIVersionV2 {
		return bad("TAX_V2_REQUIRED", "این عملیات فقط در API v2 سامانه مودیان پشتیبانی می‌شود؛ نسخه اتصال شرکت را به v2 تغییر دهید")
	}
	return nil
}
func (g *VersionedGateway) Taxpayer(ctx context.Context, c *Credentials, code string) (*TaxpayerResult, error) {
	if err := requireV2(c); err != nil {
		return nil, err
	}
	return g.v2.Taxpayer(ctx, c, code)
}
func (g *VersionedGateway) InvoiceStatuses(ctx context.Context, c *Credentials, ids []string) ([]InvoiceStatusResult, error) {
	if err := requireV2(c); err != nil {
		return nil, err
	}
	return g.v2.InvoiceStatuses(ctx, c, ids)
}
func (g *VersionedGateway) Pay(ctx context.Context, c *Credentials, p *PaymentInput) (*PaymentResult, error) {
	if err := requireV2(c); err != nil {
		return nil, err
	}
	return g.v2.Pay(ctx, c, p)
}
func (g *VersionedGateway) SearchInquiries(ctx context.Context, c *Credentials, f InquiryFilter) ([]OfficialInquiry, error) {
	if err := requireV2(c); err != nil {
		return nil, err
	}
	return g.v2.SearchInquiries(ctx, c, f)
}

var _ Gateway = (*VersionedGateway)(nil)
var _ UIDInquiryGateway = (*VersionedGateway)(nil)
var _ ExtendedGateway = (*VersionedGateway)(nil)
var _ InvoiceCatalogProvider = (*VersionedGateway)(nil)
var _ InvoiceClassifier = (*VersionedGateway)(nil)

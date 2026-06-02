package container

import (
	"context"
	"time"

	"github.com/google/uuid"
	agentsdomain "github.com/saas-accounting/backend/internal/agents/domain"
	commissionuc "github.com/saas-accounting/backend/internal/agents/usecase/commission"
	salesdocuments "github.com/saas-accounting/backend/internal/sales/usecase/documents"
	"github.com/shopspring/decimal"
)

// commissionAdapter — bridge بین sales/documents و agents/commission
type commissionAdapter struct {
	commissionUC *commissionuc.UseCase
	repo         agentsdomain.Repository
}

var _ salesdocuments.CommissionIntegration = (*commissionAdapter)(nil)

func (a *commissionAdapter) CreateForDocument(
	ctx context.Context,
	tenantID, salesDocumentID, customerID uuid.UUID,
	shares []salesdocuments.AgentShareInput,
	grossAmount, netAmount, totalAmount decimal.Decimal,
	productIDs []uuid.UUID,
) error {
	if len(shares) == 0 {
		return nil
	}
	domainShares := make([]agentsdomain.AgentShare, 0, len(shares))
	for _, s := range shares {
		domainShares = append(domainShares, agentsdomain.AgentShare{
			AgentID:      s.AgentID,
			SharePercent: s.SharePercent,
		})
	}
	in := &agentsdomain.CreateCommissionsForDocInput{
		TenantID:        tenantID,
		SalesDocumentID: salesDocumentID,
		CustomerID:      customerID,
		Shares:          domainShares,
		GrossAmount:     grossAmount,
		NetAmount:       netAmount,
		TotalAmount:     totalAmount,
		ProductIDs:      productIDs,
	}
	_, err := a.commissionUC.CreateForDocument(ctx, in)
	return err
}

func (a *commissionAdapter) CancelByDoc(
	ctx context.Context, tenantID, salesDocumentID uuid.UUID,
) error {
	return a.commissionUC.CancelByDoc(ctx, tenantID, salesDocumentID)
}

func (a *commissionAdapter) FindActiveMarketerForCustomer(
	ctx context.Context, tenantID, customerID uuid.UUID,
) (*uuid.UUID, error) {
	att, err := a.repo.FindActiveAttribution(ctx, tenantID, customerID, time.Now())
	if err != nil {
		return nil, err
	}
	if att == nil {
		return nil, nil
	}
	id := att.MarketerAgentID
	return &id, nil
}

// OnPaymentReceived — payment-side hook (Phase 3.1)
// به interface payments.CommissionIntegration وصل می‌شود.
func (a *commissionAdapter) OnPaymentReceived(
	ctx context.Context,
	tenantID, salesDocumentID, userID uuid.UUID,
	paidAmount, totalAmount decimal.Decimal,
) error {
	return a.commissionUC.OnPaymentReceived(
		ctx, tenantID, salesDocumentID, userID, paidAmount, totalAmount,
	)
}

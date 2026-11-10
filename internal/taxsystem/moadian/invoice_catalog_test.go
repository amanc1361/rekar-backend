package moadian

import (
	"testing"

	"github.com/saas-accounting/backend/internal/taxsystem/contract"
)

func TestV79PatternCatalogMatchesAllowedTypesAndSubjects(t *testing.T) {
	catalog := DefaultInvoiceAdapterRegistry().FullCatalog()
	if len(catalog.Types) != 3 || len(catalog.Patterns) != 12 || len(catalog.Subjects) != 4 {
		t.Fatalf("catalog sizes: %+v", catalog)
	}
	for _, pattern := range catalog.Patterns {
		for _, invoiceType := range pattern.AllowedTypes {
			for _, subject := range pattern.AllowedSubjects {
				if err := ValidateInvoiceIdentity(InvoiceIdentity{Type: invoiceType, Pattern: pattern.Pattern, Subject: subject}); err != nil {
					t.Fatalf("pattern=%d type=%d subject=%d: %v", pattern.Pattern, invoiceType, subject, err)
				}
			}
		}
	}
	for _, invalid := range []InvoiceIdentity{{2, 2, 1}, {1, 7, 4}, {3, 1, 1}, {1, 10, 1}} {
		if ValidateInvoiceIdentity(invalid) == nil {
			t.Fatalf("invalid identity accepted: %+v", invalid)
		}
	}
}

func TestStoreAdapterClassifiesRealSourcesOnly(t *testing.T) {
	r := DefaultInvoiceAdapterRegistry()
	individual := &contract.Candidate{SourceType: contract.SourceSaleInvoice, Party: contract.Party{NationalID: "0012345678"}}
	id, err := r.Resolve(individual)
	if err != nil || id != (InvoiceIdentity{Type: 1, Pattern: 1, Subject: 1}) {
		t.Fatalf("type1=%+v err=%v", id, err)
	}
	consumer := &contract.Candidate{SourceType: contract.SourceSaleInvoice}
	id, err = r.Resolve(consumer)
	if err != nil || id.Type != 2 {
		t.Fatalf("type2=%+v err=%v", id, err)
	}
	ret := &contract.Candidate{SourceType: contract.SourceSaleReturn, Party: contract.Party{NationalID: "0012345678"}}
	id, err = r.Resolve(ret)
	if err != nil || id.Subject != 4 {
		t.Fatalf("return=%+v err=%v", id, err)
	}
	unknown := &contract.Candidate{SourceType: "CURRENCY_SALE"}
	if _, err = r.Resolve(unknown); err == nil {
		t.Fatal("source without real module adapter accepted")
	}
}

func TestCatalogExposesOnlyActuallyAvailableVariants(t *testing.T) {
	catalog := DefaultInvoiceAdapterRegistry().FullCatalog()
	for _, pattern := range catalog.Patterns {
		if pattern.Pattern == 1 {
			if !pattern.AdapterAvailable || len(pattern.AvailableTypes) != 2 || len(pattern.AvailableSubjects) != 2 {
				t.Fatalf("sale capability=%+v", pattern)
			}
		} else if pattern.AdapterAvailable || len(pattern.AvailableTypes) != 0 || len(pattern.AvailableSubjects) != 0 {
			t.Fatalf("future pattern unexpectedly active=%+v", pattern)
		}
	}
}

package moadian

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/shopspring/decimal"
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

func TestStoreAdapterAddsSendRuleOnlyAfterOrdinaryWindow(t *testing.T) {
	itemID := uuid.New()
	candidate := &contract.Candidate{SourceType: contract.SourceSaleInvoice, SettlementType: "cash",
		Lines: []contract.Line{{LineType: "goods", ItemID: itemID, Name: "کالا", Unit: "عدد", Quantity: decimal.NewFromInt(1),
			UnitPrice: decimal.NewFromInt(1000), Gross: decimal.NewFromInt(1000), Net: decimal.NewFromInt(1000), VATRate: decimal.NewFromInt(10), VATAmount: decimal.NewFromInt(100)}}}
	identity := InvoiceIdentity{Type: 2, Pattern: 1, Subject: 1}
	issued := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	base := AdapterBuildContext{TaxID: "A48WWG0000100000000001", Serial: "0000000001", SellerEconomicCode: "14001234567", VATCalled: true, Issued: issued,
		ItemCodes: map[string]string{"goods:" + itemID.String(): "2902437800063"}, UnitCodes: map[string]string{"عدد": "1627"}}

	readHeader := func(registered time.Time, sendRule int) map[string]any {
		ctx := base
		ctx.Registered = registered
		ctx.SendingAt = registered
		ctx.SendRule = sendRule
		raw, err := (storeSaleAdapter{}).Build(ctx, candidate, identity)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct {
			Header map[string]any `json:"header"`
		}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		return payload.Header
	}
	ordinary := readHeader(issued.Add(ordinarySubmissionWindow), 0)
	if _, exists := ordinary["insr"]; exists {
		t.Fatalf("ordinary invoice contains insr: %v", ordinary)
	}
	lateAt := issued.Add(ordinarySubmissionWindow + time.Millisecond)
	late := readHeader(lateAt, 1)
	if late["insr"] != float64(1) || late["indati2m"] != float64(lateAt.UnixMilli()) {
		t.Fatalf("late invoice fields: %v", late)
	}
}

func TestStoreAdapterForcesZeroVATForTaxpayerNotCalledForVAT(t *testing.T) {
	itemID := uuid.New()
	candidate := &contract.Candidate{SourceType: contract.SourceSaleInvoice, SettlementType: "cash",
		Lines: []contract.Line{{LineType: "goods", ItemID: itemID, Name: "کالا", Unit: "عدد", Quantity: decimal.NewFromInt(1),
			UnitPrice: decimal.NewFromInt(2376000), Gross: decimal.NewFromInt(2376000), Net: decimal.NewFromInt(2376000),
			VATRate: decimal.NewFromInt(10), VATAmount: decimal.NewFromInt(237600)}}}
	ctx := AdapterBuildContext{TaxID: "A48WWG0000100000000001", Serial: "0000000001", SellerEconomicCode: "14001234567",
		VATCalled: false, Issued: time.Now(), ItemCodes: map[string]string{"goods:" + itemID.String(): "2902437800063"}, UnitCodes: map[string]string{"عدد": "1613"}}
	raw, err := (storeSaleAdapter{}).Build(ctx, candidate, InvoiceIdentity{Type: 2, Pattern: 1, Subject: 1})
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Header map[string]any   `json:"header"`
		Body   []map[string]any `json:"body"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Body[0]["vra"] != float64(0) || payload.Body[0]["vam"] != float64(0) || payload.Header["tvam"] != float64(0) {
		t.Fatalf("not-called VAT fields must all be zero: header=%v body=%v", payload.Header, payload.Body[0])
	}
	if payload.Body[0]["tsstam"] != float64(2376000) || payload.Header["tbill"] != float64(2376000) {
		t.Fatalf("not-called totals must exclude VAT: header=%v body=%v", payload.Header, payload.Body[0])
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
	void := &contract.Candidate{SourceType: contract.SourceSaleReturn, InvoiceSubject: 3, Party: contract.Party{NationalID: "0012345678"}}
	id, err = r.Resolve(void)
	if err != nil || id.Subject != 3 {
		t.Fatalf("cancellation=%+v err=%v", id, err)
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
			if !pattern.AdapterAvailable || len(pattern.AvailableTypes) != 2 || len(pattern.AvailableSubjects) != 3 {
				t.Fatalf("sale capability=%+v", pattern)
			}
		} else if pattern.AdapterAvailable || len(pattern.AvailableTypes) != 0 || len(pattern.AvailableSubjects) != 0 {
			t.Fatalf("future pattern unexpectedly active=%+v", pattern)
		}
	}
}

func TestStoreAdapterUsesEachItemsOfficialUnit(t *testing.T) {
	first, second, legacy := uuid.New(), uuid.New(), uuid.New()
	candidate := &contract.Candidate{SourceType: contract.SourceSaleInvoice, SettlementType: "cash"}
	build := AdapterBuildContext{TaxID: "A48WWG0000100000000001", Serial: "0000000001", SellerEconomicCode: "14001234567", Issued: time.Now(), ItemCodes: map[string]string{}, UnitCodes: map[string]string{"عدد": "1627", "goods:" + first.String() + ":عدد": "1613", "goods:" + second.String() + ":عدد": "1612"}}
	for _, id := range []uuid.UUID{first, second, legacy} {
		build.ItemCodes["goods:"+id.String()] = "2902437800063"
		candidate.Lines = append(candidate.Lines, contract.Line{LineType: "goods", ItemID: id, Name: "کالا", Unit: "عدد", Quantity: decimal.NewFromInt(1), UnitPrice: decimal.NewFromInt(1000), Gross: decimal.NewFromInt(1000), Net: decimal.NewFromInt(1000)})
	}
	raw, err := (storeSaleAdapter{}).Build(build, candidate, InvoiceIdentity{Type: 2, Pattern: 1, Subject: 1})
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Body []struct {
			MU string `json:"mu"`
		} `json:"body"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Body) != 3 {
		t.Fatalf("body: %s", raw)
	}
	for i, want := range []string{"1613", "1612", "1627"} {
		if payload.Body[i].MU != want {
			t.Errorf("line %d: got %s want %s", i, payload.Body[i].MU, want)
		}
	}
}

func TestDirectVoidAndSettlementHeaders(t *testing.T) {
	for method, code := range map[string]float64{"credit": 2, "cash": 1} {
		d := &contract.Candidate{SourceType: contract.SourceSaleVoid, SettlementType: method, Party: contract.Party{NationalID: "0012345678"}}
		a, i, err := DefaultInvoiceAdapterRegistry().ResolveAdapter(d)
		if err != nil {
			t.Fatal(err)
		}
		b := AdapterBuildContext{TaxID: "A48WWG0000100000000002", ReferenceTaxID: "A48WWG0000100000000001", Serial: "0000000002", Issued: time.Now()}
		raw, err := a.Build(b, d, i)
		if err != nil {
			t.Fatal(err)
		}
		var payload struct{ Header map[string]any }
		if err = json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		h := payload.Header
		if h["ins"] != 3.0 || h["irtaxid"] != b.ReferenceTaxID || h["taxid"] != b.TaxID || h["setm"] != code {
			t.Fatal(h)
		}
	}
}

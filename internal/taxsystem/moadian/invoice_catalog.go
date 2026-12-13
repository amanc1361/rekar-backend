package moadian

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/saas-accounting/backend/internal/taxsystem/contract"
	"github.com/saas-accounting/backend/internal/taxsystem/moadian/official"
	"github.com/shopspring/decimal"
)

// InvoiceIdentity is the routing key prescribed by RC_IITP.IS v7.9. Business
// modules own the data; the Moadian core owns only validation and transport.
type InvoiceIdentity struct {
	Type    int `json:"type"`    // inty: 1=full buyer, 2=consumer, 3=payment receipt
	Pattern int `json:"pattern"` // inp
	Subject int `json:"subject"` // ins: 1=original, 2=correction, 3=void, 4=return
}

type InvoicePatternDefinition struct {
	Pattern           int    `json:"pattern"`
	Key               string `json:"key"`
	Title             string `json:"title"`
	OwningModule      string `json:"owning_module"`
	AllowedTypes      []int  `json:"allowed_types"`
	AllowedSubjects   []int  `json:"allowed_subjects"`
	AdapterAvailable  bool   `json:"adapter_available"`
	AvailableTypes    []int  `json:"available_types"`
	AvailableSubjects []int  `json:"available_subjects"`
}

type InvoiceTypeDefinition struct {
	Type        int    `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Available   bool   `json:"available"`
}

type InvoiceCatalog struct {
	Types    []InvoiceTypeDefinition    `json:"types"`
	Patterns []InvoicePatternDefinition `json:"patterns"`
	Subjects []struct {
		Value int    `json:"value"`
		Title string `json:"title"`
	} `json:"subjects"`
}

var patternDefinitions = []InvoicePatternDefinition{
	{1, "sale", "فروش کالا و خدمت", "STORE", []int{1, 2}, []int{1, 2, 3, 4}, false, nil, nil},
	{2, "currency", "فروش ارز", "CURRENCY", []int{1}, []int{1, 2, 3, 4}, false, nil, nil},
	{3, "gold", "طلا، جواهر و پلاتین", "GOLD", []int{1, 2}, []int{1, 2, 3, 4}, false, nil, nil},
	{4, "contracting", "قرارداد پیمانکاری", "CONTRACTING", []int{1}, []int{1, 2, 3, 4}, false, nil, nil},
	{5, "utility", "قبوض خدماتی", "UTILITY", []int{1}, []int{1, 2, 3, 4}, false, nil, nil},
	{6, "air_ticket", "بلیت هواپیما", "AVIATION", []int{1}, []int{1, 2, 3, 4}, false, nil, nil},
	{7, "export", "صادرات", "EXPORT", []int{1}, []int{1, 2, 3}, false, nil, nil},
	{8, "waybill", "بارنامه", "LOGISTICS", []int{1}, []int{1, 2, 3}, false, nil, nil},
	{9, "petroleum", "فرآورده‌های نفتی پالایش و پخش", "PETROLEUM", []int{1, 2}, []int{1, 2, 3, 4}, false, nil, nil},
	{11, "commodity_exchange", "بورس اوراق بهادار مبتنی بر کالا", "COMMODITY_EXCHANGE", []int{1}, []int{1, 2, 3}, false, nil, nil},
	{13, "insurance", "خدمات بیمه‌ای", "INSURANCE", []int{1, 2}, []int{1, 2, 3, 4}, false, nil, nil},
	{14, "chain_sale", "فروش زنجیره‌ای", "CHAIN_SALE", []int{1}, []int{1, 2, 3, 4}, false, nil, nil},
}

// InvoiceAdapter is intentionally small: a future business module registers
// ownership of its source document and classifies it. Payload-specific data is
// then supplied by that module instead of being entered in a generic 102-field
// form. Duplicate ownership is rejected.
type InvoiceAdapter interface {
	Key() string
	SchemaVersion() int
	Pattern() int
	SupportedTypes() []int
	SupportedSubjects() []int
	Classify(*contract.Candidate) (InvoiceIdentity, bool, error)
	Build(AdapterBuildContext, *contract.Candidate, InvoiceIdentity) ([]byte, error)
}

type AdapterBuildContext struct {
	TaxID, Serial, SellerEconomicCode, ReferenceTaxID string
	VATCalled                                         bool
	SendRule                                          int
	Issued, Registered, SendingAt                     time.Time
	ItemCodes, UnitCodes                              map[string]string
}

// The Tax Administration's current ordinary submission window is 12 days.
// After that window the user must explicitly confirm the article 9 route;
// RC_IITP.IS v7.9 then requires insr=1 and indati2m.
const ordinarySubmissionWindow = 12 * 24 * time.Hour

type InvoiceAdapterRegistry struct {
	mu       sync.RWMutex
	adapters []InvoiceAdapter
}

func NewInvoiceAdapterRegistry(adapters ...InvoiceAdapter) *InvoiceAdapterRegistry {
	r := &InvoiceAdapterRegistry{}
	for _, adapter := range adapters {
		if err := r.Register(adapter); err != nil {
			panic(err)
		}
	}
	return r
}

func (r *InvoiceAdapterRegistry) Register(adapter InvoiceAdapter) error {
	if adapter == nil {
		return errors.New("adapter صورتحساب خالی است")
	}
	var definition *InvoicePatternDefinition
	for i := range patternDefinitions {
		if patternDefinitions[i].Pattern == adapter.Pattern() {
			definition = &patternDefinitions[i]
			break
		}
	}
	if definition == nil {
		return fmt.Errorf("الگوی adapter %s در V7.9 تعریف نشده است", adapter.Key())
	}
	if adapter.Key() == "" || adapter.SchemaVersion() < 1 || len(adapter.SupportedTypes()) == 0 || len(adapter.SupportedSubjects()) == 0 {
		return fmt.Errorf("مشخصات adapter الگوی %d ناقص است", adapter.Pattern())
	}
	for _, value := range adapter.SupportedTypes() {
		if !containsInt(definition.AllowedTypes, value) {
			return fmt.Errorf("adapter %s نوع غیرمجاز %d را اعلام کرده است", adapter.Key(), value)
		}
	}
	for _, value := range adapter.SupportedSubjects() {
		if !containsInt(definition.AllowedSubjects, value) {
			return fmt.Errorf("adapter %s موضوع غیرمجاز %d را اعلام کرده است", adapter.Key(), value)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, old := range r.adapters {
		if old.Key() == adapter.Key() || old.Pattern() == adapter.Pattern() {
			return fmt.Errorf("adapter تکراری صورتحساب: %s", adapter.Key())
		}
	}
	r.adapters = append(r.adapters, adapter)
	return nil
}

func (r *InvoiceAdapterRegistry) Resolve(candidate *contract.Candidate) (InvoiceIdentity, error) {
	_, identity, err := r.ResolveAdapter(candidate)
	return identity, err
}

func (r *InvoiceAdapterRegistry) ResolveAdapter(candidate *contract.Candidate) (InvoiceAdapter, InvoiceIdentity, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, adapter := range r.adapters {
		identity, ok, err := adapter.Classify(candidate)
		if err != nil {
			return nil, InvoiceIdentity{}, err
		}
		if ok {
			if err := ValidateInvoiceIdentity(identity); err != nil {
				return nil, InvoiceIdentity{}, err
			}
			if !containsInt(adapter.SupportedTypes(), identity.Type) || !containsInt(adapter.SupportedSubjects(), identity.Subject) {
				return nil, InvoiceIdentity{}, fmt.Errorf("adapter %s این نوع/موضوع صورتحساب را پیاده سازی نکرده است", adapter.Key())
			}
			return adapter, identity, nil
		}
	}
	return nil, InvoiceIdentity{}, fmt.Errorf("برای نوع سند %s، adapter ماژول واقعی ثبت نشده است", candidate.SourceType)
}

func (r *InvoiceAdapterRegistry) Catalog() []InvoicePatternDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	available := map[int]InvoiceAdapter{}
	for _, adapter := range r.adapters {
		available[adapter.Pattern()] = adapter
	}
	out := make([]InvoicePatternDefinition, len(patternDefinitions))
	copy(out, patternDefinitions)
	for i := range out {
		if adapter := available[out[i].Pattern]; adapter != nil {
			out[i].AdapterAvailable = true
			out[i].AvailableTypes = append([]int(nil), adapter.SupportedTypes()...)
			out[i].AvailableSubjects = append([]int(nil), adapter.SupportedSubjects()...)
		} else {
			out[i].AvailableTypes = []int{}
			out[i].AvailableSubjects = []int{}
		}
	}
	return out
}

func (r *InvoiceAdapterRegistry) FullCatalog() InvoiceCatalog {
	patterns := r.Catalog()
	type1, type2 := false, false
	for _, pattern := range patterns {
		if !pattern.AdapterAvailable {
			continue
		}
		type1 = type1 || containsInt(pattern.AvailableTypes, 1)
		type2 = type2 || containsInt(pattern.AvailableTypes, 2)
	}
	return InvoiceCatalog{
		Types: []InvoiceTypeDefinition{
			{1, "نوع اول", "اطلاعات کامل فروشنده، خریدار و اقلام؛ دارای قابلیت اعتبار مالیاتی خریدار", type1},
			{2, "نوع دوم", "اطلاعات فروشنده و اقلام؛ اطلاعات خریدار اختیاری و کل مبلغ نقدی", type2},
			{3, "نوع سوم", "رسید پرداخت کارتخوان/درگاه مورد پذیرش سازمان؛ منبع آن PSP و ماژول پرداخت است", false},
		},
		Patterns: patterns,
		Subjects: []struct {
			Value int    `json:"value"`
			Title string `json:"title"`
		}{{1, "اصلی"}, {2, "اصلاحی"}, {3, "ابطالی"}, {4, "برگشت از فروش"}},
	}
}

func ValidateInvoiceIdentity(identity InvoiceIdentity) error {
	for _, definition := range patternDefinitions {
		if definition.Pattern != identity.Pattern {
			continue
		}
		if !containsInt(definition.AllowedTypes, identity.Type) {
			return fmt.Errorf("نوع صورتحساب %d برای الگوی %d مجاز نیست", identity.Type, identity.Pattern)
		}
		if !containsInt(definition.AllowedSubjects, identity.Subject) {
			return fmt.Errorf("موضوع صورتحساب %d برای الگوی %d مجاز نیست", identity.Subject, identity.Pattern)
		}
		return nil
	}
	return fmt.Errorf("الگوی صورتحساب %d در RC_IITP.IS v7.9 تعریف نشده است", identity.Pattern)
}

func containsInt(values []int, wanted int) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

type storeSaleAdapter struct{}

func (storeSaleAdapter) Key() string              { return "store.sale.v79" }
func (storeSaleAdapter) SchemaVersion() int       { return 1 }
func (storeSaleAdapter) Pattern() int             { return 1 }
func (storeSaleAdapter) SupportedTypes() []int    { return []int{1, 2} }
func (storeSaleAdapter) SupportedSubjects() []int { return []int{1, 3, 4} }
func (storeSaleAdapter) Classify(candidate *contract.Candidate) (InvoiceIdentity, bool, error) {
	if candidate.SourceType != contract.SourceSaleInvoice && candidate.SourceType != contract.SourceSaleVoid && candidate.SourceType != contract.SourceSaleReturn {
		return InvoiceIdentity{}, false, nil
	}
	identity := InvoiceIdentity{Type: 1, Pattern: 1, Subject: 1}
	if candidate.Party.NationalID == "" && candidate.Party.EconomicCode == "" {
		identity.Type = 2
	}
	if candidate.SourceType == contract.SourceSaleVoid {
		identity.Subject = 3
	}
	if candidate.SourceType == contract.SourceSaleReturn {
		identity.Subject = candidate.InvoiceSubject
		if identity.Subject == 0 {
			identity.Subject = 4
		}
		if identity.Subject != 3 && identity.Subject != 4 {
			return InvoiceIdentity{}, true, fmt.Errorf("موضوع صورتحساب برگشت باید ابطالی یا برگشت از فروش باشد")
		}
	}
	return identity, true, nil
}

func (storeSaleAdapter) Build(b AdapterBuildContext, candidate *contract.Candidate, identity InvoiceIdentity) ([]byte, error) {
	in := &official.InvoiceInput{TaxID: b.TaxID, Serial: b.Serial, Issued: b.Issued, Registered: b.Registered, InvoiceType: identity.Type, Pattern: identity.Pattern, Subject: identity.Subject,
		SellerEconomicCode: b.SellerEconomicCode, BuyerNationalID: candidate.Party.NationalID, BuyerEconomicCode: candidate.Party.EconomicCode,
		BuyerPostalCode: candidate.Party.PostalCode, ReferenceTaxID: b.ReferenceTaxID,
		Settlement: map[string]int{"cash": 1, "credit": 2, "mixed": 3}[candidate.SettlementType]}
	in.SendRule = b.SendRule
	switch {
	case candidate.Party.LegalKind == "legal":
		in.BuyerType = 2
	case candidate.Party.NationalID != "":
		in.BuyerType = 1
	default:
		in.BuyerType = 5
	}
	for _, line := range candidate.Lines {
		vatRate, vatAmount := line.VATRate, line.VATAmount
		if !b.VATCalled {
			vatRate, vatAmount = decimal.Zero, decimal.Zero
		}
		in.Lines = append(in.Lines, official.InvoiceLine{ItemCode: b.ItemCodes[line.LineType+":"+line.ItemID.String()], UnitCode: resolveUnitCode(b.UnitCodes, line.LineType, line.ItemID, line.Unit), Name: line.Name,
			Quantity: line.Quantity, UnitPrice: line.UnitPrice, Gross: line.Gross, Discount: line.Discount, Allocated: line.Allocated, VATRate: vatRate, VATAmount: vatAmount})
	}
	return official.BuildInvoiceV79(in)
}

// ModuleTaxData is the versioned extension point persisted in the immutable
// source snapshot. Future adapters decode Data into their own typed structure.
type ModuleTaxData struct {
	SchemaVersion int             `json:"schema_version"`
	Adapter       string          `json:"adapter"`
	Data          json.RawMessage `json:"data"`
}

func DefaultInvoiceAdapterRegistry() *InvoiceAdapterRegistry {
	return NewInvoiceAdapterRegistry(storeSaleAdapter{})
}

type InvoiceCatalogProvider interface{ InvoiceCatalog() InvoiceCatalog }
type InvoiceClassifier interface {
	ClassifyInvoice(*contract.Candidate) (InvoiceIdentity, error)
}

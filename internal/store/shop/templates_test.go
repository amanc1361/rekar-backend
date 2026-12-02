package shop

import (
	"encoding/json"
	"os"
	"testing"
)

func validTemplatePackage() TemplatePackage {
	return TemplatePackage{
		SchemaVersion: 1, Key: "fashion-modern", Name: "مدرن پوشاک", Description: "قالب تست", Version: 1,
		Design:   TemplateDesign{Layout: "showcase", Density: "spacious", Radius: "xl", Header: "glass", Card: "elevated", ImageRatio: "portrait", AccentColor: "#c2410c"},
		Sections: []TemplateSection{{ID: "hero", Enabled: true, Order: 1}, {ID: "search", Enabled: true, Order: 2}, {ID: "products", Enabled: true, Order: 3}},
	}
}

func validDesignPackage() TemplatePackage {
	pkg := validTemplatePackage()
	pkg.SchemaVersion = 2
	pkg.Design.HeaderLayout = "centered"
	pkg.Design.Font = "vazir"
	pkg.Sections = []TemplateSection{
		{ID: "intro-main", Kind: "hero", Variant: "split", Enabled: true, Order: 1},
		{ID: "catalog-main", Kind: "products", Variant: "grid", Enabled: true, Order: 3},
		{ID: "banner-first", Kind: "banner", Variant: "cover", Enabled: true, Order: 2, Settings: &TemplateSectionSettings{Title: "اول"}},
		{ID: "banner-second", Kind: "banner", Variant: "split", Enabled: true, Order: 4, Settings: &TemplateSectionSettings{Title: "دوم"}},
	}
	return pkg
}

func TestDesignPackageRepeatedSectionsAndLegacyCompatibility(t *testing.T) {
	pkg := validDesignPackage()
	raw, _ := json.Marshal(pkg)
	decoded, err := decodeTemplatePackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Sections[1].ID != "banner-first" || len(decoded.Sections) != 4 {
		t.Fatal("section identity/order lost")
	}
	legacy := validTemplatePackage()
	if err := validateTemplatePackage(&legacy); err != nil {
		t.Fatal(err)
	}
}

func TestGhaderzadehDesignContract(t *testing.T) {
	raw, err := os.ReadFile("testdata/ghaderzadeh-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = decodeTemplatePackage(raw); err != nil {
		t.Fatal(err)
	}
}

func TestDesignPackageRejectsUnsafeOrAmbiguousLayouts(t *testing.T) {
	cases := map[string]func(*TemplatePackage){
		"duplicate identity": func(p *TemplatePackage) { p.Sections[3].ID = p.Sections[2].ID },
		"second catalog": func(p *TemplatePackage) {
			p.Sections = append(p.Sections, TemplateSection{ID: "catalog-other", Kind: "products", Enabled: true})
		},
		"unknown kind":    func(p *TemplatePackage) { p.Sections[0].Kind = "html" },
		"unknown variant": func(p *TemplatePackage) { p.Sections[0].Variant = "arbitrary-code" },
		"unsafe item": func(p *TemplatePackage) {
			p.Sections[0].Settings = &TemplateSectionSettings{Items: []TemplateSectionItem{{Title: "x", URL: "javascript:alert(1)"}}}
		},
		"unsafe color": func(p *TemplatePackage) { p.Design.BackgroundColor = "red;display:none" },
		"unbounded items": func(p *TemplatePackage) {
			p.Sections[0].Settings = &TemplateSectionSettings{Items: make([]TemplateSectionItem, 13)}
		},
		"missing collection category": func(p *TemplatePackage) { p.Sections[0].Kind = "collection"; p.Sections[0].Variant = "grid" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			pkg := validDesignPackage()
			change(&pkg)
			if err := validateTemplatePackage(&pkg); err == nil {
				t.Fatal("invalid design accepted")
			}
		})
	}
}

func TestValidateTemplatePackage(t *testing.T) {
	pkg := validTemplatePackage()
	if err := validateTemplatePackage(&pkg); err != nil {
		t.Fatal(err)
	}
	invalid := pkg
	invalid.Design.Layout = "javascript"
	if err := validateTemplatePackage(&invalid); err == nil {
		t.Fatal("executable/unknown layout must be rejected")
	}
	invalid = pkg
	invalid.Key = "classic"
	if err := validateTemplatePackage(&invalid); err == nil {
		t.Fatal("builtin key collision must be rejected")
	}
	invalid = pkg
	invalid.Sections[2].Enabled = false
	if err := validateTemplatePackage(&invalid); err == nil {
		t.Fatal("products section must stay enabled")
	}
}

func TestDecodeTemplatePackageRejectsUnknownFields(t *testing.T) {
	pkg := validTemplatePackage()
	raw, _ := json.Marshal(pkg)
	if _, err := decodeTemplatePackage(raw); err != nil {
		t.Fatal(err)
	}
	raw = []byte(`{"schema_version":1,"key":"safe-template","name":"Safe","description":"","version":1,"design":{"layout":"classic","density":"comfortable","radius":"lg","header":"solid","card":"flat","image_ratio":"square","accent_color":"#112233","script":"alert(1)"},"sections":[{"id":"products","enabled":true,"order":1}]}`)
	if _, err := decodeTemplatePackage(raw); err == nil {
		t.Fatal("unknown script field must be rejected")
	}
}

func TestValidateTemplateContentSections(t *testing.T) {
	pkg := validTemplatePackage()
	pkg.Sections = append(pkg.Sections, TemplateSection{ID: "content", Enabled: true, Order: 4, Settings: &TemplateSectionSettings{Title: "داستان ما", Subtitle: "متن امن", CTALabel: "بیشتر", CTAURL: "/about"}})
	if err := validateTemplatePackage(&pkg); err != nil {
		t.Fatal(err)
	}
	pkg.Sections[3].Settings.CTAURL = "javascript:alert(1)"
	if err := validateTemplatePackage(&pkg); err == nil {
		t.Fatal("unsafe section link must be rejected")
	}
	pkg.Sections[3].Settings.CTAURL = "/about"
	pkg.Sections[3].Settings.ImageURL = "http://insecure.example/image.jpg"
	if err := validateTemplatePackage(&pkg); err == nil {
		t.Fatal("non-https section image must be rejected")
	}
}

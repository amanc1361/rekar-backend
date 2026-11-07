package shop

import (
	"encoding/json"
	"testing"
)

func validTemplatePackage() TemplatePackage {
	return TemplatePackage{
		SchemaVersion: 1, Key: "fashion-modern", Name: "مدرن پوشاک", Description: "قالب تست", Version: 1,
		Design:   TemplateDesign{Layout: "showcase", Density: "spacious", Radius: "xl", Header: "glass", Card: "elevated", ImageRatio: "portrait", AccentColor: "#c2410c"},
		Sections: []TemplateSection{{ID: "hero", Enabled: true, Order: 1}, {ID: "search", Enabled: true, Order: 2}, {ID: "products", Enabled: true, Order: 3}},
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

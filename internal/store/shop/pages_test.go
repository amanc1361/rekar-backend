package shop

import (
	"encoding/json"
	"testing"
)

func validPagePackage() PagePackage {
	return PagePackage{
		SchemaVersion: 1,
		Slug:          "shopping-guide",
		Title:         "راهنمای خرید",
		MetaTitle:     "راهنمای خرید از فروشگاه",
		Blocks: []PageBlock{
			{ID: "intro", Kind: "heading", Title: "چطور خرید کنیم؟"},
			{ID: "body", Kind: "text", Text: "محصول را انتخاب و به سبد خرید اضافه کنید."},
			{ID: "support", Kind: "cta", Label: "تماس با ما", URL: "/contact"},
		},
	}
}

func TestValidatePagePackage(t *testing.T) {
	pkg := validPagePackage()
	if err := validatePagePackage(&pkg); err != nil {
		t.Fatal(err)
	}
	unsafe := pkg
	unsafe.Blocks = append([]PageBlock(nil), pkg.Blocks...)
	unsafe.Blocks[2].URL = "javascript:alert(1)"
	if err := validatePagePackage(&unsafe); err == nil {
		t.Fatal("unsafe CTA must be rejected")
	}
	duplicate := pkg
	duplicate.Blocks = append(duplicate.Blocks, PageBlock{ID: "body", Kind: "text", Text: "تکراری"})
	if err := validatePagePackage(&duplicate); err == nil {
		t.Fatal("duplicate block id must be rejected")
	}
}

func TestDecodePagePackageRejectsExecutableFields(t *testing.T) {
	raw, _ := json.Marshal(validPagePackage())
	var object map[string]any
	_ = json.Unmarshal(raw, &object)
	object["script"] = "alert(1)"
	raw, _ = json.Marshal(object)
	if _, err := decodePagePackage(raw); err == nil {
		t.Fatal("unknown executable field must be rejected")
	}
}

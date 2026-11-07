package shop

import (
	"encoding/json"
	"testing"
)

func validStorefrontBundle() StorefrontBundle {
	template := validTemplatePackage()
	page := validPagePackage()
	module := ModulePackage{
		SchemaVersion: 1,
		Key:           "free-shipping",
		Name:          "ارسال رایگان",
		Version:       1,
		Slot:          "before_catalog",
		Kind:          "announcement",
		Config:        json.RawMessage(`{"text":"ارسال رایگان","link":"/","background_color":"#111111","text_color":"#ffffff"}`),
	}
	return StorefrontBundle{SchemaVersion: 1, Kind: storefrontBundleKind, Name: "فروشگاه نمونه", Templates: []TemplatePackage{template}, Pages: []PagePackage{page}, Modules: []ModulePackage{module}}
}

func TestDecodeStorefrontBundleValidatesAllComponents(t *testing.T) {
	bundle := validStorefrontBundle()
	raw, _ := json.Marshal(bundle)
	if _, err := decodeStorefrontBundle(raw); err != nil {
		t.Fatal(err)
	}
	bundle.Pages = append(bundle.Pages, bundle.Pages[0])
	raw, _ = json.Marshal(bundle)
	if _, err := decodeStorefrontBundle(raw); err == nil {
		t.Fatal("duplicate page slug must be rejected")
	}
}

func TestDecodeStorefrontBundleRejectsUnknownOrExecutableFields(t *testing.T) {
	bundle := validStorefrontBundle()
	raw, _ := json.Marshal(bundle)
	var object map[string]any
	_ = json.Unmarshal(raw, &object)
	object["script"] = "alert(1)"
	raw, _ = json.Marshal(object)
	if _, err := decodeStorefrontBundle(raw); err == nil {
		t.Fatal("unknown executable field must be rejected")
	}
}

func TestJSONDocumentsEqualIgnoresObjectKeyOrder(t *testing.T) {
	if !jsonDocumentsEqual([]byte(`{"a":1,"b":{"c":2}}`), []byte(`{"b":{"c":2},"a":1}`)) {
		t.Fatal("equivalent JSON documents must compare equal")
	}
	if jsonDocumentsEqual([]byte(`{"a":1}`), []byte(`{"a":2}`)) {
		t.Fatal("different JSON documents must not compare equal")
	}
}

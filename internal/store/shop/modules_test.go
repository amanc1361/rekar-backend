package shop

import "testing"

func TestDecodeModulePackageAcceptsSafeAnnouncement(t *testing.T) {
	raw := []byte(`{"schema_version":1,"key":"black-friday","name":"تخفیف","description":"","version":1,"slot":"before_catalog","kind":"announcement","config":{"text":"ارسال رایگان","link":"/","background_color":"#111111","text_color":"#ffffff"}}`)
	if _, err := decodeModulePackage(raw); err != nil { t.Fatalf("valid package rejected: %v", err) }
}

func TestDecodeModulePackageRejectsExecutableOrUnsafeContent(t *testing.T) {
	cases := []string{
		`{"schema_version":1,"key":"bad-script","name":"bad","description":"","version":1,"slot":"before_catalog","kind":"announcement","config":{"text":"x","link":"javascript:alert(1)","background_color":"#111111","text_color":"#ffffff"}}`,
		`{"schema_version":1,"key":"bad-html","name":"bad","description":"","version":1,"slot":"before_catalog","kind":"announcement","config":{"text":"x","link":"/","background_color":"#111111","text_color":"#ffffff","html":"<script/>"}}`,
		`{"schema_version":1,"key":"bad-kind","name":"bad","description":"","version":1,"slot":"before_catalog","kind":"javascript","config":{}}`,
	}
	for _, raw := range cases { if _, err := decodeModulePackage([]byte(raw)); err == nil { t.Fatalf("unsafe package accepted: %s", raw) } }
}

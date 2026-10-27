package printtemplate

import (
	"encoding/json"
	"testing"
)

func TestConfigValidation(t *testing.T) {
	for _, raw := range []string{
		`{}`, `{"version":1,"blocks":[]}`, `{"items":{"columns":[]}}`,
		`{"theme":{"accent":"#A123bc","fontScale":1.25},"bottom":[{"id":"bank","visible":true,"text":"حساب بانکی"}]}`,
	} {
		if !validConfig(json.RawMessage(raw)) {
			t.Errorf("valid legacy config rejected: %s", raw)
		}
	}
	for _, raw := range []string{
		`null`, `[]`, `{"version":2}`, `{"theme":null}`, `{"theme":{"fontScale":100}}`,
		`{"header":{"title":12}}`, `{"bottom":[null]}`, `{"items":{"columns":[null]}}`,
		`{"items":{"columns":[{"key":"quantity","label":"مقدار","visible":true,"width":0}]}}`,
		`{"bottom":[{"id":"bank","visible":true},{"id":"bank","visible":true}]}`,
		`{"totals":{"hidden":[12]}}`, `{"custom":{"position":"invalid"}}`,
		`{"signatures":{"labels":null}}`, `{"signatures":{"stamp":"javascript:bad"}}`,
		`{"receipt":{"showParty":"false"}}`, `{"theme":{"accent":"red;display:none"}}`,
	} {
		if validConfig(json.RawMessage(raw)) {
			t.Errorf("invalid config accepted: %s", raw)
		}
	}
}

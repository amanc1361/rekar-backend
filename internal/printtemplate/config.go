package printtemplate

import (
	"encoding/json"
	"math"
	"regexp"
	"unicode/utf8"
)

// Optional fields allow older templates to pick up frontend defaults. Present
// fields must have the exact shape the renderer expects (including nested data).
type configRule func(any) bool

func object(fields map[string]configRule) configRule {
	return func(v any) bool {
		m, ok := v.(map[string]any)
		if !ok || m == nil {
			return false
		}
		for k, rule := range fields {
			if x, exists := m[k]; exists && !rule(x) {
				return false
			}
		}
		return true
	}
}
func boolean(v any) bool { _, ok := v.(bool); return ok }
func str(max int) configRule {
	return func(v any) bool { s, ok := v.(string); return ok && utf8.RuneCountInString(s) <= max }
}
func choice(values ...string) configRule {
	return func(v any) bool {
		s, ok := v.(string)
		if !ok {
			return false
		}
		for _, x := range values {
			if s == x {
				return true
			}
		}
		return false
	}
}
func number(min, max float64) configRule {
	return func(v any) bool {
		n, ok := v.(float64)
		return ok && !math.IsNaN(n) && !math.IsInf(n, 0) && n >= min && n <= max
	}
}
func array(max int, item configRule, uniqueKey string) configRule {
	return func(v any) bool {
		a, ok := v.([]any)
		if !ok || len(a) > max {
			return false
		}
		seen := map[any]bool{}
		for _, x := range a {
			if !item(x) {
				return false
			}
			if uniqueKey != "" {
				m, ok := x.(map[string]any)
				if !ok {
					return false
				}
				key, ok := m[uniqueKey].(string)
				if !ok || key == "" || seen[key] {
					return false
				}
				seen[key] = true
			}
		}
		return true
	}
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
var imagePattern = regexp.MustCompile(`^data:image/(png|jpeg|webp);base64,[a-zA-Z0-9+/=]+$`)

func color(v any) bool { s, ok := v.(string); return ok && colorPattern.MatchString(s) }
func image(v any) bool { s, ok := v.(string); return ok && (s == "" || imagePattern.MatchString(s)) }
func requiredObject(fields map[string]configRule, required ...string) configRule {
	return func(v any) bool {
		if !object(fields)(v) {
			return false
		}
		m := v.(map[string]any)
		for _, k := range required {
			if _, ok := m[k]; !ok {
				return false
			}
		}
		return true
	}
}
func validConfig(raw json.RawMessage) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return false
	}
	text := str(20000)
	return object(map[string]configRule{
		"version": number(1, 1),
		"theme":   object(map[string]configRule{"accent": color, "headBg": color, "fontScale": number(.85, 1.25), "grid": choice("full", "rows"), "zebra": boolean, "variant": choice("standard", "tax-official")}),
		"header":  object(map[string]configRule{"showLogo": boolean, "showCompanyName": boolean, "title": text}),
		"parties": object(map[string]configRule{"visible": boolean, "showBuyer": boolean, "showSeller": boolean, "layout": choice("side", "stack"), "fields": object(map[string]configRule{"code": boolean, "nationalId": boolean, "economicCode": boolean, "phone": boolean, "postalCode": boolean, "address": boolean})}),
		"topText": object(map[string]configRule{"visible": boolean, "text": text}),
		"items": object(map[string]configRule{
			"columns": array(64, requiredObject(map[string]configRule{"key": str(100), "label": str(100), "visible": boolean, "width": number(2, 60)}, "key", "label", "visible", "width"), "key"),
			"carry":   boolean, "fillRows": boolean, "totalRow": boolean,
		}),
		"bottom":     array(7, requiredObject(map[string]configRule{"id": choice("words", "meta", "description", "balance", "bank", "terms", "thanks"), "visible": boolean, "text": text}, "id", "visible"), "id"),
		"totals":     object(map[string]configRule{"visible": boolean, "hidden": array(64, str(100), "")}),
		"signatures": object(map[string]configRule{"visible": boolean, "labels": array(12, str(100), ""), "stamp": image, "signature": image}),
		"footerNote": text,
		"custom":     object(map[string]configRule{"position": choice("top", "bottom", "hidden")}),
		"receipt":    object(map[string]configRule{"showLogo": boolean, "headerText": text, "footerText": text, "showDiscount": boolean, "showParty": boolean, "showWords": boolean}),
	})(v)
}

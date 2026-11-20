package moadian

import (
	"regexp"
	"strings"

	"github.com/shopspring/decimal"
)

// Parse before text normalization so that decimal volumes retain their scale.
const catalogLiter = `(?:لیتری|لیتر|liters?|litres?|lit|l)`
const catalogML = `(?:میلی[ ‌]*لیتر(?:ی)?|سی[ ‌]*سی|ml|cc)`

var catalogVolume = regexp.MustCompile(`(?i)(^|\s)([0-9]+(?:[.٫][0-9]+)?|یک|ا)\s*(` + catalogML + `|` + catalogLiter + `)(?:$|\s)`)
var catalogLiterUnit = regexp.MustCompile(`(?i)^` + catalogLiter + `$`)

func catalogQueryVolume(raw string) (string, string) {
	m := catalogVolume.FindStringSubmatchIndex(raw)
	if m == nil {
		return raw, ""
	}
	amount := strings.ReplaceAll(raw[m[4]:m[5]], "٫", ".")
	if amount == "یک" || amount == "ا" {
		amount = "1"
	}
	n, err := decimal.NewFromString(amount)
	if err != nil {
		return raw, ""
	}
	if catalogLiterUnit.MatchString(raw[m[6]:m[7]]) {
		n = n.Shift(3)
	}
	return raw[:m[0]] + " " + raw[m[1]:], n.String()
}

package film

import (
	"strings"
	"unicode"
)

var brandZH = map[string]string{
	"FUJIFILM": "富士", "KODAK": "柯达", "ILFORD": "伊尔福", "RICOH": "理光",
	"AGFA": "爱克发", "POLAROID": "宝丽来", "ROLLEI": "禄来",
}

// Include markings printed on the canisters, which can differ from the
// initials of the display name (e.g. NC on Classic Neg).
var stockAliases = map[string]string{
	"Classic Neg":    "nc classicnegative 经典负片",
	"Classic Chrome": "经典正片",
	"Fortia SP 50":   "fujichrome フォルティア",
	"Kodak E100G":    "ektachrome100g",
	"Provia 100F":    "rdpiii",
	"Kodachrome 64":  "kr",
	"Vision3 250D":   "5207",
	"Acros 100":      "neopan",
}

func searchWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Matches accepts independent search terms in any order. Initials refer to
// whole names, keeping numeric stock identifiers intact (Portra 400 → P400).
func (f Film) Matches(query string) bool {
	if query == "" {
		return true
	}
	terms := searchWords(query)
	if len(terms) == 0 {
		return strings.TrimSpace(query) == ""
	}
	words := searchWords(f.Name)
	keys := strings.Join(words, "") + " " + strings.ToLower(f.Brand) + " " + brandZH[f.Brand] + " " + stockAliases[f.Name]
	if len(f.Versions) != 0 {
		keys += " " + strings.Join(searchWords(f.Versions[0].Name), "")
	}
	var short strings.Builder
	for _, word := range words {
		if word[0] >= '0' && word[0] <= '9' {
			short.WriteString(word)
		} else {
			// Stock names in the catalog are ASCII.
			short.WriteByte(word[0])
		}
	}
	for _, term := range terms {
		if term != short.String() && !strings.Contains(keys, term) {
			return false
		}
	}
	return true
}

package sdk

import (
	"strings"
	"unicode"
)

var foldRunes = map[rune]string{}

func init() {
	groups := map[string]string{
		"a": "àáạảãâầấậẩẫăằắặẳẵäåā", "e": "èéẹẻẽêềếệểễëē", "i": "ìíịỉĩïî", "o": "òóọỏõôồốộổỗơờớợởỡöøō",
		"u": "ùúụủũưừứựửữüûū", "y": "ỳýỵỷỹÿ", "d": "đ", "c": "ç", "n": "ñ", "ss": "ß",
	}
	for to, from := range groups {
		for _, r := range from {
			foldRunes[r] = to
		}
	}
}

// Slugify turns any title (including Vietnamese) into a-z0-9 words joined by "-".
// An empty result becomes "item".
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if f, ok := foldRunes[r]; ok {
			b.WriteString(f)
			dash = false
			continue
		}
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	if out == "" {
		return "item"
	}
	return out
}

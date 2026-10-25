package media

import (
	"strings"
	"testing"
	"unicode"
)

// FuzzCleanName checks that an uploaded file name never carries a folder, a control character or a name too long to
// store, and that the alt text suggested from it is short enough.
func FuzzCleanName(f *testing.F) {
	for _, s := range []string{"sunset-beach_01.jpg", `..\..\etc\passwd`, "a/b/c.png", "x\x00y.gif", "..", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, name string) {
		out := cleanName(name)
		if strings.ContainsAny(out, `/\`) {
			t.Fatalf("cleanName(%q) = %q has a separator", name, out)
		}
		if n := len([]rune(out)); n > 120 {
			t.Fatalf("cleanName(%q) has %d characters", name, n)
		}
		for _, r := range out {
			if unicode.IsControl(r) {
				t.Fatalf("cleanName(%q) = %q has a control character", name, out)
			}
		}
		if n := len([]rune(suggestAlt(name))); n > 200 {
			t.Fatalf("suggestAlt(%q) has %d characters", name, n)
		}
	})
}

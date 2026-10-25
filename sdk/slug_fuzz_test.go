package sdk

import (
	"strings"
	"testing"
)

// FuzzSlugify checks that any title gives a readable address: a-z, 0-9 and single dashes, with no dash at either end.
func FuzzSlugify(f *testing.F) {
	for _, s := range []string{"Áo thun nam", "T-shirt 2026!", "", "  ", "Đồ dùng — mới", "日本語", "ß straße"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := Slugify(s)
		if out == "" {
			t.Fatal("empty address")
		}
		if strings.HasPrefix(out, "-") || strings.HasSuffix(out, "-") || strings.Contains(out, "--") {
			t.Fatalf("Slugify(%q) = %q has a misplaced dash", s, out)
		}
		for _, r := range out {
			if r != '-' && !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9') {
				t.Fatalf("Slugify(%q) = %q has %q", s, out, r)
			}
		}
	})
}

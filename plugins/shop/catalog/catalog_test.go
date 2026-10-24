package catalog

import "testing"

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Áo thun Đà Nẵng": "ao-thun-da-nang", "T-shirt": "t-shirt", "  Hello, World!! ": "hello-world", "!!!": "item",
	}
	for in, want := range cases {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMoney(t *testing.T) {
	vnd, usd := CurrencyOf("VND"), CurrencyOf("USD")
	if v, ok := vnd.ParseAmount("199,000"); !ok || v != 199000 {
		t.Fatal(v, ok)
	}
	if v, ok := usd.ParseAmount("12.5"); !ok || v != 1250 {
		t.Fatal(v, ok)
	}
	if _, ok := vnd.ParseAmount("1.5"); ok {
		t.Fatal("VND has no decimals")
	}
	if _, ok := usd.ParseAmount("-3"); ok {
		t.Fatal("negative accepted")
	}
	if got := vnd.Format(199000); got != "199,000 ₫" {
		t.Fatal(got)
	}
	if got := usd.Format(123456); got != "$1,234.56" {
		t.Fatal(got)
	}
}

func TestCombinations(t *testing.T) {
	size, _ := ParseOption("Size", "S, M, L, m, ")
	color, _ := ParseOption("Color", "Red,Blue")
	got := Combinations([]Option{size, color})
	if len(got) != 6 {
		t.Fatalf("got %d combinations", len(got))
	}
	if l := Label([]Option{size, color}, got[0]); l != "S / Red" {
		t.Fatal(l)
	}
	if n := len(Combinations(nil)); n != 1 {
		t.Fatal("no options should give the single default variant")
	}
}

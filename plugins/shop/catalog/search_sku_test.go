package catalog

import (
	"context"
	"testing"
)

// TestSearchBySKU checks that the product's own SKU finds it, whether the text is the whole code or a part of it, that
// an exact SKU match comes first, and that a text matching no SKU finds nothing.
func TestSearchBySKU(t *testing.T) {
	ctx := context.Background()
	s := newSampleShop(t)
	if _, err := s.LoadSample(ctx, "industrial", nil); err != nil {
		t.Fatal(err)
	}

	// Exact SKU, any letter case.
	got, err := s.Search(ctx, "hb-m8-a2")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[0].SKU != "HB-M8-A2" {
		t.Fatalf("exact SKU should return its product first, got %v", skus(got))
	}

	// Part of a SKU finds the products that contain it.
	got, err = s.Search(ctx, "M8")
	if err != nil {
		t.Fatal(err)
	}
	if !hasSKU(got, "HB-M8-A2") || !hasSKU(got, "NUT-M8-A2") {
		t.Fatalf("partial SKU should find both M8 products, got %v", skus(got))
	}

	// A text that matches no SKU, name or description finds nothing.
	got, err = s.Search(ctx, "zzz-no-such-part")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("unknown code should find nothing, got %v", skus(got))
	}
}

func skus(list []Product) []string {
	out := make([]string, 0, len(list))
	for _, p := range list {
		out = append(out, p.SKU)
	}
	return out
}

func hasSKU(list []Product, sku string) bool {
	for _, p := range list {
		if p.SKU == sku {
			return true
		}
	}
	return false
}

package catalog

import (
	"context"
	"testing"
)

// TestSampleNotice checks the site-home notice: shown for an empty shop, hidden once the owner refuses it, and hidden
// once the shop has a product.
func TestSampleNotice(t *testing.T) {
	ctx := context.Background()
	s := newSampleShop(t)

	if !s.needsSampleNotice(ctx) {
		t.Fatal("an empty shop should show the notice")
	}
	if err := s.dismissSampleNotice(ctx); err != nil {
		t.Fatal(err)
	}
	if s.needsSampleNotice(ctx) {
		t.Fatal("a refused notice should stay hidden")
	}
	// Refusing again is harmless.
	if err := s.dismissSampleNotice(ctx); err != nil {
		t.Fatal(err)
	}
	if s.needsSampleNotice(ctx) {
		t.Fatal("a refused notice should stay hidden after a second refusal")
	}

	// A shop with a product never shows the notice, even when it was not refused.
	s2 := newSampleShop(t)
	if _, err := s2.LoadSample(ctx, "industrial", nil); err != nil {
		t.Fatal(err)
	}
	if s2.needsSampleNotice(ctx) {
		t.Fatal("a shop with products should not show the notice")
	}
}

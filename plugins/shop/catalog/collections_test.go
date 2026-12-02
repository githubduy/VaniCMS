package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestCollections checks that every category with published products becomes a card with its count, and that an empty
// shop has no cards.
func TestCollections(t *testing.T) {
	ctx := context.Background()
	empty := newSampleShop(t)
	none, err := empty.collections(ctx)
	if err != nil || len(none) != 0 {
		t.Fatalf("an empty shop should have no collections, got %v, %v", none, err)
	}

	s := newSampleShop(t)
	if _, err := s.LoadSample(ctx, "industrial", nil); err != nil {
		t.Fatal(err)
	}
	cards, err := s.collections(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cards) == 0 {
		t.Fatal("a shop with products should have collections")
	}
	total := 0
	for _, c := range cards {
		if c.Name == "" || c.Slug == "" || c.Count <= 0 {
			t.Fatalf("bad card %+v", c)
		}
		total += c.Count
	}
	if total == 0 {
		t.Fatal("the cards should count the published products")
	}
}

// TestCollectionsPage checks that the page renders with the category names and links to the categories.
func TestCollectionsPage(t *testing.T) {
	ctx := context.Background()
	s := newSampleShop(t)
	if _, err := s.LoadSample(ctx, "industrial", nil); err != nil {
		t.Fatal(err)
	}
	cards, err := s.collections(ctx)
	if err != nil || len(cards) == 0 {
		t.Fatalf("no collections to show: %v", err)
	}
	rec := httptest.NewRecorder()
	s.publicCollections(rec, httptest.NewRequest(http.MethodGet, "/shop/collections", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, c := range cards {
		if !strings.Contains(body, "/shop/category/"+c.Slug) {
			t.Fatalf("page should link to category %s", c.Slug)
		}
	}
}

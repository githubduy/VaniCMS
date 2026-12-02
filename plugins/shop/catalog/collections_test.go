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

// TestCollectionsCount checks that the count of each card is in the language of the page, with "1 product" for one and
// "2 products" for two.
func TestCollectionsCount(t *testing.T) {
	cards := []collection{{Slug: "a", Name: "A", Count: 1}, {Slug: "b", Name: "B", Count: 2}}
	var buf strings.Builder
	if err := tpl.ExecuteTemplate(&buf, "shop_collections", map[string]any{"Collections": cards, "Heading": "H", "L": "en"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<small>1 product</small>", "<small>2 products</small>"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("collections page lacks %q", want)
		}
	}
	buf.Reset()
	if err := tpl.ExecuteTemplate(&buf, "shop_collections", map[string]any{"Collections": cards, "Heading": "H", "L": "vi"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "<small>1 sản phẩm</small>") || strings.Contains(buf.String(), "products") {
		t.Errorf("Vietnamese collections page counts wrong")
	}
}

// TestCollectionsDescription checks the description of the collections page in the request's language.
func TestCollectionsDescription(t *testing.T) {
	if got := TN("en", "shop.count.collections", 1); got != "1 collection" {
		t.Errorf("one collection = %q", got)
	}
	if got := TN("vi", "shop.count.collections", 2); got != "2 bộ sưu tập" {
		t.Errorf("vi collections = %q", got)
	}
}

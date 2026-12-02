package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

//go:embed templates/*.html
var tplFS embed.FS

var tpl = template.Must(template.New("").Funcs(template.FuncMap{
	"money":  func(c Currency, v int64) string { return c.Format(v) },
	"amount": func(c Currency, v int64) string { return c.Plain(v) },
	// subtotal gives the products' amount of an order from what it was charged.
	"currencyOf": CurrencyOf,
	"subtotal":   func(total, shipping, discount int64) int64 { return total - shipping + discount },
	"join": func(vs []string) string {
		out := ""
		for i, v := range vs {
			if i > 0 {
				out += ", "
			}
			out += v
		}
		return out
	},
	"t":  T,
	"tn": TN,
	// under reports whether path is section or a page inside it, for the dock's current item.
	"under": func(path, section string) bool { return path == section || strings.HasPrefix(path, section+"/") },
	"opt": func(opts []Option, i int) Option {
		if i < len(opts) {
			return opts[i]
		}
		return Option{}
	},
}).ParseFS(tplFS, "templates/*.html"))

// render writes a full admin page (admin pages are not themed). Path marks the current item of the dock.
func render(w http.ResponseWriter, r *http.Request, status int, name string, data map[string]any) {
	data["L"] = sdk.Locale(r)
	data["Fmt"] = sdk.FormatOf(r)
	data["Path"] = r.URL.Path
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = tpl.ExecuteTemplate(w, name, data)
}

// page renders a fragment template and hands it to the core for theming (sdk.Page envelope).
func page(w http.ResponseWriter, r *http.Request, status int, name string, data map[string]any, p sdk.Page) {
	data["L"] = sdk.Locale(r)
	data["Fmt"] = sdk.FormatOf(r)
	var buf bytes.Buffer
	if err := fragment(r, &buf, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	p.Status, p.Body = status, buf.String()
	sdk.WritePage(w, p)
}

// fragment renders a fragment template into buf. The active theme may replace it with its copy in
// plugins/shop/<name with dashes>.html; a copy that does not parse is logged and the built-in fragment is used.
func fragment(r *http.Request, buf *bytes.Buffer, name string, data map[string]any) error {
	if src, ok := sdk.ThemeFile(r, "shop", strings.ReplaceAll(name, "_", "-")+".html"); ok {
		t, err := tpl.Clone()
		if err == nil {
			t, err = t.New("theme").Parse(string(src))
		}
		if err == nil {
			return t.ExecuteTemplate(buf, "theme", data)
		}
		log.Printf("shop: the theme copy of %s is not used: %v", name, err)
		buf.Reset()
	}
	return tpl.ExecuteTemplate(buf, name, data)
}

var crumbShop = sdk.Link{Name: "Shop", URL: "/shop"}

// effective is the price a customer pays (sale price when lower).
func effective(p Product) int64 {
	if p.SalePrice.Valid && p.SalePrice.Int64 < p.Price {
		return p.SalePrice.Int64
	}
	return p.Price
}

// publicList is the shop front page: every published product, with the categories, the search box and the sort order.
func (s *Shop) publicList(w http.ResponseWriter, r *http.Request) {
	list, err := s.List(r.Context(), true)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	s.showList(w, r, list, T(sdk.Locale(r), "shop.title"), "", false)
}

// publicCategory lists the published products of one category.
func (s *Shop) publicCategory(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	name, err := s.categoryName(r.Context(), slug)
	if errors.Is(err, sql.ErrNoRows) {
		shopNotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	list, err := s.query(r.Context(), true, `c.slug = ?`, slug)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	s.showList(w, r, list, name, slug, false)
}

// publicSearch lists the published products that match the text in the search box.
func (s *Shop) publicSearch(w http.ResponseWriter, r *http.Request) {
	list, err := s.Search(r.Context(), r.URL.Query().Get("q"))
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	s.showList(w, r, list, T(sdk.Locale(r), "shop.search.title"), "", true)
}

// showList writes a list of products: the heading, the category links, the search box, the sort order and the
// products. category is the slug of the category shown, if any; searching tells an empty result from an empty shop.
func (s *Shop) showList(w http.ResponseWriter, r *http.Request, list []Product, heading, category string, searching bool) {
	how := r.URL.Query().Get("sort")
	sortProducts(list, how)
	cats, err := s.Categories(r.Context())
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	cur := s.CurrencyFor(r)
	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\n", heading)
	for _, p := range list {
		fmt.Fprintf(&md, "- [%s](/shop/%s.md) — %s\n", p.Name, p.Slug, cur.Format(p.From))
	}
	// The front page opens with a hero banner and the featured products, when the shopper has not searched, filtered or sorted.
	front := !searching && category == "" && r.URL.Query().Get("q") == "" && how == "" && (r.URL.Path == "/shop" || r.URL.Path == "/shop/_front")
	var featured []Product
	for _, p := range list {
		if p.Featured && len(featured) < 4 {
			featured = append(featured, p)
		}
	}
	// The site home ("/", served from /shop/_front) keeps the site menu; the other shop pages show the shop's own navigation.
	var section []sdk.Link
	if r.URL.Path != "/shop/_front" {
		section = s.shopSection(r.Context())
	}
	view := r.URL.Query().Get("view")
	if view != "list" && view != "tree" {
		view = "card"
	}
	views := viewLinks(r, view)
	groups := groupByCategory(list, cats)
	page(w, r, http.StatusOK, "shop_list", map[string]any{"Products": list, "Cur": cur, "Heading": heading,
		"View": view, "Views": views, "Groups": groups,
		"Cats": cats, "Category": category, "Q": r.URL.Query().Get("q"), "Sort": how, "Sorts": sortOptions,
		"Searching": searching, "Hero": front, "Featured": featured, "StoreName": s.StoreSettings(r.Context()).Name,
		"SetupNotice": r.URL.Path == "/shop/_front" && sdk.CanRequest(r, sdk.CapManageShop) && s.needsSampleNotice(r.Context())}, sdk.Page{Title: heading, Description: TN(sdk.Locale(r), "shop.count.products", len(list)), Markdown: md.String(), Section: section})
}

func (s *Shop) publicProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, err := s.Get(ctx, 0, r.PathValue("slug"))
	if err != nil || p.Status != "published" {
		sdk.WritePage(w, sdk.Page{Status: http.StatusNotFound, Title: "Not found", NoIndex: true,
			Body: "<h1>" + T(sdk.Locale(r), "shop.notfound") + `</h1><p><a href="/shop">` + T(sdk.Locale(r), "shop.backtoshop") + `</a></p>`})
		return
	}
	cur := s.CurrencyFor(r)
	inStock := false
	for _, v := range p.Variants {
		inStock = inStock || !v.Stock.Valid || v.Stock.Int64 > 0
	}
	desc := p.Description
	if desc == "" {
		desc = p.Name + " — " + cur.Format(p.From)
	}
	if len([]rune(desc)) > 160 {
		desc = string([]rune(desc)[:157]) + "…"
	}
	var images []string
	for _, im := range p.Images {
		images = append(images, im.URL)
	}
	avail := "https://schema.org/OutOfStock"
	if inStock {
		avail = "https://schema.org/InStock"
	}
	ld := map[string]any{"@context": "https://schema.org", "@type": "Product", "name": p.Name, "description": p.Description,
		"sku": strconv.FormatInt(p.ID, 10),
		"offers": map[string]any{"@type": "Offer", "price": cur.Plain(p.From), "priceCurrency": cur.Code,
			"availability": avail, "url": "/shop/" + p.Slug}}
	if len(images) > 0 {
		ld["image"] = images
	}
	if p.Category != "" {
		ld["category"] = p.Category
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n\nPrice: %s\n", p.Name, cur.Format(p.From))
	if !inStock {
		md.WriteString("Availability: out of stock\n")
	}
	for _, o := range p.Options {
		fmt.Fprintf(&md, "%s: %s\n", o.Name, strings.Join(o.Values, ", "))
	}
	if p.Description != "" {
		fmt.Fprintf(&md, "\n%s\n", p.Description)
	}
	for _, u := range images {
		fmt.Fprintf(&md, "\n![%s](%s)\n", p.Name, u)
	}
	pg := sdk.Page{Title: p.Name, Description: desc, Type: "product", Markdown: md.String(), JSONLD: []any{ld}, Section: s.shopSection(r.Context()),
		Breadcrumbs: []sdk.Link{crumbShop, {Name: p.Name, URL: "/shop/" + p.Slug}}}
	if len(images) > 0 {
		pg.Image = images[0]
	}
	page(w, r, http.StatusOK, "shop_product", map[string]any{"P": p, "Cur": cur}, pg)
}

// shopSection is the navigation of the shop pages: a Home button and the product categories. It replaces the site
// menu on those pages, so the shop keeps to its own products.
func (s *Shop) shopSection(ctx context.Context) []sdk.Link {
	out := []sdk.Link{{Name: "site.home", URL: "/"}, {Name: "shop.categories.all", URL: "/shop"}, {Name: "shop.collections", URL: "/shop/collections"}}
	cats, _ := s.Categories(ctx)
	for _, c := range cats {
		out = append(out, sdk.Link{Name: fmt.Sprintf("%s (%d)", c.Name, c.Count), URL: "/shop/category/" + c.Slug})
	}
	return out
}

// viewLinks are the three product layouts as links that keep the sort order, the search and the category.
func viewLinks(r *http.Request, current string) []viewLink {
	var out []viewLink
	for _, v := range []string{"card", "list", "tree"} {
		q := r.URL.Query()
		q.Set("view", v)
		out = append(out, viewLink{Key: v, URL: r.URL.Path + "?" + q.Encode(), Current: v == current})
	}
	return out
}

type viewLink struct {
	Key, URL string
	Current  bool
}

// productGroup is one category section of the tree view.
type productGroup struct {
	Slug, Name string
	Products   []Product
}

// groupByCategory files the products under their categories, in the order the categories are listed; products
// without a category go last under "other".
func groupByCategory(list []Product, cats []Category) []productGroup {
	var out []productGroup
	index := map[string]int{}
	for _, c := range cats {
		index[c.Name] = len(out)
		out = append(out, productGroup{Slug: c.Slug, Name: c.Name})
	}
	var other []Product
	for _, p := range list {
		if i, ok := index[p.Category]; ok {
			out[i].Products = append(out[i].Products, p)
		} else {
			other = append(other, p)
		}
	}
	var kept []productGroup
	for _, g := range out {
		if len(g.Products) > 0 {
			kept = append(kept, g)
		}
	}
	if len(other) > 0 {
		kept = append(kept, productGroup{Name: "", Products: other})
	}
	return kept
}

package catalog

import (
	"bytes"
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
	"t": T,
	"opt": func(opts []Option, i int) Option {
		if i < len(opts) {
			return opts[i]
		}
		return Option{}
	},
}).ParseFS(tplFS, "templates/*.html"))

// render writes a full admin page (admin pages are not themed).
func render(w http.ResponseWriter, r *http.Request, status int, name string, data map[string]any) {
	data["L"] = sdk.Locale(r)
	data["Fmt"] = sdk.FormatOf(r)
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
	page(w, r, http.StatusOK, "shop_list", map[string]any{"Products": list, "Cur": cur, "Heading": heading,
		"Cats": cats, "Category": category, "Q": r.URL.Query().Get("q"), "Sort": how, "Sorts": sortOptions,
		"Searching": searching}, sdk.Page{Title: heading, Description: fmt.Sprintf("%d products", len(list)), Markdown: md.String()})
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
	pg := sdk.Page{Title: p.Name, Description: desc, Type: "product", Markdown: md.String(), JSONLD: []any{ld},
		Breadcrumbs: []sdk.Link{crumbShop, {Name: p.Name, URL: "/shop/" + p.Slug}}}
	if len(images) > 0 {
		pg.Image = images[0]
	}
	page(w, r, http.StatusOK, "shop_product", map[string]any{"P": p, "Cur": cur}, pg)
}

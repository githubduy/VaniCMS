package catalog

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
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
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	p.Status, p.Body = status, buf.String()
	sdk.WritePage(w, p)
}

var crumbShop = sdk.Link{Name: "Shop", URL: "/shop"}

// effective is the price a customer pays (sale price when lower).
func effective(p Product) int64 {
	if p.SalePrice.Valid && p.SalePrice.Int64 < p.Price {
		return p.SalePrice.Int64
	}
	return p.Price
}

func (s *Shop) publicList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.List(ctx, true)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	cur := s.CurrencyFor(r)
	var md strings.Builder
	md.WriteString("# Shop\n\n")
	for _, p := range list {
		fmt.Fprintf(&md, "- [%s](/shop/%s.md) — %s\n", p.Name, p.Slug, cur.Format(p.From))
	}
	page(w, r, http.StatusOK, "shop_list", map[string]any{"Products": list, "Cur": cur}, sdk.Page{
		Title: "shop.title", Description: fmt.Sprintf("%d products", len(list)), Markdown: md.String()})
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

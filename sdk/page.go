package sdk

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// PageContentType marks a plugin response the core must wrap in the active theme.
const PageContentType = "application/vnd.vani.page+json"

// HeaderWant is set by the core to "markdown" when the visitor asked for the .md version of a page.
const HeaderWant = "X-Vani-Want"

// Page is a public page a plugin hands to the core. The core adds the theme layout, navigation,
// <title>, meta description, canonical link, Open Graph tags and JSON-LD, or returns Markdown.
type Page struct {
	Status      int    `json:"status,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"` // plain text, ≤ 160 chars recommended
	Image       string `json:"image,omitempty"`       // site-relative URL of the share image
	Type        string `json:"type,omitempty"`        // Open Graph type: website, product, article
	NoIndex     bool   `json:"noindex,omitempty"`     // cart, checkout, order pages
	Body        string `json:"body"`                  // trusted HTML fragment rendered by the plugin
	Markdown    string `json:"markdown,omitempty"`    // the same content for AI readers
	JSONLD      []any  `json:"jsonld,omitempty"`      // schema.org objects
	Breadcrumbs []Link `json:"breadcrumbs,omitempty"`
	// Section is the navigation of the part of the site the page belongs to, such as a Home button and a shop's
	// categories. When set, the site header shows it instead of the site menu.
	Section []Link `json:"section,omitempty"`
}

// WritePage sends p to the core for theming.
func WritePage(w http.ResponseWriter, p Page) {
	if p.Status == 0 {
		p.Status = http.StatusOK
	}
	w.Header().Set("Content-Type", PageContentType)
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// WantsMarkdown reports whether the visitor requested the Markdown version.
func WantsMarkdown(r *http.Request) bool { return r.Header.Get(HeaderWant) == "markdown" }

// Entry is one public URL for sitemap.xml, llms.txt and feed.json.
type Entry struct {
	URL     string    `json:"url"` // site-relative, e.g. /shop/t-shirt
	Title   string    `json:"title"`
	Summary string    `json:"summary,omitempty"`
	Section string    `json:"section,omitempty"` // heading in llms.txt, e.g. "Products"
	Updated time.Time `json:"updated"`
	Feed    bool      `json:"feed,omitempty"` // include in feed.json
}

// Index registers the function listing the plugin's public URLs (served on /_vani/index).
func (p *Plugin) Index(fn func(context.Context) ([]Entry, error)) {
	p.manifest.HasIndex = true
	p.index = fn
}

// Nav adds a link to the public site navigation.
func (p *Plugin) Nav(name, url string) {
	p.manifest.Nav = append(p.manifest.Nav, Link{Name: name, URL: url})
}

// Home makes the given plugin path the site home page when this plugin's variant is chosen.
func (p *Plugin) Home(path string) { p.manifest.Home = path }

// Script adds a script the core loads on every public page, e.g. "/ho-tro/widget.js". The path must be served by the
// plugin itself (Handle), and it is loaded with defer.
func (p *Plugin) Script(path string) {
	p.manifest.Scripts = append(p.manifest.Scripts, path)
}

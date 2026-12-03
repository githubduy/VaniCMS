package theme

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"strings"
	"time"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/httpx"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// Render turns a page into a themed HTML document, or into Markdown when the visitor asked for .md.
// It returns status, content type and body so it can also rewrite proxied plugin responses.
func (e *Engine) Render(r *http.Request, p sdk.Page) (int, string, []byte) {
	if p.Status == 0 {
		p.Status = http.StatusOK
	}
	if sdk.WantsMarkdown(r) {
		if p.Markdown == "" || p.NoIndex {
			return http.StatusNotFound, "text/plain; charset=utf-8", []byte("No Markdown version of this page.\n")
		}
		return p.Status, "text/markdown; charset=utf-8", []byte(p.Markdown)
	}
	ctx := r.Context()
	get := func(k string) string { return settings.Get(ctx, e.DB, "core", k, "") }
	lang := web.Locale(r)
	id := e.Active(r)
	info, _ := e.Info(id)
	site := get("site_name")
	if site == "" {
		site = "VaniCMS"
	}
	base := httpx.BaseURL(r, get)
	accent := get("accent")
	if !colourRe.MatchString(accent) {
		accent = info.Accent
	}
	if !colourRe.MatchString(accent) { // theme.json comes from a theme folder; only a hex colour may reach the CSS
		accent = "#2563eb"
	}
	font := Fonts[get("font")]
	if font == "" {
		font = Fonts[info.Font]
	}
	if font == "" {
		font = Fonts["system"]
	}
	title := i18n.T(lang, p.Title) // a page title may be a key (plugins send keys); other titles pass through
	full := title + " – " + site
	if r.URL.Path == "/" || title == "" {
		full, title = site, site
	}
	image := p.Image
	if image != "" && strings.HasPrefix(image, "/") {
		image = base + image
	}
	logo := get("logo")
	var plugScripts []string
	if e.Scripts != nil {
		plugScripts = e.Scripts()
	}

	ld := []any{
		map[string]any{"@context": "https://schema.org", "@type": "WebSite", "name": site, "url": base + "/"},
		map[string]any{"@context": "https://schema.org", "@type": "Organization", "name": site, "url": base + "/", "logo": absolute(base, logo)},
	}
	if len(p.Breadcrumbs) > 0 {
		items := []any{}
		for i, b := range p.Breadcrumbs {
			items = append(items, map[string]any{"@type": "ListItem", "position": i + 1, "name": b.Name, "item": absolute(base, b.URL)})
		}
		ld = append(ld, map[string]any{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": items})
	}
	ld = append(ld, p.JSONLD...)
	var scripts []template.JS
	for _, obj := range ld {
		b, _ := json.Marshal(obj)                 // escapes <, > and & so it cannot close the script tag
		scripts = append(scripts, template.JS(b)) // #nosec G203 -- json.Marshal output escapes <, > and &
	}
	ogType := p.Type
	if ogType == "" {
		ogType = "website"
	}
	nav := []sdk.Link{{Name: "site.home", URL: "/"}}
	if e.Nav != nil {
		nav = append(nav, e.Nav()...)
	}
	var header, footer []MenuNode
	if e.Menu != nil {
		header, footer = e.Menu(ctx, "header"), e.Menu(ctx, "footer")
	}
	var buf bytes.Buffer
	err := web.T.ExecuteTemplate(&buf, "site.html", map[string]any{
		"L": lang, "Title": title, "FullTitle": full, "Description": p.Description, "NoIndex": p.NoIndex,
		"Canonical": base + r.URL.Path, "OGType": ogType, "SiteName": site, "Image": image, "Theme": id,
		"Accent": template.CSS(accent) /* #nosec G203 -- hex colour checked by colourRe */, "Font": template.CSS(font) /* #nosec G203 -- value of the fixed Fonts map */, "JSONLD": scripts, "Logo": logo,
		"Nav": nav, "Header": header, "Footer": footer, "Path": web.PagePath(r), "Breadcrumbs": p.Breadcrumbs, "Section": p.Section, "Body": template.HTML(p.Body) /* #nosec G203 -- page body is HTML built by core renderers and plugins, escaped upstream */, "Scripts": plugScripts, "Year": time.Now().Year(),
	})
	if err != nil {
		return http.StatusInternalServerError, "text/plain; charset=utf-8", []byte("template error\n")
	}
	return p.Status, "text/html; charset=utf-8", buf.Bytes()
}

// Write renders p straight to w (for core pages).
func (e *Engine) Write(w http.ResponseWriter, r *http.Request, p sdk.Page) {
	status, ct, body := e.Render(r, p)
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func absolute(base, u string) string {
	if u == "" || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	return base + u
}

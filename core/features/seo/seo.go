// Package seo serves robots.txt, sitemap.xml, llms.txt and feed.json from the public URLs
// that the core and the plugins announce (plugins through /_vani/index).
package seo

import (
	"context"
	"database/sql"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/shared/httpx"
	"github.com/vanicms/vanicms/sdk"
)

// AIBots are the crawlers blocked when the owner switches AI crawling off.
var AIBots = []string{"GPTBot", "ChatGPT-User", "OAI-SearchBot", "ClaudeBot", "Claude-User", "anthropic-ai",
	"PerplexityBot", "Google-Extended", "CCBot", "Bytespider", "Applebot-Extended", "meta-externalagent"}

// Service builds the indexes.
type Service struct {
	DB      *sql.DB
	Entries func(context.Context) []sdk.Entry // from plugins
}

// Register adds the routes.
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("GET /robots.txt", s.robots)
	m.HandleFunc("GET /sitemap.xml", s.sitemap)
	m.HandleFunc("GET /llms.txt", s.llms)
	m.HandleFunc("GET /feed.json", s.feed)
}

func (s *Service) get(r *http.Request, k string) string {
	return settings.Get(r.Context(), s.DB, "core", k, "")
}

func (s *Service) entries(r *http.Request) []sdk.Entry {
	out := []sdk.Entry{{URL: "/", Title: s.siteName(r), Summary: s.get(r, "site_description")}}
	if s.Entries != nil {
		out = append(out, s.Entries(r.Context())...)
	}
	return out
}

func (s *Service) siteName(r *http.Request) string {
	if n := s.get(r, "site_name"); n != "" {
		return n
	}
	return "VaniCMS"
}

func (s *Service) robots(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	if s.get(r, "published") != "1" { // not published yet: nothing may be indexed
		b.WriteString("User-agent: *\nDisallow: /\n\n")
	} else {
		b.WriteString("User-agent: *\nDisallow: /admin\nDisallow: /setup\nDisallow: /login\nAllow: /\n\n")
	}
	if s.get(r, "ai_bots") == "block" {
		for _, bot := range AIBots {
			fmt.Fprintf(&b, "User-agent: %s\nDisallow: /\n\n", bot)
		}
	}
	fmt.Fprintf(&b, "Sitemap: %s/sitemap.xml\n", httpx.BaseURL(r, func(k string) string { return s.get(r, k) }))
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Service) sitemap(w http.ResponseWriter, r *http.Request) {
	base := httpx.BaseURL(r, func(k string) string { return s.get(r, k) })
	type u struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod,omitempty"`
	}
	set := struct {
		XMLName xml.Name `xml:"urlset"`
		NS      string   `xml:"xmlns,attr"`
		URLs    []u      `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9"}
	for _, e := range s.entries(r) {
		item := u{Loc: base + e.URL}
		if !e.Updated.IsZero() {
			item.LastMod = e.Updated.UTC().Format("2006-01-02")
		}
		set.URLs = append(set.URLs, item)
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(set)
}

// llms follows llmstxt.org: title, summary, then sections of Markdown links (to the .md versions).
func (s *Service) llms(w http.ResponseWriter, r *http.Request) {
	base := httpx.BaseURL(r, func(k string) string { return s.get(r, k) })
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", s.siteName(r))
	if d := s.get(r, "site_description"); d != "" {
		fmt.Fprintf(&b, "> %s\n\n", oneLine(d))
	}
	b.WriteString("Every page below is also available as Markdown by adding .md to its URL.\n")
	sections := map[string][]sdk.Entry{}
	var names []string
	for _, e := range s.entries(r) {
		if e.URL == "/" {
			continue
		}
		sec := e.Section
		if sec == "" {
			sec = "Pages"
		}
		if _, ok := sections[sec]; !ok {
			names = append(names, sec)
		}
		sections[sec] = append(sections[sec], e)
	}
	sort.Strings(names)
	for _, sec := range names {
		fmt.Fprintf(&b, "\n## %s\n\n", sec)
		for _, e := range sections[sec] {
			fmt.Fprintf(&b, "- [%s](%s%s.md)", mdText(e.Title), base, e.URL)
			if e.Summary != "" {
				fmt.Fprintf(&b, ": %s", oneLine(e.Summary))
			}
			b.WriteString("\n")
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func (s *Service) feed(w http.ResponseWriter, r *http.Request) {
	base := httpx.BaseURL(r, func(k string) string { return s.get(r, k) })
	type item struct {
		ID          string `json:"id"`
		URL         string `json:"url"`
		Title       string `json:"title"`
		ContentText string `json:"content_text"`
		Modified    string `json:"date_modified,omitempty"`
	}
	items := []item{}
	for _, e := range s.entries(r) {
		if !e.Feed {
			continue
		}
		it := item{ID: base + e.URL, URL: base + e.URL, Title: e.Title, ContentText: e.Summary}
		if !e.Updated.IsZero() {
			it.Modified = e.Updated.UTC().Format(time.RFC3339)
		}
		items = append(items, it)
	}
	w.Header().Set("Content-Type", "application/feed+json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"version": "https://jsonfeed.org/version/1.1", "title": s.siteName(r), "home_page_url": base + "/",
		"feed_url": base + "/feed.json", "description": s.get(r, "site_description"), "items": items,
	})
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func mdText(s string) string { return strings.NewReplacer("[", "(", "]", ")").Replace(oneLine(s)) }

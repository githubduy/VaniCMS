// Package support is the Customer Care module: a contact form, a web chat with the shop's staff, and the policy pages
// (returns, shipping, privacy, terms). It is independent of the shop: any site can use its pages and inbox.
//
// The visitor's chat is identified by a secret cookie, not by an account. Staff answer in the admin inbox, and the
// visitor's chat page asks for new lines every few seconds.
package support

import (
	"bytes"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

//go:embed templates/*.html
var tplFS embed.FS

var tpl = template.Must(template.New("").Funcs(template.FuncMap{
	"t":          T,
	"paragraphs": paragraphs,
}).ParseFS(tplFS, "templates/*.html"))

// Service is the customer care module.
type Service struct {
	DB *sql.DB
}

// Register adds the public pages, the chat, the admin inbox and the migrations.
func (s *Service) Register(p *sdk.Plugin) {
	for name, text := range Migrations {
		p.Migration(name, text)
	}
	p.Translations(Strings)
	p.Nav("support.nav.contact", "/ho-tro/lien-he")
	p.AdminLinkFor(sdk.CapManageOrders, "support.admin.inbox", "/admin/support")
	p.AdminLinkFor(sdk.CapEditContent, "support.admin.policies", "/admin/support/policies")
	p.Handle("GET /ho-tro/lien-he", s.contactPage)
	p.Handle("POST /ho-tro/lien-he", s.contactSubmit)
	p.Script(widgetPath)
	p.Handle("GET "+widgetPath, s.widget)
	p.Handle("GET /ho-tro/chat", s.chatPage)
	p.Handle("GET /ho-tro/chat/messages", s.chatMessages)
	p.Handle("POST /ho-tro/chat/send", s.chatSend)
	p.Handle("GET /ho-tro/chinh-sach/{slug}", s.policyPage)
	p.Handle("GET /admin/support", s.admin(sdk.CapManageOrders, s.inbox))
	p.Handle("POST /admin/support/messages/{id}/close", s.admin(sdk.CapManageOrders, s.closeMessage))
	p.Handle("GET /admin/support/chats/{id}", s.admin(sdk.CapManageOrders, s.chatThread))
	p.Handle("POST /admin/support/chats/{id}/reply", s.admin(sdk.CapManageOrders, s.chatReply))
	p.Handle("POST /admin/support/chats/{id}/close", s.admin(sdk.CapManageOrders, s.closeChat))
	p.Handle("GET /admin/support/policies", s.admin(sdk.CapEditContent, s.policies))
	p.Handle("GET /admin/support/policies/{slug}", s.admin(sdk.CapEditContent, s.policyForm))
	p.Handle("POST /admin/support/policies/{slug}", s.admin(sdk.CapEditContent, s.policySave))
}

// admin checks the capability a page needs. The core checks it as well, before the request reaches the module.
func (s *Service) admin(capability string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sdk.CanRequest(r, capability) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

// paragraphs splits plain text into paragraphs at blank lines.
func paragraphs(text string) []string {
	var out []string
	for _, p := range strings.Split(text, "\n\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// fragment renders a named template of the public or admin templates into a string.
func fragment(name string, data map[string]any) (string, error) {
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// renderAdmin writes a full admin page (admin pages are not themed).
func renderAdmin(w http.ResponseWriter, status int, name string, data map[string]any) {
	var buf bytes.Buffer
	if err := tpl.ExecuteTemplate(&buf, name, data); err != nil {
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// writeJSON answers with a JSON body that browsers must not cache.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func randomToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

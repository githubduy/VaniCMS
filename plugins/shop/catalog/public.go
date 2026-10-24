package catalog

import (
	"embed"
	"html/template"
	"net/http"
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
	"opt": func(opts []Option, i int) Option {
		if i < len(opts) {
			return opts[i]
		}
		return Option{}
	},
}).ParseFS(tplFS, "templates/*.html"))

func render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = tpl.ExecuteTemplate(w, name, data)
}

func (s *Shop) publicList(w http.ResponseWriter, r *http.Request) {
	list, err := s.List(r.Context(), true)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	render(w, http.StatusOK, "shop_list", map[string]any{"Title": "Shop", "Products": list, "Cur": s.Currency(r.Context())})
}

func (s *Shop) publicProduct(w http.ResponseWriter, r *http.Request) {
	p, err := s.Get(r.Context(), 0, r.PathValue("slug"))
	if err != nil || p.Status != "published" {
		http.Error(w, "Product not found", http.StatusNotFound)
		return
	}
	render(w, http.StatusOK, "shop_product", map[string]any{"Title": p.Name, "P": p, "Cur": s.Currency(r.Context())})
}

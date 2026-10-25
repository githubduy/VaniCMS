// Command companion is a sample plugin for the godog tests of plugin dependencies and theme copies. It needs the hook
// plugin, and its page shows a card that a theme may replace with plugins/companion/card.html.
package main

import (
	_ "embed"
	"html/template"
	"log"
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

//go:embed card.html
var cardHTML string

func main() {
	p := sdk.New(sdk.Manifest{ID: "companion", Name: "Companion", Version: "1.0.0"})
	p.Requires("hooktest")
	p.Handle("GET /companion", func(w http.ResponseWriter, r *http.Request) {
		src, ok := sdk.ThemeFile(r, "companion", "card.html")
		if !ok {
			src = []byte(cardHTML)
		}
		t, err := template.New("card").Parse(string(src))
		if err != nil {
			http.Error(w, "the theme's card does not parse", http.StatusInternalServerError)
			return
		}
		var b strings.Builder
		if err := t.Execute(&b, map[string]string{"Title": "Companion"}); err != nil {
			http.Error(w, "the card does not render", http.StatusInternalServerError)
			return
		}
		sdk.WritePage(w, sdk.Page{Title: "Companion", Body: b.String()})
	})
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

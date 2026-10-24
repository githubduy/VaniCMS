// Command vani-shop is the Web Shop plugin (separate process). M1: registers the variant and a placeholder shop page.
package main

import (
	"flag"
	"html/template"
	"log"
	"net/http"
	"os"

	"github.com/vanicms/vanicms/sdk"
)

var version = "dev"

var shopTpl = template.Must(template.New("shop").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Shop</title></head><body><main><h1>Shop</h1><p>Products arrive in M2. Served by vani-shop {{.}}.</p></main></body></html>`))

func main() {
	manifest := flag.Bool("manifest", false, "print the plugin manifest and exit")
	flag.Parse()

	p := sdk.New(sdk.Manifest{ID: "shop", Version: version, Name: "Web Shop", SiteVariant: "webshop"})
	p.Handle("GET /shop", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = shopTpl.Execute(w, version)
	})

	if *manifest {
		if err := sdk.WriteManifest(os.Stdout, p.Manifest()); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

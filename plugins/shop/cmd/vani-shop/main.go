// Command vani-shop is the Web Shop plugin (separate process): catalog, variants, shop pages.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/vanicms/vanicms/plugins/shop/catalog"
	"github.com/vanicms/vanicms/sdk"
)

var version = "dev"

func main() {
	manifest := flag.Bool("manifest", false, "print the plugin manifest and exit")
	flag.Parse()

	p := sdk.New(sdk.Manifest{ID: "shop", Version: version, Name: "Web Shop", SiteVariant: "webshop"})
	shop := &catalog.Shop{}
	shop.Register(p)

	if *manifest {
		if err := sdk.WriteManifest(os.Stdout, p.Manifest()); err != nil {
			log.Fatal(err)
		}
		return
	}
	db, err := sdk.OpenDB()
	if err != nil {
		log.Fatal(err)
	}
	shop.DB = db
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

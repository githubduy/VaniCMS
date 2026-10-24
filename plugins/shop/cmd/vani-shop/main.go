// Command vani-shop is the Web Shop plugin. M0: prints its manifest; serving lands in M1.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/vanicms/vanicms/sdk"
)

var version = "dev"

func main() {
	manifest := flag.Bool("manifest", false, "print the plugin manifest and exit")
	flag.Parse()
	if *manifest {
		if err := sdk.WriteManifest(os.Stdout, sdk.Manifest{
			ID: "shop", Version: version, Name: "Web Shop", SiteVariant: "webshop",
		}); err != nil {
			log.Fatal(err)
		}
		return
	}
	log.Fatal("vani-shop is started by vanicms; run with --manifest to inspect it")
}

// Command vani-support is the Customer Care plugin (separate process): contact form, web chat and policy pages.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/vanicms/vanicms/plugins/support/support"
	"github.com/vanicms/vanicms/sdk"
)

var version = "dev"

func main() {
	manifest := flag.Bool("manifest", false, "print the plugin manifest and exit")
	flag.Parse()

	p := sdk.New(sdk.Manifest{ID: "support", Version: version, Name: "Customer care"})
	svc := &support.Service{}
	svc.Register(p)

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
	svc.DB = db
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

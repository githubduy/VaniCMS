// Command vani-webhooks is the Webhooks plugin (separate process): it sends the shop's events to the owner's addresses,
// signed and retried.
package main

import (
	"context"
	"flag"
	"log"
	"os"

	"github.com/vanicms/vanicms/plugins/webhooks/webhooks"
	"github.com/vanicms/vanicms/sdk"
)

var version = "dev"

func main() {
	manifest := flag.Bool("manifest", false, "print the plugin manifest and exit")
	flag.Parse()

	p := sdk.New(sdk.Manifest{ID: "webhooks", Version: version, Name: "Webhooks"})
	svc := &webhooks.Service{}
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
	key, err := webhooks.LoadKey()
	if err != nil {
		log.Fatal(err)
	}
	svc.Key = key
	// The worker runs beside the plugin's server; a slow address never delays a hook or a page.
	go svc.Work(context.Background())
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

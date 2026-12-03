// Command vani-payments is the Payments plugin (separate process): card and PayPal payments for any module.
package main

import (
	"context"
	"flag"
	"log"
	"os"

	"github.com/vanicms/vanicms/plugins/payments/pay"
	"github.com/vanicms/vanicms/sdk"
)

var version = "dev"

func main() {
	manifest := flag.Bool("manifest", false, "print the plugin manifest and exit")
	flag.Parse()

	p := sdk.New(sdk.Manifest{ID: "payments", Version: version, Name: "Payments"})
	svc := &pay.Service{}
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
	key, err := pay.LoadKey()
	if err != nil {
		log.Fatal(err)
	}
	svc.Key = key
	// Publish what can be paid before serving, so the modules that read it see the current keys after a restart.
	if err := svc.Publish(context.Background()); err != nil {
		log.Fatal(err)
	}
	if err := p.Run(); err != nil {
		log.Fatal(err)
	}
}

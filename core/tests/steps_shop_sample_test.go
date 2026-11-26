package tests

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/cucumber/godog"
)

// samplePhotos are the industrial sample's product codes and their bundled photo files, as the shop names them.
var samplePhotos = [][2]string{
	{"HB-M8-A2", "hex-bolt.jpg"}, {"NUT-M8-A2", "hex-nut.jpg"}, {"BRG-6204-2RS", "ball-bearing.jpg"},
	{"CYL-25-100", "pneumatic-cylinder.jpg"}, {"PF-8-M5", "push-in-fitting.jpg"}, {"TB-2.5-GY", "terminal-block.jpg"},
	{"GRS-NLGI2-400", "grease.jpg"}, {"TW-12-100", "torque-wrench.jpg"}, {"BRK-6061-CNC", "machined-bracket.jpg"},
}

// ownerLoadsSampleWithPhotos does what the admin page does: uploads each bundled photo to the media library, then loads
// the industrial pack with the media ids the library returned.
func (w *world) ownerLoadsSampleWithPhotos() error {
	form := url.Values{"pack": {"industrial"}}
	for _, p := range samplePhotos {
		if err := w.do(w.client, "GET", "/admin/shop/sample/"+p[1], nil); err != nil {
			return err
		}
		if err := w.status(http.StatusOK); err != nil {
			return err
		}
		if err := w.uploadBytes(w.client, p[1], []byte(w.body)); err != nil {
			return err
		}
		if err := w.status(http.StatusOK); err != nil {
			return err
		}
		id := w.media[len(w.media)-1].ID
		form.Add("photo", fmt.Sprintf("%s:%d", p[0], id))
	}
	if err := w.do(w.client, "POST", "/admin/shop/products/sample", form); err != nil {
		return err
	}
	return w.redirectedTo("/admin/shop/products?sample=ok")
}

func registerShopSample(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner loads the industrial sample with its photos$`, w.ownerLoadsSampleWithPhotos)
}

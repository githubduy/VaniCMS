package tests

import (
	"strconv"

	"github.com/cucumber/godog"
)

// ownerSetsFavicon chooses a photo of the library as the site icon, through the appearance form.
func (w *world) ownerSetsFavicon(name string) error {
	id, err := w.photoID(name)
	if err != nil {
		return err
	}
	if err := w.appearance(map[string]string{"favicon_media": strconv.FormatInt(id, 10)}); err != nil {
		return err
	}
	return w.redirectedTo("/admin/appearance?saved=1")
}

// ownerRemovesFavicon goes back to the built-in icon. The clear box is only for this save, so it is taken out of the
// values the later saves send.
func (w *world) ownerRemovesFavicon() error {
	if err := w.appearance(map[string]string{"favicon_clear": "1", "favicon_media": ""}); err != nil {
		return err
	}
	delete(w.look, "favicon_clear")
	return w.redirectedTo("/admin/appearance?saved=1")
}

func registerFavicon(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner sets the site icon to the photo "([^"]*)"$`, w.ownerSetsFavicon)
	sc.Step(`^the owner removes the site icon$`, w.ownerRemovesFavicon)
}

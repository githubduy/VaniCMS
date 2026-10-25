package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"
	"github.com/gen2brain/webp"

	"github.com/vanicms/vanicms/core/shared/config"
)

// pngBytes makes a plain PNG of the size given, for the fetch steps.
func pngBytes(w, h int) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

// uploadSized uploads a JPEG photo of the size given under a file name.
func (w *world) uploadSized(width, height int, name string) error {
	return w.uploadBytes(w.client, name, photo(width, height, 85))
}

// redirectedToMade checks that an edit went through and the library opens the new photo.
func (w *world) redirectedToMade() error {
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if loc := w.last.Header.Get("Location"); !strings.HasPrefix(loc, "/admin/media?made=") {
		return fmt.Errorf("redirected to %q, want the library with the new photo", loc)
	}
	return nil
}

// turnPhoto turns a photo a quarter turn in the given direction, as the edit page does.
func (w *world) turnPhoto(name, dir string) error {
	id, err := w.photoID(name)
	if err != nil {
		return err
	}
	if err := w.post(w.client, fmt.Sprintf("/admin/media/%d/edit", id), url.Values{"op": {"rotate-" + dir}}); err != nil {
		return err
	}
	return w.redirectedToMade()
}

// cropPhoto crops a photo to a fixed shape, as the edit page does.
func (w *world) cropPhoto(name, ratio string) error {
	id, err := w.photoID(name)
	if err != nil {
		return err
	}
	if err := w.post(w.client, fmt.Sprintf("/admin/media/%d/edit", id), url.Values{"op": {"crop"}, "ratio": {ratio}}); err != nil {
		return err
	}
	return w.redirectedToMade()
}

// photoSize checks the size of the first photo with this name.
func (w *world) photoSize(name string, width, height int) error {
	var gotW, gotH int
	if err := w.app.DB.QueryRow(`SELECT width, height FROM media WHERE name = ? ORDER BY id LIMIT 1`, name).Scan(&gotW, &gotH); err != nil {
		return fmt.Errorf("no photo named %q: %w", name, err)
	}
	if gotW != width || gotH != height {
		return fmt.Errorf("photo %q is %d by %d pixels, want %d by %d", name, gotW, gotH, width, height)
	}
	return nil
}

// newestPhotoSize checks the size of the photo added last.
func (w *world) newestPhotoSize(width, height int) error {
	var gotW, gotH int
	if err := w.app.DB.QueryRow(`SELECT width, height FROM media ORDER BY id DESC LIMIT 1`).Scan(&gotW, &gotH); err != nil {
		return err
	}
	if gotW != width || gotH != height {
		return fmt.Errorf("the new photo is %d by %d pixels, want %d by %d", gotW, gotH, width, height)
	}
	return nil
}

// webpCopy checks that the photo has a main WebP copy that decodes.
func (w *world) webpCopy(name string) error {
	var variants string
	if err := w.app.DB.QueryRow(`SELECT variants FROM media WHERE name = ? ORDER BY id LIMIT 1`, name).Scan(&variants); err != nil {
		return fmt.Errorf("no photo named %q: %w", name, err)
	}
	var v map[string]string
	if err := json.Unmarshal([]byte(variants), &v); err != nil || v["0.webp"] == "" {
		return fmt.Errorf("photo %q has no WebP copy: %s", name, variants)
	}
	data, err := os.ReadFile(filepath.Join(w.dir, filepath.FromSlash(v["0.webp"])))
	if err != nil {
		return err
	}
	img, err := webp.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("the WebP copy does not decode: %w", err)
	}
	if img.Bounds().Empty() {
		return fmt.Errorf("the WebP copy is empty")
	}
	return nil
}

// allowLocalFetch writes config.json with the owner's setting that allows photos from private networks. It must run
// before VaniCMS starts, because the setting is read at start.
func (w *world) allowLocalFetch() error {
	cfg, err := config.Load(w.dir)
	if err != nil {
		return err
	}
	cfg.AllowLocalFetch = true
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(w.dir, "config.json"), b, 0o600)
}

// serveWeb starts a web server on the loopback address, which serves a PNG, a text file and nothing else.
func (w *world) serveWeb() error {
	if w.webSrv != nil {
		return nil
	}
	w.webSrv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/photo.png":
			rw.Header().Set("Content-Type", "image/png")
			_, _ = rw.Write(pngBytes(40, 30))
		case "/text":
			rw.Header().Set("Content-Type", "text/plain")
			_, _ = rw.Write([]byte("hello, I am not a picture"))
		default:
			http.NotFound(rw, r)
		}
	}))
	return nil
}

// ownerAddsFromWeb sends the fetch form with an address on the test web server.
func (w *world) ownerAddsFromWeb(path string) error {
	if err := w.serveWeb(); err != nil {
		return err
	}
	return w.post(w.client, "/admin/media/fetch", url.Values{"url": {w.webSrv.URL + path}})
}

// ownerAddsAddress sends the fetch form with the address as typed.
func (w *world) ownerAddsAddress(raw string) error {
	return w.post(w.client, "/admin/media/fetch", url.Values{"url": {raw}})
}

// libraryRefuses checks that the fetch was refused with the message key.
func (w *world) libraryRefuses(key string) error {
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if want, loc := "/admin/media?error="+key, w.last.Header.Get("Location"); loc != want {
		return fmt.Errorf("redirected to %q, want %q", loc, want)
	}
	return nil
}

// libraryAdds checks that the fetch went through and the library opens the new photo.
func (w *world) libraryAdds() error {
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if loc := w.last.Header.Get("Location"); !strings.HasPrefix(loc, "/admin/media?fetched=") {
		return fmt.Errorf("redirected to %q, want the library with the new photo", loc)
	}
	return nil
}

// libraryHolds adds photos straight to the table, so the library has pages to scroll through. The files are not
// needed to list them.
func (w *world) libraryHolds(n int) error {
	for i := 0; i < n; i++ {
		_, err := w.app.DB.Exec(`INSERT INTO media (path, sha256, width, height, bytes, variants, name, alt) VALUES (?, ?, 10, 10, 1, ?, ?, '')`,
			fmt.Sprintf("uploads/fake/%d.jpg", i), fmt.Sprintf("fake-%d-%d", n, i),
			fmt.Sprintf(`{"0":"uploads/fake/%d.jpg"}`, i), fmt.Sprintf("fake-%d.jpg", i))
		if err != nil {
			return err
		}
	}
	return nil
}

// responseHeaderEmpty checks that a response header is empty or missing.
func (w *world) responseHeaderEmpty(name string) error {
	if v := w.last.Header.Get(name); v != "" {
		return fmt.Errorf("header %s is %q, want it empty", name, v)
	}
	return nil
}

func registerMediaTools(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner uploads a (\d+)x(\d+) photo named "([^"]*)"$`, w.uploadSized)
	sc.Step(`^the owner turns the photo "([^"]*)" (left|right)$`, w.turnPhoto)
	sc.Step(`^the owner crops the photo "([^"]*)" to "([^"]*)"$`, w.cropPhoto)
	sc.Step(`^the new photo is (\d+) by (\d+) pixels$`, w.newestPhotoSize)
	sc.Step(`^the photo "([^"]*)" is (\d+) by (\d+) pixels$`, w.photoSize)
	sc.Step(`^the photo "([^"]*)" has a WebP copy$`, w.webpCopy)
	sc.Step(`^the owner allows photos from the local network$`, w.allowLocalFetch)
	sc.Step(`^the test web server serves photos$`, w.serveWeb)
	sc.Step(`^the owner adds the photo at "([^"]*)" from the web$`, w.ownerAddsFromWeb)
	sc.Step(`^the owner adds the address "([^"]*)"$`, w.ownerAddsAddress)
	sc.Step(`^the library refuses the address with "([^"]*)"$`, w.libraryRefuses)
	sc.Step(`^the library adds the photo$`, w.libraryAdds)
	sc.Step(`^the library holds (\d+) photos$`, w.libraryHolds)
	sc.Step(`^the response header "([^"]*)" is empty$`, w.responseHeaderEmpty)
}

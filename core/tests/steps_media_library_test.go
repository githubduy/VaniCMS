package tests

import (
	"archive/zip"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/vanicms/vanicms/core/features/media"
)

// photoSeq makes each test photo different: the library keeps one copy of identical bytes.
var photoSeq int

// uploadNamed uploads a test photo under the given file name.
func (w *world) uploadNamed(name string) error {
	photoSeq++
	return w.uploadBytes(w.client, name, photo(800, 600, 50+photoSeq%40))
}

// photoID finds a photo by its file name, in the library or in the trash.
func (w *world) photoID(name string) (int64, error) {
	var id int64
	if err := w.app.DB.QueryRow(`SELECT id FROM media WHERE name = ?`, name).Scan(&id); err != nil {
		return 0, fmt.Errorf("no photo named %q: %w", name, err)
	}
	return id, nil
}

// ownerSetsAlt saves the alt text of a photo from the library form.
func (w *world) ownerSetsAlt(name, alt string) error {
	id, err := w.photoID(name)
	if err != nil {
		return err
	}
	if err := w.post(w.client, fmt.Sprintf("/admin/media/%d/alt", id), url.Values{"alt": {alt}}); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

// ownerMovesFocal saves the focal point of a photo, in percent.
func (w *world) ownerMovesFocal(name string, x, y int) error {
	id, err := w.photoID(name)
	if err != nil {
		return err
	}
	form := url.Values{"x": {strconv.Itoa(x)}, "y": {strconv.Itoa(y)}}
	if err := w.post(w.client, fmt.Sprintf("/admin/media/%d/focal", id), form); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

// ownerTrashes moves a photo to the trash, as the delete button does. The caller checks where the page goes next.
func (w *world) ownerTrashes(name string) error {
	id, err := w.photoID(name)
	if err != nil {
		return err
	}
	return w.post(w.client, fmt.Sprintf("/admin/media/%d/delete", id), url.Values{})
}

// ownerRestores takes a photo out of the trash.
func (w *world) ownerRestores(name string) error {
	id, err := w.photoID(name)
	if err != nil {
		return err
	}
	return w.post(w.client, fmt.Sprintf("/admin/media/%d/restore", id), url.Values{})
}

// selectedIDs turns photo names into the ids a bulk form sends.
func (w *world) selectedIDs(form url.Values, names ...string) (url.Values, error) {
	for _, name := range names {
		id, err := w.photoID(name)
		if err != nil {
			return nil, err
		}
		form.Add("ids", strconv.FormatInt(id, 10))
	}
	return form, nil
}

// ownerTrashesAtOnce selects two photos and moves them to the trash with the bulk action.
func (w *world) ownerTrashesAtOnce(a, b string) error {
	form, err := w.selectedIDs(url.Values{"action": {"delete"}}, a, b)
	if err != nil {
		return err
	}
	return w.post(w.client, "/admin/media/bulk", form)
}

// ownerDownloadsZip selects photos and asks for them as one zip archive.
func (w *world) ownerDownloadsZip(a, b string) error {
	form, err := w.selectedIDs(url.Values{"action": {"download"}}, a, b)
	if err != nil {
		return err
	}
	if err := w.post(w.client, "/admin/media/bulk", form); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if ct := w.last.Header.Get("Content-Type"); ct != "application/zip" {
		return fmt.Errorf("content type %q, want application/zip", ct)
	}
	return nil
}

// zipHasPhotos reads the body of the last response as a zip archive and counts its files.
func (w *world) zipHasPhotos(n int) error {
	zr, err := zip.NewReader(strings.NewReader(w.body), int64(len(w.body)))
	if err != nil {
		return fmt.Errorf("not a zip archive: %w", err)
	}
	if len(zr.File) != n {
		return fmt.Errorf("the zip has %d photos, want %d", len(zr.File), n)
	}
	return nil
}

// photoTrashedDaysAgo sets when a photo went to the trash, as if that was some days ago.
func (w *world) photoTrashedDaysAgo(name string, days int) error {
	when := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour).Format("2006-01-02 15:04:05")
	_, err := w.app.DB.Exec(`UPDATE media SET deleted_at = ? WHERE name = ?`, when, name)
	return err
}

// trashIsEmptied runs the same cleanup as the hourly job, for photos trashed more than 30 days ago.
func (w *world) trashIsEmptied() error {
	_, err := media.Purge(context.Background(), w.app.DB, w.dir, time.Now().UTC().Add(-30*24*time.Hour))
	return err
}

// photoCount counts the photos with a file name, trashed or not.
func (w *world) photoCount(name string) (int, error) {
	var n int
	err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM media WHERE name = ?`, name).Scan(&n)
	return n, err
}

func (w *world) noPhotoNamed(name string) error {
	n, err := w.photoCount(name)
	if err != nil {
		return err
	}
	if n != 0 {
		return fmt.Errorf("%d photos named %q are still in the database", n, name)
	}
	return nil
}

func (w *world) stillHasPhotoNamed(name string) error {
	n, err := w.photoCount(name)
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("%d photos named %q in the database, want 1", n, name)
	}
	return nil
}

func registerMediaLibrary(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^I upload a 800x600 photo named "([^"]*)"$`, w.uploadNamed)
	sc.Step(`^the owner sets the alt text of "([^"]*)" to "([^"]*)"$`, w.ownerSetsAlt)
	sc.Step(`^the owner clears the alt text of "([^"]*)"$`, func(name string) error { return w.ownerSetsAlt(name, "") })
	sc.Step(`^the owner moves the focal point of "([^"]*)" to (\d+)% (\d+)%$`, w.ownerMovesFocal)
	sc.Step(`^the owner moves "([^"]*)" to the trash$`, w.ownerTrashes)
	sc.Step(`^the owner tries to move "([^"]*)" to the trash$`, w.ownerTrashes)
	sc.Step(`^the owner restores "([^"]*)" from the trash$`, w.ownerRestores)
	sc.Step(`^the owner moves "([^"]*)" and "([^"]*)" to the trash at once$`, w.ownerTrashesAtOnce)
	sc.Step(`^the owner downloads "([^"]*)" and "([^"]*)" as a zip$`, w.ownerDownloadsZip)
	sc.Step(`^the zip file has (\d+) photos$`, w.zipHasPhotos)
	sc.Step(`^the photo "([^"]*)" has been in the trash for (\d+) days$`, w.photoTrashedDaysAgo)
	sc.Step(`^the trash is emptied$`, w.trashIsEmptied)
	sc.Step(`^the database has no photo named "([^"]*)"$`, w.noPhotoNamed)
	sc.Step(`^the database still has the photo named "([^"]*)"$`, w.stillHasPhotoNamed)
}

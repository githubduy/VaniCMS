package tests

import (
	"fmt"
	"net/http"
	"net/url"

	"github.com/cucumber/godog"
)

// pageID finds a page by its title, whatever its status.
func (w *world) pageID(title string) (int64, error) {
	var id int64
	if err := w.app.DB.QueryRow(`SELECT id FROM content WHERE type = 'page' AND title = ?`, title).Scan(&id); err != nil {
		return 0, fmt.Errorf("no page titled %q: %w", title, err)
	}
	return id, nil
}

// ownerPreviewsPage opens the editor's preview of a page.
func (w *world) ownerPreviewsPage(title string) error {
	id, err := w.pageID(title)
	if err != nil {
		return err
	}
	return w.do(w.client, "GET", fmt.Sprintf("/admin/pages/%d/preview", id), nil)
}

// visitorOpensPreview asks for the preview of a page as a visitor, who has no account.
func (w *world) visitorOpensPreview(title string) error {
	id, err := w.pageID(title)
	if err != nil {
		return err
	}
	return w.do(newClient(), "GET", fmt.Sprintf("/admin/pages/%d/preview", id), nil)
}

// ownerOpensDeleteQuestion opens the question that asks before a page is deleted.
func (w *world) ownerOpensDeleteQuestion(title string) error {
	id, err := w.pageID(title)
	if err != nil {
		return err
	}
	return w.do(w.client, "GET", fmt.Sprintf("/admin/pages/%d/delete", id), nil)
}

// ownerDeletesPage sends the confirmation form of a page and expects the list to say the page was deleted.
func (w *world) ownerDeletesPage(title string) error {
	id, err := w.pageID(title)
	if err != nil {
		return err
	}
	if err := w.post(w.client, fmt.Sprintf("/admin/pages/%d/delete", id), url.Values{}); err != nil {
		return err
	}
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if loc := w.last.Header.Get("Location"); loc != "/admin/pages?deleted=1" {
		return fmt.Errorf("redirected to %q, want the list with the note", loc)
	}
	return nil
}

func registerPagesManage(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner previews the page "([^"]*)"$`, w.ownerPreviewsPage)
	sc.Step(`^a visitor opens the preview of the page "([^"]*)"$`, w.visitorOpensPreview)
	sc.Step(`^the owner opens the delete question of the page "([^"]*)"$`, w.ownerOpensDeleteQuestion)
	sc.Step(`^the owner deletes the page "([^"]*)"$`, w.ownerDeletesPage)
}

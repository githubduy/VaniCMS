package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/cucumber/godog"
)

// pageRow is what the page steps need to know about a page.
type pageRow struct {
	ID     int64
	Slug   string
	Status string
}

// pageByTitle finds a page by its title.
func (w *world) pageByTitle(title string) (pageRow, error) {
	var p pageRow
	err := w.app.DB.QueryRow(`SELECT id, slug, status FROM content WHERE type = 'page' AND title = ?`, title).
		Scan(&p.ID, &p.Slug, &p.Status)
	return p, err
}

// ownerSavesChanges saves a page that exists. Its address stays; the title, status and blocks come from the editor.
func (w *world) ownerSavesChanges(title, newTitle, status string, t *godog.Table) error {
	p, err := w.pageByTitle(title)
	if err != nil {
		return err
	}
	form, err := w.pageForm(newTitle, p.Slug, status, t)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/pages/%d", p.ID), form); err != nil {
		return err
	}
	return w.savedPage()
}

// ownerPresses sends the editor form with one of its block buttons. The editor comes back at once with the blocks as
// the buttons left them; nothing is saved until the owner saves.
func (w *world) ownerPresses(action, title string, t *godog.Table) error {
	p, err := w.pageByTitle(title)
	if err != nil {
		return err
	}
	form, err := w.pageForm(title, p.Slug, p.Status, t)
	if err != nil {
		return err
	}
	form.Set("action", action)
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/pages/%d", p.ID), form); err != nil {
		return err
	}
	return w.status(http.StatusOK)
}

// ownerOpensEditor opens the editor of a page.
func (w *world) ownerOpensEditor(title string) error {
	p, err := w.pageByTitle(title)
	if err != nil {
		return err
	}
	if err := w.visit(fmt.Sprintf("/admin/pages/%d", p.ID)); err != nil {
		return err
	}
	return w.status(http.StatusOK)
}

// ownerPostsPageForm sends the editor form, with a title and the save button, to an address.
func (w *world) ownerPostsPageForm(path string) error {
	return w.do(w.client, "POST", path, url.Values{"title": {"Không có"}, "action": {"save"}})
}

// orderOf checks that both texts are in the body and that the first one comes before the second.
func orderOf(body, first, second string) error {
	i, j := strings.Index(body, first), strings.Index(body, second)
	if i < 0 || j < 0 || i > j {
		return fmt.Errorf("want %q before %q (at %d and %d)", first, second, i, j)
	}
	return nil
}

// editorShowsBefore checks that the editor shows the first text before the second one.
func (w *world) editorShowsBefore(first, second string) error {
	return orderOf(w.body, first, second)
}

// editorDoesNotShow checks that the last editor page does not contain the text.
func (w *world) editorDoesNotShow(text string) error {
	if strings.Contains(w.body, text) {
		return fmt.Errorf("the editor shows %q", text)
	}
	return nil
}

// visitorSeesBefore checks that a page, as a visitor sees it, shows the first text before the second one.
func (w *world) visitorSeesBefore(first, second, p string) error {
	if err := w.visitorSees(p, http.StatusOK, ""); err != nil {
		return err
	}
	return orderOf(w.body, first, second)
}

func registerPagesEdit(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner saves the changes to the page "([^"]*)" with title "([^"]*)" and status "([^"]*)" with the blocks:$`, w.ownerSavesChanges)
	sc.Step(`^the owner presses "([^"]*)" on the page "([^"]*)" with the blocks:$`, w.ownerPresses)
	sc.Step(`^the owner opens the editor of the page "([^"]*)"$`, w.ownerOpensEditor)
	sc.Step(`^the owner posts the page form to "([^"]*)"$`, w.ownerPostsPageForm)
	sc.Step(`^the editor shows "([^"]*)" before "([^"]*)"$`, w.editorShowsBefore)
	sc.Step(`^the editor does not show "([^"]*)"$`, w.editorDoesNotShow)
	sc.Step(`^a visitor sees "([^"]*)" before "([^"]*)" on "([^"]*)"$`, w.visitorSeesBefore)
}

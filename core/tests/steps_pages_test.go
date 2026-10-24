package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// tableRows turns a Gherkin table into one map per row, keyed by the header cells.
func tableRows(t *godog.Table) []map[string]string {
	header := t.Rows[0].Cells
	var out []map[string]string
	for _, row := range t.Rows[1:] {
		m := map[string]string{}
		for i, c := range row.Cells {
			m[header[i].Value] = c.Value
		}
		out = append(out, m)
	}
	return out
}

// latestPhoto returns the id of the photo uploaded last.
func (w *world) latestPhoto() (string, error) {
	var id int64
	err := w.app.DB.QueryRow(`SELECT id FROM media ORDER BY id DESC LIMIT 1`).Scan(&id)
	return strconv.FormatInt(id, 10), err
}

// pageForm turns a table of blocks into the form the editor posts: b0_type and b0_text for the first block, and so on.
// A media cell that says "latest" stands for the photo uploaded last.
func (w *world) pageForm(title, slug, status string, t *godog.Table) (url.Values, error) {
	form := url.Values{"title": {title}, "slug": {slug}, "status": {status}, "action": {"save"}}
	for i, row := range tableRows(t) {
		form.Set(fmt.Sprintf("b%d_type", i), row["type"])
		for name, value := range row {
			switch {
			case name == "type":
				continue
			case name == "media" && value == "latest":
				id, err := w.latestPhoto()
				if err != nil {
					return nil, err
				}
				value = id
			case name == "items":
				value = strings.ReplaceAll(value, "; ", "\n")
			}
			form.Set(fmt.Sprintf("b%d_%s", i, name), value)
		}
	}
	return form, nil
}

// postPage sends the editor form for a new page. who is "owner" or "editor"; an empty slug lets the title make it.
func (w *world) postPage(who, title, slug, status string, t *godog.Table) error {
	c := w.client
	if who == "editor" {
		if w.other == nil {
			return fmt.Errorf("the editor has not signed in")
		}
		c = w.other
	}
	form, err := w.pageForm(title, slug, status, t)
	if err != nil {
		return err
	}
	return w.do(c, "POST", "/admin/pages", form)
}

// savePage posts a page and expects the editor to save it and go back to the page's editor.
func (w *world) savePage(who, title, status string, t *godog.Table) error {
	if err := w.postPage(who, title, "", status, t); err != nil {
		return err
	}
	return w.savedPage()
}

// savedPage checks that the last request saved a page and went back to that page's editor.
func (w *world) savedPage() error {
	loc := w.last.Header.Get("Location")
	if w.last.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/admin/pages/") || !strings.HasSuffix(loc, "?saved=1") {
		return fmt.Errorf("got %d to %q, want the saved page (body %q)", w.last.StatusCode, loc, w.body)
	}
	return nil
}

// saveEmptyPage saves a page that has no blocks.
func (w *world) saveEmptyPage(title, status string) error {
	form := url.Values{"title": {title}, "status": {status}, "action": {"save"}}
	if err := w.do(w.client, "POST", "/admin/pages", form); err != nil {
		return err
	}
	return w.savedPage()
}

// addsBlock presses Add block on a new page whose title is already typed, as the owner does before saving.
func (w *world) addsBlock(typ, title string) error {
	form := url.Values{"title": {title}, "status": {"draft"}, "action": {"add"}, "newtype": {typ}}
	return w.do(w.client, "POST", "/admin/pages", form)
}

// editorShows checks that the last editor page contains the text, such as a message or a title that was typed.
func (w *world) editorShows(text string) error {
	if !strings.Contains(w.body, text) {
		return fmt.Errorf("the editor does not show %q (body %q)", text, w.body)
	}
	return nil
}

// visitorDoesNotSee checks that a page, as a visitor sees it, does not contain the text.
func (w *world) visitorDoesNotSee(text, p string) error {
	if err := w.visitorSees(p, http.StatusOK, ""); err != nil {
		return err
	}
	if strings.Contains(w.body, text) {
		return fmt.Errorf("%s shows %q", p, text)
	}
	return nil
}

// visitorSeesPhoto checks that a page, as a visitor sees it, shows a photo from the library at the given size.
func (w *world) visitorSeesPhoto(p string, width, height int) error {
	if err := w.visitorSees(p, http.StatusOK, "/uploads/"); err != nil {
		return err
	}
	if want := fmt.Sprintf(`width="%d" height="%d"`, width, height); !strings.Contains(w.body, want) {
		return fmt.Errorf("%s has no photo with %s", p, want)
	}
	return nil
}

func registerPages(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the (owner|editor) saves the page "([^"]*)" as "([^"]*)" with the blocks:$`, w.savePage)
	sc.Step(`^the owner tries to save the page "([^"]*)" as "([^"]*)" with the blocks:$`, func(title, status string, t *godog.Table) error {
		return w.postPage("owner", title, "", status, t)
	})
	sc.Step(`^the owner tries to save the page "([^"]*)" at the address "([^"]*)" with the blocks:$`, func(title, slug string, t *godog.Table) error {
		return w.postPage("owner", title, slug, "published", t)
	})
	sc.Step(`^the owner saves an empty page "([^"]*)" as "([^"]*)"$`, w.saveEmptyPage)
	sc.Step(`^the owner adds a "([^"]*)" block to a page titled "([^"]*)"$`, w.addsBlock)
	sc.Step(`^the editor shows "([^"]*)"$`, w.editorShows)
	sc.Step(`^a visitor does not see "([^"]*)" on "([^"]*)"$`, w.visitorDoesNotSee)
	sc.Step(`^a visitor sees the photo on "([^"]*)" at (\d+)x(\d+)$`, w.visitorSeesPhoto)
}

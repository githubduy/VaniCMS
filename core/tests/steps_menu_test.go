package tests

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// menuID finds an entry of a menu by its label. The scenarios use distinct labels.
func (w *world) menuID(label string) (int64, error) {
	var id int64
	err := w.app.DB.QueryRow(`SELECT id FROM menu_items WHERE label = ?`, label).Scan(&id)
	return id, err
}

// postMenuItem sends the add form of a menu, from the owner's browser or the editor's. The response is not checked.
func (w *world) postMenuItem(who, label, position, kind, pageTitle, address, parentLabel string) error {
	c := w.client
	if who == "editor" {
		if w.other == nil {
			return fmt.Errorf("the editor has not signed in")
		}
		c = w.other
	}
	form := url.Values{"position": {position}, "label": {label}, "kind": {kind}, "page_id": {"0"}, "url": {address}, "parent_id": {"0"}}
	if pageTitle != "" {
		p, err := w.pageByTitle(pageTitle)
		if err != nil {
			return err
		}
		form.Set("page_id", strconv.FormatInt(p.ID, 10))
	}
	if parentLabel != "" {
		id, err := w.menuID(parentLabel)
		if err != nil {
			return err
		}
		form.Set("parent_id", strconv.FormatInt(id, 10))
	}
	return w.do(c, "POST", "/admin/menus", form)
}

// savedMenu checks that the last request saved the menu and went back to the editor.
func (w *world) savedMenu() error {
	if loc := w.last.Header.Get("Location"); w.last.StatusCode != http.StatusSeeOther || loc != "/admin/menus?saved=1" {
		return fmt.Errorf("got %d to %q, want the saved menu (body %q)", w.last.StatusCode, loc, w.body)
	}
	return nil
}

func (w *world) ownerAddsMenuLink(label, position, page string) error {
	if err := w.postMenuItem("owner", label, position, "page", page, "", ""); err != nil {
		return err
	}
	return w.savedMenu()
}

func (w *world) ownerAddsMenuAddress(label, position, address string) error {
	if err := w.postMenuItem("owner", label, position, "url", "", address, ""); err != nil {
		return err
	}
	return w.savedMenu()
}

func (w *world) ownerNestsMenuAddress(label, position, parent, address string) error {
	if err := w.postMenuItem("owner", label, position, "url", "", address, parent); err != nil {
		return err
	}
	return w.savedMenu()
}

func (w *world) ownerTriesMenuLink(label, position, page string) error {
	return w.postMenuItem("owner", label, position, "page", page, "", "")
}

func (w *world) ownerTriesMenuAddress(label, position, address string) error {
	return w.postMenuItem("owner", label, position, "url", "", address, "")
}

func (w *world) ownerTriesNestedMenuAddress(label, position, parent, address string) error {
	return w.postMenuItem("owner", label, position, "url", "", address, parent)
}

func (w *world) editorAddsMenuAddress(label, position, address string) error {
	if err := w.postMenuItem("editor", label, position, "url", "", address, ""); err != nil {
		return err
	}
	return w.savedMenu()
}

// ownerMovesMenuItem moves an entry one place up or down among its siblings.
func (w *world) ownerMovesMenuItem(label, direction string) error {
	id, err := w.menuID(label)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/menus/%d/move", id), url.Values{"direction": {direction}}); err != nil {
		return err
	}
	return w.savedMenu()
}

// ownerChangesMenuLevel nests an entry under the entry above it (action "indent") or moves it out ("outdent").
func (w *world) ownerChangesMenuLevel(label, action string) error {
	id, err := w.menuID(label)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/menus/%d/%s", id, action), nil); err != nil {
		return err
	}
	return w.savedMenu()
}

// ownerDeletesMenuItem deletes an entry and the entries below it.
func (w *world) ownerDeletesMenuItem(label string) error {
	id, err := w.menuID(label)
	if err != nil {
		return err
	}
	if err := w.do(w.client, "POST", fmt.Sprintf("/admin/menus/%d/delete", id), nil); err != nil {
		return err
	}
	return w.savedMenu()
}

// postJSON sends a JSON body with the owner's session and the CSRF header, as the menu script does.
func (w *world) postJSON(path, body string) error {
	tok, err := w.csrf(w.client)
	if err != nil {
		return err
	}
	req, err := http.NewRequest("POST", w.srv.URL+path, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", tok)
	res, err := w.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	w.last, w.body = res, string(b)
	return nil
}

// ownerSavesMenuOrder sends the arrangement that drag and drop sends: every entry in display order, with its parent.
func (w *world) ownerSavesMenuOrder(position string, t *godog.Table) error {
	type entry struct {
		ID     int64 `json:"id"`
		Parent int64 `json:"parent"`
	}
	var items []entry
	for _, row := range tableRows(t) {
		id, err := w.menuID(row["label"])
		if err != nil {
			return err
		}
		var parent int64
		if p := row["parent"]; p != "" {
			if parent, err = w.menuID(p); err != nil {
				return err
			}
		}
		items = append(items, entry{ID: id, Parent: parent})
	}
	body, err := json.Marshal(map[string]any{"position": position, "items": items})
	if err != nil {
		return err
	}
	if err := w.postJSON("/admin/menus/order", string(body)); err != nil {
		return err
	}
	return w.status(http.StatusOK)
}

// visitorSeesMenuLink checks that a page, as a visitor sees it, links the label to the address.
func (w *world) visitorSeesMenuLink(label, address, p string) error {
	if err := w.visitorSees(p, http.StatusOK, ""); err != nil {
		return err
	}
	if want := fmt.Sprintf(`<a href="%s">%s</a>`, address, label); !strings.Contains(w.body, want) {
		return fmt.Errorf("%s has no menu link %s", p, want)
	}
	return nil
}

// visitorSeesNested checks that a page shows the child entry inside the parent entry's list.
func (w *world) visitorSeesNested(child, parent, p string) error {
	if err := w.visitorSees(p, http.StatusOK, ""); err != nil {
		return err
	}
	if !strings.Contains(w.body, ">"+parent+"</a><ul>") || !strings.Contains(w.body, ">"+child+"</a>") {
		return fmt.Errorf("%s does not nest %q under %q", p, child, parent)
	}
	return nil
}

// visitorDoesNotSeeMenuLink checks that a page has no menu entry with the label.
func (w *world) visitorDoesNotSeeMenuLink(label, p string) error {
	if err := w.visitorSees(p, http.StatusOK, ""); err != nil {
		return err
	}
	if strings.Contains(w.body, ">"+label+"</a>") {
		return fmt.Errorf("%s still shows the menu entry %q", p, label)
	}
	return nil
}

// visitorSeesInFooter checks that the footer menu of a page has the label.
func (w *world) visitorSeesInFooter(label, p string) error {
	if err := w.visitorSees(p, http.StatusOK, ""); err != nil {
		return err
	}
	footer := strings.Index(w.body, "site-footer-nav")
	if footer < 0 || !strings.Contains(w.body[footer:], ">"+label+"</a>") {
		return fmt.Errorf("%s has no footer menu entry %q", p, label)
	}
	return nil
}

func registerMenu(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner adds the menu item "([^"]*)" to the "([^"]*)" menu linking to the page "([^"]*)"$`, w.ownerAddsMenuLink)
	sc.Step(`^the owner adds the menu item "([^"]*)" to the "([^"]*)" menu linking to the address "([^"]*)"$`, w.ownerAddsMenuAddress)
	sc.Step(`^the owner adds the menu item "([^"]*)" to the "([^"]*)" menu under "([^"]*)" linking to the address "([^"]*)"$`, w.ownerNestsMenuAddress)
	sc.Step(`^the owner tries to add the menu item "([^"]*)" to the "([^"]*)" menu linking to the page "([^"]*)"$`, w.ownerTriesMenuLink)
	sc.Step(`^the owner tries to add the menu item "([^"]*)" to the "([^"]*)" menu linking to the address "([^"]*)"$`, w.ownerTriesMenuAddress)
	sc.Step(`^the owner tries to add the menu item "([^"]*)" to the "([^"]*)" menu under "([^"]*)" linking to the address "([^"]*)"$`, w.ownerTriesNestedMenuAddress)
	sc.Step(`^the editor adds the menu item "([^"]*)" to the "([^"]*)" menu linking to the address "([^"]*)"$`, w.editorAddsMenuAddress)
	sc.Step(`^the owner moves the menu item "([^"]*)" (up|down)$`, w.ownerMovesMenuItem)
	sc.Step(`^the owner (nests|moves) the menu item "([^"]*)" (in|out)$`, func(_, label, dir string) error {
		action := "indent"
		if dir == "out" {
			action = "outdent"
		}
		return w.ownerChangesMenuLevel(label, action)
	})
	sc.Step(`^the owner deletes the menu item "([^"]*)"$`, w.ownerDeletesMenuItem)
	sc.Step(`^the owner saves the order of the "([^"]*)" menu as:$`, w.ownerSavesMenuOrder)
	sc.Step(`^a visitor sees the menu link "([^"]*)" to "([^"]*)" on "([^"]*)"$`, w.visitorSeesMenuLink)
	sc.Step(`^a visitor sees "([^"]*)" nested under "([^"]*)" on "([^"]*)"$`, w.visitorSeesNested)
	sc.Step(`^a visitor does not see the menu link "([^"]*)" on "([^"]*)"$`, w.visitorDoesNotSeeMenuLink)
	sc.Step(`^a visitor sees "([^"]*)" in the footer on "([^"]*)"$`, w.visitorSeesInFooter)
}

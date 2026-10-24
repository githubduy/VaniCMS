package menu

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vanicms/vanicms/core/web"
)

// positions are the two menus of the site, in the order the editor shows them.
var positions = []string{"header", "footer"}

// Service is the menu editor: both menus, their entries and their order.
type Service struct {
	DB *sql.DB
}

// Register adds the editor's routes. The order endpoint takes JSON from drag and drop; the others take forms.
func (s *Service) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/menus", s.list)
	m.HandleFunc("POST /admin/menus", s.add)
	m.HandleFunc("POST /admin/menus/order", s.order)
	m.HandleFunc("POST /admin/menus/{id}/move", s.move)
	m.HandleFunc("POST /admin/menus/{id}/indent", s.indent)
	m.HandleFunc("POST /admin/menus/{id}/outdent", s.outdent)
	m.HandleFunc("POST /admin/menus/{id}/delete", s.remove)
}

// list shows both menus.
func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, nil, r.URL.Query().Get("saved") == "1")
}

// render shows the editor with the given messages.
func (s *Service) render(w http.ResponseWriter, r *http.Request, status int, errs []string, saved bool) {
	ctx, lang := r.Context(), web.Locale(r)
	var secs []section
	for _, pos := range positions {
		items, err := load(ctx, s.DB, pos)
		if err != nil {
			http.Error(w, "could not load menu", http.StatusInternalServerError)
			return
		}
		t := newTree(items)
		secs = append(secs, section{Position: pos, Heading: "menu." + pos, Root: adminTree(t, pos, lang, 0),
			ParentOptions: parentOptions(t, 0, 0, nil)})
	}
	pages, err := publishedPages(ctx, s.DB)
	if err != nil {
		http.Error(w, "could not load pages", http.StatusInternalServerError)
		return
	}
	web.Render(w, r, status, "menus.html", map[string]any{"Title": "menu.title", "Sections": secs,
		"Pages": pages, "Errors": errs, "Saved": saved})
}

// add creates an entry after the last sibling of the chosen parent, then saves the menu in order.
func (s *Service) add(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pos := r.FormValue("position")
	if !validPosition(pos) {
		http.Error(w, "unknown menu", http.StatusBadRequest)
		return
	}
	items, err := load(ctx, s.DB, pos)
	if err != nil {
		http.Error(w, "could not load menu", http.StatusInternalServerError)
		return
	}
	t := newTree(items)
	parent, _ := strconv.ParseInt(r.FormValue("parent_id"), 10, 64)
	label := strings.TrimSpace(r.FormValue("label"))
	var errs []string
	if n := utf8.RuneCountInString(label); n == 0 || n > 60 {
		errs = append(errs, "menu.error.label")
	}
	var pageID int64
	var address string
	switch r.FormValue("kind") {
	case "page":
		pageID, _ = strconv.ParseInt(r.FormValue("page_id"), 10, 64)
		if !isPublishedPage(ctx, s.DB, pageID) {
			errs = append(errs, "menu.error.page")
		}
	case "url":
		address = strings.TrimSpace(r.FormValue("url"))
		if !safeAddress(address) {
			errs = append(errs, "menu.error.url")
		}
	default:
		errs = append(errs, "menu.error.target")
	}
	if parent != 0 {
		switch {
		case t.byID[parent].ID == 0:
			errs = append(errs, "menu.error.parent")
		case t.depth(parent) >= MaxDepth:
			errs = append(errs, "menu.error.depth")
		}
	}
	if len(items) >= MaxItems {
		errs = append(errs, "menu.error.full")
	}
	if len(errs) > 0 {
		s.render(w, r, http.StatusUnprocessableEntity, errs, false)
		return
	}
	if err := insert(ctx, s.DB, pos, parent, label, pageID, address); err != nil {
		http.Error(w, "could not add entry", http.StatusInternalServerError)
		return
	}
	if items, err = load(ctx, s.DB, pos); err != nil {
		http.Error(w, "could not load menu", http.StatusInternalServerError)
		return
	}
	if err := save(ctx, s.DB, newTree(items).placements(), nil); err != nil {
		http.Error(w, "could not save menu", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/menus?saved=1", http.StatusSeeOther)
}

// order saves the arrangement that drag and drop sent: the menu, then every entry in display order with its parent.
func (s *Service) order(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		Position string `json:"position"`
		Items    []struct {
			ID     int64 `json:"id"`
			Parent int64 `json:"parent"`
		} `json:"items"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil || !validPosition(in.Position) {
		http.Error(w, "malformed order", http.StatusBadRequest)
		return
	}
	items, err := load(ctx, s.DB, in.Position)
	if err != nil {
		http.Error(w, "could not load menu", http.StatusInternalServerError)
		return
	}
	t := newTree(items)
	list := make([]placement, 0, len(in.Items))
	for _, x := range in.Items {
		list = append(list, placement{ID: x.ID, Parent: x.Parent})
	}
	w.Header().Set("Content-Type", "application/json")
	if key := t.rearrange(list); key != "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": key})
		return
	}
	if err := save(ctx, s.DB, t.placements(), nil); err != nil {
		http.Error(w, "could not save menu", http.StatusInternalServerError)
		return
	}
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// move swaps an entry with its neighbour above (direction up) or below (direction down).
func (s *Service) move(w http.ResponseWriter, r *http.Request) {
	dir := 1
	if r.FormValue("direction") == "up" {
		dir = -1
	}
	s.mutate(w, r, func(t *tree, id int64) ([]int64, string) {
		t.move(id, dir)
		return nil, ""
	})
}

// indent makes an entry the last child of the entry above it.
func (s *Service) indent(w http.ResponseWriter, r *http.Request) {
	s.mutate(w, r, func(t *tree, id int64) ([]int64, string) { return nil, t.indent(id) })
}

// outdent moves an entry out of its parent.
func (s *Service) outdent(w http.ResponseWriter, r *http.Request) {
	s.mutate(w, r, func(t *tree, id int64) ([]int64, string) {
		t.outdent(id)
		return nil, ""
	})
}

// remove deletes an entry and the entries below it.
func (s *Service) remove(w http.ResponseWriter, r *http.Request) {
	s.mutate(w, r, func(t *tree, id int64) ([]int64, string) { return t.remove(id), "" })
}

// mutate changes the entry in the address and saves its menu. A mistake sends the editor back with its message.
func (s *Service) mutate(w http.ResponseWriter, r *http.Request, change func(t *tree, id int64) ([]int64, string)) {
	ctx := r.Context()
	id, ok := pathID(r)
	pos := ""
	if ok {
		pos = positionOf(ctx, s.DB, id)
	}
	if pos == "" {
		http.NotFound(w, r)
		return
	}
	items, err := load(ctx, s.DB, pos)
	if err != nil {
		http.Error(w, "could not load menu", http.StatusInternalServerError)
		return
	}
	t := newTree(items)
	removed, key := change(t, id)
	if key != "" {
		s.render(w, r, http.StatusUnprocessableEntity, []string{key}, false)
		return
	}
	if err := save(ctx, s.DB, t.placements(), removed); err != nil {
		http.Error(w, "could not save menu", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/menus?saved=1", http.StatusSeeOther)
}

// pathID reads the entry id from an address such as /admin/menus/12/move.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// safeAddress accepts a web address or a path on this site. Anything else, such as javascript:, is refused.
func safeAddress(v string) bool {
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
		return true
	}
	u, err := url.Parse(v)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

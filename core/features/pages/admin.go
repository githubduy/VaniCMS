package pages

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/blocks"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/web"
)

// draft is a page as the editor has it: what the owner typed, before it is checked and saved.
type draft struct {
	ID      int64
	Title   string
	Slug    string // the typed address; empty means the title makes one
	Summary string
	Status  string
	Blocks  []blocks.Raw
}

// draftOf turns a stored page into the editor's state.
func draftOf(p row) draft {
	return draft{ID: p.ID, Title: p.Title, Slug: p.Slug, Summary: p.Summary, Status: p.Status, Blocks: blocks.FromStored(p.Blocks)}
}

// list shows every page.
func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	rows, err := s.all(r.Context())
	if err != nil {
		http.Error(w, "could not list pages", http.StatusInternalServerError)
		return
	}
	web.Render(w, r, http.StatusOK, "pages.html", map[string]any{"Title": "pages.title", "Pages": rows,
		"Deleted": r.URL.Query().Get("deleted") == "1"})
}

// newPage shows an empty editor.
func (s *Service) newPage(w http.ResponseWriter, r *http.Request) {
	s.editor(w, r, http.StatusOK, draft{Status: Draft}, nil, false)
}

// edit shows a page in the editor.
func (s *Service) edit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	p, err := s.find(r.Context(), id)
	if err != nil {
		loadFailed(w, r, err)
		return
	}
	s.editor(w, r, http.StatusOK, draftOf(p), nil, r.URL.Query().Get("saved") == "1")
}

// submitNew creates a page from the editor form.
func (s *Service) submitNew(w http.ResponseWriter, r *http.Request) { s.submit(w, r, 0) }

// submitEdit saves a page from the editor form.
func (s *Service) submitEdit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.submit(w, r, id)
}

// submit handles every button of the editor. Save checks the page and stores it. Add, up, down and remove only
// change the block list and show the editor again, so nothing the owner has typed is lost.
func (s *Service) submit(w http.ResponseWriter, r *http.Request, id int64) {
	lang := web.Locale(r)
	if id > 0 {
		if _, err := s.find(r.Context(), id); err != nil {
			loadFailed(w, r, err)
			return
		}
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "malformed form", http.StatusBadRequest)
		return
	}
	d := draft{ID: id, Title: r.PostForm.Get("title"), Slug: r.PostForm.Get("slug"), Summary: r.PostForm.Get("summary"),
		Status: r.PostForm.Get("status"), Blocks: blocks.FromForm(r.PostForm)}
	action, arg, _ := strings.Cut(r.PostForm.Get("action"), ":")
	n, _ := strconv.Atoi(arg)
	switch action {
	case "add":
		if len(d.Blocks) >= blocks.MaxBlocks {
			s.editor(w, r, http.StatusUnprocessableEntity, d, []string{i18n.T(lang, "pages.error.too_many")}, false)
			return
		}
		if raw, ok := blocks.New(r.PostForm.Get("newtype")); ok {
			d.Blocks = append(d.Blocks, raw)
		}
	case "up", "down", "remove":
		d.move(action, n)
	default:
		s.store(w, r, d)
		return
	}
	s.editor(w, r, http.StatusOK, d, nil, false)
}

// move swaps a block with its neighbour, or removes it. A position outside the list changes nothing.
func (d *draft) move(action string, i int) {
	switch {
	case action == "remove" && i >= 0 && i < len(d.Blocks):
		d.Blocks = slices.Delete(d.Blocks, i, i+1)
	case action == "up" && i > 0 && i < len(d.Blocks):
		d.Blocks[i-1], d.Blocks[i] = d.Blocks[i], d.Blocks[i-1]
	case action == "down" && i >= 0 && i+1 < len(d.Blocks):
		d.Blocks[i], d.Blocks[i+1] = d.Blocks[i+1], d.Blocks[i]
	}
}

// store checks the page and saves it. On a mistake the editor comes back with the messages and the owner's text.
func (s *Service) store(w http.ResponseWriter, r *http.Request, d draft) {
	p, errs := s.check(r.Context(), d, web.Locale(r))
	if len(errs) > 0 {
		s.editor(w, r, http.StatusUnprocessableEntity, d, errs, false)
		return
	}
	if err := s.save(r.Context(), auth.UserID(r, s.DB), &p); err != nil {
		http.Error(w, "could not save page", http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/pages/%d?saved=1", p.ID), http.StatusSeeOther)
}

// check turns the editor's text into a page, or returns the messages to show in the owner's language. A message
// about a block names the block by its number.
func (s *Service) check(ctx context.Context, d draft, lang string) (row, []string) {
	var errs []string
	add := func(msg string) {
		if !slices.Contains(errs, msg) {
			errs = append(errs, msg)
		}
	}
	p := row{ID: d.ID, Title: strings.TrimSpace(d.Title), Summary: strings.TrimSpace(d.Summary), Status: Draft, Blocks: []blocks.Block{}}
	if d.Status == Published {
		p.Status = Published
	}
	if p.Title == "" || len([]rune(p.Title)) > maxTitle {
		add(i18n.T(lang, "pages.error.title"))
	}
	if len([]rune(p.Summary)) > maxSummary {
		add(i18n.T(lang, "pages.error.summary"))
	}
	photos := library{ctx: ctx, db: s.DB}
	for i, raw := range d.Blocks {
		b, key := blocks.Clean(raw, photos)
		if key != "" {
			add(fmt.Sprintf("%s %d: %s", i18n.T(lang, "pages.block"), i+1, i18n.T(lang, key)))
			continue
		}
		p.Blocks = append(p.Blocks, b)
	}
	if p.Title != "" {
		slug, key := s.address(ctx, d.ID, d.Slug, p.Title)
		if key != "" {
			add(i18n.T(lang, key))
		}
		p.Slug = slug
	}
	return p, errs
}

// editor renders the page editor with the given state and messages.
func (s *Service) editor(w http.ResponseWriter, r *http.Request, status int, d draft, errs []string, saved bool) {
	heading, action, public := "pages.new", "/admin/pages", ""
	if d.ID > 0 {
		heading, action = "pages.edit", fmt.Sprintf("/admin/pages/%d", d.ID)
		if d.Status == Published && d.Slug != "" {
			public = "/" + d.Slug
		}
	}
	web.Render(w, r, status, "page_edit.html", map[string]any{
		"Title": heading, "Action": action, "Public": public, "Errors": errs, "Saved": saved,
		"Name": d.Title, "Slug": d.Slug, "Summary": d.Summary, "Status": d.Status,
		"ID": d.ID, "Blocks": blocks.Forms(d.Blocks, library{ctx: r.Context(), db: s.DB}), "Types": blocks.Types,
	})
}

// pathID reads the page id from an address such as /admin/pages/12.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

// loadFailed answers a page that could not be read: 404 when it does not exist, 500 otherwise.
func loadFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	http.Error(w, "could not load page", http.StatusInternalServerError)
}

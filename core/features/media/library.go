// The photo library: the page at /admin/media and the actions on its photos. Every action sends the visitor back to
// the page the form came from, so the search and the filter survive a save.
package media

import (
	"archive/zip"
	"context"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/web"
)

// pageSize is how many photos the library shows at a time.
const pageSize = 48

// views are the filters of the library, in the order the select shows them.
var views = []string{"all", "unused", "noalt", "trash"}

// usage says where a photo is used: on a page or in a shop product.
type usage struct {
	Owner    string
	EntityID int64
	Link     string
}

// card is one photo in the grid.
type card struct {
	Item
	Created string
	Deleted bool
	Missing bool // the alt text is still empty
	Uses    []usage
}

// library shows one filter of the photos, newest first, a page at a time.
func (s *Service) library(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	view := q.Get("view")
	if !slices.Contains(views, view) {
		view = "all"
	}
	search := strings.TrimSpace(q.Get("q"))
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	cards, next, err := s.page(r.Context(), search, view, before)
	if err != nil {
		http.Error(w, "could not load the library", http.StatusInternalServerError)
		return
	}
	nextURL := ""
	if next > 0 {
		v := url.Values{"view": {view}, "before": {strconv.FormatInt(next, 10)}}
		if search != "" {
			v.Set("q", search)
		}
		nextURL = "/admin/media?" + v.Encode()
	}
	if q.Get("fragment") == "1" {
		// The next part of the grid, for the infinite scroll: the cards only, and the address of the part after.
		w.Header().Set("X-Next", nextURL)
		web.Render(w, r, http.StatusOK, "media_grid", map[string]any{"Items": cards, "Here": r.URL.RequestURI()})
		return
	}
	web.Render(w, r, http.StatusOK, "media.html", map[string]any{"Title": "media.title", "Items": cards,
		"Q": search, "View": view, "Views": views, "NextURL": nextURL, "Here": r.URL.RequestURI(),
		"Error": libraryError(q.Get("error")), "Fetched": q.Get("fetched"), "Made": q.Get("made"),
		"Skipped": q.Get("skipped"), "Saved": q.Get("saved") == "1",
		"Deleted": q.Get("deleted") == "1", "Restored": q.Get("restored") == "1"})
}

// page loads one page of the library, newest first, with the places that use each photo.
func (s *Service) page(ctx context.Context, search, view string, before int64) ([]card, int64, error) {
	where, args := []string{"deleted_at IS NULL"}, []any{}
	if view == "trash" {
		where = []string{"deleted_at IS NOT NULL"}
	}
	switch view {
	case "unused":
		where = append(where, "id NOT IN (SELECT media_id FROM media_usage)")
	case "noalt":
		where = append(where, "TRIM(alt) = ''")
	}
	if search != "" {
		like := "%" + search + "%"
		where = append(where, "(name LIKE ? OR alt LIKE ?)")
		args = append(args, like, like)
	}
	if before > 0 {
		where = append(where, "id < ?")
		args = append(args, before)
	}
	args = append(args, pageSize+1) // one more than a page, to know whether there is a next page
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+`, created_at, deleted_at IS NOT NULL FROM media
		WHERE `+strings.Join(where, " AND ")+` ORDER BY id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var cards []card
	for rows.Next() {
		var c card
		it, err := scan(rows, &c.Created, &c.Deleted)
		if err != nil {
			return nil, 0, err
		}
		c.Item, c.Missing = it, strings.TrimSpace(it.Alt) == ""
		cards = append(cards, c)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(cards) > pageSize {
		cards = cards[:pageSize]
		next = cards[len(cards)-1].ID
	}
	ids := make([]int64, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}
	uses, err := s.usages(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range cards {
		cards[i].Uses = uses[cards[i].ID]
	}
	return cards, next, nil
}

// usages maps each photo to the places that use it.
func (s *Service) usages(ctx context.Context, ids []int64) (map[int64][]usage, error) {
	out := map[int64][]usage{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT media_id, owner, entity_id FROM media_usage
		WHERE media_id IN (`+marks(len(ids))+`) ORDER BY owner, entity_id`, idArgs(ids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, entity int64
		var owner string
		if err := rows.Scan(&id, &owner, &entity); err != nil {
			return nil, err
		}
		out[id] = append(out[id], usage{Owner: owner, EntityID: entity, Link: link(owner, entity)})
	}
	return out, rows.Err()
}

// inUse counts the places that use a photo.
func (s *Service) inUse(ctx context.Context, id int64) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM media_usage WHERE media_id = ?`, id).Scan(&n)
	return n, err
}

// link is the admin page where the place that uses a photo is edited.
func link(owner string, id int64) string {
	switch owner {
	case "page":
		return "/admin/pages/" + strconv.FormatInt(id, 10)
	case "shop":
		return "/admin/shop/products/" + strconv.FormatInt(id, 10)
	}
	return ""
}

// setAlt saves the alt text. An empty alt text is allowed; the library then marks the photo.
func (s *Service) setAlt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	alt := []rune(strings.TrimSpace(r.FormValue("alt")))
	if len(alt) > 200 {
		alt = alt[:200]
	}
	if _, err := s.DB.ExecContext(r.Context(), `UPDATE media SET alt = ? WHERE id = ? AND deleted_at IS NULL`, string(alt), id); err != nil {
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	goBack(w, r, "saved", "1")
}

// setFocal saves where the subject is, in percent of the width and the height, so a crop keeps it in view.
func (s *Service) setFocal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	x, errX := strconv.ParseFloat(r.FormValue("x"), 64)
	y, errY := strconv.ParseFloat(r.FormValue("y"), 64)
	if !ok || errX != nil || errY != nil || math.IsNaN(x) || math.IsNaN(y) {
		http.Error(w, "the focal point needs x and y", http.StatusBadRequest)
		return
	}
	if _, err := s.DB.ExecContext(r.Context(), `UPDATE media SET focal_x = ?, focal_y = ? WHERE id = ? AND deleted_at IS NULL`,
		clamp(x), clamp(y), id); err != nil {
		http.Error(w, "could not save", http.StatusInternalServerError)
		return
	}
	goBack(w, r, "saved", "1")
}

// remove moves a photo to the trash. A photo that a page or a product uses stays, unless the form says force.
func (s *Service) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	n, err := s.inUse(r.Context(), id)
	if err != nil {
		http.Error(w, "could not check the photo", http.StatusInternalServerError)
		return
	}
	if n > 0 && r.FormValue("force") != "1" {
		goBack(w, r, "error", "inuse")
		return
	}
	if err := s.setTrashed(r.Context(), []int64{id}, true); err != nil {
		http.Error(w, "could not move the photo", http.StatusInternalServerError)
		return
	}
	goBack(w, r, "deleted", "1")
}

// restore takes a photo out of the trash.
func (s *Service) restore(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err := s.setTrashed(r.Context(), []int64{id}, false); err != nil {
		http.Error(w, "could not restore the photo", http.StatusInternalServerError)
		return
	}
	goBack(w, r, "restored", "1")
}

// bulk runs one action on the selected photos: move them to the trash (photos in use are skipped), take them out of
// the trash, or download them as one zip file.
func (s *Service) bulk(w http.ResponseWriter, r *http.Request) {
	ids := selected(r)
	switch r.FormValue("action") {
	case "delete":
		var free []int64
		skipped := 0
		for _, id := range ids {
			n, err := s.inUse(r.Context(), id)
			if err != nil {
				http.Error(w, "could not check the photos", http.StatusInternalServerError)
				return
			}
			if n > 0 {
				skipped++
				continue
			}
			free = append(free, id)
		}
		if err := s.setTrashed(r.Context(), free, true); err != nil {
			http.Error(w, "could not move the photos", http.StatusInternalServerError)
			return
		}
		goBack(w, r, "deleted", "1", "skipped", strconv.Itoa(skipped))
	case "restore":
		if err := s.setTrashed(r.Context(), ids, false); err != nil {
			http.Error(w, "could not restore the photos", http.StatusInternalServerError)
			return
		}
		goBack(w, r, "restored", "1")
	case "download":
		s.download(w, r, ids)
	default:
		http.Error(w, "unknown action", http.StatusBadRequest)
	}
}

// setTrashed moves photos to the trash, or takes them out of it.
func (s *Service) setTrashed(ctx context.Context, ids []int64, trashed bool) error {
	for _, id := range ids {
		var err error
		if trashed {
			_, err = s.DB.ExecContext(ctx, `UPDATE media SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`, stamp(), id)
		} else {
			_, err = s.DB.ExecContext(ctx, `UPDATE media SET deleted_at = NULL WHERE id = ? AND deleted_at IS NOT NULL`, id)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// download sends the original files of the selected photos as one zip archive.
func (s *Service) download(w http.ResponseWriter, r *http.Request, ids []int64) {
	if len(ids) == 0 {
		http.Error(w, "select some photos first", http.StatusBadRequest)
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), `SELECT id, path, name FROM media
		WHERE id IN (`+marks(len(ids))+`) AND deleted_at IS NULL ORDER BY id`, idArgs(ids)...)
	if err != nil {
		http.Error(w, "could not load the photos", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="vanicms-media.zip"`)
	zw := zip.NewWriter(w)
	for rows.Next() {
		var id int64
		var rel, name string
		if err := rows.Scan(&id, &rel, &name); err != nil {
			break
		}
		p, ok := safePath(s.DataDir, rel)
		if !ok {
			continue
		}
		src, err := os.Open(p)
		if err != nil {
			continue // a file that is missing on disk is left out
		}
		if dst, err := zw.Create(entryName(id, name)); err == nil {
			_, _ = io.Copy(dst, src)
		}
		src.Close()
	}
	_ = zw.Close()
}

// entryName names a photo inside the zip: its id comes first, so two photos with the same file name stay apart.
func entryName(id int64, name string) string {
	if name == "" {
		name = "photo.jpg"
	}
	return strconv.FormatInt(id, 10) + "-" + name
}

// selected reads the photo ids a bulk form sent. Anything that is not a number is ignored.
func selected(r *http.Request) []int64 {
	_ = r.ParseForm()
	var ids []int64
	for _, v := range r.Form["ids"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// marks writes n placeholders for an IN list.
func marks(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

// idArgs turns photo ids into query arguments.
func idArgs(ids []int64) []any {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return args
}

// pathID reads the photo id from the URL.
func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil
}

// clamp keeps a focal point inside the photo.
func clamp(v float64) float64 { return math.Max(0, math.Min(100, v)) }

// back is the page a form was sent from. Only pages of the library are accepted.
func back(r *http.Request) string {
	b := r.FormValue("back")
	if !strings.HasPrefix(b, "/admin/media") || strings.HasPrefix(b, "//") || strings.ContainsAny(b, "\\\r\n") {
		return "/admin/media"
	}
	return b
}

// goBack sends the visitor back to the page the form came from, with the given name and value pairs added.
func goBack(w http.ResponseWriter, r *http.Request, pairs ...string) {
	u, err := url.Parse(back(r))
	if err != nil {
		u = &url.URL{Path: "/admin/media"}
	}
	q := u.Query()
	for i := 0; i+1 < len(pairs); i += 2 {
		q.Set(pairs[i], pairs[i+1])
	}
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther)
}

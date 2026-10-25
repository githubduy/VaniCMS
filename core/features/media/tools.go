// Bringing a photo in from a web address, and changing a stored photo: a turn, or a crop. A change makes a new photo and
// keeps the original; the new photo keeps the alt text of the original. A fetch refuses private and loopback addresses
// unless the owner allowed them, so the site cannot be made to read its own network.
package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/vanicms/vanicms/core/shared/imagex"
	"github.com/vanicms/vanicms/core/web"
)

// Errors of a fetch and of an edit. Each one's text is the message key the page shows.
var (
	errBadURL   = errors.New("media.fetch.badurl")
	errPrivate  = errors.New("media.fetch.private")
	errFetch    = errors.New("media.fetch.failed")
	errLarge    = errors.New("media.fetch.large")
	errEdit     = errors.New("media.edit.failed")
	errNoChange = errors.New("media.edit.nochange")
)

// ratios are the fixed shapes of a crop, by the value the form sends. "free" is not in the map.
var ratios = map[string]float64{"1:1": 1, "4:3": 4.0 / 3, "16:9": 16.0 / 9}

// Fetch downloads a picture from a web address and stores it like an upload. Only http and https addresses are used.
func (s *Service) Fetch(ctx context.Context, raw string) (Item, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Item{}, errBadURL
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Item{}, errBadURL
	}
	res, err := s.fetchClient().Do(req)
	if err != nil {
		if errors.Is(err, errPrivate) {
			return Item{}, errPrivate
		}
		return Item{}, errFetch
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Item{}, errFetch
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, imagex.MaxInput+1))
	if err != nil {
		return Item{}, errFetch
	}
	if len(data) > imagex.MaxInput {
		return Item{}, errLarge
	}
	return s.Store(path.Base(u.Path), data)
}

// fetchClient downloads with a dialer that refuses private and loopback addresses, which also catches a name that
// resolves to one, and checks every redirect. The owner's setting lifts the address check. When a proxy is set in the
// environment, the proxy connects instead, and the address check applies to the proxy.
func (s *Service) fetchClient() *http.Client {
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		if ip := net.ParseIP(host); ip != nil && !s.AllowLocalFetch && isPrivate(ip) {
			return errPrivate
		}
		return nil
	}}
	return &http.Client{
		Timeout:   20 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, Proxy: http.ProxyFromEnvironment},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errFetch
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return errBadURL
			}
			return nil
		},
	}
}

// isPrivate reports whether an address belongs to this machine or to a private network.
func isPrivate(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast()
}

// fetch takes the web address from the library form and stores the picture it points to.
func (s *Service) fetch(w http.ResponseWriter, r *http.Request) {
	it, err := s.Fetch(r.Context(), r.FormValue("url"))
	if err != nil {
		http.Redirect(w, r, "/admin/media?error="+url.QueryEscape(fetchKey(err)), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/media?fetched="+strconv.FormatInt(it.ID, 10), http.StatusSeeOther)
}

// fetchKey gives the message key of a failed fetch.
func fetchKey(err error) string {
	switch {
	case errors.Is(err, errBadURL):
		return errBadURL.Error()
	case errors.Is(err, errPrivate):
		return errPrivate.Error()
	case errors.Is(err, errLarge):
		return errLarge.Error()
	case errors.Is(err, imagex.ErrNotImage), errors.Is(err, imagex.ErrTooLarge):
		return "media.fetch.notimage"
	}
	return errFetch.Error()
}

// libraryError keeps the messages the library page may show from a redirect; anything else is dropped.
func libraryError(key string) string {
	if key == "inuse" || strings.HasPrefix(key, "media.fetch.") {
		return key
	}
	return ""
}

// Edit describes a change to a stored photo. Turn is a quarter turn: 1 clockwise, -1 counter-clockwise. A crop is
// either a free box in percent of the picture (X, Y, W, H), or, when Ratio is above 0, the largest box of that
// width-to-height ratio around the focal point of the photo.
type Edit struct {
	Turn       int
	Ratio      float64
	X, Y, W, H float64
}

// Derive makes a new photo from a change to a stored one. The original stays.
func (s *Service) Derive(ctx context.Context, src Item, e Edit) (Item, error) {
	if e.Turn == 0 && e.Ratio == 0 && e.W == 0 && e.H == 0 {
		return Item{}, errNoChange
	}
	file, ok := safePath(s.DataDir, strings.TrimPrefix(src.URL, "/"))
	if !ok {
		return Item{}, errEdit
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Item{}, errEdit
	}
	img, err := imagex.Decode(data)
	if err != nil {
		return Item{}, errEdit
	}
	if e.Turn != 0 {
		img = imagex.Rotate(img, e.Turn > 0)
	}
	b := img.Bounds()
	switch {
	case e.W > 0 || e.H > 0:
		img = imagex.Crop(img, imagex.FreeBox(b.Dx(), b.Dy(), e.X, e.Y, e.W, e.H))
	case e.Ratio > 0:
		img = imagex.Crop(img, imagex.CropBox(b.Dx(), b.Dy(), e.Ratio, src.FocalX, src.FocalY))
	}
	if img.Bounds().Empty() {
		return Item{}, errEdit
	}
	workers <- struct{}{}
	vs, err := imagex.ProcessImage(img)
	<-workers
	if err != nil {
		return Item{}, errEdit
	}
	sum := sha256.Sum256(vs[0].Data)
	hash := hex.EncodeToString(sum[:])
	if it, err := s.byHash(hash); err == nil {
		it.Dup = true
		return it, nil
	}
	return s.save(editName(src.Name), src.Alt, hash, vs)
}

// editName names a photo made from another: "sunset.png" becomes "sunset-edit.jpg".
func editName(name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" {
		base = "photo"
	}
	return cleanName(base + "-edit.jpg")
}

// editPage shows the form that turns and crops a photo.
func (s *Service) editPage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	it, ok := Find(r.Context(), s.DB, id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	web.Render(w, r, http.StatusOK, "media_edit.html", map[string]any{"Title": "media.edit.title", "Item": it,
		"Error": editError(r.URL.Query().Get("error"))})
}

// edit turns or crops a photo. The result is a new photo, and the library opens it.
func (s *Service) edit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	it, ok := Find(r.Context(), s.DB, id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var e Edit
	switch r.FormValue("op") {
	case "rotate-left":
		e.Turn = -1
	case "rotate-right":
		e.Turn = 1
	case "crop":
		if e.Ratio = ratios[r.FormValue("ratio")]; e.Ratio == 0 {
			e.X, e.Y = number(r, "x"), number(r, "y")
			e.W, e.H = number(r, "w"), number(r, "h")
		}
	}
	made, err := s.Derive(r.Context(), it, e)
	if err != nil {
		back := "/admin/media/" + strconv.FormatInt(id, 10) + "/edit?error=" + url.QueryEscape(editKey(err))
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/media?made="+strconv.FormatInt(made.ID, 10), http.StatusSeeOther)
}

// editKey gives the message key of a failed edit.
func editKey(err error) string {
	if errors.Is(err, errNoChange) {
		return errNoChange.Error()
	}
	return errEdit.Error()
}

// editError keeps the messages the edit page may show from a redirect; anything else is dropped.
func editError(key string) string {
	if key == errNoChange.Error() || key == errEdit.Error() {
		return key
	}
	return ""
}

// number reads a form value as a number; a missing or broken value is 0.
func number(r *http.Request, key string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue(key)), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

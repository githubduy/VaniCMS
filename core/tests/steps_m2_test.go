package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/cucumber/godog"
)

type mediaItem struct {
	ID     int64  `json:"id"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bytes  int    `json:"bytes"`
	Ms     int64  `json:"ms"`
}

// photo makes a photo-like JPEG: smooth gradients plus sensor-style noise.
func photo(w, h, quality int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			n := r.IntN(40)
			img.SetRGBA(x, y, color.RGBA{uint8(x*255/w + n/2), uint8(y*255/h + n/3), uint8((x+y)*128/(w+h) + n), 255})
		}
	}
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, &jpeg.Options{Quality: quality})
	return b.Bytes()
}

func (w *world) uploadBytes(c *http.Client, name string, data []byte) error {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	mw.Close()
	req, _ := http.NewRequest("POST", w.srv.URL+"/admin/api/media", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	tok, err := w.csrf(c)
	if err != nil {
		return err
	}
	req.Header.Set("X-CSRF-Token", tok)
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(res.Body)
	w.last, w.body = res, buf.String()
	if res.StatusCode == http.StatusOK {
		var items []mediaItem
		if err := json.Unmarshal(buf.Bytes(), &items); err != nil {
			return err
		}
		w.media = append(w.media, items...)
	}
	return nil
}

func (w *world) uploadBig() error {
	data := photo(4000, 3000, 97)
	if len(data) < 4<<20 || len(data) > 15<<20 {
		return fmt.Errorf("test photo is %d bytes, want 4–15 MB", len(data))
	}
	w.photo = data
	return w.uploadBytes(w.client, "big.jpg", data)
}

func (w *world) uploadSmall() error {
	if w.photo == nil {
		w.photo = photo(1200, 900, 90)
	}
	return w.uploadBytes(w.client, "small.jpg", w.photo)
}

func (w *world) visitorUpload() error {
	return w.uploadBytes(newClient(), "small.jpg", photo(1200, 900, 90))
}

func (w *world) lastMedia() (mediaItem, error) {
	if len(w.media) == 0 {
		return mediaItem{}, fmt.Errorf("no upload succeeded (status %d: %s)", w.last.StatusCode, w.body)
	}
	return w.media[len(w.media)-1], nil
}

func (w *world) storedUnder(kb int) error {
	m, err := w.lastMedia()
	if err != nil {
		return err
	}
	st, err := os.Stat(filepath.Join(w.dir, filepath.FromSlash(strings.TrimPrefix(m.URL, "/"))))
	if err != nil {
		return err
	}
	if st.Size() >= int64(kb)*1024 {
		return fmt.Errorf("stored %d KB", st.Size()/1024)
	}
	return nil
}

func (w *world) longestSide(px int) error {
	m, err := w.lastMedia()
	if err != nil {
		return err
	}
	if max(m.Width, m.Height) > px {
		return fmt.Errorf("%dx%d", m.Width, m.Height)
	}
	return nil
}

func (w *world) thumbsExist(a, b int) error {
	m, err := w.lastMedia()
	if err != nil {
		return err
	}
	base := strings.TrimSuffix(filepath.Join(w.dir, filepath.FromSlash(strings.TrimPrefix(m.URL, "/"))), ".jpg")
	for _, s := range []int{a, b} {
		if _, err := os.Stat(fmt.Sprintf("%s-%d.jpg", base, s)); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) tookLess(secs int) error {
	m, err := w.lastMedia()
	if err != nil {
		return err
	}
	fmt.Printf("      image processing: %d ms\n", m.Ms)
	if m.Ms >= int64(secs)*1000 {
		return fmt.Errorf("took %d ms", m.Ms)
	}
	return nil
}

func (w *world) sameMediaID() error {
	if len(w.media) < 2 || w.media[0].ID != w.media[1].ID {
		return fmt.Errorf("ids: %+v", w.media)
	}
	return nil
}

func (w *world) postProduct(c *http.Client, origin string, form url.Values) error {
	tok, err := w.csrf(c)
	if err != nil {
		return err
	}
	form.Set("csrf", tok)
	req, _ := http.NewRequest("POST", w.srv.URL+"/admin/shop/products/new", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(res.Body)
	w.last, w.body = res, buf.String()
	return nil
}

func (w *world) addProduct(name, price, category, opt, values string) error {
	m, err := w.lastMedia()
	if err != nil {
		return err
	}
	form := url.Values{"name": {name}, "price": {price}, "category": {category}, "option1_name": {opt},
		"option1_values": {values}, "media_ids": {fmt.Sprint(m.ID)}, "action": {"publish"}}
	if err := w.postProduct(w.client, w.srv.URL, form); err != nil {
		return err
	}
	if w.last.StatusCode != http.StatusSeeOther {
		return fmt.Errorf("save: %d %s", w.last.StatusCode, w.body)
	}
	return nil
}

func (w *world) addDraft(name, price string) error {
	if err := w.postProduct(w.client, "", url.Values{"name": {name}, "price": {price}, "action": {"draft"}}); err != nil {
		return err
	}
	if w.last.StatusCode != http.StatusSeeOther {
		return fmt.Errorf("save: %d %s", w.last.StatusCode, w.body)
	}
	return nil
}

func (w *world) variantCount(slug string, n int) error {
	var got int
	err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE p.slug = ?`, slug).Scan(&got)
	if err != nil {
		return err
	}
	if got != n {
		return fmt.Errorf("%d variants", got)
	}
	return nil
}

func (w *world) login(c *http.Client, email, pw string) error {
	return w.do(c, "POST", "/login", url.Values{"email": {email}, "password": {pw}})
}

func registerM2(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^I upload a 4000x3000 photo of about 8 MB$`, w.uploadBig)
	sc.Step(`^I upload a 1200x900 photo$`, w.uploadSmall)
	sc.Step(`^I upload the same photo again$`, w.uploadSmall)
	sc.Step(`^a visitor uploads a 1200x900 photo$`, w.visitorUpload)
	sc.Step(`^I upload a text file named "([^"]*)"$`, func(name string) error {
		return w.uploadBytes(w.client, name, []byte("this is not an image at all"))
	})
	sc.Step(`^the stored image is smaller than (\d+) KB$`, w.storedUnder)
	sc.Step(`^its longest side is at most (\d+) px$`, w.longestSide)
	sc.Step(`^thumbnails of (\d+) and (\d+) px exist$`, w.thumbsExist)
	sc.Step(`^processing took less than (\d+) seconds$`, w.tookLess)
	sc.Step(`^both uploads return the same media id$`, w.sameMediaID)
	sc.Step(`^I add the product "([^"]*)" priced "([^"]*)" in category "([^"]*)" with option "([^"]*)" values "([^"]*)" and the uploaded photo$`, w.addProduct)
	sc.Step(`^I add the draft product "([^"]*)" priced "([^"]*)"$`, w.addDraft)
	sc.Step(`^the product "([^"]*)" has (\d+) variants$`, w.variantCount)
	sc.Step(`^a visitor opens "([^"]*)"$`, func(p string) error { return w.do(newClient(), "GET", p, nil) })
	sc.Step(`^another site posts a new product "([^"]*)"$`, func(name string) error {
		return w.postProduct(w.client, "http://evil.example", url.Values{"name": {name}, "price": {"1"}})
	})
	sc.Step(`^a new browser logs in as "([^"]*)" with "([^"]*)"$`, func(e, p string) error { return w.login(newClient(), e, p) })
	sc.Step(`^a new browser fails to log in as "([^"]*)" (\d+) times$`, func(e string, n int) error {
		for i := 0; i < n; i++ {
			if err := w.login(newClient(), e, "definitely wrong"); err != nil {
				return err
			}
		}
		return nil
	})
}

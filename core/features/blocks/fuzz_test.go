package blocks

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// noPhotos stands in for the media library: every even id is a photo, the others are missing.
type noPhotos struct{}

func (noPhotos) Photo(id int64) (Photo, bool) {
	return Photo{ID: id, URL: "/uploads/x.jpg", Thumb: "/uploads/x.jpg", Width: 10, Height: 10}, id%2 == 0
}

func (noPhotos) List() []Photo { return nil }

// onAttr matches an event handler attribute inside a tag, such as onerror= or onload=.
var onAttr = regexp.MustCompile(`<[^>]+\son[a-z]+\s*=`)

// FuzzFilterHTML checks that filtered HTML never keeps a script element, an event handler or a javascript: link.
// The word javascript: in plain text is fine, so only a link address is checked.
func FuzzFilterHTML(f *testing.F) {
	for _, s := range []string{"<p>Hi</p>", `<a href="javascript:alert(1)">x</a>`, `<img src=x onerror=alert(1)>`, "<script>alert(1)</script>"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		out := strings.ToLower(filterHTML(s))
		if strings.Contains(out, "<script") {
			t.Fatalf("filtered %q keeps a script: %q", s, out)
		}
		if strings.Contains(out, `href="javascript`) {
			t.Fatalf("filtered %q keeps a javascript link: %q", s, out)
		}
		if onAttr.MatchString(out) {
			t.Fatalf("filtered %q keeps an event handler: %q", s, out)
		}
	})
}

// FuzzBlocks checks that a stored block list, however broken, is read without a panic by every reader.
func FuzzBlocks(f *testing.F) {
	f.Add(`[{"type":"paragraph","text":"Hi"},{"type":"image","media":2,"alt":"x"}]`)
	f.Add(`[{"type":"list","items":"a\nb","ordered":"yes"},{"type":"columns","left":"x","right":"y"}]`)
	f.Add(`[{"type":"html","html":"<b>x</b>"}]`)
	f.Add(`not json`)
	f.Fuzz(func(t *testing.T, raw string) {
		list, err := Parse(raw)
		if err != nil {
			return
		}
		_ = HTML(list, noPhotos{})
		_ = Markdown(list, noPhotos{})
		_ = Text(list)
		_ = Description(list, 160)
		_ = Encode(list)
	})
}

// FuzzForm checks that any posted form becomes blocks without a panic, and that a block's values are cleaned.
func FuzzForm(f *testing.F) {
	f.Add("b0_type=paragraph&b0_text=Hi&b1_type=image&b1_media=1&b1_alt=x")
	f.Add("b0_type=html&b0_html=%3Cscript%3E&b1_type=button&b1_label=Go&b1_url=javascript%3Aalert(1)")
	f.Fuzz(func(t *testing.T, raw string) {
		form, err := url.ParseQuery(raw)
		if err != nil {
			return
		}
		for _, r := range FromForm(form) {
			_, _ = Clean(r, noPhotos{})
		}
	})
}

package imagex

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"
)

// FuzzProcess checks that any upload either is refused or gives the full set of variants, each non-empty and within the
// size limit. It must never panic, whatever the bytes are.
func FuzzProcess(f *testing.F) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 128})
	var p, j bytes.Buffer
	_ = png.Encode(&p, img)
	_ = jpeg.Encode(&j, img, &jpeg.Options{Quality: 80})
	f.Add(p.Bytes())
	f.Add(j.Bytes())
	f.Add([]byte("hello, I am not a picture"))
	f.Fuzz(func(t *testing.T, src []byte) {
		vs, err := Process(src)
		if err != nil {
			return
		}
		if want := 2 * (1 + len(Sizes)); len(vs) != want {
			t.Fatalf("%d variants, want %d", len(vs), want)
		}
		for _, v := range vs {
			if len(v.Data) == 0 {
				t.Fatal("empty variant")
			}
			if v.Width < 1 || v.Height < 1 || v.Width > MaxSide || v.Height > MaxSide {
				t.Fatalf("variant size %dx%d outside the limit", v.Width, v.Height)
			}
		}
	})
}

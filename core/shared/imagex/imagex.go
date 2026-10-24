// Package imagex turns an uploaded image into upright, compressed JPEG variants (pure Go).
// Standard: longest side ≤ 1600 px, target < 900 KB, never > 1200 KB; extra 800 and 400 px versions.
package imagex

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"

	_ "image/gif"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	MaxSide    = 1600
	TargetSize = 900 * 1024
	HardLimit  = 1200 * 1024
	MaxInput   = 15 << 20
	MaxPixels  = 60_000_000
)

// Sizes of the extra variants (longest side).
var Sizes = []int{800, 400}

// ErrNotImage is returned for anything that does not decode as JPEG, PNG, GIF or WebP.
var ErrNotImage = errors.New("not a supported image")

// ErrTooLarge is returned for images with more than MaxPixels pixels.
var ErrTooLarge = errors.New("image dimensions too large")

// Variant is one encoded output.
type Variant struct {
	Side          int // requested longest side; 0 = main image
	Width, Height int
	Data          []byte
}

// Process decodes src, fixes orientation, flattens transparency on white and encodes the variants.
func Process(src []byte) ([]Variant, error) {
	ct := http.DetectContentType(src)
	if ct != "image/jpeg" && ct != "image/png" && ct != "image/gif" && ct != "image/webp" {
		return nil, ErrNotImage
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, ErrNotImage
	}
	if cfg.Width*cfg.Height > MaxPixels {
		return nil, ErrTooLarge // decompression bomb guard
	}
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, ErrNotImage
	}
	// Resize first, then rotate the small image: much faster than rotating a 12 MP photo.
	main := fit(img, MaxSide)
	if ct == "image/jpeg" {
		main = orient(main, jpegOrientation(src))
	}
	out := []Variant{}
	data, err := encodeUnder(main)
	if err != nil {
		return nil, err
	}
	out = append(out, Variant{0, main.Bounds().Dx(), main.Bounds().Dy(), data})
	for _, side := range Sizes {
		v := fit(main, side)
		b, err := encode(v, 80)
		if err != nil {
			return nil, err
		}
		out = append(out, Variant{side, v.Bounds().Dx(), v.Bounds().Dy(), b})
	}
	return out, nil
}

// FitDims returns the size of a w×h picture scaled so that its longest side is at most side. A smaller picture keeps
// its size. The media library uses it to give the size of the 800 px copy.
func FitDims(w, h, side int) (int, int) {
	if w <= side && h <= side {
		return w, h
	}
	if w >= h {
		return side, h * side / w
	}
	return w * side / h, side
}

// fit scales img down so its longest side is ≤ side, drawing onto white (no alpha in JPEG).
func fit(img image.Image, side int) *image.RGBA {
	b := img.Bounds()
	w, h := FitDims(b.Dx(), b.Dy(), side)
	dst := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
	} else {
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	}
	return dst
}

// encodeUnder lowers quality 85 → 60, then shrinks the image, until it is under TargetSize.
func encodeUnder(img *image.RGBA) ([]byte, error) {
	for {
		var last []byte
		for q := 85; q >= 60; q -= 10 {
			b, err := encode(img, q)
			if err != nil {
				return nil, err
			}
			if len(b) <= TargetSize {
				return b, nil
			}
			last = b
		}
		side := max(img.Bounds().Dx(), img.Bounds().Dy()) * 85 / 100
		if side < 400 {
			if len(last) <= HardLimit {
				return last, nil
			}
			return nil, errors.New("image cannot be compressed under the size limit")
		}
		img = fit(img, side)
	}
}

func encode(img image.Image, q int) ([]byte, error) {
	var buf bytes.Buffer
	err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: q})
	return buf.Bytes(), err
}

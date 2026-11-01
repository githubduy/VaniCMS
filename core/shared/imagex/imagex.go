// Package imagex turns an uploaded image into upright, compressed variants (pure Go): JPEG for every browser, and WebP
// (encoded by libwebp transpiled to Go). Standard: longest side ≤ 1600 px, JPEG target < 900 KB, never > 1200 KB;
// extra 800 and 400 px versions. It also turns and crops a stored photo.
package imagex

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"net/http"

	_ "image/gif"
	_ "image/png"

	"github.com/gen2brain/webp"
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

// webpQuality is the quality of the WebP copies.
const webpQuality = 80

// ErrNotImage is returned for anything that does not decode as JPEG, PNG, GIF or WebP.
var ErrNotImage = errors.New("not a supported image")

// ErrTooLarge is returned for images with more than MaxPixels pixels.
var ErrTooLarge = errors.New("image dimensions too large")

// Formats of the variants.
const (
	JPEG = "jpeg"
	WebP = "webp"
)

// Variant is one encoded output.
type Variant struct {
	Side          int    // requested longest side; 0 = main image
	Format        string // JPEG or WebP
	Width, Height int
	Data          []byte
}

// Process decodes src, fixes orientation, flattens transparency on white and encodes the variants.
// Speed: BenchmarkProcessLargePhoto (imagex_test.go) and the "processing took less than 3 seconds" step of the
// "A large photo is compressed to the size standard" scenario (core/tests/features/media.feature). Re-check both after
// changing the resize or encode steps below.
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
	return variants(main)
}

// ProcessImage makes the variants of a picture that is already upright, such as a stored photo after a turn or a crop.
func ProcessImage(img image.Image) ([]Variant, error) {
	return variants(fit(img, MaxSide))
}

// Decode reads a picture of any supported format.
func Decode(src []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, ErrNotImage
	}
	return img, nil
}

// variants encodes the main picture (JPEG under the size target, and WebP) and the smaller copies of both formats.
// WebP does not depend on the JPEG output, so the two encoders run side by side. The WebP encoder is the slowest
// step (about 0.3 s for the main picture on the development PC); measure it with BenchmarkProcessLargePhoto before
// and after any change here.
func variants(main *image.RGBA) ([]Variant, error) {
	smaller := make([]*image.RGBA, len(Sizes))
	for i, side := range Sizes {
		smaller[i] = fit(main, side)
	}
	type result struct {
		vs  []Variant
		err error
	}
	done := make(chan result, 1)
	go func() {
		vs, err := webpVariants(main, smaller)
		done <- result{vs, err}
	}()
	out, err := jpegVariants(main, smaller)
	r := <-done
	if err != nil {
		return nil, err
	}
	if r.err != nil {
		return nil, r.err
	}
	return append(out, r.vs...), nil
}

// jpegVariants encodes the main picture under the size target, then the smaller copies at quality 80.
func jpegVariants(main *image.RGBA, smaller []*image.RGBA) ([]Variant, error) {
	w, h := main.Bounds().Dx(), main.Bounds().Dy()
	data, err := encodeUnder(main)
	if err != nil {
		return nil, err
	}
	out := []Variant{{0, JPEG, w, h, data}}
	for i, side := range Sizes {
		v := smaller[i]
		b, err := encode(v, 80)
		if err != nil {
			return nil, err
		}
		out = append(out, Variant{side, JPEG, v.Bounds().Dx(), v.Bounds().Dy(), b})
	}
	return out, nil
}

// webpVariants encodes the main picture and the smaller copies as WebP.
func webpVariants(main *image.RGBA, smaller []*image.RGBA) ([]Variant, error) {
	w, h := main.Bounds().Dx(), main.Bounds().Dy()
	wp, err := encodeWebP(main)
	if err != nil {
		return nil, err
	}
	out := []Variant{{0, WebP, w, h, wp}}
	for i, side := range Sizes {
		v := smaller[i]
		wb, err := encodeWebP(v)
		if err != nil {
			return nil, err
		}
		out = append(out, Variant{side, WebP, v.Bounds().Dx(), v.Bounds().Dy(), wb})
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

// Rotate turns img a quarter turn: clockwise when cw is true, counter-clockwise otherwise.
func Rotate(img image.Image, cw bool) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dy(), b.Dx()))
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := img.At(b.Min.X+x, b.Min.Y+y)
			if cw {
				dst.Set(b.Dy()-1-y, x, c)
			} else {
				dst.Set(y, b.Dx()-1-x, c)
			}
		}
	}
	return dst
}

// Crop returns the part of img inside r, clipped to the picture.
func Crop(img image.Image, r image.Rectangle) *image.RGBA {
	r = r.Intersect(img.Bounds())
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), img, r.Min, draw.Src)
	return dst
}

// CropBox returns the largest box of the given aspect (width ÷ height) that fits a w×h picture and is centred on the
// point fx, fy, in percent. The box moves inside the picture when the point is near an edge. A ratio of 0 keeps the
// whole picture.
func CropBox(w, h int, ratio, fx, fy float64) image.Rectangle {
	if ratio <= 0 {
		return image.Rect(0, 0, w, h)
	}
	bw, bh := float64(w), float64(h)
	if bw/bh > ratio {
		bw = bh * ratio
	} else {
		bh = bw / ratio
	}
	cx, cy := pct(fx)/100*float64(w), pct(fy)/100*float64(h)
	x0 := math.Min(math.Max(cx-bw/2, 0), float64(w)-bw)
	y0 := math.Min(math.Max(cy-bh/2, 0), float64(h)-bh)
	return image.Rect(round(x0), round(y0), round(x0+bw), round(y0+bh))
}

// FreeBox turns a box given in percent of a w×h picture (left, top, width, height) into a rectangle inside it.
func FreeBox(w, h int, x, y, bw, bh float64) image.Rectangle {
	x0, y0 := pct(x)/100*float64(w), pct(y)/100*float64(h)
	x1 := math.Min(x0+pct(bw)/100*float64(w), float64(w))
	y1 := math.Min(y0+pct(bh)/100*float64(h), float64(h))
	return image.Rect(round(x0), round(y0), round(x1), round(y1))
}

// pct keeps a percentage between 0 and 100.
func pct(v float64) float64 { return math.Max(0, math.Min(100, v)) }

func round(v float64) int { return int(math.Round(v)) }

// fit scales img down so its longest side is ≤ side, drawing onto white (no alpha in JPEG). It uses approximate
// bilinear resampling: about 14× faster than CatmullRom on a 12 MP photo, at some cost in sharpness.
func fit(img image.Image, side int) *image.RGBA {
	b := img.Bounds()
	w, h := FitDims(b.Dx(), b.Dy(), side)
	dst := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{color.White}, image.Point{}, draw.Src)
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
	} else {
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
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

func encodeWebP(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := webp.Encode(&buf, img, webp.Options{Quality: webpQuality})
	return buf.Bytes(), err
}

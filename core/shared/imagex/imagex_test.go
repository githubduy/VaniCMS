package imagex

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"
)

func TestProcessTransparentPNGBecomesWhiteJPEG(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3000, 1000)) // fully transparent
	var buf bytes.Buffer
	_ = png.Encode(&buf, src)
	vs, err := Process(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if vs[0].Width != 1600 || vs[0].Height != 533 {
		t.Fatalf("main %dx%d", vs[0].Width, vs[0].Height)
	}
	img, _ := jpeg.Decode(bytes.NewReader(vs[0].Data))
	r, g, b, _ := img.At(10, 10).RGBA()
	if r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Fatal("transparent area should be white")
	}
	if vs[2].Side != 400 || vs[2].Width != 400 {
		t.Fatalf("thumb %+v", vs[2].Width)
	}
}

func TestProcessRejectsText(t *testing.T) {
	if _, err := Process([]byte("hello, I am not a picture")); err != ErrNotImage {
		t.Fatalf("got %v", err)
	}
}

// exifJPEG builds a JPEG with an APP1 EXIF segment carrying orientation o.
func exifJPEG(t *testing.T, w, h, o int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var j bytes.Buffer
	_ = jpeg.Encode(&j, img, nil)
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")
	binary.BigEndian.PutUint16(tiff[18:], uint16(o))
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(seg)+2))
	b := j.Bytes()
	out := append([]byte{}, b[:2]...)
	out = append(out, app1...)
	out = append(out, seg...)
	return append(out, b[2:]...)
}

func TestOrientationRotatesPortraitPhoto(t *testing.T) {
	src := exifJPEG(t, 200, 100, 6) // camera held upright: stored landscape, display portrait
	if o := jpegOrientation(src); o != 6 {
		t.Fatalf("orientation %d", o)
	}
	vs, err := Process(src)
	if err != nil {
		t.Fatal(err)
	}
	if vs[0].Width != 100 || vs[0].Height != 200 {
		t.Fatalf("want 100x200, got %dx%d", vs[0].Width, vs[0].Height)
	}
}

// largePhoto builds a 4000×3000 JPEG of about 8 MB, the photo of the "A large photo is compressed to the size
// standard" scenario in core/tests/features/media.feature.
func largePhoto(t testing.TB) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4000, 3000))
	r := rand.New(rand.NewSource(1))
	for y := 0; y < 3000; y++ {
		for x := 0; x < 4000; x++ {
			n := uint8(r.Intn(40))
			img.Set(x, y, color.RGBA{uint8(x/16) + n, uint8(y/12) + n, 128, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// BenchmarkProcessLargePhoto times Process on the large photo. Run it with:
//
//	go test -run=^$ -bench=ProcessLargePhoto ./shared/imagex/
//
// Before the speed-up (CatmullRom resize, encoders in sequence) it took about 2.1 s on the development PC; after it,
// about 1 s. The "processing took less than 3 seconds" step of media.feature checks the same work through the upload.
func BenchmarkProcessLargePhoto(b *testing.B) {
	src := largePhoto(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		vs, err := Process(src)
		if err != nil {
			b.Fatal(err)
		}
		if vs[0].Width != 1600 || len(vs) != 6 {
			b.Fatalf("unexpected variants: %d, main %dx%d", len(vs), vs[0].Width, vs[0].Height)
		}
	}
}

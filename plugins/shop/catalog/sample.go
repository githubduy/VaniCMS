// Sample product packs for a new Web Shop. The owner loads one from the empty product list to see the store with
// realistic data, then edits or deletes the products. A pack loads only when no product exists yet, and it sets the
// store currency to the one the pack's prices are written in.
package catalog

import (
	"context"
	"embed"
	"errors"
	"fmt"
)

//go:embed assets/sample/*.jpg
var samplePhotoFS embed.FS

// samplePhotos names the photo of each product of a pack, by product code. The photos are Wikimedia Commons images,
// credited in assets/sample/CREDITS.md. The owner's own photos replace them later.
var samplePhotos = map[string]string{
	"HB-M8-A2":      "hex-bolt.jpg",
	"NUT-M8-A2":     "hex-nut.jpg",
	"BRG-6204-2RS":  "ball-bearing.jpg",
	"CYL-25-100":    "pneumatic-cylinder.jpg",
	"PF-8-M5":       "push-in-fitting.jpg",
	"TB-2.5-GY":     "terminal-block.jpg",
	"GRS-NLGI2-400": "grease.jpg",
	"TW-12-100":     "torque-wrench.jpg",
	"BRK-6061-CNC":  "machined-bracket.jpg",
}

// samplePhotoCredits is the credit each bundled photo carries, as the licence asks for it (see assets/sample/CREDITS.md).
var samplePhotoCredits = map[string]string{
	"hex-bolt.jpg":           "Dietmar Rabich, CC BY-SA 4.0",
	"hex-nut.jpg":            "MH, public domain",
	"ball-bearing.jpg":       "R. Henrik Nilsson, CC BY 4.0",
	"pneumatic-cylinder.jpg": "Mixabest, CC BY-SA 3.0",
	"push-in-fitting.jpg":    "Peter Southwood, CC0",
	"terminal-block.jpg":     "S.J. de Waard, CC BY 2.5",
	"grease.jpg":             "Bryn Pinzgauer, CC BY 2.0",
	"torque-wrench.jpg":      "Heron2, CC BY-SA 3.0",
	"machined-bracket.jpg":   "Mike1024, public domain",
}

// SamplePhoto is one product photo the admin page uploads before it loads a pack.
type SamplePhoto struct {
	SKU, File string
}

// SamplePhotoList returns the photos of a pack's products, in the pack's order.
func SamplePhotoList(pack string) []SamplePhoto {
	var out []SamplePhoto
	for _, sp := range samplePacks[pack].Products {
		if f, ok := samplePhotos[sp.SKU]; ok {
			out = append(out, SamplePhoto{SKU: sp.SKU, File: f})
		}
	}
	return out
}

// SamplePhotoBytes returns one bundled sample photo. It is an error for a name that is not a sample photo.
func SamplePhotoBytes(file string) ([]byte, error) {
	for _, f := range samplePhotos {
		if f == file {
			return samplePhotoFS.ReadFile("assets/sample/" + file)
		}
	}
	return nil, ErrSampleUnknown
}

// ErrSampleNotEmpty is returned when the product list already holds products.
var ErrSampleNotEmpty = errors.New("the product list is not empty")

// ErrSampleUnknown is returned for a pack name that does not exist.
var ErrSampleUnknown = errors.New("unknown sample pack")

// sampleProduct is one product of a pack. Price is written in major units of the pack's currency, e.g. "0.45" or
// "250000", and Stock is the shared stock of the product.
type sampleProduct struct {
	Name, Category, Description string
	Price                       string
	Stock                       int64
	SKU, Unit, Specs            string
}

// samplePack is a set of products in one currency.
type samplePack struct {
	Currency string
	Products []sampleProduct
}

// samplePacks are the packs the product list offers, by name. The industrial pack is in English, the flower pack in
// Vietnamese.
var samplePacks = map[string]samplePack{
	"industrial": {Currency: "USD", Products: []sampleProduct{
		{"M8 Hex Bolt, Stainless 304", "Fasteners", "DIN 933 hex head bolt in A2-70 stainless steel. Sold per piece.", "0.45", 2400,
			"HB-M8-A2", "pc", "Standard: DIN 933\nThread: M8 x 1.25\nMaterial: A2-70 stainless steel\nHead: hex, 13 mm across flats\nLength: 30 mm"},
		{"Ball Bearing 6204-2RS", "Bearings", "Deep groove ball bearing, 20 x 47 x 14 mm, with rubber seals on both sides.", "3.80", 320,
			"BRG-6204-2RS", "pc", "Type: deep groove ball bearing\nBore: 20 mm\nOuter diameter: 47 mm\nWidth: 14 mm\nSeals: rubber, both sides (2RS)"},
		{"Pneumatic Cylinder 25 mm", "Pneumatics", "Double acting cylinder, 25 mm bore and 100 mm stroke. Sold per piece.", "48.00", 12,
			"CYL-25-100", "pc", "Action: double acting\nBore: 25 mm\nStroke: 100 mm"},
		{"Machined Aluminium Bracket", "Custom machining", "CNC milled bracket in 6061-T6 aluminium. Sold per piece.", "12.50", 85,
			"BRK-6061-CNC", "pc", "Material: 6061-T6 aluminium\nProcess: CNC milling"},
		{"Hex Nut M8, Stainless 304", "Fasteners", "DIN 934 hex nut in A2-70 stainless steel. Sold per piece.", "0.20", 4000,
			"NUT-M8-A2", "pc", "Standard: DIN 934\nThread: M8 x 1.25\nMaterial: A2-70 stainless steel\nAcross flats: 13 mm"},
		{"Push-in Fitting 8 mm", "Pneumatics", "Straight push-in fitting for 8 mm polyurethane tube. Sold per piece.", "2.90", 600,
			"PF-8-M5", "pc", "Tube outside diameter: 8 mm\nThread: M5"},
		{"Terminal Block 2.5 mm²", "Electrical", "Feed-through screw terminal block, 2.5 mm² conductors, grey. Sold per piece.", "0.85", 900,
			"TB-2.5-GY", "pc", "Conductor cross-section: 2.5 mm²\nColour: grey\nMounting: 35 mm DIN rail"},
		{"Grease Cartridge NLGI 2", "Lubricants", "Lithium multi-purpose grease, NLGI 2, 400 g cartridge. Sold per cartridge.", "9.90", 80,
			"GRS-NLGI2-400", "cartridge", "Grade: NLGI 2\nBase: lithium\nNet weight: 400 g"},
		{"Torque Wrench 1/2 in, 20–100 Nm", "Hand tools", "Click-type torque wrench with a 1/2 in square drive. Sold per piece.", "85.00", 6,
			"TW-12-100", "pc", "Drive: 1/2 in square\nRange: 20–100 Nm\nType: click"},
	}},
	"flower": {Currency: "VND", Products: []sampleProduct{
		{"Hoa hồng đỏ (10 bông)", "Hoa tươi", "Bó 10 bông hồng đỏ tươi.", "250000", 30, "", "bó", ""},
		{"Giỏ trái cây nhập khẩu", "Giỏ trái cây", "Giỏ trái cây tươi, chọn theo mùa.", "690000", 15, "", "giỏ", ""},
		{"Lan hồ điệp trắng (chậu)", "Cây cảnh", "Chậu lan hồ điệp trắng với một cành hoa.", "420000", 10, "", "chậu", ""},
		{"Hướng dương (5 bông)", "Hoa tươi", "Bó 5 bông hướng dương tươi.", "180000", 20, "", "bó", ""},
	}},
}

// sampleNoticeKey is the shop setting that records the owner refused the sample notice on the site home.
const sampleNoticeKey = "sample_notice_dismissed"

// needsSampleNotice reports whether the site home should point the owner at the sample packs: the product list is
// empty and the owner has not refused the notice.
func (s *Shop) needsSampleNotice(ctx context.Context) bool {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_products`).Scan(&n); err != nil || n > 0 {
		return false
	}
	var dismissed string
	_ = s.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE owner = 'shop' AND key = ?`, sampleNoticeKey).Scan(&dismissed)
	return dismissed == ""
}

// dismissSampleNotice records that the owner refused the sample notice. It stays hidden until the setting is cleared.
func (s *Shop) dismissSampleNotice(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO settings (owner, key, value) VALUES ('shop', ?, '1')
		ON CONFLICT (owner, key) DO UPDATE SET value = excluded.value`, sampleNoticeKey)
	return err
}

// LoadSample adds the products of a pack and sets the store currency to the pack's. photos maps a product code to the
// media id of its uploaded photo; a product without one has no photo. It returns the number of products added. Each
// product goes through Save, one transaction per product; a failure part-way leaves the products saved before it.
func (s *Shop) LoadSample(ctx context.Context, pack string, photos map[string]int64) (int, error) {
	p, ok := samplePacks[pack]
	if !ok {
		return 0, ErrSampleUnknown
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_products`).Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, ErrSampleNotEmpty
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO settings (owner, key, value) VALUES ('shop', 'currency', ?)
		ON CONFLICT (owner, key) DO UPDATE SET value = excluded.value`, p.Currency); err != nil {
		return 0, err
	}
	cur := CurrencyOf(p.Currency)
	for _, sp := range p.Products {
		price, ok := cur.ParseAmount(sp.Price)
		if !ok {
			return 0, fmt.Errorf("sample price %q is not a %s amount", sp.Price, p.Currency)
		}
		stock := sp.Stock
		var media []int64
		var credits map[int64]string
		if id := photos[sp.SKU]; id > 0 {
			media = []int64{id}
			credits = map[int64]string{id: "Photo: " + samplePhotoCredits[samplePhotos[sp.SKU]] + ", Wikimedia Commons"}
		}
		if _, err := s.Save(ctx, 0, Input{Name: sp.Name, Description: sp.Description, Category: sp.Category,
			Status: "published", Price: price, Stock: &stock, SKU: sp.SKU, Unit: sp.Unit, Specs: sp.Specs, MediaIDs: media, MediaCredits: credits}); err != nil {
			return 0, err
		}
	}
	return len(p.Products), nil
}

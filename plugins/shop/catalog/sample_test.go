package catalog

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/vanicms/vanicms/core/shared/sqlitex"
)

// TestSamplePacksParse checks that every price of every pack reads in the pack's currency, and that no pack repeats a
// product name.
func TestSamplePacksParse(t *testing.T) {
	for name, pack := range samplePacks {
		cur := CurrencyOf(pack.Currency)
		seen := map[string]bool{}
		for _, sp := range pack.Products {
			if _, ok := cur.ParseAmount(sp.Price); !ok {
				t.Errorf("%s: price %q does not read as %s", name, sp.Price, pack.Currency)
			}
			if seen[sp.Name] {
				t.Errorf("%s: product %q is listed twice", name, sp.Name)
			}
			seen[sp.Name] = true
		}
	}
}

// newSampleShop opens an empty shop database with the shop migrations and the settings table of the core.
func newSampleShop(t *testing.T) *Shop {
	t.Helper()
	db, err := sqlitex.Open(filepath.Join(t.TempDir(), "shop.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	// The core's tables that the shop reads, with the columns the shop uses.
	if _, err := db.Exec(`CREATE TABLE settings (owner TEXT NOT NULL DEFAULT 'core', key TEXT NOT NULL, value TEXT NOT NULL,
		PRIMARY KEY (owner, key));
		CREATE TABLE media (id INTEGER PRIMARY KEY, deleted_at TEXT);
		CREATE TABLE media_usage (media_id INTEGER NOT NULL, owner TEXT NOT NULL, entity_id INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := sqlitex.MigrateMap(db, "shop", Migrations); err != nil {
		t.Fatal(err)
	}
	return &Shop{DB: db}
}

func TestLoadSampleIndustrial(t *testing.T) {
	s := newSampleShop(t)
	ctx := context.Background()
	n, err := s.LoadSample(ctx, "industrial", nil)
	if err != nil {
		t.Fatal(err)
	}
	if n != 9 {
		t.Fatalf("added %d products, want 9", n)
	}
	var price int64
	if err := s.DB.QueryRow(`SELECT price FROM shop_products WHERE name = 'M8 Hex Bolt, Stainless 304'`).Scan(&price); err != nil {
		t.Fatal(err)
	}
	if price != 45 { // USD minor units: 0.45
		t.Fatalf("price %d, want 45 cents", price)
	}
	var variants int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM shop_variants`).Scan(&variants); err != nil {
		t.Fatal(err)
	}
	if variants != 9 { // one variant per product without options
		t.Fatalf("%d variants, want 9", variants)
	}
	if cur := s.Currency(ctx); cur.Code != "USD" {
		t.Fatalf("store currency %s, want USD", cur.Code)
	}
}

func TestLoadSampleOnlyIntoEmptyList(t *testing.T) {
	s := newSampleShop(t)
	ctx := context.Background()
	if _, err := s.LoadSample(ctx, "flower", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadSample(ctx, "industrial", nil); err != ErrSampleNotEmpty {
		t.Fatalf("second load: got %v, want ErrSampleNotEmpty", err)
	}
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM shop_products`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("%d products after a refused load, want 4", n)
	}
}

func TestLoadSampleFlowerKeepsVietnameseNames(t *testing.T) {
	s := newSampleShop(t)
	ctx := context.Background()
	if _, err := s.LoadSample(ctx, "flower", nil); err != nil {
		t.Fatal(err)
	}
	var price int64
	err := s.DB.QueryRow(`SELECT price FROM shop_products WHERE name = ?`, "Giỏ trái cây nhập khẩu").Scan(&price)
	if err == sql.ErrNoRows {
		t.Fatal("flower product not found by its Vietnamese name")
	}
	if err != nil {
		t.Fatal(err)
	}
	if price != 690000 { // VND has no minor units
		t.Fatalf("price %d, want 690000", price)
	}
	if cur := s.Currency(ctx); cur.Code != "VND" {
		t.Fatalf("store currency %s, want VND", cur.Code)
	}
}

func TestLoadSampleUnknownPack(t *testing.T) {
	s := newSampleShop(t)
	if _, err := s.LoadSample(context.Background(), "furniture", nil); err != ErrSampleUnknown {
		t.Fatalf("got %v, want ErrSampleUnknown", err)
	}
}

// TestSamplePhotosBundled checks that every photo the industrial pack names is bundled, and that each product of the
// pack with a photo is listed for upload.
func TestSamplePhotosBundled(t *testing.T) {
	list := SamplePhotoList("industrial")
	if len(list) != 9 {
		t.Fatalf("%d photos listed, want 9", len(list))
	}
	for _, ph := range list {
		if _, err := SamplePhotoBytes(ph.File); err != nil {
			t.Errorf("photo %s of %s is not bundled: %v", ph.File, ph.SKU, err)
		}
	}
	if _, err := SamplePhotoBytes("../admin.go"); err != ErrSampleUnknown {
		t.Errorf("a file outside the sample photos is served: %v", err)
	}
}

// TestSamplePhotoIDsSkipsJunk checks that the photo pairs read back as product code and media id, and bad pairs drop.
func TestSamplePhotoIDsSkipsJunk(t *testing.T) {
	got := samplePhotoIDs([]string{"HB-M8-A2:12", "NUT:x", "PF-8-M5:0", "bad", "TB-2.5-GY:7"})
	if len(got) != 2 || got["HB-M8-A2"] != 12 || got["TB-2.5-GY"] != 7 {
		t.Fatalf("samplePhotoIDs = %v", got)
	}
}

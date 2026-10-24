package sqlitex

import (
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestMigrateAppliesOncePerOwner(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files := fstest.MapFS{
		"m/001_a.sql": {Data: []byte("CREATE TABLE a (id INTEGER);")},
		"m/002_b.sql": {Data: []byte("CREATE TABLE b (id INTEGER);")},
	}
	got, err := Migrate(db, "core", files, "m")
	if err != nil || len(got) != 2 {
		t.Fatalf("first run: %v %v", got, err)
	}
	got, err = Migrate(db, "core", files, "m")
	if err != nil || len(got) != 0 {
		t.Fatalf("second run should apply nothing: %v %v", got, err)
	}
	// Another owner tracks its own migrations independently.
	shop := fstest.MapFS{"s/001_a.sql": {Data: []byte("CREATE TABLE shop_a (id INTEGER);")}}
	if got, err = Migrate(db, "shop", shop, "s"); err != nil || len(got) != 1 {
		t.Fatalf("shop: %v %v", got, err)
	}
}

func TestMigrateRollsBackFailedFile(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	files := fstest.MapFS{"m/001_bad.sql": {Data: []byte("CREATE TABLE ok (id INTEGER); NOT SQL;")}}
	if _, err := Migrate(db, "core", files, "m"); err == nil {
		t.Fatal("expected error")
	}
	var n int
	_ = db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='ok'`).Scan(&n)
	if n != 0 {
		t.Fatal("table from failed migration should be rolled back")
	}
}

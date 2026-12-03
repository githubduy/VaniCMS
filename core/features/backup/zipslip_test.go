package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestStageRefusesEscapingEntries(t *testing.T) {
	for _, name := range []string{"../evil", "uploads/../../evil", "/abs", "uploads/..", `uploads\..\evil`, "C:/x", "other/file"} {
		dir := t.TempDir()
		zp := filepath.Join(dir, "b.zip")
		f, _ := os.Create(zp)
		zw := zip.NewWriter(f)
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte("x"))
		_ = zw.Close()
		_ = f.Close()
		data := filepath.Join(dir, "data")
		_ = os.Mkdir(data, 0o750)
		if err := Stage(zp, data); err == nil {
			t.Errorf("%q accepted", name)
		}
		if _, err := os.Stat(filepath.Join(dir, "evil")); err == nil {
			t.Errorf("%q wrote outside the data folder", name)
		}
	}
}

func TestStageRefusesSymlinkEntry(t *testing.T) {
	dir := t.TempDir()
	zp := filepath.Join(dir, "b.zip")
	f, _ := os.Create(zp)
	zw := zip.NewWriter(f)
	h := &zip.FileHeader{Name: "uploads/link"}
	h.SetMode(os.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(h)
	_, _ = w.Write([]byte("/etc/passwd"))
	_ = zw.Close()
	_ = f.Close()
	data := filepath.Join(dir, "data")
	_ = os.Mkdir(data, 0o750)
	if err := Stage(zp, data); err == nil {
		t.Fatal("symlink entry accepted")
	}
}

func TestSafeJoin(t *testing.T) {
	root := t.TempDir()
	if _, err := safeJoin(root, "uploads/../../x"); err == nil {
		t.Fatal("escape accepted")
	}
	if p, err := safeJoin(root, "uploads/a/b.png"); err != nil || p != filepath.Join(root, "uploads", "a", "b.png") {
		t.Fatalf("got %q, %v", p, err)
	}
}

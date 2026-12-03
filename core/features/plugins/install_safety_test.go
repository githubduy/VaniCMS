package plugins

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestZipPluginIDRefusesTraversal(t *testing.T) {
	for _, name := range []string{"../evil/vani-evil", "/abs/vani-abs", "a/../vani-a", `a\b/vani-a`, "Bad_ID/vani-Bad_ID", "a/b/vani-a"} {
		data := zipOf(map[string]string{name: "x"})
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatal(err)
		}
		if id, err := zipPluginID(zr); err == nil {
			t.Errorf("%q accepted with id %q", name, id)
		}
	}
}

func TestEntryPathStaysInside(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"x/../../evil", "x/..", "x/", "/etc/passwd", `x/a\b`, "x/a:b", "x/y/z", "evil"} {
		if p, err := entryPath(dir, name); err == nil {
			t.Errorf("%q accepted as %q", name, p)
		}
	}
	p, err := entryPath(dir, "x/vani-x")
	if err != nil || p != filepath.Join(dir, "vani-x") {
		t.Fatalf("got %q, %v", p, err)
	}
}

func TestExtractRefusesEscapingName(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("x/../../escape")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := extract(zr, filepath.Join(root, "plug")); err == nil {
		t.Fatal("extract accepted an escaping name")
	}
	if _, err := os.Stat(filepath.Join(root, "escape")); err == nil {
		t.Fatal("a file was written outside the plugin folder")
	}
}

func TestUninstallRefusesBadID(t *testing.T) {
	m := &Manager{Dir: t.TempDir()}
	for _, id := range []string{"..", "../x", "a/b", "A", "", "a b"} {
		if err := m.Uninstall(id); err == nil || err == errUninstallFirst {
			t.Errorf("id %q: err %v", id, err)
		}
	}
}

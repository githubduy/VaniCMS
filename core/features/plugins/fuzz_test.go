package plugins

import (
	"archive/zip"
	"bytes"
	"testing"
)

// FuzzZipLayout checks that a plugin zip is read without a panic, and that an accepted plugin id is always a plain
// folder name, so an install can never write outside the plugins folder.
func FuzzZipLayout(f *testing.F) {
	f.Add(zipOf(map[string]string{"hooktest/vani-hooktest": "x"}))
	f.Add(zipOf(map[string]string{"vani-hooktest": "x"}))
	f.Add(zipOf(map[string]string{"../evil/vani-evil": "x"}))
	f.Add([]byte("not a zip"))
	f.Fuzz(func(t *testing.T, data []byte) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		id, err := zipPluginID(zr)
		if err == nil && !installIDRe.MatchString(id) {
			t.Fatalf("accepted plugin id %q", id)
		}
	})
}

// zipOf builds a zip in memory from file name and content pairs, for the seeds.
func zipOf(files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// Installing a plugin from a zip. The zip holds one folder named after the plugin, and in it the program vani-<id>.
// Only that folder is unpacked; the program must answer --manifest with the same id and the protocol this core speaks.
package plugins

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/vanicms/vanicms/sdk"
)

// Install limits: a plugin is a program and its files, far below these.
const (
	maxInstallBytes = 100 << 20
	maxInstallFiles = 50
)

var installIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// InstallError is a refused install. Key is the translation key of the message to show.
type InstallError struct {
	Key    string
	Detail error
}

func (e *InstallError) Error() string {
	if e.Detail != nil {
		return e.Key + ": " + e.Detail.Error()
	}
	return e.Key
}

// Installed is a plugin that was installed. It starts at the next start.
type Installed struct {
	ID   string
	Name string
}

// Install unpacks a plugin zip into the plugins folder and switches the plugin on. It does not start the plugin.
func (m *Manager) Install(src io.ReaderAt, size int64) (Installed, error) {
	zr, err := zip.NewReader(src, size)
	if err != nil {
		return Installed{}, &InstallError{Key: "plugins.install.notzip", Detail: err}
	}
	id, err := zipPluginID(zr)
	if err != nil {
		return Installed{}, err
	}
	if !installIDRe.MatchString(id) { // zipPluginID checks this too; the path below is built only from a checked id
		return Installed{}, &InstallError{Key: "plugins.install.badid"}
	}
	target := filepath.Join(m.Dir, id)
	if _, err := os.Stat(target); err == nil {
		return Installed{}, &InstallError{Key: "plugins.install.exists"}
	}
	stage, err := os.MkdirTemp(m.Dir, "."+id+"-install-")
	if err != nil {
		return Installed{}, err
	}
	defer os.RemoveAll(stage)
	folder := filepath.Join(stage, id)
	if err := extract(zr, folder); err != nil {
		return Installed{}, err
	}
	exe := programIn(folder, id)
	if exe == "" {
		return Installed{}, &InstallError{Key: "plugins.install.layout"}
	}
	mf, err := manifestOf(exe)
	if err == nil && (mf.ID != id || mf.Protocol != sdk.ProtocolVersion) {
		err = fmt.Errorf("id %q, protocol %d (core speaks %d)", mf.ID, mf.Protocol, sdk.ProtocolVersion)
	}
	if err != nil {
		return Installed{}, &InstallError{Key: "plugins.install.badplugin", Detail: err}
	}
	if err := os.Rename(folder, target); err != nil {
		return Installed{}, err
	}
	if _, err := m.DB.Exec(`INSERT INTO plugins (id, enabled, version, name) VALUES (?, 1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET enabled = 1, version = excluded.version, name = excluded.name`, id, mf.Version, mf.Name); err != nil {
		return Installed{}, err
	}
	return Installed{ID: id, Name: mf.Name}, nil
}

// zipPluginID checks the layout of a plugin zip and returns the plugin id: every file sits directly in one folder
// named after the id, and the folder holds the program. Anything else is refused before a byte is written.
func zipPluginID(zr *zip.Reader) (string, error) {
	layout := &InstallError{Key: "plugins.install.layout"}
	var id string
	var total uint64
	var files int
	var program bool
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		parts := strings.Split(f.Name, "/")
		if len(parts) != 2 || f.Mode()&fs.ModeSymlink != 0 {
			return "", layout
		}
		if id == "" {
			id = parts[0]
		} else if parts[0] != id {
			return "", layout
		}
		name := parts[1]
		if name == "" || name == "." || name == ".." || strings.Contains(name, `\`) {
			return "", layout
		}
		if name == "vani-"+id || name == "vani-"+id+".exe" {
			program = true
		}
		total += f.UncompressedSize64
		files++
	}
	if id == "" || !program {
		return "", layout
	}
	if !installIDRe.MatchString(id) {
		return "", &InstallError{Key: "plugins.install.badid"}
	}
	if total > maxInstallBytes {
		return "", &InstallError{Key: "plugins.install.size"}
	}
	if files > maxInstallFiles {
		return "", layout
	}
	return id, nil
}

// extract writes the files of the zip into dir. Only the names checked by zipPluginID get here.
func extract(zr *zip.Reader, dir string) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		// Files are used only by the user running VaniCMS, so no group or other access; the program needs execute.
		mode := os.FileMode(0o600)
		name := path.Base(f.Name)
		if strings.HasPrefix(name, "vani-") {
			mode = 0o700
		}
		dst, err := entryPath(dir, f.Name)
		if err != nil {
			return err
		}
		if err := copyEntry(f, dst, mode); err != nil {
			return err
		}
	}
	return nil
}

// entryPath returns where a zip entry goes: directly in dir. A name with a folder part other than the plugin folder,
// "..", a backslash, a drive or an absolute path is refused, and so is a result that is not inside dir.
func entryPath(dir, name string) (string, error) {
	parts := strings.Split(name, "/")
	if len(parts) != 2 || filepath.IsAbs(name) {
		return "", &InstallError{Key: "plugins.install.layout"}
	}
	base := parts[1]
	if base == "" || base == "." || base == ".." || strings.ContainsAny(base, `\:`) {
		return "", &InstallError{Key: "plugins.install.layout"}
	}
	dst := filepath.Join(dir, base)
	if filepath.Dir(dst) != filepath.Clean(dir) {
		return "", &InstallError{Key: "plugins.install.layout"}
	}
	return dst, nil
}

// copyEntry writes one zip file. The size is checked again while copying, since the zip may lie about it.
func copyEntry(f *zip.File, dst string, mode os.FileMode) error {
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode) // #nosec G304 -- dst comes from entryPath
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(src, maxInstallBytes+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxInstallBytes {
		return &InstallError{Key: "plugins.install.size"}
	}
	return nil
}

// programIn returns the program of an unpacked plugin folder, or "".
func programIn(folder, id string) string {
	for _, name := range []string{"vani-" + id + exeSuffix(), "vani-" + id, "vani-" + id + ".exe"} {
		p := filepath.Join(folder, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// manifestOf runs the program with --manifest and reads what it announces, giving up after five seconds.
func manifestOf(exe string) (sdk.Manifest, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "--manifest").Output()
	if err != nil {
		return sdk.Manifest{}, err
	}
	var mf sdk.Manifest
	return mf, json.Unmarshal(out, &mf)
}

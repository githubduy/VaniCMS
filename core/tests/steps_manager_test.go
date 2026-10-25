package tests

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/vanicms/vanicms/core/features/plugins"
)

// exeName is the program file name of a sample plugin on this system.
func exeName(id string) string {
	if runtime.GOOS == "windows" {
		return "vani-" + id + ".exe"
	}
	return "vani-" + id
}

// copyPlugin copies the program of one sample plugin into the plugin folder dst.
func copyPlugin(src, dst, name string) error {
	b, err := os.ReadFile(filepath.Join(src, name))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dst, name), b, 0o755)
}

// startWithFreshFolder starts VaniCMS with a plugin folder that holds only the shop plugin, so the owner can install
// the other plugins from zip files.
func (w *world) startWithFreshFolder() error {
	dir := filepath.Join(w.dir, "plugins-fresh")
	if err := copyPlugin(filepath.Join(fixtureDir, "shop"), filepath.Join(dir, "shop"), exeName("shop")); err != nil {
		return err
	}
	w.plugins = dir
	return w.startWith(dir)
}

// pluginNamed returns the started process of a plugin by its id, or nil.
func (w *world) pluginNamed(id string) *plugins.Plugin {
	for _, p := range w.app.Plugins.Plugins() {
		if p.Manifest.ID == id {
			return p
		}
	}
	return nil
}

// waitUntil polls ok until it holds, or gives up after d.
func waitUntil(d time.Duration, ok func() bool) bool {
	deadline := time.Now().Add(d)
	for !ok() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// hookPluginCrashesFive kills the hook plugin each time it is back, so it crashes MaxFails times in a row and the
// supervisor gives up on it.
func (w *world) hookPluginCrashesFive() error {
	p := w.pluginNamed("hooktest")
	if p == nil {
		return fmt.Errorf("the hook plugin is not running")
	}
	for crash := 1; crash <= plugins.MaxFails; crash++ {
		if !waitUntil(10*time.Second, p.Up) {
			return fmt.Errorf("the hook plugin is not back before crash %d", crash)
		}
		if err := p.KillForTest(); err != nil {
			return err
		}
		if !waitUntil(5*time.Second, func() bool { return !p.Up() }) {
			return fmt.Errorf("the hook plugin still answers after crash %d", crash)
		}
	}
	return nil
}

// ownerOpensRestartQuestion opens the question that asks before VaniCMS restarts.
func (w *world) ownerOpensRestartQuestion() error {
	return w.visit("/admin/plugins/restart")
}

// ownerRestartsFromModuleManager confirms the restart and checks that the program was asked to restart. The test
// does not restart the program itself; the request is only received.
func (w *world) ownerRestartsFromModuleManager() error {
	if err := w.post(w.client, "/admin/plugins/restart", url.Values{}); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	select {
	case <-w.app.Restart:
		return nil
	case <-time.After(3 * time.Second):
		return fmt.Errorf("the program was not asked to restart")
	}
}

// zipSample returns a zip of the files of one sample plugin, laid out the way an install expects.
func zipSample(id string) ([]byte, error) {
	dir := filepath.Join(fixtureDir, id)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		fw, err := zw.Create(id + "/" + e.Name())
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(b); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// uploadZip posts a file as the plugin field of the install form, the way the browser does.
func (w *world) uploadZip(name string, data []byte) error {
	tok, err := w.csrf(w.client)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("csrf", tok); err != nil {
		return err
	}
	part, err := mw.CreateFormFile("plugin", name)
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	res, err := w.client.Post(w.srv.URL+"/admin/plugins/install", mw.FormDataContentType(), &body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	w.last, w.body = res, string(b)
	return nil
}

// ownerInstallsSample installs a sample plugin from a zip of its folder.
func (w *world) ownerInstallsSample(id string) error {
	data, err := zipSample(id)
	if err != nil {
		return err
	}
	return w.uploadZip(id+".zip", data)
}

// ownerUploadsRootFileZip uploads a zip whose program is not in a folder of its own.
func (w *world) ownerUploadsRootFileZip() error {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fw, err := zw.Create("vani-hooktest")
	if err != nil {
		return err
	}
	if _, err := fw.Write([]byte("not a plugin")); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return w.uploadZip("loose.zip", buf.Bytes())
}

// installAccepted checks that the install went through and the list names the plugin.
func (w *world) installAccepted(id string) error {
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if want, loc := "/admin/plugins?installed="+id, w.last.Header.Get("Location"); loc != want {
		return fmt.Errorf("redirected to %q, want %q", loc, want)
	}
	return nil
}

// installRefused checks that the install was refused with the message key.
func (w *world) installRefused(key string) error {
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if want, loc := "/admin/plugins?error="+url.QueryEscape(key), w.last.Header.Get("Location"); loc != want {
		return fmt.Errorf("redirected to %q, want %q", loc, want)
	}
	return nil
}

// moduleManagerRowShows checks that the row of a plugin on the Module Manager page shows the text.
func (w *world) moduleManagerRowShows(id, text string) error {
	row, err := w.moduleManagerRow(id)
	if err != nil {
		return err
	}
	if !strings.Contains(row, text) {
		return fmt.Errorf("the row of %q does not show %q: %s", id, text, row)
	}
	return nil
}

func registerManager(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^VaniCMS starts with the shop plugin in a new plugin folder$`, w.startWithFreshFolder)
	sc.Step(`^the hook plugin crashes five times in a row$`, w.hookPluginCrashesFive)
	sc.Step(`^the owner asks to restart VaniCMS$`, w.ownerOpensRestartQuestion)
	sc.Step(`^the owner restarts VaniCMS from the Module Manager$`, w.ownerRestartsFromModuleManager)
	sc.Step(`^the owner installs the sample plugin "([^"]*)" from a zip$`, w.ownerInstallsSample)
	sc.Step(`^the owner uploads a zip with a file at its top level$`, w.ownerUploadsRootFileZip)
	sc.Step(`^the install is accepted for "([^"]*)"$`, w.installAccepted)
	sc.Step(`^the install is refused with "([^"]*)"$`, w.installRefused)
	sc.Step(`^the Module Manager row of "([^"]*)" shows "([^"]*)"$`, w.moduleManagerRowShows)
	registerManagerMore(sc, w)
}

package tests

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"

	"github.com/cucumber/godog"
)

// zipOf builds a zip archive holding one entry.
func zipOf(name string, data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, err := zw.Create(name)
	if err != nil {
		return nil, err
	}
	if _, err := f.Write(data); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// postMultipart sends a file upload the way the restore form does, with the CSRF token in the header.
func (w *world) postMultipart(c *http.Client, path string, file []byte, fields map[string]string) error {
	tok, err := w.csrf(c)
	if err != nil {
		return err
	}
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			return err
		}
	}
	fw, err := mw.CreateFormFile("file", "backup.zip")
	if err != nil {
		return err
	}
	if _, err := fw.Write(file); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest("POST", w.srv.URL+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-CSRF-Token", tok)
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	w.last, w.body = res, string(b)
	return nil
}

func (w *world) downloadBackup() error {
	if err := w.do(w.client, "GET", "/admin/backup/download", nil); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	w.backup = []byte(w.body)
	return nil
}

func (w *world) backupHas(a, b string) error {
	zr, err := zip.NewReader(bytes.NewReader(w.backup), int64(len(w.backup)))
	if err != nil {
		return fmt.Errorf("backup is not a zip: %w", err)
	}
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, n := range []string{a, b} {
		if !have[n] {
			return fmt.Errorf("backup has no %s (has %v)", n, have)
		}
	}
	return nil
}

func (w *world) stopAndDeleteData() error {
	w.stop()
	return os.RemoveAll(w.dir)
}

func (w *world) startInNewFolder() error {
	d, err := os.MkdirTemp("", "vanicms-test-*")
	if err != nil {
		return err
	}
	w.dir, w.client = d, newClient()
	return w.startWith(w.pluginsOrNone())
}

func (w *world) restoreFromSetup() error {
	if err := w.postMultipart(w.client, "/setup/restore", w.backup, map[string]string{"confirm": "1"}); err != nil {
		return err
	}
	if err := w.status(http.StatusOK); err != nil {
		return err
	}
	if !strings.Contains(w.body, "staged") {
		return fmt.Errorf("no confirmation in %q", w.body)
	}
	return nil
}

func (w *world) uploadAsBackup(name string) error {
	z, err := zipOf(name, []byte("not a backup"))
	if err != nil {
		return err
	}
	return w.postMultipart(w.client, "/admin/backup/restore", z, map[string]string{"confirm": "1"})
}

func (w *world) loginWorks(email, pw string) error {
	if err := w.login(newClient(), email, pw); err != nil {
		return err
	}
	return w.redirectedTo("/admin")
}

func registerBackup(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner downloads a backup$`, w.downloadBackup)
	sc.Step(`^the backup is a zip containing "([^"]*)" and "([^"]*)"$`, w.backupHas)
	sc.Step(`^VaniCMS is stopped and its data folder is deleted$`, w.stopAndDeleteData)
	sc.Step(`^VaniCMS starts again in a new data folder$`, w.startInNewFolder)
	sc.Step(`^the owner restores the backup from the setup page$`, w.restoreFromSetup)
	sc.Step(`^the owner uploads a zip containing "([^"]*)" as a backup$`, w.uploadAsBackup)
	sc.Step(`^the owner can log in with "([^"]*)" and "([^"]*)"$`, w.loginWorks)
}

// Package tests runs the Gherkin features in tests/features with godog (filter with GODOG_TAGS).
// TestMain builds the real vani-shop plugin so plugin scenarios exercise the separate process.
package tests

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cucumber/godog"

	"github.com/vanicms/vanicms/core/app"
	"github.com/vanicms/vanicms/core/features/plugins"
)

var pluginsDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "vanicms-plugins-*")
	if err != nil {
		panic(err)
	}
	exe := "vani-shop"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	out := filepath.Join(dir, "shop", exe)
	cmd := exec.Command("go", "build", "-o", out, "github.com/vanicms/vanicms/plugins/shop/cmd/vani-shop")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		panic("build vani-shop: " + err.Error())
	}
	buildPlugin(filepath.Join(dir, "payments", "vani-payments"), "github.com/vanicms/vanicms/plugins/payments/cmd/vani-payments")
	buildPlugin(filepath.Join(dir, "support", "vani-support"), "github.com/vanicms/vanicms/plugins/support/cmd/vani-support")
	buildFixtures(dir)
	pluginsDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type world struct {
	dir       string
	plugins   string
	app       *app.App
	srv       *httptest.Server
	client    *http.Client      // the owner's browser (keeps cookies, does not follow redirects)
	apiTokens map[string]string // API tokens the owner created in a scenario, by name (the page shows each once)
	last      *http.Response
	body      string
	media     []mediaItem
	photo     []byte
	// M3: the shopper's browser and the link of the order they placed.
	visitor  *http.Client
	other    *http.Client // a second person signed in (M5 users)
	orderURL string
	look     map[string]string // appearance form values (M4)
	backup   []byte            // a downloaded backup (M5b)
	started  int64             // journey clock, unix nanoseconds (M5d)
	mailbox  *fakeSMTP         // a fake mail server for the mail features
	events   *atomic.Int32     // events the core handled, counted by the last "counts the event" step
	webSrv   *httptest.Server  // a web server that serves photos, for the fetch steps
}

func newClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (w *world) emptyDataFolder() error {
	d, err := os.MkdirTemp("", "vanicms-test-*")
	w.dir, w.client = d, newClient()
	return err
}

func (w *world) startWith(plugins string) error {
	a, err := app.New(w.dir, plugins, "test")
	if err != nil {
		return err
	}
	w.app, w.srv = a, httptest.NewServer(a.Handler)
	return nil
}

func (w *world) start() error         { return w.startWith(filepath.Join(w.dir, "no-plugins")) }
func (w *world) startWithShop() error { w.plugins = pluginsDir; return w.startWith(pluginsDir) }
func (w *world) restart() error       { w.stop(); return w.startWith(w.pluginsOrNone()) }
func (w *world) pluginsOrNone() string {
	if w.plugins != "" {
		return w.plugins
	}
	return filepath.Join(w.dir, "no-plugins")
}

func (w *world) stop() {
	if w.srv != nil {
		w.srv.Close()
		w.srv = nil
	}
	if w.webSrv != nil {
		w.webSrv.Close()
		w.webSrv = nil
	}
	if w.app != nil {
		w.app.Close()
		w.app = nil
	}
}

func (w *world) do(c *http.Client, method, path string, form url.Values) error {
	if method == "POST" {
		if form == nil {
			form = url.Values{}
		}
		if form.Get("csrf") == "" { // a browser would send the token from the page's form
			tok, err := w.csrf(c)
			if err != nil {
				return err
			}
			form.Set("csrf", tok)
		}
	}
	var res *http.Response
	var err error
	if method == "GET" {
		res, err = c.Get(w.srv.URL + path)
	} else {
		res, err = c.PostForm(w.srv.URL+path, form)
	}
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	w.last, w.body = res, string(b)
	return nil
}

// csrf loads /setup in client c to obtain the CSRF cookie + form value.
func (w *world) csrf(c *http.Client) (string, error) {
	if err := w.do(c, "GET", "/healthz", nil); err != nil {
		return "", err
	}
	u, _ := url.Parse(w.srv.URL)
	for _, ck := range c.Jar.Cookies(u) {
		if ck.Name == "vani_csrf" {
			return ck.Value, nil
		}
	}
	return "", fmt.Errorf("no csrf cookie")
}

func (w *world) post(c *http.Client, path string, form url.Values) error {
	tok, err := w.csrf(c)
	if err != nil {
		return err
	}
	form.Set("csrf", tok)
	return w.do(c, "POST", path, form)
}

func (w *world) createAdmin(name, email, pw string) error {
	return w.post(w.client, "/setup/admin", url.Values{"account": {"admin"}, "name": {name}, "email": {email}, "password": {pw}})
}
func (w *world) chooseVariant(v string) error {
	return w.post(w.client, "/setup/variant", url.Values{"variant": {v}})
}
func (w *world) strangerVariant(v string) error {
	return w.post(newClient(), "/setup/variant", url.Values{"variant": {v}})
}
func (w *world) chooseTheme(t string) error {
	return w.post(w.client, "/setup/theme", url.Values{"theme": {t}})
}

func (w *world) setupCompleted() error {
	for _, step := range []func() error{
		func() error { return w.createAdmin("Lan", "owner@example.com", "correct horse 42") },
		func() error { return w.chooseVariant("webshop") },
		func() error { return w.chooseTheme("market") },
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return w.redirectedTo("/admin")
}

func (w *world) visit(p string) error { return w.do(w.client, "GET", p, nil) }

func (w *world) redirectedTo(p string) error {
	if w.last.StatusCode != http.StatusSeeOther || w.last.Header.Get("Location") != p {
		return fmt.Errorf("got %d to %q, want 303 to %q (body %q)", w.last.StatusCode, w.last.Header.Get("Location"), p, w.body)
	}
	return nil
}

func (w *world) status(code int) error {
	if w.last.StatusCode != code {
		return fmt.Errorf("status %d, want %d (body %q)", w.last.StatusCode, code, w.body)
	}
	return nil
}

func (w *world) get(p string, code int, want string) error {
	if err := w.visit(p); err != nil {
		return err
	}
	if err := w.status(code); err != nil {
		return err
	}
	if !strings.Contains(strings.ToLower(w.body), strings.ToLower(want)) {
		return fmt.Errorf("body %q does not contain %q", w.body, want)
	}
	return nil
}

func (w *world) eventually(secs int, p string, code int, want string) error {
	deadline := time.Now().Add(time.Duration(secs) * time.Second)
	for {
		err := w.get(p, code, want)
		if err == nil || time.Now().After(deadline) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// shopPlugin returns the running shop plugin. Plugins are listed in folder order, so the shop is not always first.
func (w *world) shopPlugin() (*plugins.Plugin, error) {
	for _, p := range w.app.Plugins.Plugins() {
		if p.Manifest.ID == "shop" {
			return p, nil
		}
	}
	return nil, fmt.Errorf("the shop plugin is not running")
}

func (w *world) killShop() error {
	p, err := w.shopPlugin()
	if err != nil {
		return err
	}
	return p.KillForTest()
}

func (w *world) shopRejectsWithoutToken() error {
	p, err := w.shopPlugin()
	if err != nil {
		return err
	}
	code, err := p.ProbeWithoutToken()
	if err != nil {
		return err
	}
	if code != http.StatusForbidden {
		return fmt.Errorf("plugin answered %d without token", code)
	}
	return nil
}

func (w *world) containsFiles(a, b string) error {
	for _, f := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(w.dir, f)); err != nil {
			return fmt.Errorf("missing %s", f)
		}
	}
	return nil
}

func (w *world) migrationOnce(name string) error {
	var n int
	if err := w.app.DB.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE owner='core' AND name=?`, name).Scan(&n); err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("recorded %d times", n)
	}
	return nil
}

func initScenario(sc *godog.ScenarioContext) {
	w := &world{}
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		w.stop()
		os.RemoveAll(w.dir)
		if w.mailbox != nil {
			w.mailbox.Close()
		}
		return ctx, err
	})
	sc.Step(`^an empty data folder$`, w.emptyDataFolder)
	sc.Step(`^VaniCMS starts$`, w.start)
	sc.Step(`^VaniCMS starts with the shop plugin$`, w.startWithShop)
	sc.Step(`^VaniCMS restarts$`, w.restart)
	sc.Step(`^setup is completed$`, w.setupCompleted)
	sc.Step(`^the data folder contains "([^"]*)" and "([^"]*)"$`, w.containsFiles)
	sc.Step(`^core migration "([^"]*)" is recorded once$`, w.migrationOnce)
	sc.Step(`^I visit "([^"]*)"$`, w.visit)
	sc.Step(`^I am redirected to "([^"]*)"$`, w.redirectedTo)
	sc.Step(`^the response status is (\d+)$`, w.status)
	sc.Step(`^GET "([^"]*)" returns (\d+) containing "(.*)"$`, func(p string, c int, s string) error {
		return w.get(p, c, strings.ReplaceAll(s, `\"`, `"`))
	})
	sc.Step(`^within (\d+) seconds GET "([^"]*)" returns (\d+) containing "(.*)"$`, w.eventually)
	sc.Step(`^I create the admin "([^"]*)" "([^"]*)" with password "([^"]*)"$`, w.createAdmin)
	sc.Step(`^I choose the site type "([^"]*)"$`, w.chooseVariant)
	sc.Step(`^a different browser chooses the site type "([^"]*)"$`, w.strangerVariant)
	sc.Step(`^I choose the theme "([^"]*)"$`, w.chooseTheme)
	sc.Step(`^the shop plugin process is killed$`, w.killShop)
	sc.Step(`^the shop plugin rejects a request without the core token$`, w.shopRejectsWithoutToken)
	registerM2(sc, w)
	registerM3(sc, w)
	registerM4(sc, w)
	registerM5(sc, w)
	registerHooks(sc, w)
	registerPlugins(sc, w)
	registerManager(sc, w)
	registerMediaTools(sc, w)
	registerFavicon(sc, w)
	registerCoupons(sc, w)
	registerStorefront(sc, w)
	registerPayments(sc, w)
	registerSupport(sc, w)
	registerAPITokens(sc, w)
}

// featureTags picks the godog tag expression.
// The @perf scenarios measure wall-clock time, so they fail when many packages share a loaded
// machine (go test ./... in parallel). A normal run skips them with "~@perf". CI runs them in
// their own job by setting GODOG_TAGS=@perf. When GODOG_TAGS is set, its value is used as is.
// The "~" negation is a Cucumber tag expression, supported by godog v0.15.1.
func featureTags() string {
	if tags := os.Getenv("GODOG_TAGS"); tags != "" {
		return tags
	}
	return "~@perf"
}

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		ScenarioInitializer: initScenario,
		Options: &godog.Options{
			Format: "pretty", Paths: []string{"features"}, Tags: featureTags(),
			Strict: true, TestingT: t,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("feature tests failed")
	}
}

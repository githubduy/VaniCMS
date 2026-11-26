//go:build browser

package tests

// Browser checks of the screens a person sees, at a phone width (375 px) and a laptop width (1366 px), as the plan
// asks (section 7b). They drive a real browser with Playwright. Run them with:
//
//	go test -tags browser -run TestBrowser -count=1 ./core/tests/
//
// The browser is Chromium from the Playwright cache, or Microsoft Edge when VANI_BROWSER=msedge is set, or the
// executable named by VANI_BROWSER_PATH. The test stops with a clear message when no browser can start.

import (
	"fmt"
	"os"
	"testing"

	"github.com/playwright-community/playwright-go"
)

type viewport struct {
	name string
	w, h int
}

var viewports = []viewport{{"phone", 375, 812}, {"laptop", 1366, 768}}

// noOverflow fails the page when it scrolls sideways: a horizontal scroll bar is never wanted on either size.
func noOverflow(p playwright.Page) error {
	v, err := p.Evaluate(`() => document.documentElement.scrollWidth - document.documentElement.clientWidth`)
	if err != nil {
		return err
	}
	if n, _ := v.(int); n > 1 {
		return fmt.Errorf("the page is %d px wider than the screen", n)
	}
	return nil
}

// smallTargets lists the visible buttons and links smaller than 44 px on a phone (the plan's tap-target size).
func smallTargets(p playwright.Page) error {
	v, err := p.Evaluate(`() => [...document.querySelectorAll('main a, main button, .admin-shell a, .admin-shell button')]
		.filter(e => { const b = e.getBoundingClientRect(); return b.width && b.height && b.height < 44 && getComputedStyle(e).visibility !== 'hidden' && !e.closest('[aria-hidden=true]') && !e.closest('.skip'); })
		.map(e => e.textContent.trim().slice(0, 30))`)
	if err != nil {
		return err
	}
	if list, _ := v.([]interface{}); len(list) > 0 {
		dbg, _ := p.Evaluate(`() => [matchMedia('(max-width: 767px)').matches, document.styleSheets.length, getComputedStyle(document.querySelector('.admin-nav a') || document.body).minHeight, [...document.styleSheets].map(s => s.href).join(' ')]`)
		return fmt.Errorf("targets under 44 px: %v (debug %v)", list, dbg)
	}
	return nil
}

// dockClear scrolls to the end of a page with the shop dock and checks the last content element ends above the dock.
func dockClear(p playwright.Page) error {
	v, err := p.Evaluate(`() => {
		window.scrollTo(0, document.documentElement.scrollHeight);
		const dock = document.querySelector('.dock');
		if (!dock) return 'no dock';
		const dt = dock.getBoundingClientRect().top;
		const items = [...document.querySelectorAll('main button, main a.btn, main a.button, main input, main textarea, main select')]
			.filter(e => e.getBoundingClientRect().height > 0);
		const last = items[items.length - 1];
		return last ? Math.round(last.getBoundingClientRect().bottom - dt) : 'no field';
	}`)
	if err != nil {
		return err
	}
	if n, ok := v.(int); ok && n > 0 {
		return fmt.Errorf("the dock covers the last control by %d px", n)
	}
	return nil
}

func launchBrowser(t *testing.T, pw *playwright.Playwright) playwright.Browser {
	t.Helper()
	opts := playwright.BrowserTypeLaunchOptions{Headless: playwright.Bool(true)}
	if ch := os.Getenv("VANI_BROWSER"); ch != "" {
		opts.Channel = playwright.String(ch)
	}
	if path := os.Getenv("VANI_BROWSER_PATH"); path != "" {
		opts.ExecutablePath = playwright.String(path)
	}
	b, err := pw.Chromium.Launch(opts)
	if err != nil {
		t.Skipf("no browser to test with (%v); install one with `go run github.com/playwright-community/playwright-go/cmd/playwright install chromium` or set VANI_BROWSER", err)
	}
	return b
}

func TestBrowser(t *testing.T) {
	pw, err := playwright.Run(&playwright.RunOptions{SkipInstallBrowsers: true})
	if err != nil {
		t.Skipf("playwright driver: %v", err)
	}
	defer pw.Stop()

	w := &world{dir: t.TempDir(), client: newClient(), plugins: pluginsDir}
	if err := w.startWithShop(); err != nil {
		t.Fatal(err)
	}
	defer w.stop()
	base := w.srv.URL
	if err := w.createAdmin("Lan", "owner@example.com", "correct horse 42"); err != nil {
		t.Fatal(err)
	}
	if err := w.chooseVariant("webshop"); err != nil {
		t.Fatal(err)
	}
	if err := w.chooseTheme("market"); err != nil {
		t.Fatal(err)
	}

	br := launchBrowser(t, pw)
	defer br.Close()

	for _, vp := range viewports {
		vp := vp
		t.Run(vp.name, func(t *testing.T) {
			page, err := br.NewPage(playwright.BrowserNewPageOptions{Viewport: &playwright.Size{Width: vp.w, Height: vp.h}})
			if err != nil {
				t.Fatal(err)
			}
			defer page.Close()
			check := func(name string, p string, extra ...func(playwright.Page) error) {
				t.Run(name, func(t *testing.T) {
					if _, err := page.Goto(base + p); err != nil {
						t.Fatal(err)
					}
					for _, fn := range append([]func(playwright.Page) error{noOverflow}, extra...) {
						if err := fn(page); err != nil {
							t.Error(err)
						}
					}
				})
			}
			phoneOnly := func(fn func(playwright.Page) error) func(playwright.Page) error {
				if vp.name != "phone" {
					return func(playwright.Page) error { return nil }
				}
				return fn
			}

			// Owner signs in, then the admin screens.
			t.Run("sign in", func(t *testing.T) {
				if _, err := page.Goto(base + "/login"); err != nil {
					t.Fatal(err)
				}
				if err := page.Fill(`input[type=email]`, "owner@example.com"); err != nil {
					t.Fatal(err)
				}
				if err := page.Fill(`input[type=password]`, "correct horse 42"); err != nil {
					t.Fatal(err)
				}
				if err := page.Click(`button:has-text("Log in")`); err != nil {
					t.Fatal(err)
				}
				if err := page.WaitForURL(base + "/admin"); err != nil {
					t.Error(err)
				}
			})
			check("dashboard", "/admin", phoneOnly(smallTargets))
			check("photo library", "/admin/media", phoneOnly(smallTargets))
			check("shop products", "/admin/shop/products", phoneOnly(smallTargets))
			check("new product", "/admin/shop/products/new", dockClear)
			check("settings", "/admin/settings", phoneOnly(smallTargets))

			// The storefront is still a coming-soon page for visitors until the owner publishes; the owner sees it all.
			check("storefront", "/", phoneOnly(smallTargets))
		})
	}
}

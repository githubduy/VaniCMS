package tests

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/cucumber/godog"
)

var ldRe = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

func unq(s string) string { return strings.ReplaceAll(s, `\"`, `"`) }

func (w *world) pageContains(s string) error {
	if !strings.Contains(w.body, unq(s)) {
		return fmt.Errorf("page does not contain %q:\n%s", unq(s), w.body)
	}
	return nil
}

func (w *world) exactlyOne(s string) error {
	if n := strings.Count(w.body, s); n != 1 {
		return fmt.Errorf("found %d of %q", n, s)
	}
	return nil
}

func (w *world) jsonLD(typ, price, currency string) error {
	for _, m := range ldRe.FindAllStringSubmatch(w.body, -1) {
		var obj map[string]any
		if err := json.Unmarshal([]byte(m[1]), &obj); err != nil {
			return fmt.Errorf("invalid JSON-LD: %v", err)
		}
		if obj["@type"] != typ {
			continue
		}
		offer, _ := obj["offers"].(map[string]any)
		if offer["price"] != price || offer["priceCurrency"] != currency {
			return fmt.Errorf("offer %v", offer)
		}
		return nil
	}
	return fmt.Errorf("no JSON-LD of type %s", typ)
}

func (w *world) contentType(ct string) error {
	if got := w.last.Header.Get("Content-Type"); got != ct {
		return fmt.Errorf("content type %q", got)
	}
	return nil
}

func (w *world) getNot(p string, code int, not string) error {
	if err := w.visit(p); err != nil {
		return err
	}
	if err := w.status(code); err != nil {
		return err
	}
	if strings.Contains(w.body, not) {
		return fmt.Errorf("body contains %q", not)
	}
	return nil
}

// appearance posts the appearance form, keeping earlier choices of this scenario.
func (w *world) appearance(changes map[string]string) error {
	if w.look == nil {
		w.look = map[string]string{"theme": "market", "accent": "#0f7b4b", "font": "system", "site_name": "Test shop", "site_description": "Clothes made in Da Nang", "locale": "en"}
	}
	for k, v := range changes {
		w.look[k] = v
	}
	form := url.Values{}
	for k, v := range w.look {
		form.Set(k, v)
	}
	return w.do(w.client, "POST", "/admin/appearance", form)
}

func registerM4(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the page has exactly one "(.*)"$`, w.exactlyOne)
	sc.Step(`^the page contains "(.*)"$`, w.pageContains)
	sc.Step(`^the page has JSON-LD of type "([^"]*)" with price "([^"]*)" and currency "([^"]*)"$`, w.jsonLD)
	sc.Step(`^the response content type is "([^"]*)"$`, w.contentType)
	sc.Step(`^GET "([^"]*)" returns (\d+) not containing "(.*)"$`, w.getNot)
	sc.Step(`^the owner turns AI crawlers off$`, func() error {
		if err := w.appearance(map[string]string{"ai_bots": "block"}); err != nil {
			return err
		}
		return w.redirectedTo("/admin/appearance?saved=1")
	})
	sc.Step(`^the owner sets the accent colour to "([^"]*)"$`, func(c string) error {
		return w.appearance(map[string]string{"accent": c})
	})
	sc.Step(`^the owner switches to the theme "([^"]*)"$`, func(t string) error {
		if err := w.appearance(map[string]string{"theme": t}); err != nil {
			return err
		}
		return w.redirectedTo("/admin/appearance?saved=1")
	})
	sc.Step(`^the data folder has a theme "([^"]*)" whose CSS contains "([^"]*)"$`, func(id, css string) error {
		dir := filepath.Join(w.dir, "themes", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "theme.css"), []byte(css+"\n:root{}\n"), 0o644)
	})
}

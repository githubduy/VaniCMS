// Package tests runs the Gherkin features in tests/features with godog (tag-filter via GODOG_TAGS).
package tests

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cucumber/godog"

	"github.com/vanicms/vanicms/core/app/httpapi"
	"github.com/vanicms/vanicms/core/migrations"
	"github.com/vanicms/vanicms/core/shared/config"
	"github.com/vanicms/vanicms/core/shared/sqlitex"
)

type world struct {
	dir string
	db  *sql.DB
	srv *httptest.Server
}

func (w *world) emptyDataFolder() error {
	d, err := os.MkdirTemp("", "vanicms-test-*")
	w.dir = d
	return err
}

// start mirrors cmd/vanicms run() without the browser and real port.
func (w *world) start() error {
	if _, err := config.Load(w.dir); err != nil {
		return err
	}
	db, err := sqlitex.Open(filepath.Join(w.dir, "site.db"))
	if err != nil {
		return err
	}
	if _, err := sqlitex.Migrate(db, "core", migrations.FS, "."); err != nil {
		return err
	}
	w.db = db
	w.srv = httptest.NewServer((&httpapi.Server{DB: db, Version: "test"}).Handler())
	return nil
}

func (w *world) stop() {
	if w.srv != nil {
		w.srv.Close()
	}
	if w.db != nil {
		w.db.Close()
	}
}

func (w *world) restart() error { w.stop(); return w.start() }

func (w *world) containsFiles(a, b string) error {
	for _, f := range []string{a, b} {
		if _, err := os.Stat(filepath.Join(w.dir, f)); err != nil {
			return fmt.Errorf("missing %s", f)
		}
	}
	return nil
}

func (w *world) get(path string, code int, want string) error {
	res, err := http.Get(w.srv.URL + path)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != code {
		return fmt.Errorf("status %d, want %d", res.StatusCode, code)
	}
	if !strings.Contains(string(body), want) {
		return fmt.Errorf("body %q does not contain %q", body, want)
	}
	return nil
}

func (w *world) migrationOnce(name string) error {
	var n int
	if err := w.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE owner='core' AND name=?`, name).Scan(&n); err != nil {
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
		return ctx, err
	})
	sc.Step(`^an empty data folder$`, w.emptyDataFolder)
	sc.Step(`^VaniCMS starts$`, w.start)
	sc.Step(`^VaniCMS restarts$`, w.restart)
	sc.Step(`^the data folder contains "([^"]*)" and "([^"]*)"$`, w.containsFiles)
	sc.Step(`^GET "([^"]*)" returns (\d+) containing "(.*)"$`, func(p string, c int, s string) error {
		return w.get(p, c, strings.ReplaceAll(s, `\"`, `"`))
	})
	sc.Step(`^core migration "([^"]*)" is recorded once$`, w.migrationOnce)
}

func TestFeatures(t *testing.T) {
	suite := godog.TestSuite{
		ScenarioInitializer: initScenario,
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"features"},
			Tags:     os.Getenv("GODOG_TAGS"),
			Strict:   true,
			TestingT: t,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("feature tests failed")
	}
}

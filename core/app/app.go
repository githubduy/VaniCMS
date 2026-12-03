// Package app assembles a running VaniCMS instance (data folder, DB, plugins, router). Used by cmd and tests.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/vanicms/vanicms/core/app/httpapi"
	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/backup"
	"github.com/vanicms/vanicms/core/features/general"
	"github.com/vanicms/vanicms/core/features/mail"
	"github.com/vanicms/vanicms/core/features/media"
	"github.com/vanicms/vanicms/core/features/menu"
	"github.com/vanicms/vanicms/core/features/plugins"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/features/theme"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/migrations"
	"github.com/vanicms/vanicms/core/shared/config"
	"github.com/vanicms/vanicms/core/shared/hooks"
	"github.com/vanicms/vanicms/core/shared/sqlitex"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// App is one site.
type App struct {
	Config      config.Config
	DB          *sql.DB
	Plugins     *plugins.Manager
	Mail        *mail.Service
	Handler     http.Handler
	stopJanitor context.CancelFunc // ends the trash cleanup started by New
	Restart     chan struct{}      // receives a value when the Module Manager asks for a restart
	closeOnce   sync.Once
}

// adminNav builds the admin frame's data for a request: the signed-in user's name, the sections the user's role may
// open, and the plugin links the role may open.
func adminNav(db *sql.DB, pm *plugins.Manager) func(*http.Request) web.AdminNav {
	return func(r *http.Request) web.AdminNav {
		id := auth.UserID(r, db)
		if id == 0 {
			return web.AdminNav{}
		}
		role := auth.Role(r, db, id)
		nav := web.AdminNav{Signed: true,
			CanContent: sdk.RoleCan(role, sdk.CapEditContent), CanMedia: sdk.RoleCan(role, sdk.CapUploadMedia),
			CanPlugins: sdk.RoleCan(role, sdk.CapManagePlugins), CanSettings: sdk.RoleCan(role, sdk.CapManageSettings),
			CanUsers: sdk.RoleCan(role, sdk.CapManageUsers), CanBackup: sdk.RoleCan(role, sdk.CapManageBackup)}
		_ = db.QueryRowContext(r.Context(), `SELECT name FROM users WHERE id = ?`, id).Scan(&nav.Name)
		nav.Initials = web.Initials(nav.Name)
		for _, l := range pm.AdminLinks() {
			if l.Cap == "" || sdk.RoleCan(role, l.Cap) {
				nav.Links = append(nav.Links, l)
			}
		}
		return nav
	}
}

// New prepares dataDir, migrates, starts plugins from pluginsDir and builds the router.
func New(dataDir, pluginsDir, version string) (*App, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "uploads"), 0o750); err != nil {
		return nil, err
	}
	cfg, err := config.Load(dataDir)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	if err := backup.ApplyPending(dataDir); err != nil {
		return nil, fmt.Errorf("restore: %w", err)
	}
	dbPath := filepath.Join(dataDir, "site.db")
	db, err := sqlitex.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("db: %w", err)
	}
	if _, err := sqlitex.Migrate(db, "core", migrations.FS, "."); err != nil {
		db.Close()
		return nil, err
	}
	pm := &plugins.Manager{Dir: pluginsDir, DBPath: dbPath, DB: db, Locale: func(r *http.Request) string { return web.Locale(r) }, UserOf: func(r *http.Request) (int64, string) {
		id := auth.UserID(r, db)
		if id == 0 {
			return 0, ""
		}
		return id, auth.Role(r, db, id)
	}}
	mailer := mail.New(db, cfg.Secret)
	bus := hooks.New()
	bus.On("order.created", mail.OrderNotifier(db, mailer))
	bus.On("support.message", mail.SupportNotifier(db, mailer))
	bus.On("stock.low", mail.StockNotifier(db, mailer))
	pm.Bus = bus
	pm.Format = general.Requests(db)
	web.AssetVersion = fmt.Sprintf("%s-%d", version, time.Now().Unix())
	web.Format = general.Requests(db)
	web.Locale = func(r *http.Request) string {
		return i18n.FromRequest(r, settings.Get(r.Context(), db, "core", "locale", i18n.Default))
	}
	web.Admin = adminNav(db, pm)
	eng := &theme.Engine{DB: db, DataDir: dataDir, Nav: pm.Nav, Scripts: pm.Scripts,
		Menu: func(ctx context.Context, position string) []theme.MenuNode { return menu.Tree(ctx, db, position) }}
	pm.Render = eng.Render
	if err := pm.StartAll(); err != nil {
		pm.StopAll()
		db.Close()
		return nil, err
	}
	for _, p := range pm.Plugins() {
		i18n.Merge(p.Manifest.Strings)
	}
	mailer.Start()
	restart := make(chan struct{}, 1)
	pm.ThemeDir = eng.OverrideDir
	h, errs := (&httpapi.Server{DB: db, AllowLocalFetch: cfg.AllowLocalFetch, Mail: mailer, Version: version, Plugins: pm, DataDir: dataDir, Theme: eng, Modules: &plugins.Admin{DB: db, Manager: pm, Restart: restart}}).Handler()
	for _, e := range errs {
		log.Println(e)
	}
	ctx, stop := context.WithCancel(context.Background())
	go media.Janitor(ctx, db, dataDir)
	return &App{Config: cfg, DB: db, Plugins: pm, Handler: h, Mail: mailer, stopJanitor: stop, Restart: restart}, nil
}

// StartPath is the page the browser opens on start: setup until the first owner exists, then the dashboard.
func (a *App) StartPath() string {
	if settings.Get(context.Background(), a.DB, "core", "setup_done", "") == "1" {
		return "/admin"
	}
	return "/setup"
}

// Close stops plugins and closes the DB.
func (a *App) Close() {
	a.closeOnce.Do(a.close)
}

func (a *App) close() {
	if a.stopJanitor != nil {
		a.stopJanitor()
	}
	a.Mail.Close()
	a.Plugins.StopAll()
	a.DB.Close()
}

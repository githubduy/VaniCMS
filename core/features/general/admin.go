package general

import (
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/vanicms/vanicms/core/features/auth"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// sample is the moment the choices are shown with, so each style reads as an example.
var sample = time.Date(2026, time.October, 25, 17, 30, 0, 0, time.UTC)

// Admin serves the General settings page.
type Admin struct{ DB *sql.DB }

// Register mounts the page at /admin/settings.
func (a *Admin) Register(m *http.ServeMux) {
	m.HandleFunc("GET /admin/settings", a.page)
	m.HandleFunc("POST /admin/settings", a.save)
}

// option is one choice of a select: the key it stores, an example of it, and whether it is the current one.
type option struct {
	Key, Example string
	Selected     bool
}

// langRow holds the date and number choices of one language.
type langRow struct {
	Code    string
	Dates   []option
	Numbers []option
}

func (a *Admin) page(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var langs []langRow
	for _, code := range i18n.Supported() {
		f := FormatFor(ctx, a.DB, code)
		langs = append(langs, choices(code, f.DateStyle, f.NumberStyle))
	}
	zone := settings.Get(ctx, a.DB, "core", keyZone, sdk.DefaultFormat(i18n.Default).Zone)
	show(w, r, http.StatusOK, zone, langs, nil, r.URL.Query().Get("saved") == "1")
}

func (a *Admin) save(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	zone := strings.TrimSpace(r.FormValue("timezone"))
	values := map[string]string{keyZone: zone}
	var langs []langRow
	badDate, badNumber := false, false
	for _, code := range i18n.Supported() {
		date, number := r.FormValue(keyDate+code), r.FormValue(keyNumber+code)
		badDate = badDate || !slices.Contains(sdk.DateStyles, date)
		badNumber = badNumber || !slices.Contains(sdk.NumberStyles, number)
		values[keyDate+code], values[keyNumber+code] = date, number
		langs = append(langs, choices(code, date, number))
	}
	var errs []string
	if !sdk.ValidZone(zone) {
		errs = append(errs, "settings.error.timezone")
	}
	if badDate {
		errs = append(errs, "settings.error.date")
	}
	if badNumber {
		errs = append(errs, "settings.error.number")
	}
	if len(errs) > 0 {
		show(w, r, http.StatusUnprocessableEntity, zone, langs, errs, false)
		return
	}
	for k, v := range values {
		if err := settings.Set(ctx, a.DB, "core", k, v); err != nil {
			http.Error(w, "Could not save", http.StatusInternalServerError)
			return
		}
	}
	_, _ = a.DB.ExecContext(ctx, `INSERT INTO audit_log (user_id, action, entity, entity_id, detail) VALUES (NULLIF(?, 0), 'settings.saved', 'site', NULL, ?)`,
		auth.UserID(r, a.DB), zone)
	http.Redirect(w, r, "/admin/settings?saved=1", http.StatusSeeOther)
}

// choices lists every style of a language and marks the ones in use.
func choices(code, date, number string) langRow {
	row := langRow{Code: code}
	for _, k := range sdk.DateStyles {
		row.Dates = append(row.Dates, option{Key: k, Example: sdk.Format{DateStyle: k}.Date(sample), Selected: k == date})
	}
	for _, k := range sdk.NumberStyles {
		row.Numbers = append(row.Numbers, option{Key: k, Example: sdk.Format{NumberStyle: k}.Decimal(123456789, 2), Selected: k == number})
	}
	return row
}

func show(w http.ResponseWriter, r *http.Request, status int, zone string, langs []langRow, errs []string, saved bool) {
	web.Render(w, r, status, "settings.html", map[string]any{"Title": "settings.title", "Zones": zones, "Zone": zone,
		"Langs": langs, "Errors": errs, "Saved": saved})
}

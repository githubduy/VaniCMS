package theme

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/features/media"
	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/web"
)

// appearance: theme, accent colour, font, logo, favicon, site name/description and the AI-crawler switch.
func (e *Engine) appearance(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	get := func(k, def string) string { return settings.Get(ctx, e.DB, "core", k, def) }
	data := map[string]any{"Title": "appearance.title", "Themes": e.List(), "Fonts": []string{"system", "serif", "rounded"},
		"Saved": r.URL.Query().Get("saved") == "1"}
	if r.Method == http.MethodPost {
		f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		var errs []string
		if _, ok := e.Info(f("theme")); !ok {
			errs = append(errs, "appearance.error.theme")
		}
		if a := f("accent"); a != "" && !colourRe.MatchString(a) {
			errs = append(errs, "appearance.error.accent")
		}
		if Fonts[f("font")] == "" {
			errs = append(errs, "appearance.error.font")
		}
		if f("site_name") == "" || len(f("site_name")) > 80 {
			errs = append(errs, "appearance.error.sitename")
		}
		if !i18n.Known(f("locale")) {
			errs = append(errs, "appearance.error.locale")
		}
		logo := ""
		if ids := strings.Split(f("logo_media"), ","); ids[0] != "" {
			id, _ := strconv.ParseInt(ids[len(ids)-1], 10, 64) // the last uploaded image wins
			var path string
			if err := e.DB.QueryRowContext(ctx, `SELECT path FROM media WHERE id = ? AND deleted_at IS NULL`, id).Scan(&path); err == nil {
				logo = "/" + path
			} else if err != sql.ErrNoRows {
				errs = append(errs, "appearance.error.logo")
			}
		}
		favicon := ""
		if ids := strings.Split(f("favicon_media"), ","); ids[0] != "" {
			id, _ := strconv.ParseInt(ids[len(ids)-1], 10, 64) // the last uploaded image wins
			if it, ok := media.Find(ctx, e.DB, id); ok {
				favicon = it.Thumb // the 400 px copy is enough for an icon
			} else {
				errs = append(errs, "appearance.error.favicon")
			}
		}
		if len(errs) > 0 {
			data["Errors"] = errs
			data["V"] = map[string]string{"theme": f("theme"), "accent": f("accent"), "font": f("font"), "site_name": f("site_name"),
				"site_description": f("site_description"), "ai_bots": f("ai_bots"), "logo": get("logo", ""), "favicon": get("favicon", ""),
				"locale": f("locale")}
			web.Render(w, r, http.StatusUnprocessableEntity, "appearance.html", data)
			return
		}
		ai := "allow"
		if f("ai_bots") == "block" {
			ai = "block"
		}
		vals := map[string]string{"theme": f("theme"), "accent": f("accent"), "font": f("font"), "site_name": f("site_name"),
			"site_description": f("site_description"), "ai_bots": ai, "locale": f("locale")}
		if logo != "" || f("logo_clear") == "1" {
			vals["logo"] = logo
		}
		if favicon != "" || f("favicon_clear") == "1" {
			vals["favicon"] = favicon
		}
		for k, v := range vals {
			if err := settings.Set(ctx, e.DB, "core", k, v); err != nil {
				http.Error(w, "Could not save", http.StatusInternalServerError)
				return
			}
		}
		http.Redirect(w, r, "/admin/appearance?saved=1", http.StatusSeeOther)
		return
	}
	active := e.Active(r)
	info, _ := e.Info(active)
	data["V"] = map[string]string{"theme": active, "accent": get("accent", info.Accent), "font": get("font", info.Font),
		"site_name": get("site_name", "VaniCMS"), "site_description": get("site_description", ""), "ai_bots": get("ai_bots", "allow"),
		"logo": get("logo", ""), "favicon": get("favicon", ""), "locale": get("locale", i18n.Default)}
	web.Render(w, r, http.StatusOK, "appearance.html", data)
}

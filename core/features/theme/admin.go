package theme

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/web"
)

// appearance: theme, accent colour, font, logo, site name/description and the AI-crawler switch.
func (e *Engine) appearance(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	get := func(k, def string) string { return settings.Get(ctx, e.DB, "core", k, def) }
	data := map[string]any{"Title": "Appearance", "Themes": e.List(), "Fonts": []string{"system", "serif", "rounded"},
		"Saved": r.URL.Query().Get("saved") == "1"}
	if r.Method == http.MethodPost {
		f := func(k string) string { return strings.TrimSpace(r.FormValue(k)) }
		var errs []string
		if _, ok := e.Info(f("theme")); !ok {
			errs = append(errs, "Pick one of the themes.")
		}
		if a := f("accent"); a != "" && !colourRe.MatchString(a) {
			errs = append(errs, "Accent colour must look like #1f6feb.")
		}
		if Fonts[f("font")] == "" {
			errs = append(errs, "Pick a font.")
		}
		if f("site_name") == "" || len(f("site_name")) > 80 {
			errs = append(errs, "Site name is required (max 80 characters).")
		}
		logo := ""
		if ids := strings.Split(f("logo_media"), ","); ids[0] != "" {
			id, _ := strconv.ParseInt(ids[len(ids)-1], 10, 64) // the last uploaded image wins
			var path string
			if err := e.DB.QueryRowContext(ctx, `SELECT path FROM media WHERE id = ? AND deleted_at IS NULL`, id).Scan(&path); err == nil {
				logo = "/" + path
			} else if err != sql.ErrNoRows {
				errs = append(errs, "Could not read the logo.")
			}
		}
		if len(errs) > 0 {
			data["Errors"] = errs
			data["V"] = map[string]string{"theme": f("theme"), "accent": f("accent"), "font": f("font"), "site_name": f("site_name"),
				"site_description": f("site_description"), "ai_bots": f("ai_bots"), "logo": get("logo", "")}
			web.Render(w, http.StatusUnprocessableEntity, "appearance.html", data)
			return
		}
		ai := "allow"
		if f("ai_bots") == "block" {
			ai = "block"
		}
		vals := map[string]string{"theme": f("theme"), "accent": f("accent"), "font": f("font"), "site_name": f("site_name"),
			"site_description": f("site_description"), "ai_bots": ai}
		if logo != "" || f("logo_clear") == "1" {
			vals["logo"] = logo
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
		"site_name": get("site_name", "VaniCMS"), "site_description": get("site_description", ""), "ai_bots": get("ai_bots", "allow"), "logo": get("logo", "")}
	web.Render(w, http.StatusOK, "appearance.html", data)
}

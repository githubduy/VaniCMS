package auth

import (
	"database/sql"
	"net/http"
	"strings"

	"github.com/vanicms/vanicms/core/shared/httpx"
	"github.com/vanicms/vanicms/sdk"
)

// capabilityFor says which capability a part of the owner's area needs. The longest matching prefix wins.
var capabilityFor = []struct{ prefix, capability string }{
	{"/admin/users", sdk.CapManageUsers},
	{"/admin/backup", sdk.CapManageBackup},
	{"/admin/plugins", sdk.CapManagePlugins},
	{"/admin/appearance", sdk.CapManageSettings},
	{"/admin/pages", sdk.CapEditContent},
	{"/admin/menus", sdk.CapEditContent},
	{"/admin/mail", sdk.CapManageSettings},
	{"/admin/settings", sdk.CapManageSettings},
	{"/admin/shop/settings", sdk.CapManageSettings},
	{"/admin/api-tokens", sdk.CapManageSettings},
	{"/admin/publish", sdk.CapPublish},
	{"/admin/unpublish", sdk.CapPublish},
	{"/admin/shop/orders", sdk.CapManageOrders},
	{"/admin/shop/products", sdk.CapManageShop},
	{"/admin/api/media", sdk.CapUploadMedia},
	{"/admin/media", sdk.CapUploadMedia},
}

// requiredCapability returns the capability a path needs; "" for the dashboard itself.
// An unknown part of the owner's area needs the settings capability, so only administrators reach it.
func requiredCapability(path string) string {
	if path == "/admin" || path == "/admin/" {
		return ""
	}
	best, need := -1, sdk.CapManageSettings
	for _, rule := range capabilityFor {
		if strings.HasPrefix(path, rule.prefix) && len(rule.prefix) > best {
			best, need = len(rule.prefix), rule.capability
		}
	}
	return need
}

// Guard protects the owner's area. Anonymous visitors are sent to log in (API calls get 401); signed-in
// users without the capability for a page get 403. Public pages pass through.
func Guard(db *sql.DB, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !httpx.Under(r.URL.Path, "/admin") {
			next.ServeHTTP(w, r)
			return
		}
		id := UserID(r, db)
		if id == 0 {
			if strings.HasPrefix(r.URL.Path, "/admin/api/") {
				http.Error(w, "login required", http.StatusUnauthorized)
			} else {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
			}
			return
		}
		if need := requiredCapability(r.URL.Path); need != "" && !sdk.RoleCan(Role(r, db, id), need) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Can reports whether the signed-in user of a request has a capability. Pages use it to show or hide links.
func Can(r *http.Request, db *sql.DB, capability string) bool {
	id := UserID(r, db)
	return id != 0 && sdk.RoleCan(Role(r, db, id), capability)
}

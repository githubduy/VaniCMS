package sdk

import "net/http"

// Capabilities are what a role may do. The core checks them for every /admin page; plugins check
// their own pages with RoleCan.
const (
	CapManageSettings = "manage_settings" // appearance, store, mail and general settings
	CapManageUsers    = "manage_users"    // people who can sign in, and their roles
	CapManagePlugins  = "manage_plugins"  // turn plugins on and off
	CapManageBackup   = "manage_backup"   // download and restore backups
	CapPublish        = "publish_site"    // open or close the storefront
	CapManageShop     = "manage_shop"     // products, photos and variants
	CapManageOrders   = "manage_orders"   // orders and their status
	CapEditContent    = "edit_content"    // pages, blocks and menus
	CapUploadMedia    = "upload_media"    // photos and files
)

// Roles VaniCMS has.
const (
	RoleAdmin  = "admin"
	RoleEditor = "editor"
)

// editorCaps are the capabilities an editor has. Everything else belongs to administrators.
var editorCaps = map[string]bool{
	CapManageShop:   true,
	CapManageOrders: true,
	CapEditContent:  true,
	CapUploadMedia:  true,
}

// RoleCan reports whether a role has a capability. Administrators have every capability.
func RoleCan(role, capability string) bool {
	switch role {
	case RoleAdmin:
		return true
	case RoleEditor:
		return editorCaps[capability]
	}
	return false
}

// CanRequest reports whether the signed-in user of a request has a capability, using the role the core passed.
func CanRequest(r *http.Request, capability string) bool {
	_, role := User(r)
	return RoleCan(role, capability)
}

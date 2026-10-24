// Package general is the General settings page: the site time zone, and the date and number styles of each
// language. The values sit in the settings table (owner "core"); plugins get them with every request.
package general

import (
	"context"
	"database/sql"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/sdk"
)

// Settings keys, owner "core". The styles are per language, for example date_style.vi.
const (
	keyZone   = "timezone"
	keyDate   = "date_style."
	keyNumber = "number_style."
)

// zones are offered in the time zone field. Any other IANA name is accepted too.
var zones = []string{
	"UTC", "Asia/Ho_Chi_Minh", "Asia/Bangkok", "Asia/Singapore", "Asia/Shanghai", "Asia/Tokyo", "Asia/Seoul",
	"Asia/Kolkata", "Asia/Dubai", "Europe/London", "Europe/Paris", "Europe/Berlin", "Europe/Moscow",
	"America/New_York", "America/Chicago", "America/Denver", "America/Los_Angeles", "America/Sao_Paulo",
	"Australia/Sydney", "Pacific/Auckland",
}

// FormatFor returns how the site writes dates and numbers in lang. Unset values take the language's defaults.
func FormatFor(ctx context.Context, db *sql.DB, lang string) sdk.Format {
	def := sdk.DefaultFormat(lang)
	return sdk.Format{
		DateStyle:   settings.Get(ctx, db, "core", keyDate+lang, def.DateStyle),
		NumberStyle: settings.Get(ctx, db, "core", keyNumber+lang, def.NumberStyle),
		Zone:        settings.Get(ctx, db, "core", keyZone, def.Zone),
	}
}

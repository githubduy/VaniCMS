package general

import (
	"database/sql"
	"net/http"

	"github.com/vanicms/vanicms/core/web"
	"github.com/vanicms/vanicms/sdk"
)

// Requests returns the format of a request, in the request's language. The app gives it to the web package
// (admin pages) and to the Module Manager (plugin requests).
func Requests(db *sql.DB) func(*http.Request) sdk.Format {
	return func(r *http.Request) sdk.Format {
		return FormatFor(r.Context(), db, web.Locale(r))
	}
}

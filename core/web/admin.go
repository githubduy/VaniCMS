package web

import (
	"net/http"
	"strings"
	"unicode"

	"github.com/vanicms/vanicms/sdk"
)

// AdminNav is what the admin frame shows about the signed-in user: the name and initials of the account menu,
// the core sections the user may open, and the plugin links (such as the shop's) the user may open.
// The zero value means nobody is signed in, and the admin templates then draw the page without the frame.
type AdminNav struct {
	Signed                           bool
	Name, Initials                   string
	CanContent, CanMedia, CanPlugins bool
	CanSettings, CanUsers, CanBackup bool
	Links                            []sdk.Link
}

// Admin fills AdminNav for a request under /admin. The app sets it.
var Admin = func(*http.Request) AdminNav { return AdminNav{} }

// Initials returns the first letters of the first two words of a name, in capitals, for the account avatar.
func Initials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		out = append(out, unicode.ToUpper([]rune(w)[0]))
		if len(out) == 2 {
			break
		}
	}
	return string(out)
}

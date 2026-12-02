package mail

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/hooks"
)

// supportSubjectMax is how many characters of a message the subject line quotes.
const supportSubjectMax = 80

// SupportNotifier emails the owner when a shopper writes to support: a contact message or a chat line. The support
// plugin emits support.message with the kind, the sender's details (empty for chat) and an excerpt of the text. The
// owner is the first active administrator, as for OrderNotifier.
func SupportNotifier(db *sql.DB, svc *Service) hooks.Handler {
	return func(ctx context.Context, data map[string]any) {
		var to string
		if err := db.QueryRowContext(ctx, `SELECT email FROM users WHERE role = 'admin' AND disabled = 0 AND email <> '' ORDER BY id LIMIT 1`).Scan(&to); err != nil {
			return
		}
		lang := settings.Get(ctx, db, "core", "locale", i18n.Default)
		field := func(k string) string { return fmt.Sprint(data[k]) }
		// The excerpt may hold line breaks, which a mail subject must not have.
		excerpt := strings.Join(strings.Fields(field("excerpt")), " ")
		if r := []rune(excerpt); len(r) > supportSubjectMax {
			excerpt = string(r[:supportSubjectMax])
		}
		subject := fmt.Sprintf(i18n.T(lang, "support.notify.subject"), excerpt)
		body := fmt.Sprintf(i18n.T(lang, "support.notify.body"), dash(field("name")), dash(field("email")),
			dash(field("phone")), field("excerpt"))
		_ = svc.Enqueue(ctx, to, subject, body)
	}
}

// dash shows an empty detail as a dash, so the email never has a blank line where a value should be.
func dash(s string) string {
	if s == "" || s == "<nil>" {
		return "-"
	}
	return s
}

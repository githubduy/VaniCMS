package mail

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/hooks"
)

// OrderNotifier emails the owner about each new order. The owner is the first active administrator.
func OrderNotifier(db *sql.DB, svc *Service) hooks.Handler {
	return func(ctx context.Context, data map[string]any) {
		var to string
		if err := db.QueryRowContext(ctx, `SELECT email FROM users WHERE role = 'admin' AND disabled = 0 AND email <> '' ORDER BY id LIMIT 1`).Scan(&to); err != nil {
			return
		}
		lang := settings.Get(ctx, db, "core", "locale", i18n.Default)
		field := func(k string) string { return fmt.Sprint(data[k]) }
		subject := fmt.Sprintf(i18n.T(lang, "order.notify.subject"), field("code"))
		body := fmt.Sprintf(i18n.T(lang, "order.notify.body"), field("code"), field("name"), field("phone"),
			field("address"), field("payment"), field("total"), field("currency"))
		_ = svc.Enqueue(ctx, to, subject, body)
	}
}

package mail

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/vanicms/vanicms/core/features/settings"
	"github.com/vanicms/vanicms/core/i18n"
	"github.com/vanicms/vanicms/core/shared/hooks"
)

// StockNotifier emails the owner when a product variant runs low after an order. The shop emits stock.low.
func StockNotifier(db *sql.DB, svc *Service) hooks.Handler {
	return func(ctx context.Context, data map[string]any) {
		var to string
		if err := db.QueryRowContext(ctx, `SELECT email FROM users WHERE role = 'admin' AND disabled = 0 AND email <> '' ORDER BY id LIMIT 1`).Scan(&to); err != nil {
			return
		}
		lang := settings.Get(ctx, db, "core", "locale", i18n.Default)
		field := func(k string) string { return fmt.Sprint(data[k]) }
		subject := fmt.Sprintf(i18n.T(lang, "stock.notify.subject"), field("product"))
		body := fmt.Sprintf(i18n.T(lang, "stock.notify.body"), field("product"), field("stock"), field("threshold"))
		_ = svc.Enqueue(ctx, to, subject, body)
	}
}

package webhooks

// Migrations are applied by the core before the module serves. Tables are prefixed with the module id.
var Migrations = map[string]string{
	"001_webhooks.sql": `
CREATE TABLE webhooks_endpoints (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	url TEXT NOT NULL,                         -- https address that receives the events
	events TEXT NOT NULL,                      -- comma-separated event names
	secret TEXT NOT NULL,                      -- signing secret, sealed with the module key
	active INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0,1)),
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE webhooks_deliveries (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	endpoint_id INTEGER NOT NULL REFERENCES webhooks_endpoints(id) ON DELETE CASCADE,
	event TEXT NOT NULL,
	event_key TEXT NOT NULL,                   -- identity of the event; one event is queued once per address
	delivery_id TEXT NOT NULL UNIQUE,          -- sent as X-Vani-Delivery; the same on every try
	body TEXT NOT NULL,                        -- the JSON sent, kept so every try sends the same bytes
	status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','delivered','failed')),
	attempts INTEGER NOT NULL DEFAULT 0,
	last_code INTEGER NOT NULL DEFAULT 0,      -- HTTP status of the last try, 0 when no answer came
	last_error TEXT NOT NULL DEFAULT '',
	next_at TEXT NOT NULL,                     -- UTC, when the next try may start
	created_at TEXT NOT NULL,
	UNIQUE (endpoint_id, event_key)
);
CREATE INDEX webhooks_deliveries_due ON webhooks_deliveries(status, next_at);
`,
}

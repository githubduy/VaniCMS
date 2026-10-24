-- Mail outbox: every message is stored here first and sent by the worker. Times are UTC text.
CREATE TABLE IF NOT EXISTS mail_outbox (
	id INTEGER PRIMARY KEY,
	to_addr TEXT NOT NULL,
	subject TEXT NOT NULL,
	body TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'queued',   -- queued, sent or failed
	attempts INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	next_try_at TEXT NOT NULL DEFAULT (datetime('now')),
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	sent_at TEXT
);
CREATE INDEX IF NOT EXISTS mail_outbox_due ON mail_outbox(status, next_try_at);

-- Password reset links. Only the hash of the token is stored; a link is used once.
CREATE TABLE IF NOT EXISTS password_resets (
	id INTEGER PRIMARY KEY,
	user_id INTEGER NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	expires_at TEXT NOT NULL,
	used_at TEXT,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

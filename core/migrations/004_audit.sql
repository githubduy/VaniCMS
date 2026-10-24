CREATE TABLE IF NOT EXISTS audit_log (
	id INTEGER PRIMARY KEY,
	user_id INTEGER,
	action TEXT NOT NULL,
	entity TEXT NOT NULL,
	entity_id INTEGER,
	detail TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS audit_log_entity ON audit_log(entity, entity_id);

CREATE TABLE IF NOT EXISTS media (
	id INTEGER PRIMARY KEY,
	path TEXT NOT NULL,              -- uploads/YYYY/MM/name.jpg (main image)
	sha256 TEXT NOT NULL,            -- of the uploaded bytes, for de-duplication
	mime TEXT NOT NULL DEFAULT 'image/jpeg',
	width INTEGER NOT NULL,
	height INTEGER NOT NULL,
	bytes INTEGER NOT NULL,
	alt TEXT NOT NULL DEFAULT '',
	variants TEXT NOT NULL DEFAULT '{}', -- {"800":"uploads/...-800.jpg","400":"..."}
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	deleted_at TEXT
);
CREATE INDEX IF NOT EXISTS media_sha256 ON media(sha256);

CREATE TABLE IF NOT EXISTS media_usage (
	media_id INTEGER NOT NULL REFERENCES media(id),
	owner TEXT NOT NULL,
	entity_id INTEGER NOT NULL,
	PRIMARY KEY (media_id, owner, entity_id)
);

ALTER TABLE users ADD COLUMN failed_logins INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN locked_until TEXT;

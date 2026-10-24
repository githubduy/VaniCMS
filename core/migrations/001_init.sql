CREATE TABLE IF NOT EXISTS settings (
	owner TEXT NOT NULL DEFAULT 'core',
	key TEXT NOT NULL,
	value TEXT NOT NULL,
	PRIMARY KEY (owner, key)
);

INSERT OR IGNORE INTO settings (owner, key, value) VALUES ('core', 'site_name', 'VaniCMS');

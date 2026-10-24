-- Content: pages now (type 'page'); news or products can share the table later.
CREATE TABLE IF NOT EXISTS content (
	id INTEGER PRIMARY KEY,
	type TEXT NOT NULL,                   -- 'page'
	slug TEXT NOT NULL,                   -- the address after the site: gioi-thieu for /gioi-thieu
	title TEXT NOT NULL,
	summary TEXT NOT NULL DEFAULT '',     -- optional short description for search and share cards
	blocks TEXT NOT NULL DEFAULT '[]',    -- JSON list of blocks, see core/features/blocks
	status TEXT NOT NULL DEFAULT 'draft', -- 'draft' (owner only) or 'published'
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at TEXT NOT NULL DEFAULT (datetime('now')),
	UNIQUE (type, slug)
);

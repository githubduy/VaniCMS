-- Menus: the header and footer entries. parent_id 0 is the top level. page_id 0 means the entry links to url.
CREATE TABLE IF NOT EXISTS menu_items (
	id INTEGER PRIMARY KEY,
	position TEXT NOT NULL,                -- 'header' or 'footer'
	parent_id INTEGER NOT NULL DEFAULT 0,  -- the entry this one sits under; 0 = top level
	sort INTEGER NOT NULL DEFAULT 0,       -- order among its siblings, counted from 1
	label TEXT NOT NULL,
	page_id INTEGER NOT NULL DEFAULT 0,    -- a page of the content table; 0 when url is used
	url TEXT NOT NULL DEFAULT '',          -- a web address or a path on this site
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX IF NOT EXISTS menu_items_position ON menu_items(position, parent_id, sort);

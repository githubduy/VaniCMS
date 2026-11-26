package support

// Migrations are applied by the core before the module serves. Tables are prefixed with the module id.
var Migrations = map[string]string{
	"001_support.sql": `
CREATE TABLE support_messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	email TEXT NOT NULL DEFAULT '',
	phone TEXT NOT NULL DEFAULT '',
	subject TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE support_chats (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	token TEXT NOT NULL UNIQUE,              -- the visitor's secret, kept in their cookie
	status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	last_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE support_chat_lines (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	chat_id INTEGER NOT NULL REFERENCES support_chats(id) ON DELETE CASCADE,
	from_staff INTEGER NOT NULL CHECK (from_staff IN (0,1)),
	body TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX support_chat_lines_chat ON support_chat_lines(chat_id, id);
CREATE TABLE support_policies (
	slug TEXT PRIMARY KEY,                   -- returns, shipping, privacy, terms
	title TEXT NOT NULL DEFAULT '',          -- empty: the default title of the language is used
	body TEXT NOT NULL DEFAULT '',           -- plain text; a blank line starts a new paragraph
	updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
INSERT INTO support_policies (slug) VALUES ('returns'), ('shipping'), ('privacy'), ('terms');
`,
}

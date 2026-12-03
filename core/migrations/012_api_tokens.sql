-- API tokens for extensions that call /api/v1. Only the SHA-256 hash of a token is stored; the token itself is shown
-- once, when it is created. scopes is a comma-separated list of scope names (see apitokens.Scopes). A revoked token
-- keeps its row, with revoked_at set, so the audit trail still names it.
CREATE TABLE IF NOT EXISTS api_tokens (
	id INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	token_hash TEXT NOT NULL UNIQUE,
	scopes TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	last_used_at TEXT,
	revoked_at TEXT
);

-- An account name to log in with, as an alternative to the email. Optional: an account without one logs in by email.
-- Unique and case-insensitive, like the email.
ALTER TABLE users ADD COLUMN username TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX IF NOT EXISTS users_username ON users (username COLLATE NOCASE) WHERE username <> '';

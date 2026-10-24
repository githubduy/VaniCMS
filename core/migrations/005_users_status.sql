-- A disabled user cannot sign in, and their sessions stop working at once.
ALTER TABLE users ADD COLUMN disabled INTEGER NOT NULL DEFAULT 0;

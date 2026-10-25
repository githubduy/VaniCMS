-- Module Manager: the name a plugin announces, shown next to its folder name. Filled in when the plugin starts or is installed.
ALTER TABLE plugins ADD COLUMN name TEXT NOT NULL DEFAULT '';

package catalog

// Migrations are sent to the core in the handshake; the core applies them with owner "shop".
var Migrations = map[string]string{
	"001_catalog.sql": `
CREATE TABLE IF NOT EXISTS shop_categories (
	id INTEGER PRIMARY KEY,
	parent_id INTEGER REFERENCES shop_categories(id),
	name TEXT NOT NULL,
	slug TEXT NOT NULL UNIQUE,
	sort INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS shop_products (
	id INTEGER PRIMARY KEY,
	category_id INTEGER REFERENCES shop_categories(id),
	name TEXT NOT NULL,
	slug TEXT NOT NULL UNIQUE,
	price INTEGER NOT NULL,          -- minor units of the store currency
	sale_price INTEGER,
	stock INTEGER,                   -- NULL = not tracked
	description TEXT NOT NULL DEFAULT '',
	options TEXT NOT NULL DEFAULT '[]',
	status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published')),
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS shop_product_images (
	product_id INTEGER NOT NULL REFERENCES shop_products(id) ON DELETE CASCADE,
	media_id INTEGER NOT NULL REFERENCES media(id),
	sort INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (product_id, media_id)
);
CREATE TABLE IF NOT EXISTS shop_variants (
	id INTEGER PRIMARY KEY,
	product_id INTEGER NOT NULL REFERENCES shop_products(id) ON DELETE CASCADE,
	sku TEXT NOT NULL DEFAULT '',
	options TEXT NOT NULL DEFAULT '{}',
	label TEXT NOT NULL DEFAULT '',
	price INTEGER NOT NULL,
	stock INTEGER,
	media_id INTEGER REFERENCES media(id)
);
CREATE INDEX IF NOT EXISTS shop_variants_product ON shop_variants(product_id);
`,
}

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
	"002_orders.sql": `
CREATE TABLE IF NOT EXISTS shop_carts (
	token_hash TEXT PRIMARY KEY,
	updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS shop_cart_items (
	cart TEXT NOT NULL REFERENCES shop_carts(token_hash) ON DELETE CASCADE,
	variant_id INTEGER NOT NULL REFERENCES shop_variants(id) ON DELETE CASCADE,
	qty INTEGER NOT NULL CHECK (qty > 0),
	PRIMARY KEY (cart, variant_id)
);
CREATE TABLE IF NOT EXISTS shop_orders (
	id INTEGER PRIMARY KEY,
	code TEXT NOT NULL UNIQUE,
	view_token TEXT NOT NULL,          -- secret part of the customer's order link
	customer_name TEXT NOT NULL,
	phone TEXT NOT NULL,
	address TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	payment TEXT NOT NULL CHECK (payment IN ('cod','bank','message')),
	status TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new','confirmed','shipping','done','cancelled')),
	currency TEXT NOT NULL,
	total INTEGER NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS shop_order_items (
	order_id INTEGER NOT NULL REFERENCES shop_orders(id) ON DELETE CASCADE,
	product_id INTEGER,
	variant_id INTEGER,
	name TEXT NOT NULL,                -- name and price as they were when ordered
	price INTEGER NOT NULL,
	qty INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS shop_orders_status ON shop_orders(status, id);
`,
	"003_variant_overrides.sql": `
-- A variant holds its own price or stock only when it differs from the product's shared value (NULL = follows it).
ALTER TABLE shop_variants ADD COLUMN price_override INTEGER;
ALTER TABLE shop_variants ADD COLUMN stock_override INTEGER;
UPDATE shop_variants SET price_override = CASE WHEN options = '{}' THEN NULL
	WHEN price = (SELECT p.price FROM shop_products p WHERE p.id = shop_variants.product_id) THEN NULL ELSE price END,
	stock_override = CASE WHEN options = '{}' THEN NULL
	WHEN stock IS (SELECT p.stock FROM shop_products p WHERE p.id = shop_variants.product_id) THEN NULL ELSE stock END;
-- A product without options keeps the price and stock its only variant held.
UPDATE shop_products SET price = (SELECT v.price FROM shop_variants v WHERE v.product_id = shop_products.id AND v.options = '{}')
	WHERE EXISTS (SELECT 1 FROM shop_variants v WHERE v.product_id = shop_products.id AND v.options = '{}');
UPDATE shop_products SET stock = (SELECT v.stock FROM shop_variants v WHERE v.product_id = shop_products.id AND v.options = '{}')
	WHERE EXISTS (SELECT 1 FROM shop_variants v WHERE v.product_id = shop_products.id AND v.options = '{}');
`,
}

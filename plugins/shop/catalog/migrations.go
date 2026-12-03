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
	"004_coupons_shipping.sql": `
-- Coupons: a percentage (1–100) or a fixed amount in minor units, optionally with a minimum, an expiry day and a limit.
CREATE TABLE IF NOT EXISTS shop_coupons (
	id INTEGER PRIMARY KEY,
	code TEXT NOT NULL UNIQUE COLLATE NOCASE,
	percent INTEGER NOT NULL DEFAULT 0,
	amount INTEGER NOT NULL CHECK (amount > 0),
	min_subtotal INTEGER NOT NULL DEFAULT 0,
	expires_at TEXT NOT NULL DEFAULT '',   -- YYYY-MM-DD, the last day it works; '' = never
	max_uses INTEGER NOT NULL DEFAULT 0,   -- 0 = no limit
	uses INTEGER NOT NULL DEFAULT 0,
	active INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
-- Each order keeps what it was charged: the discount, the shipping fee and the coupon code it used.
ALTER TABLE shop_orders ADD COLUMN discount INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shop_orders ADD COLUMN shipping INTEGER NOT NULL DEFAULT 0;
ALTER TABLE shop_orders ADD COLUMN coupon TEXT NOT NULL DEFAULT '';
`,
	"005_staff_notes_featured.sql": `
-- A private note the staff write on an order; the customer never sees it.
ALTER TABLE shop_orders ADD COLUMN staff_note TEXT NOT NULL DEFAULT '';
-- A featured product is listed first in the shop.
ALTER TABLE shop_products ADD COLUMN featured INTEGER NOT NULL DEFAULT 0;
`,
	// Card and PayPal need new payment values, and SQLite cannot change a CHECK in place. The table is rebuilt
	// with its items moved aside first, so dropping the parent cannot cascade into them.
	"006_card_paypal.sql": `
CREATE TABLE shop_orders_new (
	id INTEGER PRIMARY KEY,
	code TEXT NOT NULL UNIQUE,
	view_token TEXT NOT NULL,
	customer_name TEXT NOT NULL,
	phone TEXT NOT NULL,
	address TEXT NOT NULL,
	note TEXT NOT NULL DEFAULT '',
	payment TEXT NOT NULL CHECK (payment IN ('cod','bank','message','card','paypal')),
	status TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new','confirmed','shipping','done','cancelled')),
	currency TEXT NOT NULL,
	total INTEGER NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	updated_at TEXT NOT NULL DEFAULT (datetime('now')),
	discount INTEGER NOT NULL DEFAULT 0,
	shipping INTEGER NOT NULL DEFAULT 0,
	coupon TEXT NOT NULL DEFAULT '',
	staff_note TEXT NOT NULL DEFAULT '',
	paid_at TEXT NOT NULL DEFAULT '',      -- set once the provider confirms the payment
	pay_ref TEXT NOT NULL DEFAULT ''       -- Stripe checkout session id or PayPal order id
);
INSERT INTO shop_orders_new (id, code, view_token, customer_name, phone, address, note, payment, status, currency, total,
	created_at, updated_at, discount, shipping, coupon, staff_note)
	SELECT id, code, view_token, customer_name, phone, address, note, payment, status, currency, total,
	created_at, updated_at, discount, shipping, coupon, staff_note FROM shop_orders;
CREATE TABLE shop_order_items_keep AS SELECT * FROM shop_order_items;
DROP TABLE shop_order_items;
DROP TABLE shop_orders;
ALTER TABLE shop_orders_new RENAME TO shop_orders;
CREATE INDEX shop_orders_status ON shop_orders(status, id);
CREATE TABLE shop_order_items (
	order_id INTEGER NOT NULL REFERENCES shop_orders(id) ON DELETE CASCADE,
	product_id INTEGER,
	variant_id INTEGER,
	name TEXT NOT NULL,
	price INTEGER NOT NULL,
	qty INTEGER NOT NULL
);
INSERT INTO shop_order_items (order_id, product_id, variant_id, name, price, qty)
	SELECT order_id, product_id, variant_id, name, price, qty FROM shop_order_items_keep;
DROP TABLE shop_order_items_keep;
`,
	// The provider keys moved to the Payments module, which keeps them in its own settings. The copy keeps a key the
	// owner already saved; the shop's copy is removed so the secrets are kept in one place.
	"007_gateways_to_payments.sql": `
INSERT OR IGNORE INTO settings (owner, key, value)
	SELECT 'payments', key, value FROM settings
	WHERE owner = 'shop' AND key IN ('stripe_key', 'stripe_webhook', 'paypal_id', 'paypal_secret', 'paypal_mode');
DELETE FROM settings WHERE owner = 'shop' AND key IN ('stripe_key', 'stripe_webhook', 'paypal_id', 'paypal_secret', 'paypal_mode');
`,
	// Parts need a product code, a unit of sale and a spec sheet. The specs are kept as "Name: value" lines.
	"008_product_specs.sql": `
ALTER TABLE shop_products ADD COLUMN sku TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_products ADD COLUMN unit TEXT NOT NULL DEFAULT '';
ALTER TABLE shop_products ADD COLUMN specs TEXT NOT NULL DEFAULT '';
`,
	// A sample photo keeps its credit, because the licences of the bundled photos ask for it on the page.
	"009_photo_credits.sql": `
ALTER TABLE shop_product_images ADD COLUMN credit TEXT NOT NULL DEFAULT '';
`,
	// Bulk prices: from min_qty pieces on, each piece costs price (minor units of the store currency).
	"010_price_tiers.sql": `
CREATE TABLE IF NOT EXISTS shop_price_tiers (
	product_id INTEGER NOT NULL REFERENCES shop_products(id) ON DELETE CASCADE,
	min_qty INTEGER NOT NULL CHECK (min_qty >= 2),
	price INTEGER NOT NULL CHECK (price >= 0),
	PRIMARY KEY (product_id, min_qty)
);
`,
	// API v1. A variant keeps when its stock last changed, so the stock feed can page by updated_at. The triggers keep
	// that true for every path that moves stock (checkout, cancellation, admin save, API). The times have milliseconds,
	// so two changes in one second keep their order.
	"011_api.sql": `
ALTER TABLE shop_variants ADD COLUMN updated_at TEXT NOT NULL DEFAULT '';
UPDATE shop_variants SET updated_at = strftime('%Y-%m-%d %H:%M:%f', 'now');
CREATE TRIGGER shop_variants_touch_insert AFTER INSERT ON shop_variants
BEGIN
	UPDATE shop_variants SET updated_at = strftime('%Y-%m-%d %H:%M:%f', 'now') WHERE id = NEW.id;
END;
CREATE TRIGGER shop_variants_touch_override AFTER UPDATE OF stock_override ON shop_variants
WHEN NEW.stock_override IS NOT OLD.stock_override
BEGIN
	UPDATE shop_variants SET updated_at = strftime('%Y-%m-%d %H:%M:%f', 'now') WHERE id = NEW.id;
END;
CREATE TRIGGER shop_products_touch_stock AFTER UPDATE OF stock ON shop_products
WHEN NEW.stock IS NOT OLD.stock
BEGIN
	UPDATE shop_variants SET updated_at = strftime('%Y-%m-%d %H:%M:%f', 'now') WHERE product_id = NEW.id;
END;
CREATE INDEX IF NOT EXISTS shop_variants_updated ON shop_variants(updated_at, id);
-- Idempotency-Key of the API: a write made with a key is kept for 24 hours with the answer it got. The key is per API
-- token, and the fingerprint is the method, path and body of the request it came with.
CREATE TABLE IF NOT EXISTS shop_api_idempotency (
	token_id TEXT NOT NULL,
	idem_key TEXT NOT NULL,
	fingerprint TEXT NOT NULL,
	status INTEGER NOT NULL,
	response TEXT NOT NULL,
	created_at INTEGER NOT NULL,      -- unix seconds
	PRIMARY KEY (token_id, idem_key)
);
CREATE INDEX IF NOT EXISTS shop_api_idempotency_created ON shop_api_idempotency(created_at);
`,
}

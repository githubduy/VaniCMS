package pay

// Migrations are applied by the core before the module serves. Tables are prefixed with the module id.
var Migrations = map[string]string{
	"001_charges.sql": `
CREATE TABLE payments_charges (
	id TEXT PRIMARY KEY,                       -- random; the provider sees it as the reference
	owner TEXT NOT NULL,                       -- the module that asked, e.g. shop
	owner_ref TEXT NOT NULL,                   -- the owner's own record, e.g. the order code
	token TEXT NOT NULL,                       -- the owner's secret for the payer's links
	method TEXT NOT NULL CHECK (method IN ('card','paypal')),
	amount INTEGER NOT NULL CHECK (amount > 0),  -- minor units (cents, or whole dong)
	decimals INTEGER NOT NULL,
	currency TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	return_path TEXT NOT NULL,                 -- where the payer goes back to on this site
	status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','paid')),
	provider_ref TEXT NOT NULL DEFAULT '',     -- Stripe session id or PayPal order id
	paid_at TEXT NOT NULL DEFAULT '',
	announced INTEGER NOT NULL DEFAULT 0,      -- 1 once the owner got the payment.paid event
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	UNIQUE (owner, owner_ref)
);`,
}

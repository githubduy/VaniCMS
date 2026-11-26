package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// Shop holds the plugin's DB handle (the site SQLite file shared with the core).
type Shop struct{ DB *sql.DB }

// Currency reads the store currency from the store settings.
func (s *Shop) Currency(ctx context.Context) Currency {
	return CurrencyOf(s.StoreSettings(ctx).Currency)
}

// CurrencyFor is the store currency written in the number style of the request's language.
func (s *Shop) CurrencyFor(r *http.Request) Currency {
	return s.Currency(r.Context()).In(sdk.FormatOf(r))
}

// Input is a validated product form. Overrides holds what the form said about each variant row it showed.
type Input struct {
	Name, Description, Category, Status string
	Tiers                               []PriceTier
	SKU, Unit, Specs                    string
	Featured                            bool
	Price                               int64
	SalePrice, Stock                    *int64
	Options                             []Option
	MediaIDs                            []int64
	MediaCredits                        map[int64]string // credit of a photo the sample pack brings
	VariantSKU                          map[int64]string
	VariantMedia                        map[int64]int64
	Overrides                           map[int64]Override
}

// Override is what the form said about one variant. A value equal to the shared value the form was loaded
// with (or a blank stock) means "shared": the variant follows the shared value from then on.
type Override struct {
	PriceSet, StockSet bool
	Price, Stock       *int64
}

// Image is a product picture with its URLs.
type Image struct {
	MediaID       int64
	URL, Thumb    string // 1600 px and 400 px versions
	Mid           string // 800 px version
	Width, Height int
	Credit        string // who made the photo and under which licence; "" for the owner's own photos
}

// Variant is one sellable combination. Price and Stock are what the owner edits; Final is what a customer pays.
type Variant struct {
	ID    int64
	Label string
	Price int64
	Final int64
	SKU   string
	Media int64
	Thumb string
	Stock sql.NullInt64
}

// Product is what admin and public pages show.
type Product struct {
	ID                              int64
	Name, Slug, Description, Status string
	Category                        string
	SKU, Unit, Specs                string // product code, unit of sale, and the spec sheet as "Name: value" lines
	SpecRows                        []Spec
	Tiers                           []PriceTier // bulk prices, lowest quantity first
	Price                           int64
	SalePrice, Stock                sql.NullInt64
	Options                         []Option
	Images                          []Image
	Variants                        []Variant
	From                            int64 // the lowest price a customer pays, sale included
	Featured                        bool  // listed first in the shop
}

// Pricing rules, shared by every query. A variant without its own price pays the product price;
// the sale price applies when it is lower. A product without options keeps its stock on the product.
const (
	finalPrice = `CASE WHEN p.sale_price IS NOT NULL AND p.sale_price < COALESCE(v.price_override, p.price)
		THEN p.sale_price ELSE COALESCE(v.price_override, p.price) END`
	ownStock = `CASE WHEN v.options = '{}' THEN p.stock ELSE COALESCE(v.stock_override, p.stock) END`
)

// Save creates (id == 0) or updates a product with its photos and variants, in one transaction.
func (s *Shop) Save(ctx context.Context, id int64, in Input) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	catID, err := categoryID(ctx, tx, in.Category)
	if err != nil {
		return 0, err
	}
	opts, _ := json.Marshal(in.Options)
	var oldOpts string
	var oldPrice int64
	var oldStock sql.NullInt64
	if id == 0 {
		slug, err := uniqueSlug(ctx, tx, Slugify(in.Name))
		if err != nil {
			return 0, err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO shop_products (category_id, name, slug, price, sale_price, stock, description, options, status, featured, sku, unit, specs)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, catID, in.Name, slug, in.Price, in.SalePrice, in.Stock, in.Description, string(opts), in.Status, in.Featured, in.SKU, in.Unit, in.Specs)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else {
		if err := tx.QueryRowContext(ctx, `SELECT options, price, stock FROM shop_products WHERE id = ?`, id).Scan(&oldOpts, &oldPrice, &oldStock); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_products SET category_id = ?, name = ?, price = ?, sale_price = ?, stock = ?, description = ?, options = ?, status = ?, featured = ?, sku = ?, unit = ?, specs = ?,
			updated_at = datetime('now') WHERE id = ?`, catID, in.Name, in.Price, in.SalePrice, in.Stock, in.Description, string(opts), in.Status, in.Featured, in.SKU, in.Unit, in.Specs, id); err != nil {
			return 0, err
		}
	}
	if err := saveImages(ctx, tx, id, in.MediaIDs, in.MediaCredits); err != nil {
		return 0, err
	}
	if err := saveTiers(ctx, tx, id, in.Tiers); err != nil {
		return 0, err
	}
	if err := syncVariants(ctx, tx, id, in, string(opts), oldOpts, oldPrice, oldStock); err != nil {
		return 0, err
	}
	if err := saveVariantFields(ctx, tx, id, in.VariantSKU, in.VariantMedia); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

func categoryID(ctx context.Context, tx *sql.Tx, name string) (any, error) {
	if name == "" {
		return nil, nil
	}
	slug := Slugify(name)
	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO shop_categories (name, slug) VALUES (?, ?)`, name, slug); err != nil {
		return nil, err
	}
	var c int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM shop_categories WHERE slug = ?`, slug).Scan(&c); err != nil {
		return nil, err
	}
	return c, nil
}

func saveImages(ctx context.Context, tx *sql.Tx, productID int64, mediaIDs []int64, credits map[int64]string) error {
	// A photo that stays keeps its credit, so editing the product does not drop it.
	kept := map[int64]string{}
	rows, err := tx.QueryContext(ctx, `SELECT media_id, credit FROM shop_product_images WHERE product_id = ?`, productID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var mid int64
		var credit string
		if err := rows.Scan(&mid, &credit); err != nil {
			rows.Close()
			return err
		}
		kept[mid] = credit
	}
	rows.Close()
	if _, err := tx.ExecContext(ctx, `DELETE FROM shop_product_images WHERE product_id = ?`, productID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_usage WHERE owner = 'shop' AND entity_id = ?`, productID); err != nil {
		return err
	}
	for i, mid := range mediaIDs {
		credit := credits[mid]
		if credit == "" {
			credit = kept[mid]
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO shop_product_images (product_id, media_id, sort, credit) VALUES (?, ?, ?, ?)`, productID, mid, i, credit); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO media_usage (media_id, owner, entity_id) VALUES (?, 'shop', ?)`, mid, productID); err != nil {
			return err
		}
	}
	return nil
}

// ownValue is the price and stock a variant holds itself (NULL = follows the product).
type ownValue struct{ price, stock sql.NullInt64 }

// currentVariants returns the variant id and the own values of each combination (keyed by its options JSON).
func currentVariants(ctx context.Context, tx *sql.Tx, productID int64) (map[string]int64, map[string]ownValue, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, options, price_override, stock_override FROM shop_variants WHERE product_id = ?`, productID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ids := map[string]int64{}
	own := map[string]ownValue{}
	for rows.Next() {
		var id int64
		var key string
		var o ownValue
		if err := rows.Scan(&id, &key, &o.price, &o.stock); err != nil {
			return nil, nil, err
		}
		ids[key] = id
		own[key] = o
	}
	return ids, own, rows.Err()
}

// syncVariants keeps one variant per combination of options. Changing the options rebuilds the combinations,
// but keeps the own price and stock of every combination that still exists, so no stock count is lost.
// The overrides from the form are applied by combination, so they also work when options changed in the same save.
func syncVariants(ctx context.Context, tx *sql.Tx, productID int64, in Input, optsJSON, oldOptsJSON string, oldPrice int64, oldStock sql.NullInt64) error {
	before, own, err := currentVariants(ctx, tx, productID)
	if err != nil {
		return err
	}
	now := before
	if optsJSON != oldOptsJSON {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_variants WHERE product_id = ?`, productID); err != nil {
			return err
		}
		for _, combo := range Combinations(in.Options) {
			b, _ := json.Marshal(combo)
			kept := own[string(b)]
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_variants (product_id, options, label, price, price_override, stock_override)
				VALUES (?, ?, ?, ?, ?, ?)`, productID, string(b), Label(in.Options, combo), in.Price, kept.price, kept.stock); err != nil {
				return err
			}
		}
		if now, _, err = currentVariants(ctx, tx, productID); err != nil {
			return err
		}
	}
	keyOf := map[int64]string{}
	for key, id := range before {
		keyOf[id] = key
	}
	for postedID, ov := range in.Overrides {
		key, ok := keyOf[postedID]
		if !ok || key == "{}" { // a product without options has no own values
			continue
		}
		id, ok := now[key]
		if !ok {
			continue
		}
		if err := applyOverride(ctx, tx, id, ov, oldPrice, oldStock); err != nil {
			return err
		}
	}
	return nil
}

// applyOverride stores what the form said about one variant. A value equal to the shared value means "shared".
func applyOverride(ctx context.Context, tx *sql.Tx, variantID int64, ov Override, oldPrice int64, oldStock sql.NullInt64) error {
	if ov.PriceSet {
		price := sql.NullInt64{}
		if ov.Price != nil && *ov.Price != oldPrice {
			price = sql.NullInt64{Int64: *ov.Price, Valid: true}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_variants SET price_override = ? WHERE id = ?`, price, variantID); err != nil {
			return err
		}
	}
	if ov.StockSet {
		stock := sql.NullInt64{}
		if ov.Stock != nil && !(oldStock.Valid && *ov.Stock == oldStock.Int64) {
			stock = sql.NullInt64{Int64: *ov.Stock, Valid: true}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_variants SET stock_override = ? WHERE id = ?`, stock, variantID); err != nil {
			return err
		}
	}
	return nil
}

// takeStock lowers the stock a sale uses. The first sale of a size with no own number copies the shared number.
func takeStock(ctx context.Context, tx *sql.Tx, variantID, qty int64) error {
	return moveStock(ctx, tx, variantID, -qty)
}

// giveStock puts the stock back, for a cancelled order.
func giveStock(ctx context.Context, tx *sql.Tx, variantID, qty int64) error {
	return moveStock(ctx, tx, variantID, qty)
}

func moveStock(ctx context.Context, tx *sql.Tx, variantID, delta int64) error {
	var simple bool
	var productID int64
	var own, shared sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT v.options = '{}', v.product_id, v.stock_override, p.stock
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE v.id = ?`, variantID).Scan(&simple, &productID, &own, &shared)
	if errors.Is(err, sql.ErrNoRows) { // the combination was removed later; there is nothing to count
		return nil
	}
	if err != nil {
		return err
	}
	if simple {
		if !shared.Valid { // not tracked
			return nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE shop_products SET stock = stock + ? WHERE id = ?`, delta, productID)
		return err
	}
	current := shared
	if own.Valid {
		current = own
	}
	if !current.Valid {
		return nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE shop_variants SET stock_override = ? WHERE id = ?`, current.Int64+delta, variantID)
	return err
}

func uniqueSlug(ctx context.Context, tx *sql.Tx, base string) (string, error) {
	slug := base
	for i := 2; ; i++ {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_products WHERE slug = ?`, slug).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return slug, nil
		}
		slug = base + "-" + strconv.Itoa(i)
	}
}

const productCols = `p.id, p.name, p.slug, p.description, p.status, COALESCE(c.name, ''), p.price, p.sale_price, p.stock, p.options, p.featured, p.sku, p.unit, p.specs
	FROM shop_products p LEFT JOIN shop_categories c ON c.id = p.category_id`

// List returns products, newest first; publishedOnly for the public shop.
func (s *Shop) List(ctx context.Context, publishedOnly bool) ([]Product, error) {
	return s.query(ctx, publishedOnly, "")
}

// query loads the products that match cond, an SQL condition on p and c with its arguments, newest first.
func (s *Shop) query(ctx context.Context, publishedOnly bool, cond string, args ...any) ([]Product, error) {
	var conds []string
	if publishedOnly {
		conds = append(conds, `p.status = 'published'`)
	}
	if cond != "" {
		conds = append(conds, cond)
	}
	q := `SELECT ` + productCols
	if len(conds) > 0 {
		q += ` WHERE ` + strings.Join(conds, ` AND `)
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY p.id DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	lowest, err := s.lowestPrices(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Images, _ = s.images(ctx, out[i].ID)
		out[i].From = effective(out[i])
		if f, ok := lowest[out[i].ID]; ok {
			out[i].From = f
		}
	}
	return out, nil
}

// lowestPrices returns the lowest price a customer pays for each product.
func (s *Shop) lowestPrices(ctx context.Context) (map[int64]int64, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT v.product_id, MIN(`+finalPrice+`)
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id GROUP BY v.product_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var id, price int64
		if err := rows.Scan(&id, &price); err != nil {
			return nil, err
		}
		out[id] = price
	}
	return out, rows.Err()
}

// Get loads one product by id or slug with its photos and variants.
func (s *Shop) Get(ctx context.Context, id int64, slug string) (Product, error) {
	where, arg := ` WHERE p.id = ?`, any(id)
	if slug != "" {
		where, arg = ` WHERE p.slug = ?`, slug
	}
	p, err := scanProduct(s.DB.QueryRowContext(ctx, `SELECT `+productCols+where, arg))
	if err != nil {
		return p, err
	}
	if p.Images, err = s.images(ctx, p.ID); err != nil {
		return p, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.id, v.label, COALESCE(v.price_override, p.price), `+finalPrice+`, `+ownStock+`
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE v.product_id = ? ORDER BY v.id`, p.ID)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var v Variant
		if err := rows.Scan(&v.ID, &v.Label, &v.Price, &v.Final, &v.Stock); err != nil {
			return p, err
		}
		p.Variants = append(p.Variants, v)
	}
	if err := rows.Err(); err != nil {
		return p, err
	}
	if err := s.variantExtras(ctx, &p); err != nil {
		return p, err
	}
	tiers, err := loadTiers(ctx, s.DB, []int64{p.ID})
	if err != nil {
		return p, err
	}
	p.Tiers = tiers[p.ID]
	p.From = effective(p)
	for i, v := range p.Variants {
		if i == 0 || v.Final < p.From {
			p.From = v.Final
		}
	}
	return p, nil
}

type scanner interface{ Scan(...any) error }

func scanProduct(r scanner) (Product, error) {
	var p Product
	var opts string
	err := r.Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.Status, &p.Category, &p.Price, &p.SalePrice, &p.Stock, &opts, &p.Featured,
		&p.SKU, &p.Unit, &p.Specs)
	_ = json.Unmarshal([]byte(opts), &p.Options)
	p.SpecRows = ParseSpecs(p.Specs)
	return p, err
}

func (s *Shop) images(ctx context.Context, productID int64) ([]Image, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.path, m.variants, m.width, m.height, i.credit FROM shop_product_images i
		JOIN media m ON m.id = i.media_id WHERE i.product_id = ? AND m.deleted_at IS NULL ORDER BY i.sort`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Image
	for rows.Next() {
		var im Image
		var path, variants string
		if err := rows.Scan(&im.MediaID, &path, &variants, &im.Width, &im.Height, &im.Credit); err != nil {
			return nil, err
		}
		var v map[string]string
		_ = json.Unmarshal([]byte(variants), &v)
		im.URL, im.Thumb, im.Mid = "/"+path, "/"+path, "/"+path
		if t := v["400"]; t != "" {
			im.Thumb = "/" + t
		}
		if t := v["800"]; t != "" {
			im.Mid = "/" + t
		}
		out = append(out, im)
	}
	return out, rows.Err()
}

// ParseIDs reads "3,5,9" into ids, skipping junk.
func ParseIDs(s string) []int64 {
	var out []int64
	for _, part := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

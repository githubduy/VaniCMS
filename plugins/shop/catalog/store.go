package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
)

// Shop holds the plugin's DB handle (the site SQLite file shared with the core).
type Shop struct{ DB *sql.DB }

// Currency reads the store currency from core settings (VND until the store config step in M3).
func (s *Shop) Currency(ctx context.Context) Currency {
	return CurrencyOf(s.StoreSettings(ctx).Currency)
}

// Input is a validated product form.
type Input struct {
	Name, Description, Category, Status string
	Price                               int64
	SalePrice, Stock                    *int64
	Options                             []Option
	MediaIDs                            []int64
}

// Image is a product picture with its URLs.
type Image struct {
	MediaID       int64
	URL, Thumb    string // 1600 and 400 px versions
	Mid           string // 800 px version
	Width, Height int
}

// Variant is one sellable combination.
type Variant struct {
	ID    int64
	Label string
	Price int64
	Stock sql.NullInt64
}

// Product is what admin and public pages show.
type Product struct {
	ID                              int64
	Name, Slug, Description, Status string
	Category                        string
	Price                           int64
	SalePrice, Stock                sql.NullInt64
	Options                         []Option
	Images                          []Image
	Variants                        []Variant
}

// Save creates (id == 0) or updates a product, its images and its variants in one transaction.
func (s *Shop) Save(ctx context.Context, id int64, in Input) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var catID any
	if in.Category != "" {
		slug := Slugify(in.Category)
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO shop_categories (name, slug) VALUES (?, ?)`, in.Category, slug); err != nil {
			return 0, err
		}
		var c int64
		if err := tx.QueryRowContext(ctx, `SELECT id FROM shop_categories WHERE slug = ?`, slug).Scan(&c); err != nil {
			return 0, err
		}
		catID = c
	}
	opts, _ := json.Marshal(in.Options)
	var oldOpts string
	if id == 0 {
		slug, err := uniqueSlug(ctx, tx, Slugify(in.Name))
		if err != nil {
			return 0, err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO shop_products (category_id, name, slug, price, sale_price, stock, description, options, status)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, catID, in.Name, slug, in.Price, in.SalePrice, in.Stock, in.Description, string(opts), in.Status)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else {
		if err := tx.QueryRowContext(ctx, `SELECT options FROM shop_products WHERE id = ?`, id).Scan(&oldOpts); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_products SET category_id=?, name=?, price=?, sale_price=?, stock=?, description=?, options=?, status=?,
			updated_at=datetime('now') WHERE id=?`, catID, in.Name, in.Price, in.SalePrice, in.Stock, in.Description, string(opts), in.Status, id); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM shop_product_images WHERE product_id = ?`, id); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_usage WHERE owner='shop' AND entity_id = ?`, id); err != nil {
		return 0, err
	}
	for i, mid := range in.MediaIDs {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO shop_product_images (product_id, media_id, sort) VALUES (?, ?, ?)`, id, mid, i); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO media_usage (media_id, owner, entity_id) VALUES (?, 'shop', ?)`, mid, id); err != nil {
			return 0, err
		}
	}
	// Options changed (or new product): rebuild variants with the product price and stock.
	if string(opts) != oldOpts {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shop_variants WHERE product_id = ?`, id); err != nil {
			return 0, err
		}
		for _, combo := range Combinations(in.Options) {
			b, _ := json.Marshal(combo)
			if _, err := tx.ExecContext(ctx, `INSERT INTO shop_variants (product_id, options, label, price, stock) VALUES (?, ?, ?, ?, ?)`,
				id, string(b), Label(in.Options, combo), in.Price, in.Stock); err != nil {
				return 0, err
			}
		}
	}
	return id, tx.Commit()
}

// SetVariant updates the price and stock of one variant of a product.
func (s *Shop) SetVariant(ctx context.Context, productID, variantID, price int64, stock *int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE shop_variants SET price = ?, stock = ? WHERE id = ? AND product_id = ?`, price, stock, variantID, productID)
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

const productCols = `p.id, p.name, p.slug, p.description, p.status, COALESCE(c.name, ''), p.price, p.sale_price, p.stock, p.options
	FROM shop_products p LEFT JOIN shop_categories c ON c.id = p.category_id`

// List returns products, newest first; publishedOnly for the public shop.
func (s *Shop) List(ctx context.Context, publishedOnly bool) ([]Product, error) {
	q := `SELECT ` + productCols
	if publishedOnly {
		q += ` WHERE p.status = 'published'`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY p.id DESC LIMIT 500`)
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
	for i := range out {
		out[i].Images, _ = s.images(ctx, out[i].ID)
	}
	return out, nil
}

// Get loads one product by id or slug with images and variants.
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
	rows, err := s.DB.QueryContext(ctx, `SELECT id, label, price, stock FROM shop_variants WHERE product_id = ? ORDER BY id`, p.ID)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		var v Variant
		if err := rows.Scan(&v.ID, &v.Label, &v.Price, &v.Stock); err != nil {
			return p, err
		}
		p.Variants = append(p.Variants, v)
	}
	return p, rows.Err()
}

type scanner interface{ Scan(...any) error }

func scanProduct(r scanner) (Product, error) {
	var p Product
	var opts string
	err := r.Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.Status, &p.Category, &p.Price, &p.SalePrice, &p.Stock, &opts)
	_ = json.Unmarshal([]byte(opts), &p.Options)
	return p, err
}

func (s *Shop) images(ctx context.Context, productID int64) ([]Image, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.path, m.variants, m.width, m.height FROM shop_product_images i
		JOIN media m ON m.id = i.media_id WHERE i.product_id = ? AND m.deleted_at IS NULL ORDER BY i.sort`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Image
	for rows.Next() {
		var im Image
		var path, variants string
		if err := rows.Scan(&im.MediaID, &path, &variants, &im.Width, &im.Height); err != nil {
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

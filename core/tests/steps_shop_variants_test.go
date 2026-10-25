package tests

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// variantChange is the SKU, and the photo name when there is one, that the owner gives a size.
type variantChange struct{ size, sku, photo string }

// postVariants saves the product form with the given sizes changed. Everything else keeps its value, as it does in
// a browser: the price, the stock and the photos of the product, and the price and stock of each size.
func (w *world) postVariants(product string, changes ...variantChange) error {
	var id, price int64
	var category, opts string
	var stock sql.NullInt64
	if err := w.app.DB.QueryRow(`SELECT p.id, p.price, COALESCE(c.name, ''), p.options, p.stock FROM shop_products p
		LEFT JOIN shop_categories c ON c.id = p.category_id WHERE p.name = ?`, product).Scan(&id, &price, &category, &opts, &stock); err != nil {
		return err
	}
	photos, err := w.productPhotos(id)
	if err != nil {
		return err
	}
	for _, c := range changes {
		if c.photo == "" {
			continue
		}
		pid, err := w.photoID(c.photo)
		if err != nil {
			return err
		}
		if s := strconv.FormatInt(pid, 10); !slices.Contains(photos, s) {
			photos = append(photos, s)
		}
	}
	form := url.Values{"name": {product}, "price": {strconv.FormatInt(price, 10)}, "category": {category},
		"action": {"publish"}, "media_ids": {strings.Join(photos, ",")}}
	if stock.Valid {
		form.Set("stock", strconv.FormatInt(stock.Int64, 10))
	}
	var options []savedOption
	_ = json.Unmarshal([]byte(opts), &options)
	if len(options) > 0 {
		form.Set("option1_name", options[0].Name)
		form.Set("option1_values", strings.Join(options[0].Values, ", "))
	}
	rows, err := w.sizeRows(id)
	if err != nil {
		return err
	}
	for _, r := range rows {
		form.Set(fmt.Sprintf("variant_price_%d", r.id), strconv.FormatInt(r.price, 10))
		if r.stock.Valid {
			form.Set(fmt.Sprintf("variant_stock_%d", r.id), strconv.FormatInt(r.stock.Int64, 10))
		}
		sku, photo := r.sku, r.media
		for _, c := range changes {
			if c.size != r.label {
				continue
			}
			sku = c.sku
			if c.photo != "" {
				if photo, err = w.photoID(c.photo); err != nil {
					return err
				}
			}
		}
		form.Set(fmt.Sprintf("variant_sku_%d", r.id), sku)
		form.Set(fmt.Sprintf("variant_media_%d", r.id), strconv.FormatInt(photo, 10))
	}
	return w.post(w.client, fmt.Sprintf("/admin/shop/products/%d", id), form)
}

// productPhotos lists the photo ids a product has, in order, as form values.
func (w *world) productPhotos(productID int64) ([]string, error) {
	rows, err := w.app.DB.Query(`SELECT media_id FROM shop_product_images WHERE product_id = ? ORDER BY sort`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	photos := []string{}
	for rows.Next() {
		var m int64
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		photos = append(photos, strconv.FormatInt(m, 10))
	}
	return photos, rows.Err()
}

// sizeRow is one variant row of a product as the form shows it.
type sizeRow struct {
	id, media, price int64
	label, sku       string
	stock            sql.NullInt64
}

// sizeRows reads every variant row of a product.
func (w *world) sizeRows(productID int64) ([]sizeRow, error) {
	rows, err := w.app.DB.Query(`SELECT v.id, v.label, v.sku, COALESCE(v.media_id, 0), COALESCE(v.price_override, p.price),
		CASE WHEN v.options = '{}' THEN p.stock ELSE COALESCE(v.stock_override, p.stock) END
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE v.product_id = ? ORDER BY v.id`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []sizeRow
	for rows.Next() {
		var r sizeRow
		if err := rows.Scan(&r.id, &r.label, &r.sku, &r.media, &r.price, &r.stock); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ownerSetsSKU saves a SKU for one size, and expects the product to be saved.
func (w *world) ownerSetsSKU(product, size, sku string) error {
	if err := w.postVariants(product, variantChange{size: size, sku: sku}); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

// ownerSetsSKUWithPhoto saves a SKU and a photo for one size, and expects the product to be saved.
func (w *world) ownerSetsSKUWithPhoto(product, size, sku, photo string) error {
	if err := w.postVariants(product, variantChange{size: size, sku: sku, photo: photo}); err != nil {
		return err
	}
	return w.status(http.StatusSeeOther)
}

// ownerTriesSKU saves a SKU for one size without expecting anything; the scenario checks the answer.
func (w *world) ownerTriesSKU(product, size, sku string) error {
	return w.postVariants(product, variantChange{size: size, sku: sku})
}

// ownerTriesSameSKU gives two sizes the same SKU in one form, which the shop refuses.
func (w *world) ownerTriesSameSKU(product, a, b, sku string) error {
	return w.postVariants(product, variantChange{size: a, sku: sku}, variantChange{size: b, sku: sku})
}

// variantHasSKU checks the SKU a size has in the database.
func (w *world) variantHasSKU(product, size, sku string) error {
	var got string
	if err := w.app.DB.QueryRow(`SELECT v.sku FROM shop_variants v JOIN shop_products p ON p.id = v.product_id
		WHERE p.name = ? AND v.label = ?`, product, size).Scan(&got); err != nil {
		return err
	}
	if got != sku {
		return fmt.Errorf("the SKU of %s %s is %q, want %q", product, size, got, sku)
	}
	return nil
}

// variantShowsPhoto checks the photo a size has in the database.
func (w *world) variantShowsPhoto(product, size, photo string) error {
	var got int64
	if err := w.app.DB.QueryRow(`SELECT COALESCE(v.media_id, 0) FROM shop_variants v JOIN shop_products p ON p.id = v.product_id
		WHERE p.name = ? AND v.label = ?`, product, size).Scan(&got); err != nil {
		return err
	}
	want, err := w.photoID(photo)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("the photo of %s %s is %d, want %d", product, size, got, want)
	}
	return nil
}

func registerShopVariants(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the owner sets the SKU of "([^"]*)" size "([^"]*)" to "([^"]*)"$`, w.ownerSetsSKU)
	sc.Step(`^the owner sets the SKU of "([^"]*)" size "([^"]*)" to "([^"]*)" with the photo "([^"]*)"$`, w.ownerSetsSKUWithPhoto)
	sc.Step(`^the owner tries to set the SKU of "([^"]*)" size "([^"]*)" to "([^"]*)"$`, w.ownerTriesSKU)
	sc.Step(`^the owner tries to give "([^"]*)" sizes "([^"]*)" and "([^"]*)" the same SKU "([^"]*)"$`, w.ownerTriesSameSKU)
	sc.Step(`^the variant of "([^"]*)" size "([^"]*)" has the SKU "([^"]*)"$`, w.variantHasSKU)
	sc.Step(`^the variant of "([^"]*)" size "([^"]*)" shows the photo "([^"]*)"$`, w.variantShowsPhoto)
}

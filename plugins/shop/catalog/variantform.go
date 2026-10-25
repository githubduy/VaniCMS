// Variant SKUs and photos: the product form sets them for each variant, the storefront shows the photo a shopper
// chooses the variant by, and the product search finds a SKU.
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// maxSKU is the longest SKU, in characters.
const maxSKU = 64

// variantFields reads the SKU and the photo that the product form gave each variant (variant_sku_<id> and
// variant_media_<id>). A photo that is not one of the product's photos becomes none (0). bad reports a SKU that is
// too long or given to two variants of the same form.
func variantFields(r *http.Request, mediaIDs []int64) (skus map[int64]string, media map[int64]int64, bad bool) {
	_ = r.ParseForm()
	skus, media = map[int64]string{}, map[int64]int64{}
	seen := map[string]bool{}
	for key := range r.Form {
		if id, ok := formVariant(key, "variant_sku_"); ok {
			sku := strings.TrimSpace(r.FormValue(key))
			if len([]rune(sku)) > maxSKU || (sku != "" && seen[sku]) {
				bad = true
			}
			seen[sku] = true
			skus[id] = sku
		}
		if id, ok := formVariant(key, "variant_media_"); ok {
			mid, err := strconv.ParseInt(r.FormValue(key), 10, 64)
			if err == nil && slices.Contains(mediaIDs, mid) {
				media[id] = mid
			} else {
				media[id] = 0
			}
		}
	}
	return skus, media, bad
}

// formVariant reads the variant id at the end of a form field name such as variant_sku_12.
func formVariant(key, prefix string) (int64, bool) {
	rest, ok := strings.CutPrefix(key, prefix)
	if !ok {
		return 0, false
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	return id, err == nil
}

// skuTaken reports whether a SKU of the form is already used by another variant.
func (s *Shop) skuTaken(ctx context.Context, skus map[int64]string) (bool, error) {
	for id, sku := range skus {
		if sku == "" {
			continue
		}
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM shop_variants WHERE sku = ? AND id <> ?`, sku, id).Scan(&n); err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

// saveVariantFields writes the SKU and the photo of each variant of the product, inside the save transaction.
func saveVariantFields(ctx context.Context, tx *sql.Tx, productID int64, skus map[int64]string, media map[int64]int64) error {
	for id, sku := range skus {
		if _, err := tx.ExecContext(ctx, `UPDATE shop_variants SET sku = ? WHERE id = ? AND product_id = ?`, sku, id, productID); err != nil {
			return err
		}
	}
	for id, mid := range media {
		var photo any // NULL when the variant has no photo
		if mid != 0 {
			photo = mid
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shop_variants SET media_id = ? WHERE id = ? AND product_id = ?`, photo, id, productID); err != nil {
			return err
		}
	}
	return nil
}

// variantExtras adds the SKU and the photo of each variant of a product, for the product form and the storefront.
func (s *Shop) variantExtras(ctx context.Context, p *Product) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, sku, COALESCE(media_id, 0) FROM shop_variants WHERE product_id = ?`, p.ID)
	if err != nil {
		return err
	}
	type extra struct {
		sku   string
		media int64
	}
	byID := map[int64]extra{}
	for rows.Next() {
		var id, media int64
		var sku string
		if err := rows.Scan(&id, &sku, &media); err != nil {
			rows.Close()
			return err
		}
		byID[id] = extra{sku, media}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for i := range p.Variants {
		e := byID[p.Variants[i].ID]
		p.Variants[i].SKU, p.Variants[i].Media = e.sku, e.media
		if e.media != 0 {
			p.Variants[i].Thumb = s.mediaThumb(ctx, e.media)
		}
	}
	return nil
}

// mediaThumb is the 400 px copy of a photo, or the original when there is no copy. It is "" when the photo is gone.
func (s *Shop) mediaThumb(ctx context.Context, id int64) string {
	var path, variants string
	if err := s.DB.QueryRowContext(ctx, `SELECT path, variants FROM media WHERE id = ? AND deleted_at IS NULL`, id).Scan(&path, &variants); err != nil {
		return ""
	}
	var v map[string]string
	_ = json.Unmarshal([]byte(variants), &v)
	if t := v["400"]; t != "" {
		return "/" + t
	}
	return "/" + path
}

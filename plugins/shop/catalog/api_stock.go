package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// stockJSON is one variant's stock. Stock is null when the variant does not track it.
type stockJSON struct {
	VariantID int64  `json:"variant_id"`
	ProductID int64  `json:"product_id"`
	SKU       string `json:"sku"`
	Label     string `json:"label"`
	Stock     *int64 `json:"stock"`
	UpdatedAt string `json:"updated_at"`
}

// apiListStock serves GET /api/v1/stock: every variant with its stock, the one changed longest ago first. A variant
// comes back again whenever its stock changes, by a sale, a cancellation, a save or the API.
func (s *Shop) apiListStock(w http.ResponseWriter, r *http.Request) {
	lp, bad := parseList(r)
	if bad != nil {
		writeResult(w, invalid(bad))
		return
	}
	cond, args := pageWhere("v.updated_at", "v.id", lp)
	items, next, err := listPage(r.Context(), s.DB, `SELECT v.id, v.product_id, v.sku, v.label, `+ownStock+`, v.updated_at
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE `+cond+` ORDER BY v.updated_at, v.id LIMIT ?`,
		args, lp.limit, func(rows *sql.Rows) (stockJSON, keyed, error) {
			var it stockJSON
			var n sql.NullInt64
			var at string
			if err := rows.Scan(&it.VariantID, &it.ProductID, &it.SKU, &it.Label, &n, &at); err != nil {
				return it, keyed{}, err
			}
			it.Stock, it.UpdatedAt = nullInt(n), apiTime(at)
			return it, keyed{at: at, id: it.VariantID}, nil
		})
	if err != nil {
		apiFailed(w, r, err)
		return
	}
	writeResult(w, reply(http.StatusOK, listJSON(items, next)))
}

// apiSetVariantStock serves PATCH /api/v1/variants/{id}/stock. The body sets the count ("stock") or changes it ("delta").
func (s *Shop) apiSetVariantStock(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeResult(w, notFound("variant"))
		return
	}
	s.idempotent(w, r, func(ctx context.Context, tx *sql.Tx, body []byte) (apiResult, error) {
		return setVariantStock(ctx, tx, id, body)
	})
}

// setVariantStock writes the new stock of one variant inside tx. The stock triggers of the migration keep updated_at.
func setVariantStock(ctx context.Context, tx *sql.Tx, id int64, body []byte) (apiResult, error) {
	var in struct {
		Stock *int64 `json:"stock"`
		Delta *int64 `json:"delta"`
	}
	if err := decodeBody(body, &in); err != nil {
		return failure(http.StatusBadRequest, "invalid_json", err.Error()), nil
	}
	if (in.Stock == nil) == (in.Delta == nil) {
		return invalid(map[string]string{"stock": `send exactly one of "stock" (the new count) or "delta" (a change)`}), nil
	}
	var productID int64
	var simple bool
	var sku, label string
	var current sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT v.product_id, v.options = '{}', v.sku, v.label, `+ownStock+`
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id WHERE v.id = ?`, id).Scan(&productID, &simple, &sku, &label, &current)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound("variant"), nil
	}
	if err != nil {
		return apiResult{}, err
	}
	var next int64
	if in.Stock != nil {
		if *in.Stock < 0 {
			return invalid(map[string]string{"stock": "cannot be negative"}), nil
		}
		next = *in.Stock
	} else {
		if !current.Valid {
			return failure(http.StatusUnprocessableEntity, "not_tracked", "this variant does not track stock; send an absolute stock first"), nil
		}
		next = current.Int64 + *in.Delta
		if next < 0 {
			return failure(http.StatusUnprocessableEntity, "stock_below_zero", fmt.Sprintf("the change would leave stock at %d", next)), nil
		}
	}
	if simple {
		_, err = tx.ExecContext(ctx, `UPDATE shop_products SET stock = ? WHERE id = ?`, next, productID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE shop_variants SET stock_override = ? WHERE id = ?`, next, id)
	}
	if err != nil {
		return apiResult{}, err
	}
	var at string
	if err := tx.QueryRowContext(ctx, `SELECT updated_at FROM shop_variants WHERE id = ?`, id).Scan(&at); err != nil {
		return apiResult{}, err
	}
	return reply(http.StatusOK, stockJSON{VariantID: id, ProductID: productID, SKU: sku, Label: label, Stock: &next, UpdatedAt: apiTime(at)}), nil
}

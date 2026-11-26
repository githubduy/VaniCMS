package catalog

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// PriceTier is one step of a product's bulk prices: from MinQty pieces on, each one costs Price (minor units).
type PriceTier struct {
	MinQty int64
	Price  int64
}

// maxTiers bounds the price steps of one product.
const maxTiers = 10

// parseTiers reads bulk prices written as one "quantity: price" line per step. A line that does not read, a quantity
// under 2, or a repeated quantity makes the text invalid (ok is false). A blank line is skipped.
func parseTiers(text string, cur Currency) (tiers []PriceTier, ok bool) {
	seen := map[int64]bool{}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		qty, price, found := strings.Cut(line, ":")
		n, err := strconv.ParseInt(strings.TrimSpace(qty), 10, 64)
		p, pok := cur.ParseAmount(strings.TrimSpace(price))
		if !found || err != nil || n < 2 || !pok || p < 0 || seen[n] || len(tiers) == maxTiers {
			return nil, false
		}
		seen[n] = true
		tiers = append(tiers, PriceTier{MinQty: n, Price: p})
	}
	sort.Slice(tiers, func(i, j int) bool { return tiers[i].MinQty < tiers[j].MinQty })
	return tiers, true
}

// tierPrice is the unit price for qty pieces: the step with the largest quantity that qty reaches. ok is false when no
// step applies.
func tierPrice(tiers []PriceTier, qty int64) (int64, bool) {
	var price int64
	ok := false
	for _, t := range tiers {
		if qty >= t.MinQty {
			price, ok = t.Price, true
		}
	}
	return price, ok
}

// loadTiers returns the bulk prices of the given products, sorted by quantity.
func loadTiers(ctx context.Context, q interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, productIDs []int64) (map[int64][]PriceTier, error) {
	out := map[int64][]PriceTier{}
	if len(productIDs) == 0 {
		return out, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(productIDs)), ",")
	args := make([]any, len(productIDs))
	for i, id := range productIDs {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx, `SELECT product_id, min_qty, price FROM shop_price_tiers WHERE product_id IN (`+ph+`) ORDER BY product_id, min_qty`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var t PriceTier
		if err := rows.Scan(&id, &t.MinQty, &t.Price); err != nil {
			return nil, err
		}
		out[id] = append(out[id], t)
	}
	return out, rows.Err()
}

// applyTiers lowers the unit price of each cart line to the bulk price its product reaches. The quantity counts every
// size of the product in the cart. A bulk price is used only when it is lower than the line's own price.
func applyTiers(lines []Line, tiers map[int64][]PriceTier) {
	qty := map[int64]int64{}
	for _, l := range lines {
		qty[l.ProductID] += l.Qty
	}
	for i := range lines {
		if p, ok := tierPrice(tiers[lines[i].ProductID], qty[lines[i].ProductID]); ok && p < lines[i].Price {
			lines[i].Price = p
		}
	}
}

// saveTiers replaces the bulk prices of a product.
func saveTiers(ctx context.Context, tx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, productID int64, tiers []PriceTier) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM shop_price_tiers WHERE product_id = ?`, productID); err != nil {
		return err
	}
	for _, t := range tiers {
		if _, err := tx.ExecContext(ctx, `INSERT INTO shop_price_tiers (product_id, min_qty, price) VALUES (?, ?, ?)`, productID, t.MinQty, t.Price); err != nil {
			return fmt.Errorf("save bulk price: %w", err)
		}
	}
	return nil
}

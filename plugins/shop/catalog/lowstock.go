// Low stock: the owner sets a level; an order that brings a variant down to it is reported to the core, which emails
// the owner, and the product list can show what is running low.
package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// defaultLowStock is the level used until the owner sets one.
const defaultLowStock = 3

// lowStockAlert is a variant of a product that an order brought down to the low-stock level.
type lowStockAlert struct {
	ProductID, VariantID, Stock, Level int64
	Name                               string
}

// lowLevel reads the level the owner set. An empty or negative value means the default.
func lowLevel(v string) int {
	if n, err := strconv.Atoi(v); err == nil && n >= 0 {
		return n
	}
	return defaultLowStock
}

// stockOf reads what a variant has left. tracked is false when its stock is not counted.
func stockOf(ctx context.Context, tx *sql.Tx, variantID int64) (left int64, tracked bool, err error) {
	var n sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT `+ownStock+` FROM shop_variants v JOIN shop_products p ON p.id = v.product_id
		WHERE v.id = ?`, variantID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return n.Int64, n.Valid, err
}

// lowStockIDs returns the products that have a variant at or below the level.
func (s *Shop) lowStockIDs(ctx context.Context, level int) (map[int64]bool, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT v.product_id FROM shop_variants v JOIN shop_products p ON p.id = v.product_id
		WHERE `+ownStock+` IS NOT NULL AND `+ownStock+` <= ?`, level)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// announceLow tells the core about each variant an order brought down to the level. A failed announcement is logged
// and does not undo the order.
func (s *Shop) announceLow(alerts []lowStockAlert) {
	for _, a := range alerts {
		// The shop name of a variant has an em dash; plain ASCII keeps the mail subject readable in any mail client.
		name := strings.ReplaceAll(a.Name, " — ", " / ")
		// The variant and the stock it fell to make the key: an order crosses the level once, so the pair is unique.
		key := fmt.Sprintf("low:%d:%d", a.VariantID, a.Stock)
		err := sdk.EmitOnce(key, "stock.low", map[string]any{"product": name, "stock": a.Stock, "threshold": a.Level, "id": a.ProductID})
		if err != nil {
			log.Printf("shop: low stock of %s not announced: %v", a.Name, err)
		}
	}
}

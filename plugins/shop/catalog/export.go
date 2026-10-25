// CSV exports for the owner: the products (one row per variant, with its SKU) and the orders.
package catalog

import (
	"database/sql"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
)

// utf8BOM makes spreadsheet programs read the file as UTF-8, so Vietnamese names stay readable.
var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// csvCell stops a spreadsheet program from reading a cell as a formula.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// csvFile sends a CSV download: the byte order mark, the header and the rows.
func csvFile(w http.ResponseWriter, name string, header []string, rows [][]string) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(utf8BOM)
	cw := csv.NewWriter(w)
	_ = cw.Write(header)
	for _, row := range rows {
		for i := range row {
			row[i] = csvCell(row[i])
		}
		_ = cw.Write(row)
	}
	cw.Flush()
}

// amount writes an amount in minor units without separators, the way a spreadsheet reads it; empty when unset.
func amount(cur Currency, v sql.NullInt64) string {
	if !v.Valid {
		return ""
	}
	return cur.Plain(v.Int64)
}

// exportProducts lists every variant of every product, with its SKU and the stock a customer sees.
func (s *Shop) exportProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cur := s.Currency(ctx)
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.name, COALESCE(c.name, ''), p.status, v.sku, v.label,
		COALESCE(v.price_override, p.price), p.sale_price, `+ownStock+`
		FROM shop_variants v JOIN shop_products p ON p.id = v.product_id
		LEFT JOIN shop_categories c ON c.id = p.category_id ORDER BY p.id, v.id`)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var out [][]string
	for rows.Next() {
		var id, price int64
		var name, category, status, sku, label string
		var sale, stock sql.NullInt64
		if err := rows.Scan(&id, &name, &category, &status, &sku, &label, &price, &sale, &stock); err != nil {
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		out = append(out, []string{strconv.FormatInt(id, 10), name, category, status, sku, label,
			cur.Plain(price), amount(cur, sale), amount(cur, stock)})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	csvFile(w, "products.csv", []string{"product_id", "product", "category", "status", "sku", "option", "price", "sale_price", "stock"}, out)
}

// exportOrders lists every order, newest first, with its total in the currency of the order.
func (s *Shop) exportOrders(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `SELECT code, created_at, customer_name, phone, address, payment, status, currency, total
		FROM shop_orders ORDER BY id DESC`)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	defer rows.Close()
	var out [][]string
	for rows.Next() {
		var code, created, name, phone, address, payment, status, currency string
		var total int64
		if err := rows.Scan(&code, &created, &name, &phone, &address, &payment, &status, &currency, &total); err != nil {
			http.Error(w, "Server error", http.StatusInternalServerError)
			return
		}
		out = append(out, []string{code, created, name, phone, address, payment, status, currency,
			CurrencyOf(currency).Plain(total)})
	}
	if err := rows.Err(); err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	csvFile(w, "orders.csv", []string{"code", "created_at", "customer", "phone", "address", "payment", "status", "currency", "total"}, out)
}

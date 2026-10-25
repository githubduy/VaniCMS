package catalog

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/vanicms/vanicms/sdk"
)

// Register adds every shop route, admin entry and migration to the plugin.
func (s *Shop) Register(p *sdk.Plugin) {
	for name, sql := range Migrations {
		p.Migration(name, sql)
	}
	p.Translations(Strings)
	p.Nav("shop.nav", "/shop")
	p.Nav("shop.cart", "/shop/cart")
	p.Home("/shop")
	p.Index(s.Index)
	p.Checks(s.Checks)
	p.OnHook("setup.variant", s.starterCategories)
	p.Handle("GET /products.json", s.productsJSON)
	p.AdminLinkFor(sdk.CapManageOrders, "shop.admin.orders", "/admin/shop/orders")
	p.AdminLinkFor(sdk.CapManageShop, "shop.admin.products", "/admin/shop/products")
	p.AdminLinkFor(sdk.CapManageSettings, "shop.admin.store", "/admin/shop/settings")
	p.Handle("GET /shop", s.publicList)
	p.Handle("GET /shop/category/{slug}", s.publicCategory)
	p.Handle("GET /shop/search", s.publicSearch)
	p.Handle("GET /admin/shop/products.csv", s.admin(sdk.CapManageShop, s.exportProducts))
	p.Handle("GET /admin/shop/orders.csv", s.admin(sdk.CapManageOrders, s.exportOrders))
	p.Handle("GET /shop/{slug}", s.publicProduct)
	p.Handle("GET /shop/cart", s.cartPage)
	p.Handle("POST /shop/cart/add", s.cartAdd)
	p.Handle("POST /shop/cart/update", s.cartUpdate)
	p.Handle("GET /shop/checkout", s.checkoutPage)
	p.Handle("POST /shop/checkout", s.checkout)
	p.Handle("GET /shop/order/{code}", s.orderPage)
	p.Handle("GET /shop/order/{code}/qr.png", s.orderQR)
	p.Handle("GET /admin/shop/orders", s.admin(sdk.CapManageOrders, s.adminOrders))
	p.Handle("GET /admin/shop/orders/{id}", s.admin(sdk.CapManageOrders, s.adminOrder))
	p.Handle("POST /admin/shop/orders/{id}/status", s.admin(sdk.CapManageOrders, s.adminOrderStatus))
	p.Handle("GET /admin/shop/settings", s.admin(sdk.CapManageSettings, s.adminStore))
	p.Handle("POST /admin/shop/settings", s.admin(sdk.CapManageSettings, s.adminStore))
	p.Handle("GET /admin/shop/products", s.admin(sdk.CapManageShop, s.adminList))
	p.Handle("GET /admin/shop/products/new", s.admin(sdk.CapManageShop, s.adminForm))
	p.Handle("POST /admin/shop/products/new", s.admin(sdk.CapManageShop, s.adminSave))
	p.Handle("GET /admin/shop/products/{id}", s.admin(sdk.CapManageShop, s.adminForm))
	p.Handle("POST /admin/shop/products/{id}", s.admin(sdk.CapManageShop, s.adminSave))
}

// admin checks the capability a page needs. The core checks it as well, before the request reaches the plugin.
func (s *Shop) admin(capability string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sdk.CanRequest(r, capability) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}

func (s *Shop) adminList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.List(ctx, false)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	level := s.StoreSettings(ctx).LowStock
	low, err := s.lowStockIDs(ctx, level)
	if err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	}
	onlyLow := r.URL.Query().Get("low") == "1"
	if onlyLow {
		var kept []Product
		for _, p := range list {
			if low[p.ID] {
				kept = append(kept, p)
			}
		}
		list = kept
	}
	render(w, r, http.StatusOK, "admin_list", map[string]any{"Title": "shop.admin.products", "Products": list, "Cur": s.CurrencyFor(r),
		"LowCount": len(low), "LowLevel": level, "OnlyLow": onlyLow})
}

func (s *Shop) adminForm(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Title": "shop.admin.newproduct", "P": Product{Status: "published"}, "Cur": s.CurrencyFor(r)}
	if idStr := r.PathValue("id"); idStr != "" {
		id, _ := strconv.ParseInt(idStr, 10, 64)
		p, err := s.Get(r.Context(), id, "")
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		data["Title"], data["P"] = "shop.admin.edit", p
	}
	data["Saved"] = r.URL.Query().Get("saved") == "1"
	render(w, r, http.StatusOK, "admin_form", data)
}

func (s *Shop) adminSave(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cur := s.Currency(ctx)
	var id int64
	if idStr := r.PathValue("id"); idStr != "" {
		id, _ = strconv.ParseInt(idStr, 10, 64)
		if _, err := s.Get(ctx, id, ""); err != nil {
			http.NotFound(w, r)
			return
		}
	}
	in, errs := readForm(r, cur)
	in.Overrides = variantOverrides(r, cur)
	var badSKU bool
	in.VariantSKU, in.VariantMedia, badSKU = variantFields(r, in.MediaIDs)
	if badSKU {
		errs = append(errs, "shop.admin.err.sku")
	}
	if taken, err := s.skuTaken(ctx, in.VariantSKU); err != nil {
		http.Error(w, "Server error", http.StatusInternalServerError)
		return
	} else if taken {
		errs = append(errs, "shop.admin.err.skutaken")
	}
	if len(errs) > 0 {
		p := Product{ID: id, Name: in.Name, Description: in.Description, Category: in.Category, Status: in.Status, Price: in.Price, Options: in.Options}
		render(w, r, http.StatusUnprocessableEntity, "admin_form", map[string]any{"Title": "shop.admin.fix", "P": p, "Cur": cur, "Errors": errs})
		return
	}
	newID, err := s.Save(ctx, id, in)
	if err != nil {
		http.Error(w, "Could not save: "+err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/admin/shop/products/"+strconv.FormatInt(newID, 10)+"?saved=1", http.StatusSeeOther)
}

// readForm validates the product form. Only name and price are required (journey: ≤ 4 required fields).
func readForm(r *http.Request, cur Currency) (Input, []string) {
	var errs []string
	in := Input{
		Name:        strings.TrimSpace(r.FormValue("name")),
		Description: strings.TrimSpace(r.FormValue("description")),
		Category:    strings.TrimSpace(r.FormValue("category")),
		Status:      "published",
		MediaIDs:    ParseIDs(r.FormValue("media_ids")),
	}
	if r.FormValue("action") == "draft" {
		in.Status = "draft"
	}
	if in.Name == "" || len([]rune(in.Name)) > 200 {
		errs = append(errs, "shop.admin.err.name")
	}
	price, ok := cur.ParseAmount(r.FormValue("price"))
	if !ok {
		errs = append(errs, "shop.admin.err.price")
	}
	in.Price = price
	if v := strings.TrimSpace(r.FormValue("sale_price")); v != "" {
		sp, ok := cur.ParseAmount(v)
		if !ok || sp >= price {
			errs = append(errs, "shop.admin.err.sale")
		}
		in.SalePrice = &sp
	}
	in.Stock = optionalInt(r.FormValue("stock"))
	for i := 1; i <= 2; i++ {
		n := strconv.Itoa(i)
		if o, ok := ParseOption(r.FormValue("option"+n+"_name"), r.FormValue("option"+n+"_values")); ok {
			in.Options = append(in.Options, o)
		}
	}
	return in, errs
}

func optionalInt(s string) *int64 {
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || n < 0 {
		return nil
	}
	return &n
}

// variantOverrides reads the variant rows of the form (variant_price_<id>, variant_stock_<id>).
func variantOverrides(r *http.Request, cur Currency) map[int64]Override {
	out := map[int64]Override{}
	for key, vals := range r.PostForm {
		if rest, ok := strings.CutPrefix(key, "variant_price_"); ok {
			id, err := strconv.ParseInt(rest, 10, 64)
			if err != nil {
				continue
			}
			o := out[id]
			o.PriceSet = true
			if p, ok := cur.ParseAmount(vals[0]); ok {
				o.Price = &p
			}
			out[id] = o
		}
		if rest, ok := strings.CutPrefix(key, "variant_stock_"); ok {
			id, err := strconv.ParseInt(rest, 10, 64)
			if err != nil {
				continue
			}
			o := out[id]
			o.StockSet = true
			o.Stock = optionalInt(vals[0])
			out[id] = o
		}
	}
	return out
}

# Kế hoạch: VaniCMS — CMS mã nguồn mở viết bằng Go — phiên bản 1 "Webshop trong 4 phút 20 giây"

> Trạng thái (2026-10-24): **M0–M5 đã làm** trong repo `D:\VaniCMS` (xem mục 13). Còn lại: M6 (5 người thật thử), đo Lighthouse, bản trình duyệt của hành trình 4:20, `vani-img`, autocert.
> Tên dự án tạm: **VaniCMS** (đã chốt). Giấy phép **GPL-3.0**.

---

## 1. Tầm nhìn

Một CMS mã nguồn mở **đi theo triết lý của WordPress** nhưng viết bằng Go:

| Triết lý WordPress | Cách làm trong dự án |
|---|---|
| "Cài đặt 5 phút" | **Một file chạy duy nhất**, không cần cài PHP/MySQL/web server. Tải về → chạy → mở trình duyệt. |
| Ai cũng tự làm website được | Trình hướng dẫn (wizard) từng bước, mặc định hợp lý, không phải đọc tài liệu. |
| Theme đổi giao diện, không đụng nội dung | Theme là thư mục template + CSS, đổi theme không mất dữ liệu. |
| Plugin mở rộng tính năng | Hệ thống **hook** (action/filter) ngay từ v1; plugin chạy cùng tiến trình. |
| Dữ liệu là của người dùng | Một file SQLite + thư mục `uploads/`. Sao lưu = chép 2 thứ đó. Xuất CSV/JSON bất kỳ lúc nào. |
| Cộng đồng, mở | Giấy phép **GPL-3.0** (giống WordPress) — đã chốt. |

**Phiên bản 1 chỉ làm một việc thật tốt: một cửa hàng online chạy được trong 4 phút 20 giây** kể từ lúc tải về.

**Quyết định đã chốt (2026-10-24):**
- **Chạy standalone, không multisite.** Mỗi bản cài = 1 site, 1 file DB.
- **Core không chứa nghiệp vụ bán hàng.** Core chỉ gồm: cài đặt, người dùng, media, trang, theme, hook, SEO, sao lưu. **Shop là một biến thể (variant) = plugin mặc định bật.**
- **Tên VaniCMS, GPL-3.0, hướng quốc tế ngay từ v1** (tiếng Anh mặc định, tiếng Việt kèm sẵn; tiền tệ, định dạng số/ngày theo locale).
- **Biến thể sản phẩm (size/màu) có trong v1.0.**
- **Plugin chạy thành process riêng ngay từ M1** (không biên dịch cùng core): core = `vanicms.exe`, shop = `plugins/shop/vani-shop.exe`. Gói tải về vẫn là 1 file zip.
- **Biến thể theo nhu cầu**, chọn ở bước 01:00: *Web Shop* (v1), *Tin tức*, *Business* (giới thiệu doanh nghiệp) — **Tin tức và Business để Phase 3**, v1 hiện "sắp có".

---

## 2. Mục tiêu đo được của v1 — hành trình 4:20

| Thời điểm | Bước | Người dùng làm | Hệ thống phải có | Tiêu chí đạt |
|---|---|---|---|---|
| 00:00 | Download | Tải 1 file từ trang Releases | Bản build sẵn cho Windows / macOS / Linux (amd64, arm64), **≤ 30MB** | Không cần cài thêm gì |
| 00:15 | Run | Nhấp đúp (Windows) hoặc `./shop` | Binary tĩnh, tự tạo `data/` cạnh file chạy, tự chọn cổng trống (mặc định 8080) | Khởi động **< 2 giây** |
| 00:25 | Open browser | Trình duyệt tự mở `http://localhost:8080/setup` | Tự mở trình duyệt (tắt được bằng cờ `--no-browser`), in link ra terminal | Trang setup hiện **< 1 giây** |
| 00:40 | Create admin | Nhập tên, email, mật khẩu | Form 3 ô, kiểm tra mật khẩu mạnh, băm pbkdf2 | Xong trong **1 màn hình** |
| 01:00 | Choose Web Shop | Chọn loại site: **Web Shop** (v1 chỉ có loại này, các loại khác hiện "sắp có") | Bộ khởi tạo (starter): tạo danh mục mẫu, trang Giới thiệu/Liên hệ, menu | 1 cú nhấp |
| 01:30 | Choose theme | Chọn 1 trong 5 theme có ảnh xem trước | 5 theme dựng sẵn (Aurora, Market, Minimal, Industrial, Flower & fruit), xem trước bằng ảnh chụp | Đổi theme không mất dữ liệu |
| 02:00 | Add product | Nhập tên, giá, mô tả ngắn | Form sản phẩm tối giản, tiền tệ theo cấu hình | **≤ 4 ô bắt buộc** |
| 03:00 | Upload image | Kéo-thả ảnh | Upload, **tự xoay theo EXIF, nén JPEG/WebP**, tạo thumbnail | Ảnh 8MB → < 900KB, xử lý **< 3 giây** |
| 03:30 | Configure store | Tên shop, quốc gia, tiền tệ, cách nhận đơn (COD / chuyển khoản / nhắn tin) | Màn hình cấu hình 1 trang; mặc định theo quốc gia (VN: VND + VietQR + Zalo; nơi khác: tiền tệ địa phương + IBAN/thông tin ngân hàng + WhatsApp/Messenger) | Có mặc định cho mọi ô |
| 04:10 | Publish | Bấm **Xuất bản** | Bật chế độ công khai, kiểm tra nhanh (có sản phẩm, có cách nhận đơn) | Hiện link cửa hàng |
| 04:20 | → working webshop | Mở link, thêm vào giỏ, đặt hàng thử | Trang chủ, danh mục, sản phẩm, giỏ hàng, đặt hàng, email/thông báo đơn | **Đặt được 1 đơn thật** |

**Bài kiểm tra nghiệm thu chính:** một người chưa từng dùng, máy sạch, làm theo màn hình, đạt webshop đặt được đơn trong **≤ 4:20** (đo bằng quay màn hình, 5 người thử, 4/5 đạt).
Có thêm một **bài kiểm tra tự động** (headless browser) chạy đủ 11 bước, chạy trong CI mỗi lần merge.

---

## 3. Phạm vi v1

### Có
- Cài đặt và wizard 11 bước như trên.
- **Cửa hàng:** danh mục, sản phẩm (tên, giá, giá khuyến mãi, tồn kho, nhiều ảnh, mô tả), **biến thể (size/màu/tuỳ chọn) — bắt buộc v1.0**: mỗi tổ hợp có giá, tồn kho, SKU, ảnh riêng.
- **Giỏ hàng + đặt hàng không cần tài khoản khách** (họ tên, SĐT, địa chỉ).
- **Nhận đơn:** COD, chuyển khoản (VietQR cho VN, thông tin IBAN/SWIFT cho quốc tế), gửi đơn qua tin nhắn (Zalo/WhatsApp/Messenger/Telegram, link + nội dung soạn sẵn), thẻ Visa/Mastercard qua Stripe Checkout, PayPal qua PayPal Orders (mục 14).
- **Quản trị:** đơn hàng (mới → xác nhận → đang giao → hoàn tất / huỷ), sản phẩm, danh mục, trang tĩnh, cấu hình, người dùng (admin/biên tập).
- **Theme:** 5 theme dựng sẵn (Aurora, Market, Minimal; thêm Industrial và Flower & fruit cho xưởng linh kiện và shop hoa quả), mobile-first, tuỳ chỉnh màu/logo/font trong admin.
- **Hook/plugin nội bộ:** API hook để các tính năng lõi tự đăng ký; plugin chạy process riêng qua giao thức plugin (mục 6c).
- **SEO cơ bản:** URL đẹp, thẻ meta, sitemap.xml, Open Graph, schema.org Product.
- **Sao lưu/khôi phục:** 1 nút xuất file `.zip` (DB + uploads), 1 nút khôi phục.
- **Quốc tế hoá:** chuỗi giao diện qua file dịch (gettext-style JSON), kèm en + vi; cộng đồng thêm ngôn ngữ không cần sửa code; hỗ trợ RTL ở CSS (logical properties); tiền tệ ISO 4217, số/ngày theo locale; múi giờ cấu hình được.

### Chưa làm (để v2+)
Thanh toán online nội địa (VNPay/MoMo; thẻ và PayPal đã có từ mục 14), nhiều người bán (marketplace), blog đầy đủ, chợ plugin/theme online, đa site, tài khoản khách hàng, mã giảm giá, vận chuyển tính phí tự động.

---

## 4. Kiến trúc

```
1 binary Go tĩnh (CGO_ENABLED=0)
├── net/http (ServeMux 1.22+)         ← không framework web
├── html/template                     ← render theme phía server
├── SQLite (modernc.org/sqlite v1.50) ← không CGO, 1 file data/site.db
├── embed                             ← nhúng admin UI + 5 theme mặc định + migration SQL
└── data/
    ├── site.db                       ← toàn bộ nội dung
    ├── uploads/YYYY/MM/              ← ảnh đã nén
    ├── themes/                       ← theme cài thêm (ghi đè theme nhúng cùng tên)
    └── config.json                   ← cổng, đường dẫn, khoá bí mật
```

Nguyên tắc:
- **Ưu tiên thư viện chuẩn của Go.** Dependency ngoài chỉ khi stdlib không có, ghim phiên bản tương thích Go 1.25: `modernc.org/sqlite` v1.50.0, `golang.org/x/image` v0.40.0 (xử lý ảnh, WebP decode), `github.com/skip2/go-qrcode` (VietQR). Không ORM, không framework web.
- **Router: dùng `net/http.ServeMux` (Go 1.22+), không dùng chi.** ServeMux đã có method + path param (`GET /p/{slug}`) và báo lỗi khi 2 route trùng (có ích khi plugin đăng ký route). Phần chi hơn — group middleware, mount subrouter — viết helper ~50 dòng trong `shared/httpx` (`Group(prefix, mw...)`). Nếu sau này cần, chi tương thích `http.Handler` nên chuyển sang không phải viết lại handler.
- **Render phía server** (HTML), JavaScript chỉ để tăng trải nghiệm (giỏ hàng, kéo-thả ảnh). Trang vẫn dùng được khi tắt JS.
- **Một tiến trình, một file DB**: đủ cho shop nhỏ và vừa (hàng nghìn đơn/ngày). Ghi DB qua 1 kết nối (`SetMaxOpenConns(1)`), đọc song song, WAL.
- **Có đường nâng cấp**: tầng lưu trữ qua interface, sau này thêm PostgreSQL mà không đổi feature.

### Cấu trúc thư mục (chuẩn bundled-feature)

```
cmd/shop/main.go           chỉ đọc cờ + nối các feature
shared/                    config, httpx, sqlitex, imagex, i18n, hooks
features/                  ── CORE (không biết gì về bán hàng)
  hooks/                   Event/Hook system: Action, Filter, ưu tiên, đồng bộ; nền của mọi thứ khác
  user/                    hồ sơ người dùng, CRUD
  auth/                    đăng nhập, session, CSRF, khoá sai mật khẩu
  rbac/                    vai trò + quyền (capability như WP: edit_pages, manage_settings...); plugin đăng ký quyền mới
  content/                 kiểu nội dung chung (content type registry): id, type, slug, title, body (blocks), status, meta
  page/                    content type "page" dựng trên content/
  media/                   upload, nén, thumbnail, thư viện ảnh
  menu/                    menu theo vị trí (header, footer), mục trỏ tới content/URL
  settings/                key-value có schema, nhóm theo owner (core/plugin)
  theme/                   Theme Engine: nạp theme, template hierarchy, tuỳ biến
  block/                   Block Engine: block registry, render block JSON → HTML, block do plugin đăng ký
  module/                  Module Manager: bật/tắt plugin, phụ thuộc, migration riêng
  seo/                     meta, canonical, sitemap, robots, llms.txt, JSON-LD (mục 6b)
  setup/                   wizard cài đặt + chọn biến thể (bước 00:25 → 01:30)
  backup/                  xuất/khôi phục zip
plugins/                   ── BIẾN THỂ (mỗi plugin 1 Go module + 1 file chạy riêng)
  shop/                    MẶC ĐỊNH BẬT — catalog, cart, orders, payment (COD, bank/VietQR, messaging link), variants, store config, schema.org Product
  news/                    Phase 3 — bài viết, chuyên mục, tác giả
  business/                Phase 3 — dịch vụ, đội ngũ, form liên hệ
app/
  httpapi/                 route theo nhóm: public.go, admin.go, setup.go
web/
  admin/                   UI quản trị (nhúng)
  themes/{aurora,market,minimal}/
migrations/                001_init.sql ...
```

Plugin khai báo qua interface `Plugin{ID, Migrations, Register(hooks, router, admin)}`; bảng của plugin có tiền tố (`shop_products`, `shop_orders`...), migration riêng trong `plugins/<id>/migrations/`. Tắt plugin không xoá dữ liệu. Core và plugin là **các Go module khác nhau** (`core/`, `sdk/`, `plugins/shop/` trong cùng repo, `go.work`); plugin chỉ được import `sdk/`, không import core.

Mỗi feature: `types.go` (doc comment liệt kê file), logic thuần tách khỏi I/O, file ≤ ~150 dòng, feature không import chéo feature khác (trừ kiểu dữ liệu).

---

## 5. Mô hình dữ liệu v1 (SQLite)

```
-- core
plugins      id, enabled, version, installed_at
users        id, email, name, password_hash, role[admin|editor], created_at
settings     key, value                     (tên shop, tiền tệ, theme, logo, màu, cách nhận đơn...)
content      id, type, slug, title, summary, blocks (JSON), status   (trang là type 'page'; loại khác dùng chung bảng)
menu_items   id, position, parent_id, sort, label, page_id, url
mail_outbox  id, to_addr, subject, body, status, attempts, last_error, next_try_at
password_resets id, user_id, token_hash, expires_at, used_at
media        id, path, width, height, bytes, sha256, variants, name, alt, focal_x, focal_y, created_at, deleted_at

sessions     id_hash, user_id, expires_at
audit_log    id, user_id, action, entity, entity_id, detail, created_at
schema_migrations owner[core|<plugin>], name, applied_at
-- plugin shop
shop_categories id, parent_id, name, slug, sort
shop_products   id, category_id, name, slug, price, sale_price, stock, description, status[draft|published], created_at, updated_at
shop_product_images product_id, media_id, sort
shop_orders     id, code, customer_name, phone, address, note, payment[cod|bank|zalo], status, total, created_at
shop_variants   id, product_id, sku, options(JSON: {size:"M",color:"Đỏ"}), price, stock, media_id
shop_order_items order_id, variant_id, product_id, name, price, qty     (lưu tên/giá tại thời điểm đặt)
```

Giá lưu bằng số nguyên (đơn vị nhỏ nhất của tiền tệ), không dùng số thực.

**Một file DB cho cả core và plugin — không tách.** Lý do:
- Đặt hàng cần **một giao dịch** ghi cả bảng plugin (`shop_orders`) lẫn core (`audit_log`, `media_usage`). SQLite chỉ đảm bảo nguyên tử giữa nhiều file `ATTACH` khi **không** dùng WAL — mà ta cần WAL để đọc song song.
- Khoá ngoại không chạy chéo file (shop_product_images → media).
- Sao lưu/khôi phục = 1 file, không lo lệch phiên bản giữa các file.
- Tách riêng không làm nhanh hơn: SQLite chỉ có 1 người ghi mỗi file; bottleneck là ổ đĩa, không phải số file.

Cách ly plugin bằng quy ước thay vì file: tiền tố bảng `<plugin>_`, migration riêng (`schema_migrations.owner`), gỡ plugin có tuỳ chọn "xoá dữ liệu" = DROP các bảng theo tiền tố.
**Ngoại lệ được tách:** dữ liệu ghi rất nhiều mà mất cũng không sao (thống kê lượt xem, cache, hàng đợi job) → `data/cache.db` riêng, để không tranh khoá ghi với đơn hàng.

---

## 6. Theme và plugin — giữ tinh thần WordPress

### Theme
- Thư mục: `theme.json` (tên, tác giả, phiên bản, ảnh xem trước, biến tuỳ chỉnh: màu, font) + `templates/*.html` + `assets/`.
- Bộ template tối thiểu: `layout`, `home`, `category`, `product`, `cart`, `checkout`, `order-done`, `page`, `404`.
- Thứ tự tìm template: theme đang chọn → theme mặc định nhúng (giống "template hierarchy" của WordPress).
- Tuỳ biến trong admin (màu, logo, font) lưu vào `settings`, không sửa file theme → cập nhật theme không mất tuỳ biến.

### Hook (nền cho plugin)
- `hooks.Action("order.created", fn)` và `hooks.Filter("product.price", fn)` — tên hook đặt theo dạng `đối_tượng.sự_kiện`.
- Mọi tính năng lõi dùng chính hook này (ví dụ: gửi thông báo đơn hàng là một action trên `order.created`), để plugin sau này làm được mọi thứ lõi làm được.
- Plugin chạy **process riêng** (mục 6c); hook gọi sang plugin qua RPC. WASM (wazero) chỉ cân nhắc sau này cho plugin nhỏ dạng filter.

### Block Engine
- Nội dung lưu dạng **JSON block** (`[{type:"heading",level:2,text:"..."},{type:"product-grid",category:3}]`), không lưu HTML thô → đổi theme vẫn render đúng, dễ xuất cho AI.
- Block lõi: heading, paragraph, image, list, quote, button, columns, html (đã lọc). Plugin shop thêm: product-grid, product-card, add-to-cart.
- Mỗi block: schema JSON (để admin dựng form), template HTML (theme ghi đè được), hàm `Text()` trả văn bản thuần (cho tìm kiếm, mô tả, AI).

---

## 6b. Chuẩn SEO và AI-readable

**SEO (mặc định bật, không cần plugin):**
- HTML render phía server, 1 `<h1>`/trang, heading đúng thứ bậc, thẻ ngữ nghĩa (`header/nav/main/article/footer`), `alt` bắt buộc khi upload ảnh.
- URL sạch, `<link rel="canonical">`, `hreflang` khi bật vi/en, redirect 301 khi đổi slug (bảng `redirects`).
- `title`/`meta description` tự sinh từ nội dung, sửa được; Open Graph + Twitter Card.
- `sitemap.xml` (chia theo loại, có `lastmod`), `robots.txt` sửa được trong admin.
- **JSON-LD** theo loại: `WebSite`+`SearchAction`, `Organization`, `BreadcrumbList`, `WebPage`; plugin shop thêm `Product`+`Offer` (giá, tồn kho), news thêm `Article`.
- Hiệu năng: ảnh `srcset` + `loading=lazy` + width/height (chống CLS), CSS tối thiểu, cache header + ETag. Mục tiêu Lighthouse SEO = 100, Performance mobile ≥ 90.

**AI-readable (cho ChatGPT/Claude/Perplexity đọc và trích dẫn):**
- `/llms.txt` tự sinh: tên site, mô tả, danh sách trang/danh mục chính kèm link (chuẩn llmstxt.org).
- Mỗi nội dung có bản **Markdown**: thêm `.md` vào URL (`/san-pham/ao-thun.md`) — sinh từ block `Text()`, không có menu/quảng cáo.
- Feed máy đọc: `/feed.json` (JSON Feed), shop thêm `/products.json` (tên, giá, tồn kho, ảnh, link) — bật/tắt trong admin.
- Nội dung chính đọc được không cần JS; dữ liệu cấu trúc khớp nội dung hiển thị.
- `robots.txt` có mục cho bot AI (GPTBot, ClaudeBot, PerplexityBot...) — mặc định cho phép, chủ shop tắt được bằng 1 công tắc.

---

## 6c. Plugin là process riêng (từ M1)

**Vì sao:** sửa/cập nhật shop không phải build lại core; plugin lỗi không làm sập site; bên thứ ba viết plugin mà không cần mã nguồn core; sau này viết plugin bằng ngôn ngữ khác được (giao thức là HTTP + JSON). Go `plugin` (.so) không chạy trên Windows nên không dùng.

**Cách chạy:**
1. Module Manager tìm `data/plugins/*/plugin.json` (+ plugin nhúng sẵn: `shop`) → khởi động file chạy của plugin bật, truyền token bí mật qua biến môi trường.
2. **Handshake:** plugin báo `protocol`, id, phiên bản, route, hook, block, quyền RBAC, settings schema, biến thể site, migration, template mặc định.
3. **HTTP:** plugin nghe trên **unix socket** (Windows 10 1803+ hỗ trợ AF_UNIX, Go `net` dùng được trực tiếp — không cần thư viện named pipe), file socket ở thư mục tạm, không mở cổng mạng. Core nhận mọi request, kiểm tra auth + RBAC + CSRF, rồi reverse-proxy (`httputil.ReverseProxy`) các route thuộc plugin, kèm header user/quyền đã xác thực.
4. **Render (đã làm M4):** plugin trả *page envelope* (`sdk.Page`: tiêu đề, mô tả, đoạn HTML thân trang, Markdown, JSON-LD, breadcrumbs); core bọc bằng layout của theme đang dùng, thêm meta SEO, hoặc trả Markdown khi URL kết thúc bằng `.md`. Theme đổi giao diện plugin qua CSS; theme thay template thân trang của plugin qua `sdk.ThemeFile` (mục 13).
5. **Hook:** core gọi plugin qua RPC JSON trên cùng kênh. Action chạy bất đồng bộ (hàng đợi, thử lại); filter đồng bộ, timeout 200ms, quá hạn thì bỏ qua và ghi log.
6. **Dữ liệu:** plugin mở **cùng file SQLite** (WAL hỗ trợ nhiều process), chỉ được ghi bảng tiền tố của mình + bảng chung dạng ghi thêm (`audit_log`, `media_usage`) → giữ được giao dịch nguyên tử khi đặt hàng. Đọc core (user, media, settings) qua API của SDK. Migration của plugin do core chạy.
7. **Vòng đời:** core giám sát, plugin chết thì khởi động lại (lùi dần); 5 lần liên tiếp → tắt plugin, route trả 503 thân thiện. Core giữ stdin của plugin; core thoát → stdin đóng → plugin tự thoát (chạy mọi OS, không cần Job Object).

**Trạng thái M1 (đã làm):** handshake, proxy route, token, tự khởi động lại, wizard. **Chưa (lúc M1):** gọi hook qua RPC từ core (làm ở mục 13), render view-model qua theme (M4 — M1 plugin trả HTML), quyền RBAC/user header (M2).

**Repo (go.work):**
```
core/            vanicms.exe
sdk/             thư viện Go cho tác giả plugin: Serve(), Route(), OnAction(), Filter(), DB(), Render()
plugins/shop/    vani-shop.exe — chỉ import sdk/
tools/vani-img/  (mục 8)
```
**Phát hành:** zip `vanicms-windows-amd64.zip` = `vanicms.exe` + `plugins/shop/`; vẫn "tải 1 file, chạy 1 file" (core tự khởi động shop).

## 7. Bảo mật (bắt buộc trước khi phát hành)

- Mật khẩu: `crypto/pbkdf2` (stdlib, 210k vòng). Session lưu hash của token, cookie HttpOnly + Secure + SameSite=Lax.
- CSRF token cho mọi form POST. Khoá đăng nhập 15 phút sau 5 lần sai.
- Upload ảnh: kiểm tra loại thật, giải mã lại bằng thư viện ảnh (bỏ dữ liệu ẩn), tên file ngẫu nhiên, không bao giờ phục vụ file người dùng như mã chạy được.
- Mô tả sản phẩm/trang: lọc HTML theo danh sách thẻ cho phép.
- Trang setup tự khoá sau khi tạo admin xong.
- Chạy sau reverse proxy: hỗ trợ `X-Forwarded-*` có cấu hình; có hướng dẫn HTTPS (Caddy/Nginx) và tuỳ chọn tự xin chứng chỉ Let's Encrypt (`autocert`) khi chạy công khai.

---

## 7b. Giao diện (admin + theme mặc định)

**Chốt: HTML render từ server + htmx + JS module thuần + SortableJS. Không React/Vue, không bước build (Node).**

| Lớp | Chọn | Lý do |
|---|---|---|
| Tương tác với server | **htmx 2.0** (~14KB) | Form, lọc, phân trang, lưu nhanh mà không viết API JSON riêng; hợp với `html/template` của Go; trang vẫn chạy khi tắt JS |
| Logic phía client | **ES module thuần + Web Components** (`<media-picker>`, `<block-editor>`) | Không framework, chạy trên mọi trình duyệt hiện đại, nhúng thẳng vào binary bằng `embed` |
| Kéo-thả | **SortableJS 1.15** (~45KB) | Dùng Pointer Events → mượt trên chuột, cảm ứng, bút; có animation, kéo giữa 2 danh sách, cuộn tự động, kéo nhiều mục; lâu năm, ổn định |
| CSS | **CSS hiện đại thuần**: biến (`--color-*`), `@layer`, nesting, container queries, `:has()` | Không Tailwind/Sass → không cần build; theme đổi màu chỉ bằng biến |

**CSS điện thoại và laptop tách độc lập:**
```html
<link rel="stylesheet" href="/a/base.css">                                   <!-- token, reset, chữ: dùng chung -->
<link rel="stylesheet" href="/a/mobile.css"  media="(max-width: 767px)">
<link rel="stylesheet" href="/a/desktop.css" media="(min-width: 768px)">
```
- Trình duyệt chỉ áp dụng file đúng màn hình (file kia tải với độ ưu tiên thấp, không chặn hiển thị).
- Mobile: thanh điều hướng dưới đáy, vùng chạm ≥ 44px, danh sách 1 cột, form full màn hình, bottom sheet thay popup.
- Ngoại lệ đã chốt (2026-11-02): admin Shop trên PC dùng dock nổi ở đáy thay sidebar, theo yêu cầu của chủ shop; dock không che nội dung (chừa khoảng trống cuối trang, đã kiểm trong test trình duyệt).
- Laptop: sidebar trái, bảng dữ liệu, kéo-thả nhiều cột, phím tắt.
- Sửa giao diện điện thoại không ảnh hưởng laptop và ngược lại. Theme cũng theo quy ước 3 file này.

**Kéo-thả dùng ở đâu:** sắp xếp menu (lồng nhiều cấp), thứ tự block trong editor, kéo block từ thư viện vào trang, thứ tự ảnh sản phẩm, sắp xếp danh mục, kéo file vào media. Trên điện thoại: giữ 300ms để bắt đầu kéo (tránh nhầm với cuộn), có tay nắm ⠿ rõ ràng; luôn có nút ↑↓ thay thế cho bàn phím/trợ năng.

**Hỗ trợ:** Chrome/Edge/Safari/Firefox 2 bản gần nhất, iOS Safari 16+, Android Chrome. Kiểm thử tự động (Playwright) trên cả cỡ 375px và 1366px.

## 8a. Trình quản lý Media (hiện đại)

**Trạng thái:** đã làm, xem mục 13: cắt và xoay (tạo ảnh mới, giữ ảnh gốc), WebP song song với JPEG, tải ảnh từ URL (chặn mạng nội bộ trừ khi `allow_local_fetch`), cuộn vô hạn (Xem thêm làm dự phòng). WebP dùng `github.com/gen2brain/webp`: libwebp dịch sang Go thuần, không cần công cụ ngoài hay cgo.


**Đưa ảnh vào — 4 cách, cùng một đường xử lý:**
- **Paste từ clipboard** (Ctrl/Cmd+V) ở mọi nơi: thư viện media, ô ảnh sản phẩm, trong editor block (paste vào giữa bài → tạo block image ngay tại con trỏ). Hỗ trợ ảnh chụp màn hình, ảnh copy từ web (lấy blob; nếu clipboard chỉ có URL thì server tải về, có giới hạn kích thước + chặn IP nội bộ).
- Kéo-thả nhiều file / cả thư mục; chọn file; chụp từ camera trên điện thoại (`capture`).
- Upload **song song 3 file**, thanh tiến độ từng file, huỷ được, tự thử lại khi rớt mạng.

**Xử lý nhanh — làm ở trình duyệt trước, server chốt sau:**
- Trình duyệt thu nhỏ ảnh về cạnh dài 2000px bằng `createImageBitmap` + `OffscreenCanvas` (Web Worker, không đứng UI) → ảnh 8MB thường còn < 1MB **trước khi gửi**, upload nhanh trên 4G.
- Server vẫn giải mã lại, xoay EXIF, nén theo chuẩn mục 8 (không tin dữ liệu client).
- Hiện **ảnh xem trước tức thì** từ blob local, không chờ server.
- Server xử lý bằng worker pool (= số CPU), trả bản chính trước, thumbnail tạo nền; sinh sẵn **WebP + JPEG** và các cỡ `400/800/1600` cho `srcset`.
- Trùng ảnh: băm SHA-256 → ảnh đã có thì dùng lại, không lưu 2 lần.

**Thư viện:**
- Lưới ảnh cuộn vô hạn, lọc theo loại/tháng/đang dùng/chưa dùng, tìm theo tên + alt.
- Sửa nhanh trong popup: cắt (tỷ lệ 1:1, 4:3, 16:9, tự do), xoay, chọn **điểm trọng tâm** (focal point) để crop tự động đúng chủ thể ở mọi cỡ.
- `alt` bắt buộc (gợi ý từ tên file/tên sản phẩm); chưa có alt thì đánh dấu cảnh báo SEO.
- Biết ảnh đang được dùng ở đâu (sản phẩm, trang, block) → cảnh báo khi xoá; xoá vào thùng rác 30 ngày.
- Chọn nhiều để xoá/tải về.

**Kỹ thuật:** bảng `media` thêm `sha256, mime, alt, focal_x, focal_y, variants(JSON), deleted_at`; bảng `media_usage(media_id, owner, entity_id)`. API: `POST /admin/api/media` (multipart, nhiều file), `POST /admin/api/media/fetch` (từ URL). JS media không framework, ~15KB, dùng chung cho thư viện + editor.

**Tiêu chí:** paste 1 ảnh chụp màn hình → hiện trong thư viện < 1 giây (localhost); 10 ảnh điện thoại 8MB → xong tất cả < 15 giây trên mạng 20Mbps.

## 8. Xử lý ảnh (bước 03:00)

Chuẩn rút ra từ dự án FPT Market:
- Xoay theo EXIF, đổi về nền trắng nếu có trong suốt, cạnh dài ≤ 1600px.
- JPEG chất lượng 85 → giảm dần đến 60 nếu > 900KB; vẫn lớn thì thu nhỏ cạnh. **Mục tiêu < 900KB, tuyệt đối ≤ 1200KB.**
- Tạo thêm thumbnail 400px cho danh sách.
- Tối đa 8 ảnh/sản phẩm, ảnh đầu vào ≤ 10MB.
- Gọi qua interface `imagex.Processor` (`Process(src, opts) → variants`). Hai bản cài đặt:
  1. **Mặc định — pure Go trong binary** (`image/jpeg`, `image/png`, `golang.org/x/image/webp`, `x/image/draw`): đủ cho shop nhỏ, giữ "1 file chạy".
  2. **[ĐÃ HUỶ, xem docs/cancelled-plans.md] Tuỳ chọn — process ảnh riêng** `vani-img` (binary phụ dựng trên **libvips**, nhanh hơn ~4–8 lần, ít RAM, ghi được WebP/AVIF). VaniCMS tự phát hiện file `vani-img` cạnh binary (hoặc đường dẫn trong `config.json`) → chuyển sang dùng; không có thì dùng bản pure Go.
- Giao tiếp với `vani-img`: tiến trình con sống lâu, nói chuyện qua stdin/stdout (JSON dòng + đường dẫn file tạm), không mở cổng mạng; chết thì tự khởi động lại, lỗi 3 lần liên tiếp thì quay về pure Go.
- `vani-img` là bản tải thêm (không bắt buộc), phát hành riêng cho từng nền tảng; binary chính vẫn CGO_ENABLED=0.
- Đo thật ở M2: nếu pure Go không đạt "8MB → < 3 giây" trên máy tầm trung thì ưu tiên làm `vani-img` cho Linux ngay trong v1.

---

## 9. Lộ trình

| Giai đoạn | Nội dung | Thời lượng ước | Xong khi |
|---|---|---|---|
| **M0 — Khung** | Repo, giấy phép, CI build **Linux amd64** (ưu tiên deploy Linux trước), binary chạy + trang "Hello", migration, lint/vet/test, godog | 1 tuần | Tải binary Linux từ CI chạy được trên Linux sạch, deploy thử lên 1 VPS (systemd) |
| **M1 — Cài đặt + tách plugin** | **Giao thức plugin + SDK + Module Manager khởi động/dừng plugin; `vani-shop.exe` rỗng đăng ký được route + hook + biến thể "Web Shop"**; wizard 00:15 → 01:30: tự mở trình duyệt, tạo admin, chọn Web Shop, chọn theme | 3 tuần | Hết bước 01:30 trên **Linux** sạch (M1 chỉ cần Linux) |
| **M2 — Plugin shop: sản phẩm** | Plugin `shop` (process riêng) mặc định bật; danh mục, sản phẩm + biến thể, upload + nén ảnh (media ở core) | 2,5 tuần | Bước 02:00 → 03:00 đạt thời gian |
| **M3 — Bán hàng** | Giỏ, đặt hàng, COD/chuyển khoản/nhắn tin (mặc định theo quốc gia), quản lý đơn, thông báo | 2 tuần | Đặt được đơn và thấy trong admin |
| **M4 — Theme** | 5 theme, tuỳ biến màu/logo, mobile, SEO | 2 tuần | Điểm Lighthouse mobile ≥ 90 |
| **M5 — Hoàn thiện** | **Build + kiểm thử Windows (amd64), macOS (amd64, arm64)**, sao lưu/khôi phục, i18n vi/en, bảo mật (mục 7), tài liệu, kiểm thử tự động 11 bước | 1,5 tuần | Toàn bộ checklist mục 10 đạt |
| **M6 — Phát hành v1.0** | Thử với 5 người dùng thật, sửa lỗi, trang giới thiệu, release, backlog kiểm thử và quét (docs/plan-deep-test.md) | 1 tuần | 4/5 người đạt ≤ 4:20 |

Tổng ước lượng: **~13,5 tuần** (thêm biến thể, quốc tế hoá, plugin process riêng) cho 1 người làm toàn thời gian.

**Phase 3 (sau v1.0, chưa làm):** plugin biến thể **Tin tức** và **Business**, dùng lại core + hook; kiểm chứng rằng tắt `shop` / bật `news` chạy được mà không sửa core.

---

## 9b. Kiểm thử bằng Cucumber / Gherkin (BDD)

**Công cụ:** `github.com/cucumber/godog` (Cucumber chính thức cho Go) chạy qua `go test`; bước trên trình duyệt dùng `github.com/playwright-community/playwright-go` (Chromium/WebKit headless, cỡ 375px và 1366px). Ghim phiên bản khi khởi tạo M0 và kiểm tra tương thích Go 1.25.

**Quy trình:** mỗi tính năng bắt đầu bằng file `.feature` (viết trước code, tiếng Anh để cộng đồng quốc tế đọc được) → review như tài liệu yêu cầu → viết step → code cho đến khi xanh. Feature là **tài liệu sống**: README liên kết tới chúng.

```
tests/features/
  journey_420.feature       hành trình 11 bước, có đo thời gian
  core/  auth, rbac, content, media, menu, settings, theme, blocks, modules, hooks, seo
  shop/  catalog, variants, cart, checkout, orders
tests/steps/                step Go: api_steps.go (HTTP), ui_steps.go (Playwright), db_steps.go
```

```gherkin
Feature: Webshop in 4 minutes 20 seconds
  Scenario: First-time owner publishes a working shop
    Given a fresh VaniCMS binary with an empty data folder
    When I run it and open the setup page
    And I create the admin "owner@example.com"
    And I choose the site type "Web Shop" and the theme "market"
    And I add the product "T-shirt" priced 199000 VND with sizes "S,M,L"
    And I paste an image from the clipboard
    And I publish the store
    Then a visitor can order "T-shirt" size "M"
    And the whole journey takes less than 4 minutes 20 seconds
```

**Phân lớp:**
- Unit test Go thường (`_test.go`) cho logic thuần — nhanh, chạy mỗi lần lưu.
- Gherkin + HTTP (không trình duyệt) cho quy tắc nghiệp vụ, RBAC, API — chạy mỗi commit, < 1 phút.
- Gherkin + Playwright cho hành trình UI, paste ảnh, kéo-thả, mobile/desktop — tag `@ui`, chạy trong CI mỗi PR.
- Tag: `@core`, `@shop`, `@ui`, `@slow`, `@wip` (bỏ qua trong CI).

**Quy tắc:** sửa lỗi phải thêm scenario tái hiện lỗi trước; PR thêm tính năng không có `.feature` thì không merge; CI chạy `go vet` → lint → unit → godog (HTTP) → godog `@ui`, bước nào đỏ là dừng.

## 10. Checklist nghiệm thu v1.0

- [ ] Binary ≤ 30MB (không tính `vani-img`), chạy trên Windows/macOS/Linux, không cần cài gì thêm.
- [ ] Khởi động < 2 giây, trình duyệt tự mở trang setup.
- [ ] 11 bước hoàn tất ≤ 4:20 (người thật 4/5, bài tự động 100%).
- [ ] Đổi theme không mất dữ liệu; tuỳ biến được giữ sau khi cập nhật theme.
- [ ] Ảnh 8MB → < 900KB trong < 3 giây; không có ảnh nào > 1200KB.
- [ ] Đặt hàng được khi tắt JavaScript.
- [ ] Không vào được admin khi chưa đăng nhập; CSRF chặn form giả; khoá sau 5 lần sai.
- [ ] Sao lưu → xoá `data/` → khôi phục → shop hoạt động như cũ.
- [ ] Lighthouse mobile ≥ 90 trên trang chủ và trang sản phẩm.
- [ ] `go vet`, `go test ./...`, lint đều sạch trong CI; **CI chặn phát hành nếu lint lỗi** (bài học từ FPT Market: không đẩy code chưa lint).
- [ ] Tài liệu: Bắt đầu nhanh, Viết theme, Viết hook/plugin, Triển khai lên VPS.

---

## 11. Rủi ro

| Rủi ro | Giảm thiểu |
|---|---|
| Xử lý ảnh pure Go chậm với ảnh lớn | Trình duyệt thu nhỏ trước khi gửi; giới hạn 10MB; chạy nền; dùng process riêng `vani-img` (libvips) khi có (mục 8) |
| Plugin process riêng: độ trễ RPC, plugin chết, khó debug | Gọi qua named pipe/loopback (< 1ms); filter có timeout 200ms; core tự khởi động lại plugin, plugin lỗi chỉ tắt route của nó; log plugin gom vào admin |
| Giao thức plugin đổi làm vỡ plugin | Giao thức có số phiên bản (`protocol: 1`), handshake từ chối phiên bản lạ; SDK giữ tương thích ngược trong cùng major |
| SQLite giới hạn khi shop lớn | Thiết kế tầng lưu trữ qua interface; tài liệu ngưỡng khuyến nghị; v2 hỗ trợ PostgreSQL |
| Mốc 4:20 không đạt với người không rành máy tính | Thử sớm từ M1 với người thật, cắt bớt ô nhập, thêm giá trị mặc định |
| Chạy trên máy cá nhân không có HTTPS công khai | Hướng dẫn 1 lệnh với Caddy; tuỳ chọn autocert; cảnh báo rõ trong admin khi chạy HTTP công khai |

---

## 13. Trạng thái triển khai

| Mốc | Trạng thái | Ghi chú |
|---|---|---|
| M0 Khung | Xong | binary, migration, godog, CI |
| M1 Cài đặt + tách plugin | Xong | wizard, plugin process, handshake, tự khởi động lại |
| M2 Sản phẩm + media | Xong | biến thể, ảnh dán/kéo thả, nén dưới 900 KB |
| M3 Bán hàng | Xong | giỏ, thanh toán không tài khoản, COD / VietQR / tin nhắn, đơn hàng |
| M4 Theme + SEO | Xong | 5 theme, SEO, llms.txt, .md, feed |
| M5 Hoàn thiện | Xong (trừ trình duyệt 4:20 và Lighthouse) | bảo mật, sao lưu/khôi phục, xuất bản, hành trình 11 bước (HTTP), i18n vi/en, build 5 nền tảng, CI, tài liệu |
| Core: người dùng và phân quyền | Xong | vai trò quản trị viên và biên tập viên, khoá tài khoản, kiểm tra quyền ở mọi trang quản trị (3316631) |
| Core: trang và khối nội dung | Xong | bảng `content` (trang là type `page`), 6 loại khối, ảnh từ thư viện ở 800 px, Markdown `.md`, sitemap; gói `core/features/pages` và `core/features/blocks`; 15 kịch bản godog trong `pages.feature` |
| Core: menu đầu trang và chân trang | Xong | lồng tối đa 3 cấp; kéo-thả có nút ↑↓ thay thế; liên kết tới trang nháp tự ẩn khỏi menu (`menu.feature`, 13 kịch bản) |
| Core: quản lý plugin | Xong | bật/tắt plugin trong quản trị, có hiệu lực sau khi khởi động lại; dữ liệu plugin được giữ (`modules.feature`, 5 kịch bản) |
| Core: email và quên mật khẩu | Xong | SMTP tuỳ chỉnh (mật khẩu mã hoá), hàng đợi thư có thử lại, gửi thử, đặt lại mật khẩu bằng email (`mail.feature`, 8 kịch bản) |
| Core: sự kiện (hook) | Xong | core gọi plugin qua `POST /_vani/hook/{tên}`: action xếp hàng riêng cho từng plugin, thử lại tối đa 3 lần (chờ 0,5 s rồi 1 s); filter đồng bộ, timeout 200 ms, quá hạn hoặc lỗi thì bỏ qua và ghi log; trang gọi filter `page.title`, `page.description` và action `page.saved`. Plugin phát sự kiện qua `sdk.Emit`, thử lại tối đa 3 lần khi core không nhận được hoặc trả lỗi 5xx; `sdk.EmitOnce` nhận khoá do plugin chọn, core xử lý mỗi khoá một lần trong 10 phút; handler chạy bất đồng bộ; thông báo đơn hàng dùng cơ chế này. (`events.feature`, 2 kịch bản; `hooks.feature`, 6 kịch bản) |
| Core: phụ thuộc giữa plugin | Xong | plugin khai `p.Requires("id")`; plugin thiếu, đã tắt hoặc đang chờ thì không chạy và không gắn route; Module Manager hiện "Đang chờ" và plugin đó cần gì (`plugin_dependencies.feature`, 5 kịch bản) |
| Core: theme thay mẫu của plugin | Xong | theme có thư mục `data/themes/<id>/plugins/<plugin>/` thay mẫu của plugin qua `sdk.ThemeFile`; theme dựng sẵn không thay được; shop dùng: mỗi fragment thay được bằng `plugins/shop/<tên-gạch-ngang>.html` (`plugin_dependencies.feature`) |
| Core: Module Manager | Xong | `/admin/plugins`: trạng thái từng plugin (đang chạy, đang chờ, đang khởi động lại, lỗi, sẽ chạy hoặc sẽ dừng sau khi khởi động lại), tên, phiên bản, lý do lỗi, hook lắng nghe; cài plugin từ zip (kiểm tra bằng `--manifest`); nút khởi động lại VaniCMS, chương trình tự mở bản mới; gỡ cài đặt (chỉ khi đã tắt và không chạy); nhật ký 20 dòng cuối của mỗi plugin; chi tiết trong `docs/module-manager.md` (`module_manager.feature`, 9 kịch bản) |
| Core: cài đặt chung | Xong | múi giờ (IANA, mặc định UTC), kiểu ngày và kiểu số theo ngôn ngữ, lưu trong bảng settings; plugin nhận qua header; áp dụng cho trang quản trị, thư và đơn hàng (`settings.feature`, 8 kịch bản) |
| Core: thư viện ảnh (mục 8a) | Xong | trang `/admin/media`: tìm theo tên và mô tả ảnh (alt), lọc theo chưa dùng, thiếu alt và thùng rác; alt gợi ý từ tên file; điểm trọng tâm bấm trên ảnh; cho biết ảnh đang dùng ở trang nào, sản phẩm nào; chuyển vào thùng rác (ảnh đang dùng phải xác nhận), khôi phục, chọn nhiều để chuyển vào thùng rác hoặc tải zip; thùng rác tự xoá sau 30 ngày; dùng chung bộ tải lên với ô chọn ảnh (kéo-thả, dán, chụp, 3 ảnh cùng lúc, thử lại khi rớt mạng) (`media_library.feature`, 11 kịch bản); cắt và xoay tạo ảnh mới, giữ ảnh gốc (`/admin/media/{id}/edit`); mỗi ảnh có bản WebP cho 800 px và 400 px, khối ảnh dùng `<picture>`; tải ảnh từ URL, chặn mạng nội bộ trừ khi `allow_local_fetch`; cuộn vô hạn, nút Xem thêm làm dự phòng (`media_tools.feature`, 9 kịch bản) |
| Shop: danh mục, tìm kiếm, sắp xếp, CSV, tồn kho thấp, SKU và ảnh biến thể | Xong | trang danh mục `/shop/category/{slug}`; tìm theo tên, mô tả và SKU; sắp xếp mới nhất, giá, tên; xuất CSV sản phẩm theo từng biến thể và đơn hàng; mức tồn kho thấp (mặc định 3) lọc danh sách và gửi thư cho chủ shop khi một đơn kéo biến thể xuống mức đó; mỗi size có SKU và ảnh riêng, khách chọn size bằng ảnh (`shop_browse.feature`, `shop_export.feature`, `shop_stock.feature`, `shop_variants.feature`, 16 kịch bản); đơn hàng và cảnh báo tồn thấp gửi qua `sdk.EmitOnce` với mã đơn và mã biến thể làm khoá, nên thử lại không gửi thư trùng |
| Core: trang và khối (bổ sung) | Xong | xoá trang, kèm liên kết menu và ảnh; xem trước bản đã lưu (không lập chỉ mục); kéo-thả thứ tự khối bằng tay nắm (phía máy chủ đã kiểm, JS chưa kiểm trên trình duyệt); khối hai cột; khối HTML đã lọc bằng bluemonday (thẻ văn bản, danh sách, tiêu đề, trích dẫn, liên kết http, https, mailto hoặc đường dẫn nội bộ) (`pages_manage.feature`, 5 kịch bản; `blocks_more.feature`, 2 kịch bản) |
| Core: menu bộ khởi tạo Web Shop | Xong | chọn Web Shop tạo trang Giới thiệu, Liên hệ và menu đầu trang; ba danh mục mẫu do plugin shop tạo qua sự kiện `setup.variant` (`setup_starter.feature`, 2 kịch bản) |
| Core: kiểm tra phần còn coming soon | Xong | mỗi lần công bố cửa hàng đều quét các địa chỉ storefront xem còn trang Coming soon (503) chưa; bước cài đặt đếm số loại site còn coming soon (`coming_soon.feature`, `coming_soon_setup.feature`) |
| M6 Phát hành v1.0 | Chưa | 5 người thật thử; 4/5 đạt ≤ 4:20 (xem mục 14); backlog kiểm thử và quét (docs/plan-deep-test.md) |

Chưa làm và ghi nhận: bản Playwright của hành trình 4:20; autocert (dùng Caddy, xem docs/deploy-vps.md).

---

## 14. Quyết định và việc tiếp theo (2026-10-24)

**Đã quyết định:**
- Lỗi giá và tồn kho: **đã sửa** (`feea7eb`). Cách tính được giải thích ngay trong form sản phẩm, nút **[?]**.
- **SMTP có ô cấu hình tuỳ ý** trong quản trị: máy chủ, cổng, kiểu bảo mật (không mã hoá / STARTTLS / TLS), tài khoản, mật khẩu (mã hoá khi lưu), tên và địa chỉ người gửi, nút **gửi thử**. Không cố định nhà cung cấp. Dùng cho: quên mật khẩu, thông báo đơn hàng cho chủ shop, mời người dùng mới.
- **Thanh toán thẻ và PayPal (2026-11-02):** làm sẵn, thay cho mục "chưa làm" về Stripe. Thẻ Visa/Mastercard đi qua Stripe Checkout, PayPal qua PayPal Orders v2; khách trả tiền trên trang của nhà cung cấp, shop không nhận số thẻ. Đơn chỉ thành "đã thanh toán" khi nhà cung cấp xác nhận: Stripe qua webhook có chữ ký (`/pay/stripe/webhook`, sự kiện `checkout.session.completed`) hoặc khi khách quay về và API xác nhận; PayPal khi capture thành công. Khoá nhà cung cấp và chế độ sandbox/live nằm ở module Thanh toán (Quản trị → Thanh toán); shop chỉ chọn bật thẻ/PayPal. Phần này đã tách sang module riêng, xem mục tiếp theo. Còn lại: khoá bí mật lưu thô trong bảng settings (chưa mã hoá như SMTP), chưa có webhook PayPal, chưa thử với tài khoản thật; danh sách tiền tệ PayPal trong `payments.go` cần đối chiếu với PayPal trước khi bật live (`plugins/payments/pay/pay_test.go`, `core/tests/features/shop_payments.feature`).
- **Module Thanh toán tách riêng (2026-11-02):** `plugins/payments` là plugin độc lập, giữ khoá Stripe và PayPal, luồng thanh toán và webhook. Shop gửi sự kiện `payment.requested` (mã đơn, số tiền, token, đường dẫn quay về) và nhận `payment.paid` để đánh dấu đơn đã trả. Module khác làm theo cùng cách: đăng ký hook `payment.paid`, gửi `payment.requested`. Phương thức sẵn sàng được ghi ở bảng settings (owner `payments`, khoá `methods`) để module khác đọc. Hạ tầng thêm vào core: `sdk.Plugin.Webhook` (route không cần token form, plugin tự kiểm chữ ký) và sự kiện của plugin được chuyển thành hook cho plugin đã đăng ký tên đó. Còn lại: chưa có webhook PayPal; staticcheck chưa chạy được vì Go runtime crash trên máy phát triển.
- **Chăm sóc khách hàng (2026-11-02):** `plugins/support` là module độc lập: form liên hệ `/ho-tro/lien-he` (ô bẫy spam; cần email hoặc điện thoại), chat web `/ho-tro/chat` (khách nhận diện bằng cookie bí mật; trang chat hỏi tin mới mỗi 3 giây), trang chính sách sửa được trong admin `/ho-tro/chinh-sach/{slug}` (returns, shipping, privacy, terms), hộp thư và trả lời chat ở `/admin/support`. Đường dẫn có tiền tố `/ho-tro/` để không che trang người dùng tạo cùng slug. Widget chat nổi góc phải dưới trên mọi trang công khai: plugin khai báo script bằng `sdk.Plugin.Script`, core chèn vào `site.html`; widget dùng shadow DOM. Còn lại: chưa có email báo tin mới; chưa xem trên trình duyệt thật.
- **Chữ ký số Windows:** chưa có chứng chỉ. Khi phát hành, file `.exe` chưa ký sẽ bị SmartScreen cảnh báo. Đưa vào kế hoạch phát hành: mua chứng chỉ ký mã hoặc chấp nhận cảnh báo và ghi rõ trong hướng dẫn.
- **GitHub:** chưa tạo repo. CI sẽ chạy khi repo được đẩy lên.
- **Tài liệu tiếng Việt:** chưa cần.
- **Công cụ kiểm thử và quét** (govulncheck, gitleaks, gosec, fuzzing, `-race`, playwright-go, axe-core, Lighthouse CI, OWASP ZAP, định dạng junit và JSON của godog): đưa vào backlog M6, chi tiết tại docs/plan-deep-test.md.
- **Ưu tiên core**, theo thứ tự danh sách: người dùng và phân quyền (RBAC), Page và Content cùng Block Engine, Menu, Module Manager (bật/tắt plugin), Event/Hook thật, Settings chung. Media thư viện và các tính năng cửa hàng làm sau.

**M6 — 5 người thật thử nghĩa là gì:** tìm 5 người chưa từng dùng VaniCMS (không phải lập trình viên). Mỗi người làm trên máy sạch, chỉ có file zip và hướng dẫn trên màn hình, không ai chỉ dẫn. Chúng tôi quay màn hình và bấm giờ từ lúc tải về đến khi có một đơn hàng thử. Đạt: ít nhất 4/5 người hoàn thành trong 4 phút 20 giây. Mục đích: kiểm chứng lời hứa sản phẩm, không phải kiểm thử kỹ thuật.

**Việc tiếp theo, theo thứ tự** (mục 1 đến 6 đã xong, xem mục 13):
1. ~~Người dùng và phân quyền~~ — xong.
2. ~~Page, Content và Block Engine~~ — xong.
3. ~~Menu~~ — xong.
4. ~~Module Manager~~ — xong.
5. ~~Event/Hook và Mail~~ — xong, kể cả thử lại sự kiện từ plugin (`sdk.Emit`).
6. ~~Settings chung~~ — xong (múi giờ mặc định UTC; kiểu ngày và số theo ngôn ngữ).
7. ~~Media thư viện~~ và ~~tính năng cửa hàng còn lại~~ — xong, kể cả thư viện ảnh (xem mục 13).
8. **Hệ sinh thái extension của Shop (1.1 và 1.2)** — kế hoạch chi tiết và quyết định ở `docs/ecosystem-1.1.md`. Đã chốt: nhiều tiền tệ; thuế cấu hình theo quốc gia; POS và CRM trong repo chính, làm trên nhánh `feature/...`; 1.1 làm nhóm 1 (POS, CRM, Desktop Manager), 1.2 làm nhóm 2 (Warehouse); extension đóng gói trong zip, cài qua Module Manager. Bước đầu: API v1 cho catalog, stock, orders (có tiền tệ và thuế), token API có scope, webhook có ký, `Idempotency-Key`, và `locations`.

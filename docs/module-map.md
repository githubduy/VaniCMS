# Bản đồ module của Go Shop — trạng thái hiện tại

Trạng thái: **Có** = chạy được và có kịch bản godog. **Một phần** = có một phần chức năng. **Chưa** = chưa có. Cột "Ở đâu" là nơi code hoặc bảng dữ liệu hiện có. Ngày kiểm: 2026-10-25.

## PLATFORM

| Module | Trạng thái | Ở đâu | Còn thiếu |
|---|---|---|---|
| Auth | Có | `core/features/auth`, bảng `users`, `sessions`, `password_resets` | Đăng nhập bằng dịch vụ ngoài |
| RBAC | Một phần | `sdk/caps.go`, `auth/guard.go` | Vai trò tuỳ chỉnh; hiện chỉ có quản trị viên và biên tập viên |
| Media | Có | `core/features/media`, bảng `media` | — |
| Content | Có | `core/features/pages`, bảng `content`, `menu_items` | — |
| Theme | Có | `core/features/theme`, `core/web/themes` | — |
| Plugin | Có | `core/features/plugins`, bảng `plugins` | — |
| Event | Có | `core/shared/hooks`, `sdk.EmitOnce` | Webhook đi ra cho bên thứ ba |
| Audit | Một phần | bảng `audit_log` | Trang xem nhật ký trong quản trị |
| Multi-store | Chưa | — | Nhiều cửa hàng trên một cài đặt |

## COMMERCE

| Module | Trạng thái | Ở đâu | Còn thiếu |
|---|---|---|---|
| Catalog | Có | `plugins/shop/catalog` | — |
| Product | Có | bảng `shop_products` | — |
| Variant | Có | bảng `shop_variants` | — |
| Category | Một phần | bảng `shop_categories` (có `parent_id`, giao diện phẳng) | Danh mục lồng nhau |
| Attribute | Chưa | chỉ có nhãn biến thể | Thuộc tính có kiểu và giá trị |
| Pricing | Một phần | giá, giá khuyến mãi, giá theo biến thể | Bảng giá, giá theo tiền tệ |
| Inventory | Một phần | tồn trên biến thể, cảnh báo tồn thấp | Tồn theo kho, kiểm kê |
| Cart | Có | `shop/catalog/cart.go`, `shop_carts` | — |
| Checkout | Có | `shop/catalog/orders.go` | — |
| Order | Có | `shop_orders`, `shop_order_items` | — |
| Customer | Chưa | chỉ có tên, SĐT, địa chỉ trên đơn | Hồ sơ khách hàng |
| Coupon | Chưa | — | Mã giảm giá |
| Tax | Chưa | — | Thuế theo quốc gia (đã chốt) |
| Refund | Chưa | chỉ có trạng thái huỷ | Hoàn tiền một phần hoặc toàn bộ |
| Invoice | Chưa | — | Hoá đơn |

**Cần thêm ngay (đã chốt):** nhiều tiền tệ (Pricing, Order) và Tax theo quốc gia — cả hai phải có trong API v1.

## CHANNELS

| Module | Trạng thái | Ở đâu | Còn thiếu |
|---|---|---|---|
| Webshop | Có | `shop`, `core/features/pages` | — |
| POS | Chưa | — | Toàn bộ (1.1, nhóm 1) |
| Mobile | Chưa | web responsive có sẵn | Ứng dụng hoặc API cho mobile |
| Desktop Manager | Chưa | — | Toàn bộ (1.1, nhóm 1) |
| Marketplace connector | Chưa | — | Toàn bộ |

## OPERATIONS

| Module | Trạng thái | Ở đâu | Còn thiếu |
|---|---|---|---|
| Warehouse | Chưa | — | 1.2 (nhóm 2) |
| Supplier | Chưa | — | 1.2 |
| Purchase Order | Chưa | — | 1.2 |
| Stock Transfer | Chưa | — | 1.2; cần `locations` |
| Shipping | Chưa | — | Phí và đơn vị vận chuyển |
| Fulfillment | Chưa | — | Đóng gói, giao hàng |

## CUSTOMER

| Module | Trạng thái | Ở đâu | Còn thiếu |
|---|---|---|---|
| CRM | Chưa | — | 1.1 (nhóm 1) |
| Loyalty | Chưa | — | Tích điểm |
| Membership | Chưa | — | Thành viên |
| Store Credit | Chưa | — | Số dư tín dụng |
| Marketing | Một phần | thư thông báo đơn hàng và tồn thấp (`core/features/mail`) | Chiến dịch, phân khúc |

## B2B

| Module | Trạng thái | Ở đâu | Còn thiếu |
|---|---|---|---|
| Organization | Chưa | — | Doanh nghiệp, nhiều người dùng |
| Customer Group | Chưa | — | Nhóm khách |
| Price List | Chưa | — | Bảng giá theo nhóm |
| RFQ | Chưa | — | Yêu cầu báo giá |
| Approval | Chưa | — | Duyệt đơn |

## EXTENSIONS

| Module | Trạng thái | Ở đâu | Còn thiếu |
|---|---|---|---|
| Payment | Một phần | COD, chuyển khoản VietQR (`vietqr.go`) | Connector thanh toán trực tuyến |
| Shipping | Chưa | — | Connector vận chuyển |
| Tax | Chưa | — | Xem COMMERCE |
| Feed | Có | `shop/catalog/feeds.go` (`feed.json`) | — |
| Report | Một phần | xuất CSV sản phẩm và đơn | Báo cáo doanh thu, tồn |
| Analytics | Chưa | — | Số liệu bán hàng |
| Fraud | Chưa | — | Chấm điểm rủi ro đơn |
| Search | Có | tìm sản phẩm (`browse.go`) | — |
| Integration | Chưa | — | API v1, token, webhook đi ra |

## Tóm tắt

- **Có:** 12 module (Auth, Media, Content, Theme, Plugin, Event, Catalog, Product, Variant, Cart, Checkout, Order, Webshop, Feed, Search…).
- **Một phần:** RBAC, Audit, Category, Pricing, Inventory, Payment, Report, Marketing.
- **Chưa:** còn lại, gồm toàn bộ POS, CRM, Warehouse, B2B, Marketplace và các connector.

Thứ tự bổ sung đề xuất nằm ở `docs/ecosystem-1.1.md` (mục 4). Phần nền tảng cần làm trước: Tax và tiền tệ trong Pricing, Customer, Refund, Invoice, API v1, token có scope, webhook có ký, `locations`. Các module còn lại làm theo phiên bản 1.1 và 1.2.

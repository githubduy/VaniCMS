# So sánh tính năng shop: WooCommerce, PrestaShop và VaniCMS

Trạng thái theo code hiện tại (2026-11-02): **Có** = đã code và có test; **Một phần** = có nhưng thiếu ý chính; **Chưa** = chưa code.
Nguồn: tài liệu WooCommerce (woocommerce.com/document) và PrestaShop 8 user guide (docs.prestashop-project.org). Trang shipping zones của WooCommerce và carriers của PrestaShop không tải được (404), nên hai mục đó chưa đối chiếu chi tiết.

## 1. Sản phẩm

| Tính năng | WooCommerce | PrestaShop | VaniCMS | Ghi chú |
|---|---|---|---|---|
| Sản phẩm đơn giản | Có (core) | Có | **Có** | Tên, giá, mô tả, danh mục, ảnh |
| Biến thể (size, màu) | Có (variable) | Có (combinations) | **Có** | Tự sinh tổ hợp từ tối đa 2 tuỳ chọn; mỗi biến thể có giá, tồn, SKU, ảnh riêng |
| Giá khuyến mãi | Có | Có | **Có** | Hiển thị khi thấp hơn giá gốc |
| Tồn kho và cảnh báo tồn thấp | Có | Có | **Có** | Ngưỡng cấu hình, gửi thư cho chủ shop |
| SKU | Có | Có | **Có** | Không trùng giữa các biến thể |
| Danh mục | Có (lồng nhau) | Có (lồng nhau) | **Một phần** | Cột `parent_id` có, giao diện còn phẳng |
| Tìm kiếm và sắp xếp | Có | Có | **Có** | Tìm theo tên, mô tả, SKU; sắp theo mới, giá, tên |
| Xuất CSV sản phẩm | Có | Có | **Có** | Một dòng cho mỗi biến thể |
| Ảnh sản phẩm (nén, dán, kéo-thả) | Có | Có | **Có** | Nén dưới 900 KB, WebP 800 px và 400 px |
| Sản phẩm nháp | Có | Có | **Có** | Ẩn khỏi khách |
| Sản phẩm nổi bật (featured) | Có | Có | **Có** | Hiện đầu trang cửa hàng và trong khối nổi bật ở trang chủ |
| Sao chép sản phẩm | Có | Có | **Có** | Tạo bản nháp: không sao chép SKU và giá/tồn riêng từng size |
| Sửa hàng loạt (giá, tồn, danh mục) | Có | Có | **Chưa** | |
| Bộ mẫu sản phẩm (demo data) | Không | Không | **Có** | Hai bộ: linh kiện công nghiệp (USD), shop hoa và trái cây (VND) |
| Sản phẩm nhóm (grouped) | Có | Không | **Chưa** | |
| Sản phẩm liên kết (external) | Có | Không | **Chưa** | |
| Sản phẩm ảo và tải về (virtual, downloadable) | Có | Có | **Chưa** | Cần cho sản phẩm số |
| Thuộc tính / đặc tính sản phẩm (features) | Có (attributes) | Có (features) | **Chưa** | PrestaShop: đặc tính cố định hiển thị bảng; WooCommerce: attributes |
| Sản phẩm liên quan, đánh giá, yêu thích | Có (extension một phần) | Có (module) | **Chưa** | |
| Tuỳ chọn thêm (add-ons: khắc chữ, gói quà) | Có (extension trả phí) | Có (module) | **Chưa** | |

## 2. Giỏ hàng và thanh toán

| Tính năng | WooCommerce | PrestaShop | VaniCMS | Ghi chú |
|---|---|---|---|---|
| Giỏ hàng, số lượng | Có | Có | **Có** | |
| Thanh toán không cần tài khoản | Có | Có | **Có** | |
| Thanh toán khi nhận hàng (COD) | Có | Có | **Có** | |
| Chuyển khoản ngân hàng | Có | Có | **Có** | VietQR cho ngân hàng Việt Nam |
| Xác nhận qua tin nhắn (Zalo, WhatsApp, Messenger, Telegram) | Không | Không | **Có** | Đặc thù cho thị trường |
| Cổng thanh toán trực tuyến (thẻ, ví) | Có (extension) | Có (module) | **Chưa** | |
| Mã giảm giá (coupon: %, số tiền) | Có (core) | Có (core) | **Có** | Hạn dùng, giới hạn lượt, giá trị tối thiểu. Chưa có: giới hạn theo sản phẩm/danh mục, miễn phí ship bằng mã |
| Thuế (theo địa chỉ, có/không gồm thuế) | Có (core) | Có (core) | **Chưa** | Hiện giá không có thuế |
| Phí vận chuyển (vùng, phương thức, miễn phí) | Có (core) | Có (core) | **Một phần** | Một phí cố định và ngưỡng miễn phí. Chưa có: vùng, nhiều phương thức, tính phí theo đơn vị vận chuyển |
| Hoá đơn VAT | Có (extension) | Có (core) | **Chưa** | |

## 3. Đơn hàng

| Tính năng | WooCommerce | PrestaShop | VaniCMS | Ghi chú |
|---|---|---|---|---|
| Trạng thái đơn (mới, xác nhận, giao, xong, huỷ) | Có | Có | **Có** | Huỷ được từ mọi trạng thái trừ "xong" |
| Email cho chủ shop khi có đơn | Có | Có | **Có** | Qua sự kiện đảm bảo không gửi trùng |
| Ghi chú nội bộ và tin nhắn cho khách | Có | Có | **Một phần** | Ghi chú nội bộ có; chưa có tin nhắn gửi khách trong đơn |
| Hoàn tiền (refund) | Có | Có | **Chưa** | |
| Trả hàng (returns) | Có (extension) | Có (core) | **Chưa** | |
| Tạo đơn thủ công trong admin | Có | Có | **Chưa** | |
| Xuất CSV đơn hàng | Có | Có | **Có** | |
| Phiếu giao hàng, hoá đơn in | Có (extension) | Có (core) | **Chưa** | |
| Nhắc giỏ hàng bỏ dở | Có (một lần, thủ công hoặc tự động) | Có (module) | **Chưa** | |
| Xoá dữ liệu cá nhân của khách | Có | Có | **Chưa** | Cần cho GDPR và luật Việt Nam |

## 4. Khách hàng

| Tính năng | WooCommerce | PrestaShop | VaniCMS | Ghi chú |
|---|---|---|---|---|
| Tài khoản khách và lịch sử đơn | Có | Có | **Chưa** | Hiện mỗi đơn là một liên kết riêng, không có tài khoản |
| Nhóm khách, danh xưng | Có | Có | **Chưa** | |
| Địa chỉ giao hàng lưu sẵn | Có | Có | **Chưa** | |

## 5. Quản trị và mở rộng

| Tính năng | WooCommerce | PrestaShop | VaniCMS | Ghi chú |
|---|---|---|---|---|
| Plugin cài từ zip, bật/tắt | Có | Có | **Có** | Module Manager, plugin chạy tiến trình riêng |
| Sự kiện và hook cho plugin | Có | Có | **Có** | `sdk.Emit`, `EmitOnce` |
| API REST cho sản phẩm và đơn | Có | Có (webservice) | **Chưa** | Nằm trong kế hoạch 1.1 (`ecosystem-1.1.md`) |
| Nhiều tiền tệ | Có | Có | **Một phần** | Chọn một tiền tệ cho cửa hàng; nhiều tiền tệ thuộc kế hoạch 1.1 |
| Báo cáo doanh thu | Có | Có | **Chưa** | |
| Feed sản phẩm (Google Shopping) | Có (extension) | Có (module) | **Có** | `feed.json` và feed |

## 6. Việc nên làm trước (đề xuất, chưa thống nhất)

1. ~~Mã giảm giá và phí vận chuyển đơn giản~~ — đã làm (xem bảng ở trên). Còn lại: giới hạn coupon theo sản phẩm/danh mục, vùng ship.
2. **Thuế (có/không gồm thuế) và giá hiển thị** — cần cho hoá đơn và giá đúng.
3. **Sản phẩm nổi bật, sao chép, sửa hàng loạt** — tiết kiệm công nhập liệu cho chủ shop có nhiều sản phẩm.
4. **Ghi chú đơn và hoàn tiền** — việc vận hành hằng ngày.
5. **Tài khoản khách** — chỉ khi có nhu cầu mua lại; hiện bỏ qua để giữ thanh toán không cần tài khoản.
6. **Sản phẩm ảo / tải về, thuộc tính, add-ons** — để sau, khi có khách hàng cụ thể cần.

Tài liệu này đối chiếu với code tại thời điểm ghi, không thay thế kế hoạch trong `docs/plan.md`. Khi thêm tính năng shop, cập nhật cột VaniCMS tại đây.

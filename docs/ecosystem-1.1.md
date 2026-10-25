# Hệ sinh thái extension của Shop — kế hoạch 1.1

Trạng thái: **bản nháp để duyệt**. Chưa có code. Tài liệu này không thay `plan.md`; khi được duyệt sẽ thêm vào mục 13 và 14 của `plan.md`.

## 1. Nguyên tắc sống còn

1. **Extension hỏng không được kéo Shop xuống.** Shop (core + plugin shop) phải chạy đúng khi mọi extension tắt, lỗi hoặc treo.
2. **Single binary, chạy trong khoảng 5 phút.** Core cung cấp website và commerce engine. Không extension nào bắt buộc để cài đặt xong.
3. **Extension là process riêng, nói chuyện qua giao thức công khai:** REST API, Webhook/Event và plugin contract hiện có. gRPC chỉ dùng cho trường hợp đặc biệt, không phải mặc định.
4. **Dữ liệu chung chỉ có một nguồn:** catalog, stock và orders nằm ở Shop. Extension đọc và ghi qua API, không mở file SQLite của core.

Nền tảng đã có: plugin là process riêng với handshake, token và tự khởi động lại (`docs/plugins.md`); hook và sự kiện có khoá chống trùng (`sdk.EmitOnce`); Module Manager quản lý bật, tắt, phụ thuộc, cài và gỡ (`docs/module-manager.md`).

## 2. Khoảng cách với core hiện tại

Những thứ mô hình này cần mà core chưa có:

| Cần | Hiện trạng | Việc phải làm |
|---|---|---|
| REST API công khai cho catalog, stock, orders | Chỉ có trang HTML và `GET /products.json` | Thiết kế API có phiên bản (`/api/v1/`), phân trang, lọc |
| Xác thực cho extension | Chỉ có session người dùng và token nội bộ của plugin | Token API theo extension, có quyền (scope) và thu hồi được |
| Webhook đi ra | Chỉ có event nội bộ (plugin → core) | Đăng ký webhook, ký HMAC, thử lại có backoff, nhật ký giao |
| Chống trùng cho ghi qua API | Chỉ có cho event | Header `Idempotency-Key` cho mọi POST/PUT |
| Đồng bộ ngoại tuyến (POS offline) | Chưa có | Dựa trên `updated_at` và cursor; xung đột theo quy tắc rõ ràng |
| Nhiều điểm bán (location) | Chỉ có một kho | Bảng `locations`; tồn kho theo location |

## 3. Các nhóm

### Nhóm 1 — POS, CRM, Desktop Manager

- **POS:** quét mã vạch, thanh toán tiền mặt / QR / thẻ, in hoá đơn (ESC/POS nhiệt), hoàn tiền, hàng đợi ngoại tuyến và đồng bộ lại, ca làm việc và chốt cuối ngày, nhiều điểm bán. Mô hình dùng chung: POS đọc catalog, trừ stock và tạo orders qua cùng API mà kênh online dùng.
- **CRM:** lịch sử mua hàng, nhãn và nhóm khách, tích điểm (loyalty), ghi chú, phân khúc, chiến dịch, nhắm mã giảm giá, số dư tín dụng cửa hàng. Đọc orders qua API và nhận webhook `order.created`.
- **Desktop Manager:** ứng dụng quản lý (Dashboard, Products, Orders, Customers, Inventory, Reports, POS) dùng cùng API. Không có kết nối riêng tới database.

### Nhóm 2 — Warehouse

Điều chỉnh tồn kho, kiểm kê, chuyển kho, nhà cung cấp, đơn đặt hàng (PO), phiếu nhập hàng, in mã vạch và nhãn, nhiều kho. Nhiều kho dùng chung bảng `locations` với POS.

### Nhóm 3 — Vertical

- **Restaurant:** bàn, khu vực, gọi món qua QR, màn hình bếp, phiếu bếp, tại bàn, mang đi, giao hàng, tách hoá đơn.
- **Khác:** Booking, Subscription, Membership, Marketplace, B2B, và các connector: Accounting, Shipping, Payment, Analytics.

Mỗi mục là một extension riêng, có vòng đời riêng. Không mục nào được sửa core để chạy.

## 4. Thứ tự đề xuất

1. **Nền tảng core (bắt buộc trước mọi extension):** API v1 cho catalog, stock, orders; token API có scope; webhook có ký và thử lại; `Idempotency-Key`; `locations`. Kiểm bằng godog: extension giả lập gọi API, nhận webhook, và việc tắt nó không ảnh hưởng checkout.
2. **Extension mẫu đầu tiên: POS đơn kho.** Chứng minh mô hình dùng chung. Đo: đơn tại quầy và đơn online cùng trừ một tồn kho.
3. **CRM** (chỉ đọc orders và nhận webhook; ít rủi ro nhất sau POS).
4. **Warehouse** (cần `locations` và phiếu kho).
5. **Restaurant** và các vertical còn lại, theo nhu cầu thực tế.

## 5. Quy tắc kiểm thử

- Mỗi extension có kịch bản godog riêng cho API của nó.
- Có kịch bản **hỏng có kiểm soát** bắt buộc: extension crash, treo, trả 500, hoặc gửi webhook trùng. Shop phải vẫn nhận đơn và trả 200 cho khách.
- Fuzzing cho parser của webhook và API (theo `docs/fuzzing.md`), chạy cuối milestone.

## 6. Quyết định đã chốt

1. **Tiền tệ và thuế:** hỗ trợ nhiều tiền tệ. Thuế cấu hình theo từng quốc gia (tỷ lệ, cách tính giá đã gồm thuế hay chưa).
2. **Repo:** POS và CRM nằm trong repo chính, làm trên nhánh `feature/...`.
3. **Phạm vi:** 1.1 làm nhóm 1 (POS, CRM, Desktop Manager). 1.2 làm nhóm 2 (Warehouse).
4. **Phát hành:** extension đóng gói cùng trong file zip, cài qua Module Manager (theo cơ chế cài zip đã có).

Hệ quả: tiền tệ và thuế phải có trong thiết kế API v1 (mục 2), vì mọi giá và đơn hàng đều mang tiền tệ và thuế.

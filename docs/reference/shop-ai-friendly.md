# Ưu điểm của shop VaniCMS khi làm việc với AI

Tài liệu này ghi các điểm giúp shop dễ đọc và dễ trích dẫn đối với AI (ChatGPT, Claude, Perplexity và các bot tìm kiếm). Chi tiết kỹ thuật theo mục 6b của `docs/plan.md`. Mỗi điểm ghi kèm nơi kiểm tra trong code.

## 1. Có cổng đọc dành riêng cho máy

| Đầu ra | Cho ai | Nội dung | Nơi trong code |
|---|---|---|---|
| `/llms.txt` | AI đọc nhanh cả site | Tên, mô tả, danh sách trang và sản phẩm, mỗi mục là link tới bản `.md` | `core/features/seo/seo.go` |
| `/feed.json` | Máy đọc feed (JSON Feed) | Danh sách sản phẩm đang bán | `plugins/shop/catalog/feeds.go` |
| `/products.json` | Ứng dụng, bot mua sắm | Tên, giá, tồn kho, ảnh, link của từng sản phẩm | `plugins/shop/catalog/feeds.go` |
| `*.md` | AI trích dẫn một trang | Cùng nội dung trang, chỉ có chữ, không có menu và quảng cáo | `sdk.Page.Markdown`, `core/features/pages` |

Điểm mạnh: AI không cần dựng lại cấu trúc từ HTML. Mỗi sản phẩm có sẵn giá và tồn kho dưới dạng số.

## 2. Dữ liệu có cấu trúc khớp với nội dung hiển thị

- **Trang sản phẩm** có JSON-LD `Product` và `Offer`: tên, mô tả, giá, tiền tệ, trạng thái còn hàng. Giá trong JSON-LD được lấy từ cùng nguồn với giá hiển thị.
- **Mọi trang** có `WebSite` và `Organization` (tên site, logo, địa chỉ gốc).
- **Breadcrumb** được sinh tự động từ đường dẫn.

Điểm mạnh: khi AI trả lời "sản phẩm X giá bao nhiêu, còn hàng không", thông tin đọc từ dữ liệu có cấu trúc chứ không phải đoán từ văn bản.

## 3. Nội dung đọc được không cần JavaScript

- HTML được render phía máy chủ; tiêu đề, giá, mô tả có trong trang ngay từ lần tải đầu.
- Mỗi trang có đúng một `<h1>`, heading đúng thứ bậc, `<link rel="canonical">` và thẻ mô tả.
- Trang giỏ hàng, thanh toán và đơn hàng có `noindex`, nên bot không lập chỉ mục dữ liệu cá nhân.

## 4. Chủ shop kiểm soát được việc bot truy cập

- Công tắc trong cài đặt giao diện chặn các bot AI qua `robots.txt`; mặc định cho phép.
- `robots.txt` và `sitemap.xml` được sinh tự động từ cấu hình và danh sách sản phẩm (cách cập nhật khi đăng hoặc gỡ sản phẩm cần kiểm tra thêm, xem mục 6).
- Sản phẩm ở trạng thái nháp không xuất hiện trong bất kỳ đầu ra nào ở trên (sản phẩm chỉ đi vào các đầu ra khi `status = published`).

## 5. Nhất quán giữa các đầu ra

Các đầu ra (`llms.txt`, `feed.json`, `products.json`, sitemap, trang HTML) đều đọc từ cùng một danh sách sản phẩm đã đăng. Khi chủ shop đổi giá hay gỡ sản phẩm, mọi đầu ra thay đổi cùng lúc, không có bản sao cũ nằm rải rác.

## 6. Giới hạn hiện tại

- Chưa kiểm tra đầy đủ các mục sau: `robots.txt` có mục riêng cho từng bot AI, `sitemap.xml` có `lastmod` cho từng trang, và JSON-LD khớp hoàn toàn với nội dung hiển thị trên mọi trang.
- Mục 6b của plan cũng nêu Lighthouse SEO mục tiêu 100 và Performance mobile ≥ 90; hai chỉ số này chưa được đo.
- Chưa có chỉ số đo lượt bot đã đọc các đầu ra trên.

## 7. Cách kiểm tra

```bash
curl -s http://127.0.0.1:8080/llms.txt
curl -s http://127.0.0.1:8080/products.json
curl -s http://127.0.0.1:8080/shop/ao-thun.md
curl -s http://127.0.0.1:8080/robots.txt
```

Thay địa chỉ và slug sản phẩm cho đúng với shop của bạn.

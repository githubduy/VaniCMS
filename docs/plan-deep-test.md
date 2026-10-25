# Kế hoạch kiểm thử sâu — VaniCMS

Tài liệu này là phần chi tiết của **M6 — Phát hành v1.0** (milestone cuối, mục 9 của `plan.md`). Nó gom các công cụ kiểm thử và quét chưa có trong dự án. Tất cả **chưa làm**, trừ khi có ghi khác.

Công cụ nào cần mạng, Docker, Chrome hoặc CI trên GitHub thì để đến M6. Repo GitHub chưa được tạo (`plan.md` mục 14).

## 1. Hiện trạng

Đã chạy cục bộ, kết quả sạch (ngày 2026-10-25):

- gofmt, `go vet` (core, sdk, plugins/shop), `go build`.
- staticcheck 2025.1.1 cho core, sdk, plugins/shop.
- godog: 198 kịch bản, 1606 bước, tất cả pass.
- Coverage do godog đo (`-coverpkg=github.com/vanicms/vanicms/core/...`): 79.6% trong tiến trình chính (sau gỡ cài đặt plugin và khoá sự kiện). Số giảm nhẹ so với 80.2% vì mã tải ảnh từ URL, cắt xoay và WebP thêm nhánh lỗi chưa có kịch bản. Plugin shop chạy tiến trình riêng nên không được tính.
- Lighthouse 12 và Chrome 156 portable, đặt trong `tools/` (không đưa lên git). Đo mobile ngày 2026-10-25 trên trang chủ và `/shop`: hiệu năng 100, trợ năng 95, thực hành tốt 96, SEO 100. Còn hai lỗi nhỏ, chưa sửa: `/favicon.ico` trả 404 (lỗi console) và hai liên kết bộ lọc shop nhỏ hơn 24px (vùng chạm).
- Unit test: imagex, sqlitex, auth, shop/catalog pass. Nhiều gói khác không có test.

Có trong `.github/workflows/ci.yml` nhưng chưa chạy lần nào: gofmt, vet, staticcheck, go test.

Việc nhỏ: `build.sh` bỏ qua staticcheck vì công cụ nằm trong `GOPATH\bin`, không có trong PATH.

## 2. Công cụ

| # | Công cụ | Làm gì | Điều kiện | Ưu tiên |
|---|---|---|---|---|
| 1 | govulncheck | Quét lỗ hổng đã biết trong dependency và thư viện chuẩn Go | Cần mạng để tải cơ sở dữ liệu lỗ hổng; chạy trước khi phát hành | Cao |
| 2 | gitleaks | Quét bí mật trong git: mật khẩu SMTP, khoá bí mật | Chạy trước lần đẩy đầu tiên lên GitHub | Cao |
| 3 | gosec | Rà lỗi bảo mật Go: timeout HTTP server, quyền file, lỗi bị bỏ qua | Cài bằng `go install`, cần mạng | Trung bình |
| 4 | Fuzzing (`go test -fuzz`) | Đầu vào từ người dùng: 7 target trong `*_fuzz_test.go` | Chạy độc lập, không qua godog; chỉ cuối milestone và sau thay đổi lớn. Xem `docs/fuzzing.md` và `scripts/fuzz.ps1` | Trung bình |
| 5 | `go test -race` | Phát hiện đua dữ liệu | Chạy trên CI Linux; máy phát triển thiếu gcc | Trung bình |
| 6 | playwright-go | Bước `@ui`: trình biên tập và trang công khai ở 375px và 1366px, không cuộn ngang; chạy cả khi tắt JavaScript | Trình duyệt headless tải qua Playwright; cần mạng lần đầu | Cao |
| 7 | axe-core | Kiểm tra trợ năng: nhãn form, độ tương phản; nạp file JS của axe-core vào trang rồi chạy qua playwright-go | Cần tải file axe-core | Cao |
| 8 | Lighthouse CI | Điểm mobile ≥ 90 trên trang chủ và trang sản phẩm, kèm SEO và hiệu năng | Cần Chrome; có thể dùng Chromium của Playwright | Trung bình |
| 9 | OWASP ZAP (baseline) | Quét động trên bản chạy local: header bảo mật, cookie, phản chiếu XSS | Cần Docker hoặc tải ZAP; chỉ quét bản local | Trung bình |
| 10 | Định dạng junit và cucumber JSON của godog | CI đọc được kết quả Gherkin | Đổi cấu hình godog | Thấp |

Ghi chú:
- Bước giao diện dùng playwright-go chạy qua godog với tag `@ui` (`plan.md` mục 9b). Không dùng playwright-bdd (Node) vì mục 9b đã có cách này.
- Tiêu chí nghiệm thu nằm ở `plan.md` mục 10: Lighthouse mobile ≥ 90, đặt hàng được khi tắt JavaScript.

## 3. Thứ tự chạy đề xuất

1. **Trước lần đẩy GitHub đầu tiên:** gitleaks (2), govulncheck (1).
2. **Mỗi PR trên CI:** staticcheck (đã có), `go test -race` trên Linux (5), `godog @ui` (6) khi có. Fuzzing (4) không chạy theo PR: `go test ./...` chỉ chạy seed của các target. Chạy đầy đủ độc lập khi kết thúc milestone hoặc sau thay đổi lớn, theo `docs/fuzzing.md`.
3. **Trước phát hành (M6):** gosec (3), axe-core (7), Lighthouse CI (8), OWASP ZAP baseline (9), và thử với 5 người thật (`plan.md` mục 9).

## 4. Khoảng trống

Lần đo đầu (76.8%) cho thấy các đường đi sau chưa có kịch bản nào. Đã bổ sung cùng ngày:

- Trang biên tập: danh sách trang, mở trang sửa, lưu trang đã có (đổi tiêu đề, giữ địa chỉ, đưa về nháp), lên/xuống/xoá khối, trang không tồn tại (404).
- Người dùng: danh sách, đổi vai trò (thành công, tự đổi bị từ chối, vai trò không hợp lệ), đăng xuất.

Sau khi bổ sung, các hàm này đều được gọi trong test. `pages.edit`, `pages.move` và `auth.logout` đạt 100%; `blocks.FromStored` đạt 90%.

Còn lại:
- Nhánh lỗi cơ sở dữ liệu và lỗi ghi (ví dụ `pages.save`, `auth.users.render`). Cần giả lập lỗi DB, không làm được bằng kịch bản HTTP thường.
- Đã sửa: kiểm tra admin cuối cùng nay nằm trong cùng câu lệnh ghi (trước đó kiểm tra rồi mới ghi, nên hai admin hạ quyền hoặc khoá nhau cùng lúc có thể để hệ thống không còn admin). Kịch bản `@concurrency` trong `users.feature` cho hai admin hạ quyền nhau 200 vòng, mỗi vòng gửi hai yêu cầu cùng lúc. Trên code cũ, kịch bản bắt được lỗi ở 2 trên 3 lần chạy. Trên code mới, mọi lần chạy đều pass.

Cập nhật tài liệu này khi một công cụ được cài hoặc chạy.

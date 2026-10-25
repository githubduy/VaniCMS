# Kế hoạch đã huỷ

Tài liệu này ghi các kế hoạch đã bỏ, và lý do. Kế hoạch còn hiệu lực nằm trong `plan.md`.

## 1. vani-img — process xử lý ảnh riêng (đã huỷ)

**Đã định:** binary phụ `vani-img` dựng trên libvips, nhanh hơn và ghi được AVIF. Core sẽ dùng nó nếu có file cạnh binary, và quay về bộ xử lý pure Go nếu không có hoặc lỗi.

**Lý do đã có:** đặc tả mục 8 chỉ yêu cầu làm `vani-img` nếu pure Go không đạt "ảnh 8 MB xử lý dưới 3 giây" trên máy tầm trung.

**Quyết định:** huỷ, theo yêu cầu của chủ dự án. Không còn `vani-img` trong kế hoạch.

**Hệ quả:**
- Mọi xử lý ảnh chạy bằng Go thuần (`core/shared/imagex`): JPEG cho mọi trình duyệt và WebP bằng `github.com/gen2brain/webp`.
- Chưa đo thời gian xử lý ảnh 8 MB trên máy này, vì lần đo bị chặn. Nếu sau này thấy upload chậm, mở lại mục này và đo bằng cách tải ảnh lên và đọc trường `ms` trong phản hồi API.

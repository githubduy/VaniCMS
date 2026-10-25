# Fuzzing

Fuzzing là chạy một hàm với hàng triệu đầu vào tự sinh, để tìm đầu vào làm hàm panic, treo hoặc vi phạm một thuộc tính. Go có sẵn cơ chế này (`go test -fuzz`).

## 1. Quy tắc

- **Fuzzing chạy độc lập, không qua godog.** Godog chỉ chạy các kịch bản Gherkin. Các target fuzz là hàm `FuzzXxx(f *testing.F)` nằm cạnh package của nó (`*_fuzz_test.go`).
- **Lúc nào chạy:** chỉ ở cuối mỗi milestone và sau những thay đổi lớn (đổi parser, đổi định dạng dữ liệu, thêm nhập liệu mới). Không chạy trong từng PR.
- **`go test ./...` vẫn chạy các target**, nhưng chỉ với các seed trong code. Lệnh này nhanh và tất định, nên CI an toàn.
- **Đầu vào gây lỗi** được Go ghi vào `testdata/fuzz/<tên target>/`. Phải commit file đó: nó trở thành test hồi quy cho mọi lần `go test` sau này.
- Sửa lỗi xong thì chạy lại đúng target đó, rồi chạy lại seed (`go test -run=FuzzXxx`) để chắc chắn.

## 2. Các target

| Package | Target | Kiểm tra |
|---|---|---|
| `sdk` | `FuzzSlugify` | Đường dẫn chỉ gồm a-z, 0-9 và dấu gạch đơn, không có gạch ở hai đầu |
| `core/shared/imagex` | `FuzzProcess` | Ảnh không đọc được bị từ chối; ảnh đọc được cho đủ biến thể, không rỗng, trong giới hạn kích thước |
| `core/features/blocks` | `FuzzFilterHTML` | HTML đã lọc không còn `<script`, liên kết `javascript:` hoặc thuộc tính sự kiện |
| `core/features/blocks` | `FuzzBlocks` | Mọi cách đọc khối (HTML, Markdown, văn bản, mô tả) không panic |
| `core/features/blocks` | `FuzzForm` | Form gửi lên luôn thành khối được, không panic |
| `core/features/media` | `FuzzCleanName` | Tên file không có dấu phân cách, ký tự điều khiển; không quá dài |
| `core/features/plugins` | `FuzzZipLayout` | Zip plugin không panic; id được chấp nhận luôn là tên thư mục hợp lệ |

## 3. Cách chạy

Chạy toàn bộ target, mỗi target một khoảng thời gian (mặc định 60 giây):

```powershell
powershell -ExecutionPolicy Bypass -File scripts\fuzz.ps1 -Seconds 300
```

Chạy một target:

```powershell
go -C core test -run=^$ -fuzz=^FuzzCleanName$ -fuzztime=120s ./features/media
```

Chỉ chạy seed (như CI):

```powershell
go -C core test -count=1 -run Fuzz ./features/media
```

## 4. Khi có lỗi

1. Đọc dòng `Failing input written to testdata\fuzz\...` trong kết quả.
2. Sửa code. Chạy lại seed để thấy đầu vào đó đã pass.
3. Commit cả code và file trong `testdata/fuzz/`.
4. Ghi lỗi vào `docs/plan-deep-test.md`, mục hiện trạng, kèm ngày và nguyên nhân.

## 5. Lịch sử

- **2026-10-25:** chạy mỗi target 45–60 giây. Một lỗi thật: `cleanName("/")` trả về `\` trên Windows vì dùng `filepath.Base`. Đã sửa bằng `path.Base`, đầu vào được lưu làm seed hồi quy trong `core/features/media/testdata/fuzz/FuzzCleanName/`. Sáu target còn lại pass.

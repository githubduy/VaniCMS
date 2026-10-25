# Trang quản trị Module Manager (plugin)

Trạng thái: **đã chốt và đã làm** (`/admin/plugins`). Tài liệu này mô tả hành vi đang có và các quyết định đã chốt.

## 1. Mục đích

Chủ site xem plugin nào đang làm gì, vì sao không chạy, và plugin nào đang lắng nghe hook nào. Từ trang này có thể bật hoặc tắt từng plugin, cài plugin từ file zip, và khởi động lại VaniCMS. Trang không gỡ plugin và không hiện log của plugin.

## 2. Người dùng và quyền

- Trang: `GET /admin/plugins`. Lưu công tắc: `POST /admin/plugins/{id}/enabled`. Cài từ zip: `POST /admin/plugins/install`. Khởi động lại: `GET /admin/plugins/restart` (câu hỏi xác nhận) rồi `POST /admin/plugins/restart`.
- Quyền: `manage_plugins` (`sdk/caps.go`, chặn ở `core/features/auth/guard.go`). Mặc định chỉ quản trị viên có.
- Liên kết "Plugin" trong trang Quản trị chỉ hiện khi có quyền.

## 3. Mỗi dòng plugin

| Thành phần | Nguồn | Hiện thị |
|---|---|---|
| Tên | manifest (`Name`), lưu trong bảng `plugins` | tên đậm; khi chưa chạy lần nào thì là mã thư mục |
| Mã plugin | tên thư mục | mã trong `<code>` |
| Phiên bản | manifest, lưu khi chạy hoặc cài | trước trạng thái |
| Trạng thái | bảng dưới | chữ trạng thái |
| Lỗi | lý do ngắn | "Lỗi: …" màu lỗi |
| Cần | plugin cần mà hiện không phục vụ | "Cần: `hooktest`" |
| Lắng nghe | hook trong manifest khi đang chạy | "Lắng nghe: `page.title`" |
| Nút | công tắc | Bật hoặc Tắt |

**Trạng thái** (trạng thái được tính lại mỗi lần tải trang, `switch.go`):

| Trạng thái | Điều kiện | Chữ hiện thị |
|---|---|---|
| Đang chạy | đang phục vụ, mọi plugin nó cần cũng đang phục vụ | Đang chạy |
| Đang chờ | bật, nhưng có plugin nó cần không phục vụ | Đang chờ |
| Đang khởi động lại | đã chạy, tiến trình vừa sập, đang được khởi động lại | Đang khởi động lại |
| Lỗi, đã dừng | không khởi động được, hoặc sập 5 lần liên tiếp | Lỗi, đã dừng |
| Sẽ chạy sau khi khởi động lại | bật, nhưng lần khởi động này không chạy (cài mới hoặc vừa bật) | Sẽ chạy sau khi khởi động lại |
| Sẽ dừng sau khi khởi động lại | đang chạy, vừa tắt | Sẽ dừng sau khi khởi động lại |
| Đã tắt | tắt, không chạy | Đã tắt |

## 4. Quy tắc đã chốt

**Phụ thuộc theo thời gian thực.** Plugin khai `p.Requires("id")`. Nếu plugin cần sập lúc đang chạy, plugin phụ thuộc ngừng phục vụ ngay: route trả 503, hook không được gọi, trạng thái hiện "Đang chờ". Khi plugin cần chạy lại, mọi thứ trở lại.

**Lỗi khi khởi động không làm sập site.** Plugin không khởi động được (bắt tay lỗi, sai protocol, lỗi migration) được ghi lại với lý do, và site vẫn chạy.

**Sập liên tục.** Plugin sập liên tiếp `MaxFails` (5) lần thì bị dừng và hiện lý do. Số lần sập chỉ được đặt lại khi plugin đã chạy ổn định ít nhất 10 giây.

**Cài từ zip.** File zip chỉ được có một thư mục `<id>/` và các file trực tiếp bên trong; thư mục phải có `vani-<id>` hoặc `vani-<id>.exe`. Id chỉ gồm chữ thường, số và dấu gạch ngang (tối đa 40 ký tự). Dung lượng giải nén tối đa 100 MB, tối đa 50 file. Chương trình được chạy với `--manifest` (tối đa 5 giây); id và protocol phải khớp, nếu không thì từ chối và không ghi gì. Thư mục đã có cùng tên thì từ chối (chưa có gỡ cài đặt). Plugin cài xong được bật và chạy sau khi khởi động lại.

**Gỡ cài đặt.** Chỉ gỡ được plugin đã tắt và không còn chạy: tắt, khởi động lại VaniCMS, rồi mới gỡ. Thư mục plugin bị xoá và dòng trong bảng `plugins` bị xoá; dữ liệu của plugin trong cơ sở dữ liệu được giữ lại.

**Nhật ký.** Mỗi plugin có khung "Nhật ký (dòng cuối)" hiện 20 dòng cuối từ đầu ra chuẩn và lỗi chuẩn của nó, kể cả khi plugin không khởi động được.

**Khởi động lại.** Nút "Khởi động lại VaniCMS" có câu hỏi xác nhận. Khi xác nhận, trang chờ được gửi trước, rồi chương trình: tắt site và plugin, mở một bản mới với cùng tham số (không mở trình duyệt), và thoát. Bản mới chờ tối đa 20 giây để lấy lại đúng cổng cũ. Trang chờ hỏi `/healthz` cho tới khi site ngừng rồi hoạt động lại, sau đó mở danh sách plugin; quá 60 giây thì báo chưa hoạt động lại. Trên Windows, bản mới không gắn console của bản cũ nên đóng cửa sổ cũ không làm dừng nó.

**Lưu ý nếu cổng bị chiếm.** Nếu cổng cũ đã bị ứng dụng khác chiếm trong lúc khởi động lại, bản mới không tự chuyển cổng; trang chờ không tìm được site và báo lỗi sau 60 giây. Chủ site mở lại VaniCMS từ cửa sổ hoặc dòng lệnh.

**Thông báo.** Sau khi bật, tắt, cài đặt hoặc từ chối cài, trang báo ngay. Nếu có thay đổi đang chờ khởi động lại, trang hiện dòng "Có thay đổi plugin đang chờ khởi động lại." (chỉ khi có quyền khởi động lại).

## 5. Ngoài phạm vi

- Cập nhật plugin: cài bản mới đè lên bản cũ chưa được hỗ trợ; phải gỡ cài đặt bản cũ trước.
- Log đầy đủ: trang chỉ hiện 20 dòng cuối của mỗi plugin; bộ nhớ giữ tối đa 50 dòng.
- Bật hoặc tắt từng hook.
- Chạy lại plugin mà không khởi động lại VaniCMS.

## 6. Bảo mật

Cài plugin nghĩa là chạy một chương trình do chủ site tải lên. Chỉ quản trị viên có quyền `manage_plugins` làm được. Core không kiểm chứng chữ ký chương trình; chủ site chỉ nên cài plugin từ nguồn tin cậy.

## 7. Kiểm thử

`core/tests/features/module_manager.feature` (6 kịch bản) và `plugin_dependencies.feature` (5 kịch bản):

- Plugin không khởi động được hiện lỗi và site vẫn chạy.
- Plugin sập 5 lần: trạng thái "Lỗi, đã dừng", plugin phụ thuộc "Đang chờ" và route trả 503.
- Hỏi xác nhận rồi khởi động lại: có yêu cầu khởi động lại được nhận.
- Tắt plugin đang chạy: "Sẽ dừng sau khi khởi động lại".
- Cài từ zip, rồi chạy sau khi khởi động lại; zip sai bố cục và plugin đã có bị từ chối.

Đã thử khởi động lại thật với binary đã build: tiến trình cũ thoát, tiến trình mới trả `/healthz` 200 trên cùng cổng, và trang plugin vẫn hiển thị sau khi khởi động lại.

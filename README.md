# GConnect v2.3.1 Dual Edition

GConnect là công cụ ADB dành cho màn hình Android trên xe Geely. Bản v2 sử dụng backend Go để có thể build thành `GConnect.exe` độc lập, không cần cài Node.js.

## Tính năng hiện có

- USB ADB và ADB Wi‑Fi.
- Wireless Pairing Android 11+.
- Chọn thiết bị ADB đang thao tác.
- Thông tin thiết bị: model, Android, CPU/platform, RAM, bộ nhớ, độ phân giải, DPI.
- Quản lý ứng dụng: mở, dừng, clear data, enable/disable, gỡ và trích xuất APK.
- Cài APK/XAPK/APKS; XAPK nhiều split dùng `adb install-multiple`.
- File Manager cho `/sdcard`: upload, download, tạo thư mục, xóa.
- ADB Terminal.
- Logcat.
- Điều khiển màn hình mượt bằng **scrcpy v4.1** (cửa sổ native), kèm screenshot/tap/swipe/keyevent dự phòng qua ADB.
- Công cụ reboot/restart ADB/volume/home/back/recent.
- Kho ứng dụng tải bằng URL nhưng người dùng thường không nhìn thấy link.
- Chế độ Admin để thêm/sửa/xóa ứng dụng và link tải.
- QR ủng hộ MBBank ở đầu giao diện.

## Chạy bản Windows

Giải nén bản phát hành và chạy:

- GConnect sẽ giữ **một cửa sổ console chính** để báo app/server đang chạy.
- Các lệnh ADB, CMD phụ và tiến trình thao tác nền vẫn chạy ẩn, không nháy cửa sổ.
- Đóng cửa sổ console chính sẽ kết thúc GConnect.
- Hoặc bấm **Thoát GConnect** ở cuối thanh bên của giao diện web để dừng GConnect, scrcpy và ADB server.

```text
GConnect.exe
```

Giao diện tự mở tại:

```text
http://127.0.0.1:8341
```

Các thành phần sau phải nằm trong cùng thư mục phát hành với `GConnect.exe`:

```text
adb.exe
AdbWinApi.dll
AdbWinUsbApi.dll
public/
config/
apks/
uploads/
scrcpy/
  ├── scrcpy.exe
  ├── scrcpy-server
  └── các DLL đi kèm
```

## Điều khiển màn hình bằng scrcpy

Vào mục **Màn hình** rồi chọn **Mở điều khiển scrcpy** hoặc **Mở toàn màn hình**. GConnect tự chọn thiết bị ADB đang active và mở scrcpy với serial tương ứng.

Mặc định khuyến nghị:

```text
30 FPS
1920 px
Audio: tắt
```

Nếu Wi‑Fi và đầu xe ổn định có thể tăng 45/60 FPS.

## Admin

Mật khẩu mặc định:

```text
admin123
```

Nên đổi ngay trong:

```text
config/settings.json
```

Kho app URL nằm tại:

```text
config/apps.json
```

Link tải không hiển thị trong chế độ người dùng bình thường; chỉ Admin mới xem/sửa được.

## Build từ source

Yêu cầu Go 1.23+.

Kiểm tra:

```bash
go test ./...
go vet ./...
```

Build Windows 64-bit:

```bash
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o GConnect.exe .
```

## Phiên bản cũ

Backend Node.js gốc được giữ trong `legacy/` và branch `stable-original` để có thể quay lại khi cần.

Đọc `AGENTS.md` trước khi thực hiện thay đổi lớn.


## v2.2.5 Stable rebuild

Bản này dùng nguyên frontend của release-v2.2-console (bản đã hoạt động ổn định).
Chỉ bổ sung backend:
- tự khởi động ADB khi mở GConnect;
- tắt ADB khi bấm Thoát GConnect;
- tắt ADB khi đóng cửa sổ console/Ctrl+C.


## v2.2.6 - File Manager / Refresh

- Thêm nút **Làm mới** trong File Manager.
- Sau khi Upload, GConnect tự tải lại đúng thư mục hiện tại và reset ô chọn file.
- GET API sử dụng `cache: no-store` và timestamp để tránh trình duyệt hiển thị dữ liệu cũ.
- Backend thêm `Cache-Control: no-store` cho API và HTML.
- Đã rà các nút làm mới hiện có: Quét thiết bị, Ứng dụng, File Manager và Kho ứng dụng.


## v2.2.7 - Sửa File Manager exit status 2

- Bỏ lệnh cưỡng bức `exit 2` khi thư mục đang duyệt không tồn tại.
- Nếu `/sdcard/Download` không có, tự fallback sang `/sdcard`, rồi `/storage/emulated/0`.
- Frontend nhận lại đường dẫn thật từ backend để Upload tiếp theo dùng đúng thư mục.


## v2.2.8 - Nhật ký hoạt động sidebar

- Thêm khung **Nhật ký hoạt động** ở khoảng trống dưới menu bên trái.
- Hiển thị thời gian, trạng thái cài APK, tên file/app và lỗi ADB đầy đủ.
- Ghi log cho cài APK thủ công, cài từ Kho ứng dụng, thao tác ứng dụng và upload File Manager.
- Màu vàng: đang xử lý; xanh: thành công; đỏ: lỗi.
- Có nút Xóa log; giữ tối đa 150 dòng và lưu localStorage để refresh trang không mất ngay.


## v2.2.9 - Log tiến trình cài APK

Khi cài APK thủ công, sidebar hiển thị:
- tên file và dung lượng;
- tiến độ upload 25% / 50% / 75% / 100%;
- thời gian gửi file;
- trạng thái chuyển sang `adb install -r`;
- kết quả ADB `Success` hoặc lỗi `INSTALL_FAILED_...`;
- thời gian xử lý/cài và tổng thời gian.

Cài từ Kho ứng dụng cũng ghi thời gian và kết quả ADB.


## v2.3.0 - Hai bản User / Publisher

### GConnect User
- Dành cho khách.
- Không hiển thị Chế độ Admin.
- Backend không đăng ký API `/api/admin/*`.
- Không cần `config/settings.json`.
- Kho ứng dụng vẫn đọc trực tiếp từ `config/apps.json`.

### GConnect Publisher
- Dành riêng cho chủ phát hành.
- Có Chế độ Admin để thêm/sửa/xóa ứng dụng.
- Có nút **Xuất apps.json**.
- Dùng `config/settings.json` để lưu mật khẩu Admin.

### Cập nhật Kho ứng dụng cho khách
1. Mở bản Publisher và thêm/sửa app.
2. Bấm **Xuất apps.json** hoặc lấy file `config/apps.json`.
3. Chép đè vào `config/apps.json` của bản User.
4. Khách bấm **Làm mới** trong Kho ứng dụng hoặc mở lại GConnect.


## v2.3.1 - Tải ứng dụng theo % và cài từ file đã tải

Kho ứng dụng đổi sang luồng:

1. Bấm **Tải về**.
2. GConnect tải file vào `apks/downloads/`.
3. Thẻ ứng dụng hiển thị phần trăm tải theo thời gian thực khi máy chủ cung cấp Content-Length.
4. Tải xong, nút tự đổi thành **Cài đặt**.
5. Cài bằng file đã lưu trong `apks/downloads/`.
6. Nếu ADB trả thành công, GConnect tự xóa file APK/XAPK đã tải.
7. Nếu cài lỗi, file được giữ lại để bấm Cài đặt lần nữa, không phải tải lại.

Cả bản User và Publisher đều dùng cùng cơ chế này.

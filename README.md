# GConnect v2.3.0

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


## Sửa lỗi v2.2.1

- Kiểm tra lại toàn bộ nút Làm mới/Refresh.
- Có trạng thái Đang làm mới và thông báo hoàn tất/lỗi.
- API dùng no-cache/no-store để luôn lấy dữ liệu mới từ thiết bị.
- File Manager, Ứng dụng, Kho ứng dụng, Thiết bị, Logcat và trạng thái scrcpy đều có luồng làm mới rõ ràng.


## Sửa lỗi v2.2.2

- Khi bấm **Thoát GConnect**, GConnect dừng scrcpy và ADB server trước khi kết thúc.
- Khi bấm **X** hoặc **Ctrl+C** ở cửa sổ console chính, GConnect cũng chạy cleanup ADB.
- Sau `adb kill-server`, Windows sẽ dọn thêm những `adb.exe` thuộc chính thư mục GConnect/scrcpy nếu còn sót.
- Không chủ động tắt `adb.exe` của công cụ khác nếu executable nằm ngoài thư mục GConnect.


## Sửa lỗi v2.2.3

- GConnect chủ động chạy `adb start-server` ngay khi mở ứng dụng.
- Console chính hiển thị trạng thái khởi động ADB.
- GitHub Actions có smoke test Windows thật: mở GConnect, kiểm tra API, kiểm tra tiến trình ADB, gọi danh sách thiết bị, thoát GConnect và xác nhận ADB đã dừng.
- ZIP chỉ được upload nếu smoke test này vượt qua.


## Sửa lỗi v2.2.4

- Sửa dấu ngoặc sai trong hàm điều hướng `go(id)` khiến toàn bộ menu bên trái không hoạt động.
- GitHub Actions kiểm tra cú pháp JavaScript trong `public/index.html` bằng `node --check` trước khi build EXE.
- Vẫn giữ smoke test Windows cho GConnect + ADB startup/API/cleanup.


## Cập nhật v2.3.0 — tối ưu cài APK/XAPK cho xe

**Cài đặt APK/XAPK/APKS**

- Nhận dạng gói theo nội dung file, không theo đuôi: file tải về bị đặt tên sai (VD `download.apk` nhưng thực chất là XAPK) vẫn cài đúng.
- Gói split chỉ cài split CPU phù hợp nhất với xe (arm64-v8a / armeabi-v7a…), bỏ split x86/mips thừa. Gói `.apks` của bundletool bỏ qua thư mục `standalones/`.
- Upload ghi thẳng xuống đĩa thay vì giữ cả file trong RAM (trước đây XAPK 1–2 GB có thể chiếm 2 GB RAM).
- Nếu `adb install` / `install-multiple` lỗi do ROM đầu xe, tự thử lại bằng chế độ tương thích (`--no-streaming`, hoặc `pm install-create/write/commit`).
- Báo lỗi cài đặt bằng tiếng Việt kèm cách khắc phục (sai chữ ký, hạ phiên bản, thiếu bộ nhớ, sai CPU, Android quá cũ…).
- Tùy chọn **Cho phép hạ phiên bản** (`-d`) và **Cấp sẵn mọi quyền** (`-g`); mặc định thêm `-t` để cài được bản test.
- Thanh tiến trình upload, kéo thả file, chống bấm cài hai gói cùng lúc.
- Mục **Kho ứng dụng** hiển thị các file trong thư mục `apks/` để cài không cần Internet.
- Lấy đúng tên file từ `Content-Disposition` khi tải từ link.
- Tự dọn thư mục `temp/` khi khởi động.

**Sửa lỗi**

- `adb shell` gửi lệnh sai (`sh -c` bị tách từ), làm File Manager, ADB Terminal (lệnh có tham số), xóa/tạo thư mục và một phần Thông tin thiết bị chạy sai.
- File Manager báo thành công khi adb lỗi; danh sách thiết bị nhận nhầm dòng thông báo của adb là thiết bị.
- `adb connect`/`adb pair` thất bại vẫn báo thành công; thêm hướng dẫn khi xe chưa bấm “Cho phép gỡ lỗi”.
- Thiết bị đã rút vẫn được giữ làm thiết bị đang chọn.
- Mở GConnect lần thứ hai chỉ mở lại trình duyệt, không đụng tới bản đang chạy.

**Bảo mật**

- Chặn trang web khác gọi API của GConnect (kiểm tra Host, Origin, Sec-Fetch-Site). Trước đây một trang web bất kỳ có thể gửi lệnh shell hoặc cài APK lên xe khi GConnect đang mở.
- Các API thay đổi trạng thái chỉ nhận POST; chặn đường dẫn kiểu `/sdcard/../data`; chống zip-slip khi giải nén XAPK; `input text` được quote an toàn.

**Giao diện**

- Không còn phụ thuộc `cdn.tailwindcss.com`: CSS dựng sẵn tại `public/app.css`, dùng được khi máy tính chỉ nối Wi-Fi của xe (không có Internet).
- Thông tin thiết bị lấy trong 1 lần gọi adb thay vì 10 lần (nhanh hơn khi dùng ADB Wi-Fi); bỏ dữ liệu giả ở trang Tổng quan.

Khi sửa class Tailwind trong `public/index.html`, tạo lại CSS:

```bash
npx tailwindcss@3.4.17 -i tailwind.in.css -o public/app.css --content public/index.html --minify
```

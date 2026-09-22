# GConnect v2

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
- Screenshot và điều khiển màn hình qua tap/swipe/keyevent/text.
- Công cụ reboot/restart ADB/volume/home/back/recent.
- Kho ứng dụng tải bằng URL nhưng người dùng thường không nhìn thấy link.
- Chế độ Admin để thêm/sửa/xóa ứng dụng và link tải.
- QR ủng hộ MBBank ở đầu giao diện.

## Chạy bản Windows

Giải nén bản phát hành và chạy:

```text
GConnect.exe
```

Giao diện tự mở tại:

```text
http://127.0.0.1:8341
```

Các file sau phải nằm cạnh `GConnect.exe`:

```text
adb.exe
AdbWinApi.dll
AdbWinUsbApi.dll
public/
config/
apks/
uploads/
```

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
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o GConnect.exe .
```

## Phiên bản cũ

Backend Node.js gốc được giữ trong `legacy/` và branch `stable-original` để có thể quay lại khi cần.

Đọc `AGENTS.md` trước khi thực hiện thay đổi lớn.

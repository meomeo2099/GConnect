# AGENTS.md — Quy tắc phát triển và khôi phục GConnect

Tệp này là quy tắc bắt buộc khi AI agent hoặc lập trình viên chỉnh sửa GConnect.

## 1. Không làm mất phiên bản đang chạy tốt

Trước thay đổi lớn phải tạo commit hoặc branch/tag ổn định. Không ghi đè lịch sử chỉ để sửa nhanh.

Branch hiện dùng:

- `main`: phát triển hiện tại.
- `stable-original`: source Node.js/giao diện gốc ban đầu.

## 2. Cấu trúc v2

- `main.go`: backend GConnect v2 bằng Go.
- `public/index.html`: giao diện chính thức.
- `config/apps.json`: danh sách app/link cho Kho ứng dụng.
- `config/settings.json`: cấu hình cục bộ, gồm mật khẩu Admin mặc định.
- `legacy/`: source Node.js gốc để tham khảo/khôi phục.
- `apks/`: APK/XAPK local, không commit binary.
- `uploads/`: file tạm, không commit.

## 3. Trước khi sửa

```bash
git checkout main
git pull origin main
git status
```

Thay đổi lớn nên tạo branch:

```bash
git checkout -b feature/<ten-tinh-nang>
```

hoặc:

```bash
git checkout -b fix/<ten-loi>
```

## 4. Quy tắc commit

Dùng commit nhỏ và rõ mục đích:

- `feat:` tính năng mới
- `fix:` sửa lỗi
- `ui:` giao diện
- `security:` bảo mật
- `refactor:` tái cấu trúc
- `build:` build/đóng gói
- `docs:` tài liệu
- `backup:` mốc ổn định

Ví dụ:

```text
feat: thêm app manager thật qua adb
ui: tăng qr ủng hộ và ẩn link kho ứng dụng
fix: sửa cài xapk nhiều split
backup: bản ổn định trước khi thêm screen control
```

## 5. Kiểm tra bắt buộc trước khi commit bản chạy thật

```bash
gofmt -w main.go
go test ./...
go vet ./...
```

Nếu sửa JavaScript trong `public/index.html`, phải kiểm tra cú pháp trước khi phát hành.

## 6. Tạo mốc ổn định

Khuyến nghị:

```bash
git tag -a stable-YYYYMMDD-HHMM -m "Mô tả bản ổn định"
git push origin stable-YYYYMMDD-HHMM
```

Bản phát hành dùng:

```text
v2.0.0
v2.0.1
v2.1.0
```

Không xóa tag/branch ổn định nếu chủ repo chưa yêu cầu.

## 7. Khôi phục

Khôi phục một file:

```bash
git restore --source=<commit-hoac-tag> -- public/index.html
```

Hoàn tác commit lỗi:

```bash
git revert <sha-commit-loi>
git push origin main
```

Khôi phục toàn project nhưng vẫn giữ lịch sử:

```bash
git checkout <commit-hoac-tag-tot> -- .
git commit -m "fix: khôi phục về <moc-tot>"
git push origin main
```

Không dùng `git reset --hard` + force-push lên `main` nếu chủ repo chưa yêu cầu rõ ràng.

## 8. Quy tắc bảo mật

- Không commit GitHub PAT, API key, private key hoặc token bí mật.
- Không mở server ra `0.0.0.0`; GConnect phải mặc định chỉ nghe `127.0.0.1`.
- Không cho origin ngoài tùy ý gọi ADB API.
- Giá trị truyền vào lệnh ADB phải được kiểm tra hoặc truyền theo argument riêng.
- File Manager chỉ thao tác vùng `/sdcard`/`/storage/emulated/0`.
- ADB Terminal là chức năng mạnh; chỉ chạy trên localhost.
- Mật khẩu Admin mặc định `admin123` phải được đổi trong bản triển khai cá nhân nếu cần bảo mật hơn.

## 9. Bản phát hành Windows

ZIP phát hành phải tối thiểu có:

```text
GConnect.exe
adb.exe
AdbWinApi.dll
AdbWinUsbApi.dll
public/index.html
config/apps.json
config/settings.json
apks/
uploads/
```

Trước khi gửi ZIP:

1. Kiểm tra ZIP không lỗi.
2. Ghi SHA-256.
3. Xác nhận `GConnect.exe` là PE64 Windows.
4. Xác nhận source cùng version đã commit lên GitHub.

## 10. Khi cập nhật lỗi

Nếu bản mới lỗi:

1. Dừng thêm tính năng.
2. Xác định commit/tag gần nhất hoạt động tốt.
3. So sánh thay đổi.
4. Restore/revert phần lỗi trước.
5. Chỉ rollback toàn bộ nếu cần.
6. Test lại rồi mới tiếp tục.

Mục tiêu: mọi phiên bản GConnect đều có đường quay lại rõ ràng.

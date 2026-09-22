# AGENTS.md — Quy tắc phát triển và khôi phục GConnect

Tệp này quy định quy trình bắt buộc dành cho mọi AI agent hoặc lập trình viên khi chỉnh sửa GConnect.

## 1. Mục tiêu chính

Luôn đảm bảo mọi phiên bản đang hoạt động đều có thể khôi phục lại.

Không được thực hiện một bản cập nhật lớn trực tiếp lên phiên bản ổn định duy nhất mà chưa lưu trạng thái hiện tại vào Git trước.

## 2. Cấu trúc repository

- `server.js` — backend Node.js/Express chạy cục bộ trên cổng `8341`.
- `public/index.html` — giao diện chính thức đang được `GConnect.exe` / backend phục vụ.
- `design/` — các bản giao diện thử nghiệm, chưa mặc định là bản chính thức.
- `apks/` — kho APK cục bộ. Không commit các file APK lên Git.
- `uploads/` — thư mục upload tạm. Không commit nội dung thư mục này.
- `package.json`, `package-lock.json` — thông tin dependency Node.js.

Không commit các mục sau:

- `node_modules/`
- `GConnect.exe`
- `adb.exe`
- các DLL của Android Platform Tools
- file APK/XAPK tạm
- file upload tạm
- file chứa mật khẩu, token hoặc khóa bí mật

## 3. Trước khi sửa bất kỳ thứ gì

1. Kiểm tra branch hiện tại và trạng thái Git.
2. Lấy phiên bản mới nhất của `main`.
3. Xác nhận phiên bản hiện tại đang hoạt động bình thường trước khi sửa.
4. Nếu đang có thay đổi chưa commit, phải tạo một commit an toàn trước.
5. Với thay đổi lớn, nên tạo branch riêng dạng `feature/` hoặc `fix/`.

Lệnh khuyến nghị:

```bash
git checkout main
git pull origin main
git status
```

Khi thêm tính năng mới:

```bash
git checkout -b feature/<ten-ngan-gon>
```

Khi sửa lỗi:

```bash
git checkout -b fix/<ten-ngan-gon>
```

## 4. Quy tắc commit

Mỗi commit chỉ nên chứa một nhóm thay đổi có liên quan.

Không gộp nhiều thay đổi không liên quan vào cùng một commit.

Tiền tố commit nên dùng:

- `feat:` thêm tính năng mới
- `fix:` sửa lỗi
- `ui:` chỉ thay đổi giao diện
- `security:` tăng cường bảo mật
- `refactor:` thay đổi cấu trúc code nhưng không đổi chức năng chính
- `build:` thay đổi cách build/đóng gói
- `docs:` chỉ thay đổi tài liệu
- `chore:` bảo trì hoặc thay đổi nhỏ
- `backup:` tạo mốc an toàn của phiên bản đang hoạt động tốt

Ví dụ:

```text
feat: thêm bộ chọn thiết bị adb wifi
ui: tăng kích thước qr ủng hộ và đơn giản hóa kho ứng dụng
fix: sửa thông báo cài apk thành công
backup: bản ổn định trước khi tích hợp điều khiển màn hình
```

## 5. Phiên bản ổn định đã kiểm tra

Trước khi thực hiện một thay đổi lớn, phải giữ lại trạng thái đang hoạt động tốt.

Tên tag ổn định khuyến nghị:

```text
stable-YYYYMMDD-HHMM
```

Tag phiên bản phát hành:

```text
v1.0.0
v1.1.0
v1.1.1
```

Ví dụ:

```bash
git tag -a stable-20260922-2000 -m "GConnect ổn định trước khi cập nhật App Manager"
git push origin stable-20260922-2000
```

Không xóa tag ổn định trừ khi chủ repository yêu cầu rõ ràng.

Có thể sử dụng thêm một branch ổn định cố định:

```bash
git branch stable-original <commit-tot>
git push origin stable-original
```

Không force-update branch ổn định trừ khi chủ repository yêu cầu.

## 6. Cách xem các phiên bản trước

Xem các commit gần đây:

```bash
git log --oneline --decorate --graph -20
```

Xem các tag ổn định:

```bash
git tag --list "stable-*" --sort=-creatordate
```

Mở một phiên bản cũ để kiểm tra mà không thay đổi `main`:

```bash
git switch --detach <commit-hoac-tag>
```

Quay lại phiên bản đang phát triển:

```bash
git switch main
```

## 7. Các cách khôi phục an toàn

### A. Khôi phục một file từ phiên bản cũ

Nên dùng khi chỉ một file bị lỗi:

```bash
git restore --source=<commit-hoac-tag> -- public/index.html
```

Sau đó kiểm tra, test và commit lại file đã khôi phục.

### B. Hoàn tác một commit bị lỗi

Nên dùng khi xác định được chính xác commit gây lỗi và vẫn muốn giữ nguyên lịch sử:

```bash
git revert <sha-commit-bi-loi>
git push origin main
```

### C. Khôi phục toàn bộ project bằng một commit rollback mới

Dùng khi phiên bản hiện tại bị lỗi nghiêm trọng nhưng vẫn muốn giữ lịch sử Git:

```bash
git checkout <tag-hoac-commit-tot> -- .
git commit -m "fix: khôi phục project về <tag-hoac-commit-tot>"
git push origin main
```

### D. Hard reset

`git reset --hard` và force-push sẽ ghi đè lịch sử Git.

**Không sử dụng trên branch `main`** trừ khi chủ repository yêu cầu rõ ràng việc viết lại lịch sử.

## 8. Trước khi merge hoặc cập nhật main

Ít nhất phải kiểm tra:

- GConnect server khởi động được tại `127.0.0.1:8341`.
- Giao diện trình duyệt mở bình thường.
- Chức năng kiểm tra thiết bị ADB hoạt động.
- Nếu có sửa phần Wi-Fi ADB thì Pair/Connect vẫn hoạt động.
- Nếu có sửa phần cài APK thì luồng cài APK vẫn hoạt động.
- Không có token, mật khẩu, private key, API key, mã kích hoạt hoặc thông tin đăng nhập cá nhân trong source.
- Không stage `node_modules`, file EXE build, upload, APK/XAPK hoặc file tạm.

Các lệnh kiểm tra hữu ích:

```bash
node --check server.js
npm ci
```

## 9. Giao diện chính thức và giao diện thử nghiệm

Không tự động thay `public/index.html` bằng một file trong thư mục `design/`.

Một giao diện demo chỉ được đưa thành giao diện chính thức sau khi chủ project xác nhận.

Khi đưa một bản demo lên bản chính thức:

1. Giữ lại commit/tag/branch ổn định hiện tại trước.
2. Chép giao diện đã được duyệt vào `public/index.html`.
3. Test với backend thật.
4. Commit riêng thay đổi này để dễ rollback.

## 10. Quy tắc bảo mật

- Không commit GitHub PAT, access token, API key, mật khẩu, private key, mã kích hoạt bí mật hoặc file `.env`.
- Ưu tiên biến môi trường hoặc cấu hình cục bộ cho dữ liệu bí mật.
- Phải kiểm tra dữ liệu do người dùng nhập trước khi truyền vào lệnh ADB.
- Với backend mới, ưu tiên `spawn` hoặc `execFile` với mảng đối số thay vì ghép chuỗi command shell.
- Không mở endpoint ADB shell không giới hạn cho mọi website/origin.
- Không đưa thông tin bí mật vào source frontend vì người dùng có thể xem được.

## 11. Thứ tự xử lý khi bản cập nhật bị lỗi

Nếu một bản cập nhật bị lỗi:

1. Dừng việc thêm thay đổi mới.
2. Xác định commit/tag/branch gần nhất đang hoạt động tốt.
3. So sánh phiên bản lỗi với mốc ổn định đó.
4. Nếu có thể, chỉ khôi phục những file bị ảnh hưởng.
5. Nếu cần, khôi phục toàn bộ project bằng một commit rollback mới.
6. Xác nhận bản khôi phục hoạt động bình thường trước khi tiếp tục phát triển.

GConnect phải luôn có khả năng quay lại phiên bản ổn định từ lịch sử Git.

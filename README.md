# GConnect

GConnect là công cụ quản lý ADB chạy cục bộ dành cho các màn hình Android trên xe Geely.

Source hiện tại sử dụng **Node.js + Express** và mở giao diện web cục bộ tại:

```text
http://127.0.0.1:8341
```

Mục tiêu của project là khi đóng gói hoàn chỉnh, người dùng chỉ cần mở:

```text
GConnect.exe
```

GConnect sẽ tự khởi động backend ADB và mở giao diện quản lý trên trình duyệt.

## Cấu trúc source

- `server.js` — backend ADB/Node.js chạy cục bộ.
- `public/index.html` — giao diện chính thức hiện tại lấy từ source gốc.
- `public/index copy.html` — bản sao dự phòng của giao diện gốc.
- `design/index-demo-v4.html` — giao diện demo mới nhất đang được phát triển; chưa tự động thay thế giao diện chính thức.
- `AGENTS.md` — quy tắc bắt buộc về Git, commit, quản lý phiên bản và rollback.
- `apks/` — thư mục chứa APK cục bộ trên máy người dùng.
- `uploads/` — thư mục tạm dùng khi upload/cài file.
- `package.json` — thông tin dependency Node.js.

## Cài dependency

Sau khi clone source về máy:

```bash
npm ci
```

Nếu project chưa có `package-lock.json`, có thể dùng:

```bash
npm install
```

## Chạy source

Chạy:

```bash
node server.js
```

Sau đó mở:

```text
http://127.0.0.1:8341
```

Nếu backend hoạt động đúng, GConnect có thể tự mở trình duyệt.

## Các file ADB

Các file runtime sau không được lưu trực tiếp trong repository source:

```text
adb.exe
AdbWinApi.dll
AdbWinUsbApi.dll
```

Khi tạo bản Windows hoàn chỉnh, các file này nên nằm cạnh:

```text
GConnect.exe
```

Ví dụ:

```text
GConnect/
├── GConnect.exe
├── adb.exe
├── AdbWinApi.dll
├── AdbWinUsbApi.dll
└── apks/
```

## Quản lý phiên bản

Trước khi chỉnh sửa hoặc thêm tính năng lớn, hãy đọc:

[`AGENTS.md`](AGENTS.md)

Nguyên tắc quan trọng nhất:

> Trước mỗi thay đổi lớn phải lưu lại phiên bản đang hoạt động tốt bằng commit, tag hoặc branch ổn định.

Điều này giúp nếu bản cập nhật mới bị lỗi thì có thể quay lại phiên bản trước mà không mất source hoặc lịch sử làm việc.

Repository hiện có branch:

```text
main
stable-original
```

- `main` — branch dùng để tiếp tục phát triển.
- `stable-original` — mốc source ban đầu để khôi phục khi cần.

## Xem lịch sử phiên bản

```bash
git log --oneline --decorate --graph -20
```

## Quay lại một file cũ

Ví dụ khôi phục giao diện:

```bash
git restore --source=stable-original -- public/index.html
```

## Hoàn tác một commit bị lỗi

```bash
git revert <commit-sha>
git push origin main
```

## Lưu ý

Không đưa những dữ liệu sau lên GitHub:

- GitHub token / PAT
- API key
- mật khẩu
- private key
- file `.env`
- mã kích hoạt bí mật
- APK/XAPK dung lượng lớn
- `node_modules/`
- bản build `GConnect.exe`

Repository này là nơi lưu **source và lịch sử phát triển**, để mọi phiên bản GConnect đều có thể kiểm tra và khôi phục khi cần.

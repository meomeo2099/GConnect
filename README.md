# GConnect

GConnect is a local ADB manager for Android-based Geely head units. The current source uses Node.js + Express and serves its web UI locally on `http://127.0.0.1:8341`.

## Source layout

- `server.js` — local ADB/backend server.
- `public/index.html` — current production UI from the original source package.
- `design/index-demo-v4.html` — latest UI prototype created during redesign work; it is not automatically production.
- `AGENTS.md` — mandatory Git/versioning/rollback rules.

## Install dependencies

```bash
npm ci
```

ADB runtime binaries (`adb.exe`, `AdbWinApi.dll`, `AdbWinUsbApi.dll`) are intentionally not stored in this source repository. Keep them beside the packaged `GConnect.exe` when distributing the Windows build.

## Run source

```bash
node server.js
```

Then open `http://127.0.0.1:8341` if it does not open automatically.

## Version recovery

Read [`AGENTS.md`](AGENTS.md) before making updates. The core rule is: commit/tag a known-good state before major changes, so a broken update can be reverted without losing history.

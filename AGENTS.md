# AGENTS.md — GConnect Development & Recovery Rules

This file defines the mandatory workflow for any agent or developer changing GConnect.

## 1. Primary goal

Keep every working version recoverable. Never make a large update directly on top of the only known-good version without first recording the current state in Git.

## 2. Repository structure

- `server.js` — local Node.js/Express backend on port `8341`.
- `public/index.html` — production web UI served by `GConnect.exe` / backend.
- `design/` — UI prototypes that are not yet the production UI.
- `apks/` — local APK library. APK binaries are not committed.
- `uploads/` — temporary uploads. Contents are not committed.
- `package.json`, `package-lock.json` — Node.js dependencies.

Do not commit `node_modules/`, `GConnect.exe`, `adb.exe`, Android platform DLLs, temporary APK/XAPK files, or uploads.

## 3. Before changing anything

1. Check the current branch and status.
2. Pull the latest `main`.
3. Confirm the current version works before modifying it.
4. Create a safety commit if there are uncommitted changes.
5. Create a feature/fix branch for non-trivial work when practical.

Recommended commands:

```bash
git checkout main
git pull origin main
git status
```

For a new feature:

```bash
git checkout -b feature/<short-name>
```

For a fix:

```bash
git checkout -b fix/<short-name>
```

## 4. Commit rules

Commit small, logical changes. Do not mix unrelated changes in one commit.

Use prefixes:

- `feat:` new feature
- `fix:` bug fix
- `ui:` interface-only change
- `security:` security hardening
- `refactor:` internal restructuring
- `build:` packaging/build changes
- `docs:` documentation only
- `chore:` maintenance
- `backup:` explicit known-good safety snapshot

Examples:

```text
feat: add wifi adb device selector
ui: enlarge donation qr and simplify app library cards
fix: correct apk install success message
backup: stable before screen-control integration
```

## 5. Known-good versions

Before a major update, preserve the current good state.

Preferred stable tag naming:

```text
stable-YYYYMMDD-HHMM
```

Release tags:

```text
v1.0.0
v1.1.0
v1.1.1
```

Example:

```bash
git tag -a stable-20260922-2000 -m "Known-good GConnect before App Manager update"
git push origin stable-20260922-2000
```

Never delete a stable tag unless the owner explicitly requests it.

A permanent stable branch may also be used:

```bash
git branch stable-original <good-commit>
git push origin stable-original
```

Do not force-update a stable branch unless the owner explicitly requests it.

## 6. How to view previous versions

Recent commits:

```bash
git log --oneline --decorate --graph -20
```

Stable tags:

```bash
git tag --list "stable-*" --sort=-creatordate
```

Inspect an old version without changing `main`:

```bash
git switch --detach <commit-or-tag>
```

Return to current development:

```bash
git switch main
```

## 7. Safe rollback methods

### A. Restore one file from an older version

Preferred when only one file broke:

```bash
git restore --source=<commit-or-tag> -- public/index.html
```

Then review, test, and commit the restoration.

### B. Revert one bad commit

Preferred when a specific commit caused the problem and history should remain intact:

```bash
git revert <bad-commit-sha>
git push origin main
```

### C. Restore the whole project as a new rollback commit

Use when the current version is broken but history must be preserved:

```bash
git checkout <good-tag-or-commit> -- .
git commit -m "fix: restore project to <good-tag-or-commit>"
git push origin main
```

### D. Hard reset

`git reset --hard` and force-push rewrite history. Do **not** use them on `main` unless the owner explicitly asks for destructive history rewriting.

## 8. Before merging or updating main

At minimum verify:

- GConnect server starts on `127.0.0.1:8341`.
- The browser UI loads.
- ADB device check works.
- Wi-Fi pairing/connect still works if touched.
- APK install flow still works if touched.
- No secret, token, password, private key, activation secret, or personal credential was added to source.
- `node_modules`, build executables, uploads, APK/XAPK binaries and temp files are not staged.

Useful checks:

```bash
node --check server.js
npm ci
```

## 9. Production UI vs prototype UI

Do not automatically replace `public/index.html` with a file from `design/`.

A design prototype becomes production only after the owner explicitly approves it.

When promoting a prototype:

1. Preserve the current known-good commit/tag/branch first.
2. Copy the approved design into `public/index.html`.
3. Test it against the real backend.
4. Commit the promotion separately.

## 10. Security rules

- Never commit access tokens, GitHub PATs, API keys, passwords, private keys, activation secrets, or `.env` files.
- Prefer environment variables or local configuration for secrets.
- Validate all user-controlled values passed to ADB commands.
- Prefer `spawn` / `execFile` argument arrays over string-built shell commands for future backend changes.
- Do not expose an unrestricted ADB shell endpoint to arbitrary browser origins.

## 11. Recovery priority

If an update fails:

1. Stop adding more changes.
2. Identify the last known-good commit/tag/branch.
3. Compare the broken version with that point.
4. Restore only the affected files if possible.
5. If necessary, restore the whole project through a new rollback commit.
6. Confirm the restored version works before continuing development.

The project must always remain recoverable from Git history.

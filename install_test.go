package main

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAllowedSD(t *testing.T) {
	ok := []string{"/sdcard", "/sdcard/", "/sdcard/Download", "/storage/emulated/0/Music", "/sdcard/a/../b"}
	bad := []string{"", "sdcard", "/data", "/sdcard/../data", "/sdcard/../../system", "/storage/emulated/0/../../..", "/sdcardx", "/sdcard/a\nb"}
	for _, p := range ok {
		if !allowedSD(p) {
			t.Errorf("allowedSD(%q) = false, want true", p)
		}
	}
	for _, p := range bad {
		if allowedSD(p) {
			t.Errorf("allowedSD(%q) = true, want false", p)
		}
	}
}

func TestSplitABI(t *testing.T) {
	cases := map[string]string{
		"config.arm64_v8a.apk":         "arm64_v8a",
		"split_config.armeabi_v7a.apk": "armeabi_v7a",
		"config.armeabi.apk":           "armeabi",
		"config.x86_64.apk":            "x86_64",
		"config.x86.apk":               "x86",
		"base-arm64_v8a.apk":           "arm64_v8a",
		"base-x86_64.apk":              "x86_64",
		"base.apk":                     "",
		"config.xxhdpi.apk":            "",
		"config.vi.apk":                "",
		"com.example.app.apk":          "",
	}
	for in, want := range cases {
		if got := splitABI(in); got != want {
			t.Errorf("splitABI(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilterSplitsForDevice(t *testing.T) {
	apks := []string{"base.apk", "config.arm64_v8a.apk", "config.armeabi_v7a.apk", "config.x86.apk", "config.x86_64.apk", "config.xxhdpi.apk"}
	got := filterSplitsForDevice(apks, []string{"arm64_v8a", "armeabi_v7a", "armeabi"})
	want := []string{"base.apk", "config.arm64_v8a.apk", "config.xxhdpi.apk"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("arm64 device: got %v want %v", got, want)
	}
	got = filterSplitsForDevice(apks, []string{"armeabi_v7a", "armeabi"})
	want = []string{"base.apk", "config.armeabi_v7a.apk", "config.xxhdpi.apk"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("arm32 device: got %v want %v", got, want)
	}
	// Không biết ABI của xe hoặc không split nào khớp → giữ nguyên.
	if got := filterSplitsForDevice(apks, nil); !reflect.DeepEqual(got, apks) {
		t.Errorf("no abi: got %v", got)
	}
	if got := filterSplitsForDevice(apks, []string{"mips"}); !reflect.DeepEqual(got, apks) {
		t.Errorf("no match: got %v", got)
	}
}

func writeZip(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "pkg.zip")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return p
}

func TestDetectPackage(t *testing.T) {
	apk := writeZip(t, map[string]string{"AndroidManifest.xml": "x", "classes.dex": "x"})
	if k, err := detectPackage(apk); err != nil || k != kindAPK {
		t.Errorf("apk: kind=%v err=%v", k, err)
	}
	xapk := writeZip(t, map[string]string{"manifest.json": "{}", "com.a.apk": "x", "config.arm64_v8a.apk": "x"})
	if k, err := detectPackage(xapk); err != nil || k != kindSplit {
		t.Errorf("xapk: kind=%v err=%v", k, err)
	}
	empty := writeZip(t, map[string]string{"readme.txt": "x"})
	if _, err := detectPackage(empty); err == nil {
		t.Error("zip without apk should fail")
	}
	notZip := filepath.Join(t.TempDir(), "x.apk")
	_ = os.WriteFile(notZip, []byte("not a zip"), 0644)
	if _, err := detectPackage(notZip); err == nil {
		t.Error("non-zip should fail")
	}
}

func TestExtractSplitPackage(t *testing.T) {
	oldExeDir := exeDir
	t.Cleanup(func() { exeDir = oldExeDir })
	exeDir = t.TempDir()
	_ = os.MkdirAll(filepath.Join(exeDir, "temp"), 0755)
	p := writeZip(t, map[string]string{
		"splits/base-master.apk":           "b",
		"splits/base-arm64_v8a.apk":        "a",
		"standalones/standalone-arm64.apk": "s",
		"Android/obb/com.game/main.1.obb":  "o",
		"../evil.apk":                      "e",
		"toc.pb":                           "t",
	})
	dir, apks, obbs, err := extractSplitPackage(p)
	defer os.RemoveAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(apks) != 2 {
		t.Errorf("want 2 split apks (standalones and ../ skipped), got %v", apks)
	}
	if len(obbs) != 1 || obbs[0].remote != "/sdcard/Android/obb/com.game/main.1.obb" {
		t.Errorf("obb: %+v", obbs)
	}
	if _, err := os.Stat(filepath.Join(exeDir, "temp", "evil.apk")); err == nil {
		t.Error("zip-slip entry was extracted")
	}
}

func TestSafeJoin(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"../x.apk", "a/../../x.apk", "/abs.apk", "C:/x.apk", "..", "."} {
		if _, ok := safeJoin(dir, n); ok {
			t.Errorf("safeJoin accepted %q", n)
		}
	}
	if _, ok := safeJoin(dir, "a/b.apk"); !ok {
		t.Error("safeJoin rejected a/b.apk")
	}
}

func TestExplainInstallError(t *testing.T) {
	err := explainInstallError("Failure [INSTALL_FAILED_VERSION_DOWNGRADE]")
	if err == nil || !contains(err.Error(), "hạ phiên bản") {
		t.Errorf("missing hint: %v", err)
	}
	if !definitiveFailure("Failure [INSTALL_FAILED_UPDATE_INCOMPATIBLE: ...]") {
		t.Error("UPDATE_INCOMPATIBLE should be definitive")
	}
	if definitiveFailure("Exception occurred while executing 'install'") {
		t.Error("generic exception should allow fallback")
	}
	if definitiveFailure("Failure [INSTALL_FAILED_INTERNAL_ERROR]") {
		t.Error("INTERNAL_ERROR should allow fallback")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestParseDevices(t *testing.T) {
	out := "adb server version (41) doesn't match this client (42); killing...\n* daemon started successfully\nList of devices attached\n192.168.1.5:5555       device product:x model:Geely device:y\nABC123 unauthorized usb:1-1\nXYZ no permissions (user in plugdev group); see [http://...]\n"
	got := parseDevices(out)
	if len(got) != 3 || got[0]["serial"] != "192.168.1.5:5555" || got[0]["state"] != "device" || got[1]["state"] != "unauthorized" {
		t.Errorf("parseDevices: %#v", got)
	}
}

func TestParseSections(t *testing.T) {
	out := "@@model\r\nGeely X\r\n@@resolution\r\nPhysical size: 1920x720\r\n@@empty\r\n"
	got := parseSections(out)
	if got["model"] != "Geely X" || got["resolution"] != "Physical size: 1920x720" || got["empty"] != "" {
		t.Errorf("parseSections: %#v", got)
	}
}

func TestLocalGuard(t *testing.T) {
	h := localGuard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	type tc struct {
		name, host, path, origin, site string
		want                           int
	}
	for _, c := range []tc{
		{"same origin post", "127.0.0.1:8341", "/api/shell", "http://127.0.0.1:8341", "same-origin", 200},
		{"localhost", "localhost:8341", "/api/shell", "http://localhost:8341", "same-origin", 200},
		{"curl / smoke test", "127.0.0.1:8341", "/api/health", "", "", 200},
		{"typed url", "127.0.0.1:8341", "/api/files/download", "", "none", 200},
		{"evil site", "127.0.0.1:8341", "/api/shell", "https://evil.example", "cross-site", 403},
		{"evil img tag", "127.0.0.1:8341", "/api/tools/reboot", "", "cross-site", 403},
		{"null origin", "127.0.0.1:8341", "/api/install-apk", "null", "", 403},
		{"dns rebinding", "evil.example:8341", "/", "", "", 403},
		{"static ok", "127.0.0.1:8341", "/index.html", "", "cross-site", 200},
	} {
		req := httptest.NewRequest("POST", "http://"+c.host+c.path, nil)
		req.Host = c.host
		if c.origin != "" {
			req.Header.Set("Origin", c.origin)
		}
		if c.site != "" {
			req.Header.Set("Sec-Fetch-Site", c.site)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: got %d want %d", c.name, rec.Code, c.want)
		}
	}
}

func TestSafeFileName(t *testing.T) {
	for in, want := range map[string]string{
		"app.apk":          "app.apk",
		"..\\..\\evil.apk": "evil.apk",
		"../../x.xapk":     "x.xapk",
		"Bản đồ (1).apk":   "B_n _ (1).apk",
		"..":               "file",
	} {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q) = %q want %q", in, got, want)
		}
	}
}

func TestBuildFileListScriptUsesRealNewline(t *testing.T) {
	s := buildFileListScript("/sdcard/Download")
	if strings.Contains(s, `\\n`) {
		t.Fatalf("printf phải dùng \\n (một dấu \\), got %q", s)
	}
	if !strings.Contains(s, `printf 'D|%s|0\n'`) || !strings.Contains(s, `printf 'F|%s|%s\n'`) {
		t.Fatalf("unexpected printf format in %q", s)
	}
	if !strings.Contains(s, "d='/sdcard/Download'") {
		t.Fatalf("dir must be shell-quoted: %q", s)
	}
}

func TestPatchIndexUsesAppVersion(t *testing.T) {
	old := appVersion
	t.Cleanup(func() { appVersion = old })
	appVersion = "9.8.7"
	out := patchIndexForAccess(`<div>GConnect v2.3.1 • <span id="editionLabel">User</span></div></body>`)
	if !strings.Contains(out, "GConnect v9.8.7 •") || strings.Contains(out, "v2.3.1") {
		t.Fatalf("version label not replaced: %s", out)
	}
}

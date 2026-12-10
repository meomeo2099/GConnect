package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	listenAddr = "127.0.0.1:8341"
	baseURL    = "http://127.0.0.1:8341"
)

var (
	edition    = "customer"
	appVersion = "2.3.5"
)

var (
	exeDir           string
	adbExecutable    string
	scrcpyExecutable string
	activeDevice     string
	activeMu         sync.RWMutex
	scrcpyMu         sync.Mutex
	scrcpyCmd        *exec.Cmd
	adminTokens      = map[string]time.Time{}
	tokenMu          sync.Mutex
	cleanupOnce      sync.Once
	libraryJobsMu    sync.Mutex
	libraryJobs      = map[string]libraryDownloadJob{}
	ipRE             = regexp.MustCompile(`^[0-9a-fA-F:.%-]+$`)
	pkgRE            = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	pairCodeRE       = regexp.MustCompile(`^[0-9]{6}$`)
	unsafeNameRE     = regexp.MustCompile(`[^A-Za-z0-9._()\- ]+`)
	slugRE           = regexp.MustCompile(`[^a-z0-9]+`)
)

type apiResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

type appItem struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Source   string `json:"source,omitempty"`
	URL      string `json:"url,omitempty"`
	Note     string `json:"note,omitempty"`
}

type settings struct {
	AdminPassword string `json:"adminPassword"`
}

type fileItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
}

type libraryDownloadJob struct {
	ID       string    `json:"id"`
	State    string    `json:"state"`
	FileName string    `json:"fileName,omitempty"`
	Path     string    `json:"-"`
	Bytes    int64     `json:"bytes"`
	Total    int64     `json:"total"`
	Percent  int       `json:"percent"`
	Error    string    `json:"error,omitempty"`
	Updated  time.Time `json:"-"`
}

func main() {
	var err error
	exeDir, err = executableDir()
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		// Thường do đã mở GConnect rồi: chỉ mở lại trình duyệt, không đụng tới ADB/temp của bản đang chạy.
		fmt.Printf("[!] Cong %s dang duoc dung (GConnect da chay?): %v\n", listenAddr, err)
		if os.Getenv("GCONNECT_NO_BROWSER") != "1" {
			_ = openBrowser(baseURL)
		}
		time.Sleep(3 * time.Second)
		os.Exit(1)
	}
	adbExecutable = os.Getenv("GCONNECT_ADB")
	if adbExecutable == "" {
		name := "adb"
		if runtime.GOOS == "windows" {
			name = "adb.exe"
		}
		adbExecutable = filepath.Join(exeDir, name)
		if _, err := os.Stat(adbExecutable); err != nil {
			adbExecutable = name
		}
	}
	scrcpyName := "scrcpy"
	if runtime.GOOS == "windows" {
		scrcpyName = "scrcpy.exe"
	}
	scrcpyExecutable = filepath.Join(exeDir, "scrcpy", scrcpyName)
	ensureDirs()
	setConsoleTitle("GConnect - ADB Manager - " + strings.ToUpper(edition))
	installConsoleCloseHandler(cleanupExternalProcesses)
	defer cleanupExternalProcesses()

	fmt.Println("[*] Dang khoi dong ADB server...")
	adbCtx, adbCancel := context.WithTimeout(context.Background(), 10*time.Second)
	adbOut, adbErr := runADBNoDevice(adbCtx, "start-server")
	adbCancel()
	if adbErr != nil {
		fmt.Printf("[-] Loi khoi dong ADB: %v\n", adbErr)
	} else {
		if strings.TrimSpace(adbOut) != "" {
			fmt.Printf("[ADB] %s\n", strings.TrimSpace(adbOut))
		}
		fmt.Println("[+] ADB server da san sang.")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		jsonOK(w, map[string]any{"version": appVersion, "edition": edition, "addr": listenAddr, "scrcpy": scrcpyAvailable()})
	})
	mux.HandleFunc("/api/check", handleCheck)
	mux.HandleFunc("/api/devices", handleDevices)
	mux.HandleFunc("/api/device/select", postOnly(handleSelectDevice))
	mux.HandleFunc("/api/disconnect-all", postOnly(handleDisconnectAll))
	mux.HandleFunc("/api/pair", postOnly(handlePair))
	mux.HandleFunc("/api/connect", postOnly(handleConnect))
	mux.HandleFunc("/api/device-info", handleDeviceInfo)
	mux.HandleFunc("/api/apps", handleApps)
	mux.HandleFunc("/api/apps/action", postOnly(handleAppAction))
	mux.HandleFunc("/api/apps/extract", handleExtractAPK)
	mux.HandleFunc("/api/files", handleFiles)
	mux.HandleFunc("/api/files/upload", postOnly(handleFileUpload))
	mux.HandleFunc("/api/files/download", handleFileDownload)
	mux.HandleFunc("/api/files/delete", postOnly(handleFileDelete))
	mux.HandleFunc("/api/files/mkdir", postOnly(handleFileMkdir))
	mux.HandleFunc("/api/files/rename", postOnly(handleFileRename))
	mux.HandleFunc("/api/shell", postOnly(handleShell))
	mux.HandleFunc("/api/logcat", handleLogcat)
	mux.HandleFunc("/api/screen/frame", handleScreenFrame)
	mux.HandleFunc("/api/screen/key", postOnly(handleScreenKey))
	mux.HandleFunc("/api/screen/tap", postOnly(handleScreenTap))
	mux.HandleFunc("/api/screen/swipe", postOnly(handleScreenSwipe))
	mux.HandleFunc("/api/screen/text", postOnly(handleScreenText))
	mux.HandleFunc("/api/scrcpy/status", handleScrcpyStatus)
	mux.HandleFunc("/api/scrcpy/start", postOnly(handleScrcpyStart))
	mux.HandleFunc("/api/scrcpy/stop", postOnly(handleScrcpyStop))
	mux.HandleFunc("/api/tools/reboot", postOnly(handleReboot))
	mux.HandleFunc("/api/tools/restart-adb", postOnly(handleRestartADB))
	mux.HandleFunc("/api/install-apk", postOnly(handleInstallUpload))
	mux.HandleFunc("/api/library", handleLocalLibrary)
	mux.HandleFunc("/api/install-library", postOnly(handleInstallLocalLibrary))
	mux.HandleFunc("/api/library/remote", handleRemoteLibrary)
	mux.HandleFunc("/api/library/download", handleRemoteDownload)
	mux.HandleFunc("/api/library/install", postOnly(handleRemoteInstall))
	mux.HandleFunc("/api/library/cache/start", postOnly(handleLibraryCacheStart))
	mux.HandleFunc("/api/library/cache/status", handleLibraryCacheStatus)
	mux.HandleFunc("/api/library/cache/install", postOnly(handleLibraryCacheInstall))
	if edition == "publisher" {
		mux.HandleFunc("/api/admin/login", postOnly(handleAdminLogin))
		mux.HandleFunc("/api/admin/apps", handleAdminApps)
		mux.HandleFunc("/api/admin/apps/export", handleAdminAppsExport)
	}
	mux.HandleFunc("/api/app/exit", postOnly(handleAppExit))

	publicDir := filepath.Join(exeDir, "public")
	mux.Handle("/", http.FileServer(http.Dir(publicDir)))

	srv := &http.Server{Addr: listenAddr, Handler: localGuard(securityHeaders(mux)), ReadHeaderTimeout: 10 * time.Second}
	if os.Getenv("GCONNECT_NO_BROWSER") != "1" {
		go func() { time.Sleep(500 * time.Millisecond); _ = openBrowser(baseURL) }()
	}
	fmt.Printf("[+] GConnect %s (%s) dang chay tai %s\n", appVersion, strings.ToUpper(edition), baseURL)
	fmt.Println("[+] Dong cua so nay hoac bam \"Thoat GConnect\" tren web de thoat.")
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func executableDir() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}
func ensureDirs() {
	// Chỉ gọi sau khi đã giữ được cổng 8341 (không có bản GConnect nào khác đang chạy):
	// dọn file tạm còn sót (XAPK vài GB) nếu lần trước GConnect bị tắt giữa chừng.
	// apks/downloads (cache Kho ứng dụng) được giữ nguyên.
	_ = os.RemoveAll(filepath.Join(exeDir, "temp"))
	for _, d := range []string{"public", "config", "apks", filepath.Join("apks", "downloads"), "uploads", "temp"} {
		_ = os.MkdirAll(filepath.Join(exeDir, d), 0755)
	}
	if edition == "publisher" {
		s := filepath.Join(exeDir, "config", "settings.json")
		if _, e := os.Stat(s); os.IsNotExist(e) {
			_ = os.WriteFile(s, []byte("{\n  \"adminPassword\": \"admin123\"\n}\n"), 0644)
		}
	}
	a := filepath.Join(exeDir, "config", "apps.json")
	if _, e := os.Stat(a); os.IsNotExist(e) {
		_ = os.WriteFile(a, []byte("[]\n"), 0644)
	}
}
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/" || strings.HasSuffix(strings.ToLower(r.URL.Path), ".html") {
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
func jsonWrite(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func jsonOK(w http.ResponseWriter, data any) {
	jsonWrite(w, 200, apiResponse{Success: true, Data: data})
}
func jsonMsg(w http.ResponseWriter, msg string) {
	jsonWrite(w, 200, apiResponse{Success: true, Message: msg})
}
func jsonErr(w http.ResponseWriter, status int, err error) {
	jsonWrite(w, status, apiResponse{Success: false, Message: err.Error()})
}
func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func adbArgs(args ...string) []string {
	activeMu.RLock()
	serial := activeDevice
	activeMu.RUnlock()
	if serial != "" {
		return append([]string{"-s", serial}, args...)
	}
	return args
}
func runADB(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, adbExecutable, adbArgs(args...)...)
	prepareHiddenCommand(cmd)
	b, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(b))
	if err != nil {
		if s != "" {
			return s, fmt.Errorf("%s", s)
		}
		return s, err
	}
	return s, nil
}
func runADBNoDevice(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, adbExecutable, args...)
	prepareHiddenCommand(cmd)
	b, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(b))
	if err != nil {
		if s != "" {
			return s, fmt.Errorf("%s", s)
		}
		return s, err
	}
	return s, nil
}
func adbBinary(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, adbExecutable, adbArgs(args...)...)
	prepareHiddenCommand(cmd)
	var errBuf strings.Builder
	cmd.Stderr = &errBuf
	b, err := cmd.Output()
	if err != nil {
		if errBuf.Len() > 0 {
			return nil, fmt.Errorf("%s", strings.TrimSpace(errBuf.String()))
		}
		return nil, err
	}
	return b, nil
}
func ctx20(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 20*time.Second)
}

var adbStates = map[string]bool{"device": true, "offline": true, "unauthorized": true, "authorizing": true, "connecting": true, "recovery": true, "rescue": true, "sideload": true, "bootloader": true, "host": true, "unknown": true, "no": true}

func parseDevices(out string) []map[string]string {
	var list []map[string]string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		f := strings.Fields(line)
		// Chỉ nhận dòng có trạng thái ADB hợp lệ, bỏ các dòng thông báo như
		// "adb server version (41) doesn't match this client (42); killing...".
		if len(f) >= 2 && adbStates[f[1]] {
			list = append(list, map[string]string{"serial": f[0], "state": f[1], "detail": strings.Join(f[2:], " ")})
		}
	}
	return list
}
func handleCheck(w http.ResponseWriter, r *http.Request) {
	ctx, c := ctx20(r)
	defer c()
	out, err := runADBNoDevice(ctx, "devices", "-l")
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonOK(w, out)
}
func handleDevices(w http.ResponseWriter, r *http.Request) {
	ctx, c := ctx20(r)
	defer c()
	out, err := runADBNoDevice(ctx, "devices", "-l")
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	list := parseDevices(out)
	var ready []string
	for _, d := range list {
		if d["state"] == "device" {
			ready = append(ready, d["serial"])
		}
	}
	// Bỏ thiết bị đã rút/mất kết nối để các lệnh sau không báo "device not found";
	// nếu chỉ còn đúng một thiết bị thì tự chọn.
	activeMu.Lock()
	if activeDevice != "" && !containsString(ready, activeDevice) {
		activeDevice = ""
	}
	if activeDevice == "" && len(ready) == 1 {
		activeDevice = ready[0]
	}
	a := activeDevice
	activeMu.Unlock()
	jsonOK(w, map[string]any{"devices": list, "active": a})
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
func handleSelectDevice(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, errors.New("POST only"))
		return
	}
	var q struct {
		Serial string `json:"serial"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	activeMu.Lock()
	activeDevice = strings.TrimSpace(q.Serial)
	activeMu.Unlock()
	jsonMsg(w, "Đã chọn thiết bị "+activeDevice)
}
func handleDisconnectAll(w http.ResponseWriter, r *http.Request) {
	ctx, c := ctx20(r)
	defer c()
	out, err := runADBNoDevice(ctx, "disconnect")
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	activeMu.Lock()
	activeDevice = ""
	activeMu.Unlock()
	jsonMsg(w, out)
}

func validPort(s string) bool { n, e := strconv.Atoi(s); return e == nil && n > 0 && n <= 65535 }
func handlePair(w http.ResponseWriter, r *http.Request) {
	var q struct{ IP, Port, Code string }
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if !ipRE.MatchString(q.IP) || !validPort(q.Port) || !pairCodeRE.MatchString(q.Code) {
		jsonErr(w, 400, errors.New("IP/port/mã ghép đôi không hợp lệ"))
		return
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := runADBNoDevice(ctx, "pair", q.IP+":"+q.Port, q.Code)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	if !strings.Contains(strings.ToLower(out), "success") {
		jsonErr(w, 502, errors.New(out))
		return
	}
	jsonMsg(w, out)
}
func handleConnect(w http.ResponseWriter, r *http.Request) {
	var q struct{ IP, Port string }
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if !ipRE.MatchString(q.IP) || !validPort(q.Port) {
		jsonErr(w, 400, errors.New("IP/port không hợp lệ"))
		return
	}
	serial := q.IP + ":" + q.Port
	ctx, c := ctx20(r)
	defer c()
	out, err := runADBNoDevice(ctx, "connect", serial)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	// adb connect thường trả exit code 0 kể cả khi thất bại, nên phải đọc nội dung.
	low := strings.ToLower(out)
	if strings.Contains(low, "authenticate") || strings.Contains(low, "unauthorized") {
		jsonErr(w, 502, errors.New(out+"\n→ Hãy bấm \"Cho phép gỡ lỗi\" trên màn hình xe rồi kết nối lại."))
		return
	}
	if !strings.Contains(low, "connected to") || strings.Contains(low, "failed") || strings.Contains(low, "cannot") {
		jsonErr(w, 502, errors.New(out))
		return
	}
	activeMu.Lock()
	activeDevice = serial
	activeMu.Unlock()
	jsonMsg(w, out)
}

// shell chạy một lệnh shell trên thiết bị. adb client nối các tham số sau "shell"
// bằng dấu cách mà KHÔNG escape, nên lệnh phải được gửi nguyên văn trong MỘT tham số.
// (Bản cũ gửi "sh" "-c" cmd làm sh trên xe chỉ nhận từ đầu tiên của lệnh → File Manager
// liệt kê nhầm thư mục gốc "/", ADB Terminal và xóa/tạo thư mục chạy sai.)
func shell(ctx context.Context, command string) (string, error) {
	return runADB(ctx, "shell", command)
}
func prop(ctx context.Context, k string) string {
	s, _ := runADB(ctx, "shell", "getprop", k)
	return strings.TrimSpace(s)
}

var deviceInfoScript = strings.Join([]string{
	"echo @@model; getprop ro.product.model",
	"echo @@manufacturer; getprop ro.product.manufacturer",
	"echo @@android; getprop ro.build.version.release",
	"echo @@sdk; getprop ro.build.version.sdk",
	"echo @@build; getprop ro.build.display.id",
	"echo @@cpu; getprop ro.board.platform",
	"echo @@abi; getprop ro.product.cpu.abilist",
	"echo @@resolution; wm size",
	"echo @@density; wm density",
	"echo @@memory; head -n 1 /proc/meminfo",
	"echo @@storage; df -h /data 2>/dev/null | tail -n 1",
}, "; ")

// parseSections tách output dạng "@@key\nvalue..." thành map.
func parseSections(out string) map[string]string {
	info := map[string]string{}
	key := ""
	var buf []string
	flush := func() {
		if key != "" {
			info[key] = strings.TrimSpace(strings.Join(buf, "\n"))
		}
	}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		if strings.HasPrefix(line, "@@") {
			flush()
			key, buf = strings.TrimPrefix(line, "@@"), nil
			continue
		}
		buf = append(buf, line)
	}
	flush()
	return info
}

// handleDeviceInfo lấy toàn bộ thông tin trong MỘT lần gọi adb shell thay vì 10 lần
// (nhanh hơn rõ rệt khi kết nối ADB qua Wi-Fi).
func handleDeviceInfo(w http.ResponseWriter, r *http.Request) {
	ctx, c := context.WithTimeout(r.Context(), 35*time.Second)
	defer c()
	out, err := shell(ctx, deviceInfoScript)
	if err != nil && !strings.Contains(out, "@@model") {
		jsonErr(w, 500, err)
		return
	}
	info := parseSections(out)
	activeMu.RLock()
	info["serial"] = activeDevice
	activeMu.RUnlock()
	jsonOK(w, info)
}

func handleApps(w http.ResponseWriter, r *http.Request) {
	t := r.URL.Query().Get("type")
	args := []string{"shell", "pm", "list", "packages"}
	switch t {
	case "user":
		args = append(args, "-3")
	case "system":
		args = append(args, "-s")
	case "disabled":
		args = append(args, "-d")
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := runADB(ctx, args...)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	var ps []string
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(l, "package:"))
		if pkgRE.MatchString(l) {
			ps = append(ps, l)
		}
	}
	sort.Strings(ps)
	jsonOK(w, ps)
}
func handleAppAction(w http.ResponseWriter, r *http.Request) {
	var q struct{ Package, Action string }
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if !pkgRE.MatchString(q.Package) {
		jsonErr(w, 400, errors.New("package không hợp lệ"))
		return
	}
	ctx, c := ctx20(r)
	defer c()
	var out string
	var err error
	switch q.Action {
	case "start":
		out, err = runADB(ctx, "shell", "monkey", "-p", q.Package, "-c", "android.intent.category.LAUNCHER", "1")
	case "stop":
		out, err = runADB(ctx, "shell", "am", "force-stop", q.Package)
	case "clear":
		out, err = runADB(ctx, "shell", "pm", "clear", q.Package)
	case "disable":
		out, err = runADB(ctx, "shell", "pm", "disable-user", "--user", "0", q.Package)
	case "enable":
		out, err = runADB(ctx, "shell", "pm", "enable", q.Package)
	case "uninstall":
		out, err = runADB(ctx, "uninstall", q.Package)
	default:
		err = errors.New("thao tác không hỗ trợ")
	}
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleExtractAPK(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("package")
	if !pkgRE.MatchString(p) {
		jsonErr(w, 400, errors.New("package không hợp lệ"))
		return
	}
	ctx, c := context.WithTimeout(r.Context(), 2*time.Minute)
	defer c()
	out, err := runADB(ctx, "shell", "pm", "path", p)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	line := strings.Split(strings.TrimSpace(out), "\n")[0]
	remote := strings.TrimPrefix(strings.TrimSpace(line), "package:")
	if remote == "" {
		jsonErr(w, 404, errors.New("không tìm thấy APK"))
		return
	}
	tmp := filepath.Join(exeDir, "temp", fmt.Sprintf("extract-%d-%s.apk", time.Now().UnixNano(), safeFileName(p)))
	defer os.Remove(tmp)
	if _, err = runADB(ctx, "pull", remote, tmp); err != nil {
		jsonErr(w, 500, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.apk"`, safeFileName(p)))
	http.ServeFile(w, r, tmp)
}

func allowedSD(p string) bool {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\x00\n\r") {
		return false
	}
	p = path.Clean(p) // chặn /sdcard/../data
	return p == "/sdcard" || strings.HasPrefix(p, "/sdcard/") || p == "/storage/emulated/0" || strings.HasPrefix(p, "/storage/emulated/0/")
}
func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func chooseBrowseDir(requested string, exists func(string) bool) (string, error) {
	requested = filepath.ToSlash(strings.TrimSpace(requested))
	if requested == "" {
		requested = "/sdcard/Download"
	}
	candidates := []string{requested, "/sdcard", "/storage/emulated/0"}
	seen := map[string]bool{}
	for _, dir := range candidates {
		dir = strings.TrimRight(filepath.ToSlash(strings.TrimSpace(dir)), "/")
		if dir == "" || seen[dir] || !allowedSD(dir) {
			continue
		}
		seen[dir] = true
		if exists(dir) {
			return dir, nil
		}
	}
	return "", errors.New("không tìm thấy bộ nhớ dùng chung /sdcard trên thiết bị")
}

func remoteDirExists(ctx context.Context, dir string) bool {
	// Đường dẫn phải được quote: adb không escape tham số, "/sdcard/$(...)" sẽ chạy lệnh trên xe.
	probe := strings.TrimRight(dir, "/") + "/."
	_, err := shell(ctx, "ls -d "+shQuote(probe))
	return err == nil
}

// buildFileListScript: mỗi mục một dòng "D|tên|0" hoặc "F|tên|kích thước".
// Dùng \n (một dấu \): bản cũ dùng \\n nên printf in ra chữ "\n" và mọi mục dính vào một dòng.
func buildFileListScript(dir string) string {
	return fmt.Sprintf(`d=%s; for f in "$d"/* "$d"/.[!.]*; do [ -e "$f" ] || continue; n=${f##*/}; if [ -d "$f" ]; then printf 'D|%%s|0\n' "$n"; else s=$(wc -c < "$f" 2>/dev/null); printf 'F|%%s|%%s\n' "$n" "$s"; fi; done`, shQuote(dir))
}

func handleFiles(w http.ResponseWriter, r *http.Request) {
	requested := r.URL.Query().Get("path")
	if requested == "" {
		requested = "/sdcard/Download"
	}
	if !allowedSD(requested) {
		jsonErr(w, 400, errors.New("chỉ cho phép duyệt /sdcard"))
		return
	}

	ctx, c := ctx20(r)
	defer c()

	dir, err := chooseBrowseDir(requested, func(candidate string) bool {
		return remoteDirExists(ctx, candidate)
	})
	if err != nil {
		jsonErr(w, 500, err)
		return
	}

	out, err := shell(ctx, buildFileListScript(dir))
	items := []fileItem{}
	for _, l := range strings.Split(out, "\n") {
		p := strings.SplitN(l, "|", 3)
		if len(p) != 3 {
			continue
		}
		sz, _ := strconv.ParseInt(strings.TrimSpace(p[2]), 10, 64)
		items = append(items, fileItem{
			Name: p[1],
			Path: strings.TrimRight(dir, "/") + "/" + p[1],
			Dir:  p[0] == "D",
			Size: sz,
		})
	}
	// Lỗi adb (mất kết nối...) mà không đọc được mục nào → báo lỗi thật thay vì "thư mục trống".
	if err != nil && len(items) == 0 {
		jsonErr(w, 500, fmt.Errorf("không thể đọc thư mục %s: %w", dir, err))
		return
	}
	jsonOK(w, map[string]any{"path": dir, "items": items})
}

func handleFileUpload(w http.ResponseWriter, r *http.Request) {
	tmp, name, fields, err := receiveUpload(r, "file", "upload")
	if err != nil {
		jsonErr(w, 400, err)
		return
	}
	defer os.Remove(tmp)
	dir := fields["path"]
	if dir == "" {
		dir = "/sdcard/Download"
	}
	if !allowedSD(dir) {
		jsonErr(w, 400, errors.New("đường dẫn không hợp lệ"))
		return
	}
	ctx, c := context.WithTimeout(r.Context(), 10*time.Minute)
	defer c()
	out, err := runADB(ctx, "push", tmp, strings.TrimRight(dir, "/")+"/"+name)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleFileDownload(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if !allowedSD(p) {
		jsonErr(w, 400, errors.New("đường dẫn không hợp lệ"))
		return
	}
	name := safeFileName(filepath.Base(filepath.ToSlash(p)))
	tmp := filepath.Join(exeDir, "temp", fmt.Sprintf("pull-%d-%s", time.Now().UnixNano(), name))
	defer os.RemoveAll(tmp)
	ctx, c := context.WithTimeout(r.Context(), 10*time.Minute)
	defer c()
	if _, err := runADB(ctx, "pull", p, tmp); err != nil {
		jsonErr(w, 500, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	http.ServeFile(w, r, tmp)
}
func handleFileDelete(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if !allowedSD(q.Path) {
		jsonErr(w, 400, errors.New("đường dẫn không hợp lệ"))
		return
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := shell(ctx, "rm -rf "+shQuote(q.Path))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleFileMkdir(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if !allowedSD(q.Path) {
		jsonErr(w, 400, errors.New("đường dẫn không hợp lệ"))
		return
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := shell(ctx, "mkdir -p "+shQuote(q.Path))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleFileRename(w http.ResponseWriter, r *http.Request) {
	var q struct{ From, To string }
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if !allowedSD(q.From) || !allowedSD(q.To) {
		jsonErr(w, 400, errors.New("đường dẫn không hợp lệ"))
		return
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := shell(ctx, "mv "+shQuote(q.From)+" "+shQuote(q.To))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}

func handleShell(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Command string `json:"command"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	q.Command = strings.TrimSpace(q.Command)
	if q.Command == "" || len(q.Command) > 4000 {
		jsonErr(w, 400, errors.New("lệnh không hợp lệ"))
		return
	}
	ctx, c := context.WithTimeout(r.Context(), 60*time.Second)
	defer c()
	out, err := shell(ctx, q.Command)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonOK(w, out)
}
func handleLogcat(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if n <= 0 {
		n = 150
	}
	if n > 500 {
		n = 500
	}
	ctx, c := context.WithTimeout(r.Context(), 30*time.Second)
	defer c()
	out, err := runADB(ctx, "logcat", "-d", "-t", strconv.Itoa(n))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonOK(w, out)
}
func handleScreenFrame(w http.ResponseWriter, r *http.Request) {
	ctx, c := context.WithTimeout(r.Context(), 15*time.Second)
	defer c()
	b, err := adbBinary(ctx, "exec-out", "screencap", "-p")
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="gconnect-screenshot.png"`)
	}
	_, _ = w.Write(b)
}

var keyMap = map[string]string{"Back": "4", "Home": "3", "Recent": "187", "Power": "26", "Vol+": "24", "Vol-": "25", "Enter": "66", "Delete": "67"}

func handleScreenKey(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Key string `json:"key"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	code, ok := keyMap[q.Key]
	if !ok {
		jsonErr(w, 400, errors.New("phím không hỗ trợ"))
		return
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := runADB(ctx, "shell", "input", "keyevent", code)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleScreenTap(w http.ResponseWriter, r *http.Request) {
	var q struct{ X, Y int }
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := runADB(ctx, "shell", "input", "tap", strconv.Itoa(q.X), strconv.Itoa(q.Y))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleScreenSwipe(w http.ResponseWriter, r *http.Request) {
	var q struct{ X1, Y1, X2, Y2, Duration int }
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if q.Duration <= 0 {
		q.Duration = 300
	}
	ctx, c := ctx20(r)
	defer c()
	out, err := runADB(ctx, "shell", "input", "swipe", strconv.Itoa(q.X1), strconv.Itoa(q.Y1), strconv.Itoa(q.X2), strconv.Itoa(q.Y2), strconv.Itoa(q.Duration))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleScreenText(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if q.Text == "" || len(q.Text) > 1000 || strings.ContainsAny(q.Text, "\x00\n\r") {
		jsonErr(w, 400, errors.New("nội dung không hợp lệ"))
		return
	}
	text := strings.ReplaceAll(q.Text, " ", "%s")
	ctx, c := ctx20(r)
	defer c()
	out, err := shell(ctx, "input text "+shQuote(text))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func scrcpyAvailable() bool {
	_, err := os.Stat(scrcpyExecutable)
	return err == nil
}

func getActiveSerial(ctx context.Context) (string, error) {
	activeMu.RLock()
	serial := strings.TrimSpace(activeDevice)
	activeMu.RUnlock()
	if serial != "" {
		return serial, nil
	}
	out, err := runADBNoDevice(ctx, "devices")
	if err != nil {
		return "", err
	}
	devices := parseDevices(out)
	var ready []string
	for _, d := range devices {
		if d["state"] == "device" {
			ready = append(ready, d["serial"])
		}
	}
	if len(ready) == 1 {
		return ready[0], nil
	}
	if len(ready) == 0 {
		return "", errors.New("chưa có thiết bị ADB đang kết nối")
	}
	return "", errors.New("có nhiều thiết bị ADB; hãy chọn thiết bị trong GConnect trước")
}

func handleScrcpyStatus(w http.ResponseWriter, r *http.Request) {
	scrcpyMu.Lock()
	running := scrcpyCmd != nil && scrcpyCmd.Process != nil && scrcpyCmd.ProcessState == nil
	pid := 0
	if running {
		pid = scrcpyCmd.Process.Pid
	}
	scrcpyMu.Unlock()
	jsonOK(w, map[string]any{
		"available": scrcpyAvailable(),
		"running":   running,
		"pid":       pid,
		"version":   "4.1",
	})
}

func handleScrcpyStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, errors.New("POST only"))
		return
	}
	if !scrcpyAvailable() {
		jsonErr(w, 500, errors.New("không tìm thấy scrcpy/scrcpy.exe; hãy dùng bản GConnect có kèm scrcpy"))
		return
	}
	var q struct {
		Fullscreen bool `json:"fullscreen"`
		Audio      bool `json:"audio"`
		MaxFPS     int  `json:"maxFps"`
		MaxSize    int  `json:"maxSize"`
	}
	if err := decodeJSON(r, &q); err != nil && !errors.Is(err, io.EOF) {
		jsonErr(w, 400, err)
		return
	}
	if q.MaxFPS <= 0 {
		q.MaxFPS = 30
	}
	if q.MaxFPS > 60 {
		q.MaxFPS = 60
	}
	if q.MaxSize <= 0 {
		q.MaxSize = 1920
	}
	if q.MaxSize > 3840 {
		q.MaxSize = 3840
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	serial, err := getActiveSerial(ctx)
	cancel()
	if err != nil {
		jsonErr(w, 400, err)
		return
	}

	scrcpyMu.Lock()
	if scrcpyCmd != nil && scrcpyCmd.Process != nil && scrcpyCmd.ProcessState == nil {
		scrcpyMu.Unlock()
		jsonMsg(w, "scrcpy đang chạy")
		return
	}

	args := []string{
		"--serial=" + serial,
		"--window-title=GConnect - Dieu khien man hinh",
		"--max-fps=" + strconv.Itoa(q.MaxFPS),
		"--max-size=" + strconv.Itoa(q.MaxSize),
		"--keep-active",
		"--no-terminal-title",
	}
	if !q.Audio {
		args = append(args, "--no-audio")
	}
	if q.Fullscreen {
		args = append(args, "--fullscreen")
	}

	cmd := exec.Command(scrcpyExecutable, args...)
	cmd.Dir = filepath.Dir(scrcpyExecutable)
	prepareHiddenCommand(cmd)
	logPath := filepath.Join(exeDir, "temp", "scrcpy.log")
	logFile, logErr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if logErr == nil {
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		scrcpyMu.Unlock()
		jsonErr(w, 500, err)
		return
	}
	scrcpyCmd = cmd
	scrcpyMu.Unlock()

	go func(c *exec.Cmd, lf *os.File) {
		err := c.Wait()
		if lf != nil {
			_ = lf.Close()
		}
		scrcpyMu.Lock()
		if scrcpyCmd == c {
			scrcpyCmd = nil
		}
		scrcpyMu.Unlock()
		if err != nil {
			log.Printf("scrcpy da dung: %v", err)
		}
	}(cmd, logFile)

	jsonMsg(w, fmt.Sprintf("Đã mở scrcpy cho %s (%d FPS, max %dpx)", serial, q.MaxFPS, q.MaxSize))
}

func handleScrcpyStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, errors.New("POST only"))
		return
	}
	scrcpyMu.Lock()
	cmd := scrcpyCmd
	if cmd == nil || cmd.Process == nil || cmd.ProcessState != nil {
		scrcpyCmd = nil
		scrcpyMu.Unlock()
		jsonMsg(w, "scrcpy chưa chạy")
		return
	}
	err := cmd.Process.Kill()
	scrcpyMu.Unlock()
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, "Đã đóng scrcpy")
}

func handleReboot(w http.ResponseWriter, r *http.Request) {
	ctx, c := ctx20(r)
	defer c()
	out, err := runADB(ctx, "reboot")
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}
func handleRestartADB(w http.ResponseWriter, r *http.Request) {
	ctx, c := ctx20(r)
	defer c()
	_, _ = runADBNoDevice(ctx, "kill-server")
	out, err := runADBNoDevice(ctx, "start-server")
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, out)
}

// receiveUpload ghi thẳng file multipart xuống đĩa (không giữ cả file trong RAM như
// ParseMultipartForm), phù hợp với XAPK game 1–2 GB. Trả về các field text đi kèm.
func receiveUpload(r *http.Request, fileField, prefix string) (tmp, name string, fields map[string]string, err error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return "", "", nil, err
	}
	fields = map[string]string{}
	for {
		part, e := mr.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil {
			err = e
			break
		}
		if part.FormName() == fileField && part.FileName() != "" && tmp == "" {
			name = safeFileName(part.FileName())
			tmp = filepath.Join(exeDir, "temp", fmt.Sprintf("%s-%d-%s", prefix, time.Now().UnixNano(), name))
			f, e := os.Create(tmp)
			if e == nil {
				_, e = io.Copy(f, part)
				if ce := f.Close(); e == nil {
					e = ce
				}
			}
			if e != nil {
				err = e
				part.Close()
				break
			}
		} else {
			b, _ := io.ReadAll(io.LimitReader(part, 64<<10))
			fields[part.FormName()] = string(b)
		}
		part.Close()
	}
	if err == nil && tmp == "" {
		err = errors.New("chưa chọn file")
	}
	if err != nil && tmp != "" {
		_ = os.Remove(tmp)
		tmp = ""
	}
	return tmp, name, fields, err
}

func formBool(v string) bool { return v == "1" || v == "true" || v == "on" }

func handleInstallUpload(w http.ResponseWriter, r *http.Request) {
	if !installMu.TryLock() {
		jsonErr(w, 409, errInstallBusy)
		return
	}
	defer installMu.Unlock()
	tmp, _, fields, err := receiveUpload(r, "apkFile", "install")
	if err != nil {
		jsonErr(w, 400, err)
		return
	}
	defer os.Remove(tmp)
	opt := installOptions{Downgrade: formBool(fields["downgrade"]), Grant: formBool(fields["grant"])}
	msg, err := installPackageOpts(r.Context(), tmp, opt)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, msg)
}
func handleLocalLibrary(w http.ResponseWriter, r *http.Request) {
	root := filepath.Join(exeDir, "apks")
	result := map[string][]string{}
	_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(info.Name()))
		if ext != ".apk" && ext != ".xapk" && ext != ".apks" {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		dir := filepath.Dir(rel)
		if dir == "." {
			dir = "Thư mục gốc"
		}
		result[dir] = append(result[dir], filepath.Base(rel))
		return nil
	})
	jsonOK(w, result)
}
func handleInstallLocalLibrary(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Folder, FileName string
		Downgrade, Grant bool
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	folder := q.Folder
	if folder == "Thư mục gốc" {
		folder = ""
	}
	name := safeFileName(q.FileName)
	p := filepath.Join(exeDir, "apks", filepath.Clean(folder), name)
	root := filepath.Join(exeDir, "apks")
	rel, err := filepath.Rel(root, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		jsonErr(w, 400, errors.New("đường dẫn không hợp lệ"))
		return
	}
	if !installMu.TryLock() {
		jsonErr(w, 409, errInstallBusy)
		return
	}
	defer installMu.Unlock()
	msg, err := installPackageOpts(r.Context(), p, installOptions{Downgrade: q.Downgrade, Grant: q.Grant})
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, msg)
}

func appsPath() string { return filepath.Join(exeDir, "config", "apps.json") }
func loadApps() ([]appItem, error) {
	b, err := os.ReadFile(appsPath())
	if err != nil {
		return nil, err
	}
	var a []appItem
	if err = json.Unmarshal(b, &a); err != nil {
		return nil, err
	}
	return a, nil
}
func saveApps(a []appItem) error {
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(appsPath(), append(b, '\n'), 0644)
}
func publicApps(a []appItem) []map[string]string {
	out := make([]map[string]string, 0, len(a))
	for _, x := range a {
		out = append(out, map[string]string{"id": x.ID, "name": x.Name, "category": x.Category, "note": x.Note})
	}
	return out
}
func findApp(id string) (appItem, error) {
	a, err := loadApps()
	if err != nil {
		return appItem{}, err
	}
	for _, x := range a {
		if x.ID == id {
			return x, nil
		}
	}
	return appItem{}, errors.New("không tìm thấy ứng dụng")
}
func handleRemoteLibrary(w http.ResponseWriter, r *http.Request) {
	a, err := loadApps()
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonOK(w, publicApps(a))
}
func libraryDownloadDir() string {
	return filepath.Join(exeDir, "apks", "downloads")
}

func libraryCachePrefix(id string) string {
	id = safeFileName(id)
	if id == "" || id == "file" {
		id = "app"
	}
	return id + "__"
}

func findCachedPackage(id string) (string, string, int64, bool) {
	dir := libraryDownloadDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", 0, false
	}
	prefix := libraryCachePrefix(id)
	for _, e := range entries {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".part") || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		st, err := e.Info()
		if err != nil {
			continue
		}
		name := strings.TrimPrefix(e.Name(), prefix)
		return p, name, st.Size(), true
	}
	return "", "", 0, false
}

func clearCachedPackages(id string) {
	dir := libraryDownloadDir()
	entries, _ := os.ReadDir(dir)
	prefix := libraryCachePrefix(id)
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func libraryJobSnapshot(id string) libraryDownloadJob {
	libraryJobsMu.Lock()
	defer libraryJobsMu.Unlock()
	if j, ok := libraryJobs[id]; ok {
		return j
	}
	if p, name, size, ok := findCachedPackage(id); ok {
		return libraryDownloadJob{ID: id, State: "ready", FileName: name, Path: p, Bytes: size, Total: size, Percent: 100}
	}
	return libraryDownloadJob{ID: id, State: "idle"}
}

func setLibraryJob(id string, fn func(*libraryDownloadJob)) libraryDownloadJob {
	libraryJobsMu.Lock()
	defer libraryJobsMu.Unlock()
	j := libraryJobs[id]
	j.ID = id
	fn(&j)
	j.Updated = time.Now()
	libraryJobs[id] = j
	return j
}

func remoteDownloadName(resp *http.Response, rawURL string) string {
	if cd := resp.Header.Get("Content-Disposition"); cd != "" {
		if _, params, err := mime.ParseMediaType(cd); err == nil {
			if n := safeFileName(params["filename"]); n != "" && n != "file" {
				return n
			}
		}
	}
	u, _ := url.Parse(rawURL)
	name := safeFileName(filepath.Base(u.Path))
	if name == "" || name == "." || name == "file" || !strings.Contains(name, ".") {
		name = "download.apk"
	}
	return name
}

func downloadAppToCache(ctx context.Context, app appItem) (libraryDownloadJob, error) {
	if strings.TrimSpace(app.URL) == "" {
		return libraryDownloadJob{}, errors.New("ứng dụng chưa có link tải")
	}
	u, err := url.Parse(app.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return libraryDownloadJob{}, errors.New("URL không hợp lệ")
	}

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, app.URL, nil)
	req.Header.Set("User-Agent", "GConnect/"+appVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return libraryDownloadJob{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return libraryDownloadJob{}, fmt.Errorf("tải file lỗi HTTP %d", resp.StatusCode)
	}

	name := remoteDownloadName(resp, app.URL)
	dir := libraryDownloadDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return libraryDownloadJob{}, err
	}
	clearCachedPackages(app.ID)
	finalPath := filepath.Join(dir, libraryCachePrefix(app.ID)+name)
	partPath := finalPath + ".part"
	f, err := os.Create(partPath)
	if err != nil {
		return libraryDownloadJob{}, err
	}

	total := resp.ContentLength
	setLibraryJob(app.ID, func(j *libraryDownloadJob) {
		j.State = "downloading"
		j.FileName = name
		j.Path = partPath
		j.Bytes = 0
		j.Total = total
		j.Percent = 0
		j.Error = ""
	})

	buf := make([]byte, 256*1024)
	var done int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err = f.Write(buf[:n]); err != nil {
				readErr = err
			}
			done += int64(n)
			pct := 0
			if total > 0 {
				pct = int(done * 100 / total)
				if pct > 99 {
					pct = 99
				}
			}
			setLibraryJob(app.ID, func(j *libraryDownloadJob) {
				j.State = "downloading"
				j.FileName = name
				j.Bytes = done
				j.Total = total
				j.Percent = pct
			})
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			_ = f.Close()
			_ = os.Remove(partPath)
			return libraryDownloadJob{}, readErr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(partPath)
		return libraryDownloadJob{}, err
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return libraryDownloadJob{}, err
	}
	st, _ := os.Stat(finalPath)
	size := done
	if st != nil {
		size = st.Size()
	}
	job := setLibraryJob(app.ID, func(j *libraryDownloadJob) {
		j.State = "ready"
		j.FileName = name
		j.Path = finalPath
		j.Bytes = size
		j.Total = size
		j.Percent = 100
		j.Error = ""
	})
	return job, nil
}

func handleLibraryCacheStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, errors.New("POST only"))
		return
	}
	var q struct {
		ID string `json:"id"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	app, err := findApp(q.ID)
	if err != nil {
		jsonErr(w, 404, err)
		return
	}
	if app.URL == "" {
		jsonErr(w, 400, errors.New("ứng dụng chưa có link tải"))
		return
	}
	cur := libraryJobSnapshot(app.ID)
	if cur.State == "downloading" || cur.State == "ready" || cur.State == "installing" {
		jsonOK(w, cur)
		return
	}
	setLibraryJob(app.ID, func(j *libraryDownloadJob) {
		j.State = "downloading"
		j.Bytes = 0
		j.Total = 0
		j.Percent = 0
		j.Error = ""
	})
	go func(a appItem) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if _, err := downloadAppToCache(ctx, a); err != nil {
			setLibraryJob(a.ID, func(j *libraryDownloadJob) {
				j.State = "error"
				j.Error = err.Error()
				j.Percent = 0
			})
		}
	}(app)
	jsonOK(w, libraryJobSnapshot(app.ID))
}

func handleLibraryCacheStatus(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		jsonErr(w, 400, errors.New("thiếu id ứng dụng"))
		return
	}
	jsonOK(w, libraryJobSnapshot(id))
}

func installCachedLibraryPackage(ctx context.Context, id string, installer func(context.Context, string, string) (string, error)) (string, bool, error) {
	path, name, _, ok := findCachedPackage(id)
	if !ok {
		return "", false, errors.New("chưa tải file ứng dụng")
	}
	setLibraryJob(id, func(j *libraryDownloadJob) {
		j.State = "installing"
		j.FileName = name
		j.Path = path
		j.Percent = 100
		j.Error = ""
	})

	msg, err := installer(ctx, path, name)
	if err != nil {
		setLibraryJob(id, func(j *libraryDownloadJob) {
			j.State = "ready"
			j.Error = err.Error()
		})
		return msg, false, err
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		setLibraryJob(id, func(j *libraryDownloadJob) {
			j.State = "ready"
			j.Error = "cài thành công nhưng xóa file tải lỗi: " + err.Error()
		})
		return msg, false, fmt.Errorf("cài thành công nhưng xóa file tải lỗi: %w", err)
	}

	setLibraryJob(id, func(j *libraryDownloadJob) {
		j.State = "idle"
		j.FileName = ""
		j.Path = ""
		j.Bytes = 0
		j.Total = 0
		j.Percent = 0
		j.Error = ""
	})
	return msg, true, nil
}

func handleLibraryCacheInstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, errors.New("POST only"))
		return
	}
	var q struct {
		ID        string `json:"id"`
		Downgrade bool   `json:"downgrade"`
		Grant     bool   `json:"grant"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	if !installMu.TryLock() {
		jsonErr(w, 409, errInstallBusy)
		return
	}
	defer installMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Minute)
	defer cancel()
	msg, deleted, err := installCachedLibraryPackage(ctx, q.ID, installerWith(installOptions{Downgrade: q.Downgrade, Grant: q.Grant}))
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonWrite(w, 200, apiResponse{Success: true, Message: msg, Data: map[string]any{"deleted": deleted}})
}

func handleRemoteDownload(w http.ResponseWriter, r *http.Request) {
	a, err := findApp(r.URL.Query().Get("id"))
	if err != nil {
		jsonErr(w, 404, err)
		return
	}
	if a.URL == "" {
		jsonErr(w, 400, errors.New("ứng dụng chưa có link tải"))
		return
	}
	tmp, name, err := downloadURL(r.Context(), a.URL)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	defer os.Remove(tmp)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, name))
	if ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	http.ServeFile(w, r, tmp)
}
func handleRemoteInstall(w http.ResponseWriter, r *http.Request) {
	var q struct {
		ID        string `json:"id"`
		Downgrade bool   `json:"downgrade"`
		Grant     bool   `json:"grant"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	a, err := findApp(q.ID)
	if err != nil {
		jsonErr(w, 404, err)
		return
	}
	if a.URL == "" {
		jsonErr(w, 400, errors.New("ứng dụng chưa có link tải"))
		return
	}
	if !installMu.TryLock() {
		jsonErr(w, 409, errInstallBusy)
		return
	}
	defer installMu.Unlock()
	tmp, _, err := downloadURL(r.Context(), a.URL)
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	defer os.RemoveAll(tmp)
	msg, err := installPackageOpts(r.Context(), tmp, installOptions{Downgrade: q.Downgrade, Grant: q.Grant})
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	jsonMsg(w, msg)
}

func loadSettings() (settings, error) {
	var s settings
	b, err := os.ReadFile(filepath.Join(exeDir, "config", "settings.json"))
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(b, &s)
	return s, err
}
func newToken() string { b := make([]byte, 24); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if edition != "publisher" {
		http.NotFound(w, r)
		return
	}
	var q struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &q); err != nil {
		jsonErr(w, 400, err)
		return
	}
	s, err := loadSettings()
	if err != nil {
		jsonErr(w, 500, err)
		return
	}
	if s.AdminPassword == "" || subtle.ConstantTimeCompare([]byte(q.Password), []byte(s.AdminPassword)) != 1 {
		jsonErr(w, 401, errors.New("sai mật khẩu admin"))
		return
	}
	t := newToken()
	tokenMu.Lock()
	adminTokens[t] = time.Now().Add(8 * time.Hour)
	tokenMu.Unlock()
	jsonOK(w, map[string]string{"token": t})
}
func isAdmin(r *http.Request) bool {
	t := strings.TrimSpace(r.Header.Get("X-Admin-Token"))
	if t == "" {
		return false
	}
	tokenMu.Lock()
	defer tokenMu.Unlock()
	exp, ok := adminTokens[t]
	if !ok || time.Now().After(exp) {
		delete(adminTokens, t)
		return false
	}
	return true
}
func handleAdminAppsExport(w http.ResponseWriter, r *http.Request) {
	if edition != "publisher" {
		http.NotFound(w, r)
		return
	}
	if !isAdmin(r) {
		jsonErr(w, 401, errors.New("chưa đăng nhập admin"))
		return
	}
	p := appsPath()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="apps.json"`)
	http.ServeFile(w, r, p)
}

func handleAdminApps(w http.ResponseWriter, r *http.Request) {
	if edition != "publisher" {
		http.NotFound(w, r)
		return
	}
	if !isAdmin(r) {
		jsonErr(w, 401, errors.New("chưa đăng nhập admin"))
		return
	}
	switch r.Method {
	case http.MethodGet:
		a, err := loadApps()
		if err != nil {
			jsonErr(w, 500, err)
			return
		}
		jsonOK(w, a)
	case http.MethodPost:
		var x appItem
		if err := decodeJSON(r, &x); err != nil {
			jsonErr(w, 400, err)
			return
		}
		x.Name = strings.TrimSpace(x.Name)
		x.URL = strings.TrimSpace(x.URL)
		if x.Name == "" {
			jsonErr(w, 400, errors.New("thiếu tên ứng dụng"))
			return
		}
		if x.URL != "" {
			u, err := url.Parse(x.URL)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
				jsonErr(w, 400, errors.New("URL phải là http/https"))
				return
			}
		}
		if x.ID == "" {
			x.ID = slug(x.Name) + "-" + strconv.FormatInt(time.Now().Unix(), 10)
		}
		a, err := loadApps()
		if err != nil {
			jsonErr(w, 500, err)
			return
		}
		found := false
		for i := range a {
			if a[i].ID == x.ID {
				a[i] = x
				found = true
				break
			}
		}
		if !found {
			a = append([]appItem{x}, a...)
		}
		if err = saveApps(a); err != nil {
			jsonErr(w, 500, err)
			return
		}
		jsonOK(w, x)
	case http.MethodDelete:
		id := r.URL.Query().Get("id")
		a, err := loadApps()
		if err != nil {
			jsonErr(w, 500, err)
			return
		}
		out := a[:0]
		for _, x := range a {
			if x.ID != id {
				out = append(out, x)
			}
		}
		if err = saveApps(out); err != nil {
			jsonErr(w, 500, err)
			return
		}
		jsonMsg(w, "Đã xóa ứng dụng")
	default:
		jsonErr(w, 405, errors.New("method không hỗ trợ"))
	}
}

func cleanupExternalProcesses() {
	cleanupOnce.Do(func() {
		fmt.Println("[*] Dang dong scrcpy va ADB...")

		scrcpyMu.Lock()
		cmd := scrcpyCmd
		if cmd != nil && cmd.Process != nil && cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
		}
		scrcpyCmd = nil
		scrcpyMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = runADBNoDevice(ctx, "kill-server")
		cancel()

		fmt.Println("[+] Da dong ADB.")
	})
}

func handleAppExit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, errors.New("POST only"))
		return
	}

	jsonMsg(w, "GConnect dang tat...")

	go func() {
		time.Sleep(250 * time.Millisecond)
		cleanupExternalProcesses()
		os.Exit(0)
	}()
}

func downloadURL(parent context.Context, raw string) (string, string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", errors.New("URL không hợp lệ")
	}
	ctx, c := context.WithTimeout(parent, 15*time.Minute)
	defer c()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	req.Header.Set("User-Agent", "GConnect/"+appVersion)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("tải file lỗi HTTP %d", resp.StatusCode)
	}
	name := ""
	if _, params, e := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); e == nil && params["filename"] != "" {
		name = safeFileName(params["filename"])
	}
	if name == "" || name == "file" || !strings.Contains(name, ".") {
		name = safeFileName(path.Base(resp.Request.URL.Path))
	}
	if name == "" || name == "file" || !strings.Contains(name, ".") {
		name = "download.apk"
	}
	tmp := filepath.Join(exeDir, "temp", fmt.Sprintf("remote-%d-%s", time.Now().UnixNano(), name))
	f, err := os.Create(tmp)
	if err != nil {
		return "", "", err
	}
	_, err = io.Copy(f, resp.Body)
	cerr := f.Close()
	if err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return "", "", err
	}
	return tmp, name, nil
}
func safeFileName(s string) string {
	s = path.Base(strings.ReplaceAll(s, "\\", "/"))
	s = unsafeNameRE.ReplaceAllString(s, "_")
	if s == "" || s == "." || s == ".." || s == "/" {
		return "file"
	}
	return s
}
func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = slugRE.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		s = "app"
	}
	return s
}
func openBrowser(u string) error {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("cmd", "/c", "start", "", u)
		prepareHiddenCommand(cmd)
		return cmd.Start()
	case "darwin":
		return exec.Command("open", u).Start()
	default:
		return exec.Command("xdg-open", u).Start()
	}
}

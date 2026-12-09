package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// installMu đảm bảo mỗi lúc chỉ cài một gói lên xe.
var installMu sync.Mutex

var errInstallBusy = errors.New("đang cài một gói khác, vui lòng đợi cài xong")

type installOptions struct {
	Downgrade bool // adb install -d
	Grant     bool // adb install -g
}

func (o installOptions) flags() []string {
	f := []string{"-r", "-t"}
	if o.Downgrade {
		f = append(f, "-d")
	}
	if o.Grant {
		f = append(f, "-g")
	}
	return f
}

type packageKind int

const (
	kindAPK packageKind = iota
	kindSplit
)

// detectPackage nhận dạng file theo nội dung thay vì phần mở rộng, nên file
// tải về bị đặt tên sai (download.apk nhưng thực chất là XAPK) vẫn cài đúng.
func detectPackage(p string) (packageKind, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return 0, errors.New("file không phải APK/XAPK/APKS hợp lệ (không đọc được dạng zip)")
	}
	defer zr.Close()
	hasAPK := false
	for _, f := range zr.File {
		n := strings.ToLower(filepath.ToSlash(f.Name))
		if n == "androidmanifest.xml" {
			return kindAPK, nil
		}
		if strings.HasSuffix(n, ".apk") {
			hasAPK = true
		}
	}
	if hasAPK {
		return kindSplit, nil
	}
	return 0, errors.New("file không chứa APK nào")
}

// installPackage giữ chữ ký cũ (ctx, đường dẫn, tên file) cho Kho ứng dụng/cache;
// tên file không còn quyết định loại gói vì đã nhận dạng theo nội dung.
func installPackage(parent context.Context, p, _ string) (string, error) {
	return installPackageOpts(parent, p, installOptions{})
}

// installerWith trả về hàm cài có tùy chọn, dùng cho installCachedLibraryPackage.
func installerWith(opt installOptions) func(context.Context, string, string) (string, error) {
	return func(ctx context.Context, p, _ string) (string, error) { return installPackageOpts(ctx, p, opt) }
}

// installPackageOpts cài APK đơn hoặc gói split (XAPK/APKS/ZIP). Người gọi phải giữ installMu.
func installPackageOpts(parent context.Context, p string, opt installOptions) (string, error) {
	ctx, cancel := context.WithTimeout(parent, 20*time.Minute)
	defer cancel()
	kind, err := detectPackage(p)
	if err != nil {
		return "", err
	}
	if kind == kindAPK {
		return installSingleAPK(ctx, p, opt)
	}
	return installSplitPackage(ctx, p, opt)
}

func outputText(out string, err error) string {
	if strings.TrimSpace(out) != "" {
		return out
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func installFailed(out string, err error) bool {
	if err != nil {
		return true
	}
	return strings.Contains(out, "Failure") || strings.Contains(out, "INSTALL_FAILED") || strings.Contains(out, "INSTALL_PARSE_FAILED")
}

// definitiveFailure: lỗi do Package Manager quyết định hoặc mất kết nối thiết bị,
// thử lại bằng chế độ khác cũng không giúp được.
func definitiveFailure(text string) bool {
	t := strings.ToLower(text)
	for _, s := range []string{"no devices", "device offline", "not found", "unauthorized", "no such file"} {
		if strings.Contains(t, s) {
			return true
		}
	}
	if strings.Contains(text, "INSTALL_FAILED_INTERNAL_ERROR") || strings.Contains(text, "INSTALL_FAILED_ABORTED") {
		return false
	}
	return strings.Contains(text, "INSTALL_FAILED_") || strings.Contains(text, "INSTALL_PARSE_FAILED_")
}

var installHints = []struct{ code, hint string }{
	{"INSTALL_FAILED_UPDATE_INCOMPATIBLE", "Chữ ký khác bản đang cài trên xe. Hãy gỡ ứng dụng cũ rồi cài lại."},
	{"INSTALL_FAILED_VERSION_DOWNGRADE", "Bản này cũ hơn bản đang có trên xe. Bật \"Cho phép hạ phiên bản\" hoặc gỡ bản cũ."},
	{"INSTALL_FAILED_INSUFFICIENT_STORAGE", "Bộ nhớ trên xe không đủ. Hãy xóa bớt ứng dụng hoặc file."},
	{"INSTALL_FAILED_NO_MATCHING_ABIS", "Ứng dụng không hỗ trợ CPU của màn hình xe. Hãy tải bản đúng kiến trúc (arm64-v8a hoặc armeabi-v7a)."},
	{"INSTALL_FAILED_OLDER_SDK", "Ứng dụng yêu cầu phiên bản Android mới hơn bản trên xe."},
	{"INSTALL_FAILED_MISSING_SPLIT", "Gói thiếu file split. Hãy tải lại bản XAPK/APKS đầy đủ."},
	{"INSTALL_FAILED_USER_RESTRICTED", "Hệ thống xe đang chặn cài qua ADB. Hãy bật cho phép cài qua USB/ADB trong tùy chọn nhà phát triển."},
	{"INSTALL_PARSE_FAILED_NO_CERTIFICATES", "File APK chưa được ký hoặc bị hỏng."},
	{"INSTALL_FAILED_INVALID_APK", "File APK bị hỏng hoặc không hợp lệ. Hãy tải lại."},
	{"INSTALL_FAILED_CONFLICTING_PROVIDER", "Trùng provider với một ứng dụng khác trên xe."},
	{"INSTALL_FAILED_DUPLICATE_PERMISSION", "Trùng quyền với một ứng dụng khác trên xe."},
}

func explainInstallError(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		text = "cài đặt thất bại"
	}
	for _, h := range installHints {
		if strings.Contains(text, h.code) {
			return fmt.Errorf("%s\n→ %s", text, h.hint)
		}
	}
	return errors.New(text)
}

func installSingleAPK(ctx context.Context, p string, opt installOptions) (string, error) {
	args := append([]string{"install"}, opt.flags()...)
	out, err := runADB(ctx, append(args, p)...)
	if !installFailed(out, err) {
		return out, nil
	}
	first := outputText(out, err)
	if definitiveFailure(first) || ctx.Err() != nil {
		return out, explainInstallError(first)
	}
	// Một số ROM đầu xe lỗi với streamed install: thử lại kiểu cũ (push + pm install).
	args = append([]string{"install", "--no-streaming"}, opt.flags()...)
	out, err = runADB(ctx, append(args, p)...)
	if !installFailed(out, err) {
		return out + " (chế độ tương thích)", nil
	}
	return out, explainInstallError(outputText(out, err))
}

type obbFile struct{ local, remote string }

// extractSplitPackage giải nén các APK và OBB trong gói vào một thư mục tạm.
func extractSplitPackage(p string) (dir string, apks []string, obbs []obbFile, err error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return "", nil, nil, err
	}
	defer zr.Close()

	// Gói .apks của bundletool có cả splits/ và standalones/; chỉ được cài một loại.
	hasSplitsDir := false
	for _, f := range zr.File {
		if strings.HasPrefix(strings.ToLower(filepath.ToSlash(f.Name)), "splits/") {
			hasSplitsDir = true
			break
		}
	}

	dir = filepath.Join(exeDir, "temp", fmt.Sprintf("xapk-%d", time.Now().UnixNano()))
	if err = os.MkdirAll(dir, 0755); err != nil {
		return "", nil, nil, err
	}
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := filepath.ToSlash(f.Name)
		low := strings.ToLower(name)
		isAPK := strings.HasSuffix(low, ".apk")
		obbIdx := strings.Index(low, "android/obb/")
		if !isAPK && obbIdx < 0 {
			continue
		}
		if isAPK && hasSplitsDir && strings.HasPrefix(low, "standalones/") {
			continue
		}
		target, ok := safeJoin(dir, name)
		if !ok {
			continue
		}
		if err = extractZipFile(f, target); err != nil {
			return dir, nil, nil, err
		}
		if isAPK {
			apks = append(apks, target)
		} else {
			obbs = append(obbs, obbFile{target, "/sdcard/Android/obb/" + name[obbIdx+len("android/obb/"):]})
		}
	}
	if len(apks) == 0 {
		return dir, nil, nil, errors.New("gói không chứa APK")
	}
	return dir, apks, obbs, nil
}

// safeJoin chống zip-slip: tên trong zip không được thoát ra ngoài dir.
func safeJoin(dir, name string) (string, bool) {
	if name == "" || strings.Contains(name, ":") || strings.HasPrefix(name, "/") {
		return "", false
	}
	target := filepath.Join(dir, filepath.FromSlash(name))
	rel, err := filepath.Rel(dir, target)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return target, true
}

func extractZipFile(f *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// Thứ tự quan trọng: tên dài kiểm tra trước (x86_64 trước x86, armeabi_v7a trước armeabi).
var knownABIs = []string{"arm64_v8a", "armeabi_v7a", "armeabi", "x86_64", "x86", "mips64", "mips"}

func normalizeABI(s string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "-", "_")
}

// splitABI trả về ABI của một split APK (config.arm64_v8a.apk, base-armeabi_v7a.apk...), hoặc "" nếu không phải split ABI.
func splitABI(file string) string {
	n := normalizeABI(strings.TrimSuffix(filepath.Base(file), filepath.Ext(file)))
	for _, abi := range knownABIs {
		if strings.HasSuffix(n, "."+abi) || strings.HasSuffix(n, "_"+abi) {
			return abi
		}
	}
	return ""
}

func deviceABIs(ctx context.Context) []string {
	s := prop(ctx, "ro.product.cpu.abilist")
	if s == "" {
		s = prop(ctx, "ro.product.cpu.abi")
	}
	var out []string
	for _, a := range strings.Split(s, ",") {
		if a = normalizeABI(a); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// filterSplitsForDevice chỉ giữ split ABI phù hợp nhất với CPU của xe (giống cách
// Google Play chọn), bỏ các split x86/mips... thừa làm cài lâu hoặc bị lỗi.
func filterSplitsForDevice(apks, abis []string) []string {
	if len(abis) == 0 {
		return apks
	}
	present := map[string]bool{}
	for _, a := range apks {
		if abi := splitABI(a); abi != "" {
			present[abi] = true
		}
	}
	if len(present) == 0 {
		return apks
	}
	best := ""
	for _, abi := range abis {
		if present[abi] {
			best = abi
			break
		}
	}
	if best == "" {
		return apks // không split nào khớp: để Package Manager báo lỗi rõ ràng
	}
	var out []string
	for _, a := range apks {
		if abi := splitABI(a); abi == "" || abi == best {
			out = append(out, a)
		}
	}
	return out
}

func installSplitPackage(ctx context.Context, p string, opt installOptions) (string, error) {
	dir, apks, obbs, err := extractSplitPackage(p)
	if dir != "" {
		defer os.RemoveAll(dir)
	}
	if err != nil {
		return "", err
	}
	apks = filterSplitsForDevice(apks, deviceABIs(ctx))

	var msg string
	if len(apks) == 1 {
		msg, err = installSingleAPK(ctx, apks[0], opt)
	} else {
		args := append([]string{"install-multiple"}, opt.flags()...)
		out, e := runADB(ctx, append(args, apks...)...)
		msg = out
		if installFailed(out, e) {
			text := outputText(out, e)
			if definitiveFailure(text) || ctx.Err() != nil {
				err = explainInstallError(text)
			} else {
				// Dự phòng cho ROM đầu xe không hỗ trợ install-multiple qua adb.
				msg, err = installViaPMSession(ctx, apks, opt)
			}
		}
	}
	if err != nil {
		return msg, err
	}
	msg = fmt.Sprintf("%s (%d APK)", strings.TrimSpace(msg), len(apks))
	for _, o := range obbs {
		if _, e := runADB(ctx, "push", o.local, o.remote); e != nil {
			return msg + "\nCài APK thành công nhưng copy OBB lỗi: " + e.Error(), e
		}
	}
	if len(obbs) > 0 {
		msg += fmt.Sprintf("\nĐã copy %d file OBB", len(obbs))
	}
	return msg, nil
}

var sessionRE = regexp.MustCompile(`\[(\d+)\]`)

const remoteInstallDir = "/data/local/tmp/gconnect-install"

// installViaPMSession: push các split lên xe rồi dùng pm install-create/write/commit.
func installViaPMSession(ctx context.Context, apks []string, opt installOptions) (string, error) {
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_, _ = shell(c, "rm -rf "+remoteInstallDir)
		cancel()
	}()
	if _, err := shell(ctx, "rm -rf "+remoteInstallDir+" && mkdir -p "+remoteInstallDir); err != nil {
		return "", explainInstallError(err.Error())
	}
	var total int64
	sizes := make([]int64, len(apks))
	remotes := make([]string, len(apks))
	for i, a := range apks {
		st, err := os.Stat(a)
		if err != nil {
			return "", err
		}
		sizes[i] = st.Size()
		total += st.Size()
		remotes[i] = fmt.Sprintf("%s/%d.apk", remoteInstallDir, i)
		if _, err := runADB(ctx, "push", a, remotes[i]); err != nil {
			return "", explainInstallError(err.Error())
		}
	}
	out, err := shell(ctx, "pm install-create "+strings.Join(opt.flags(), " ")+" -S "+strconv.FormatInt(total, 10))
	m := sessionRE.FindStringSubmatch(out)
	if err != nil || m == nil {
		return out, explainInstallError(outputText(out, err))
	}
	sid := m[1]
	for i := range apks {
		cmd := fmt.Sprintf("pm install-write -S %d %s split_%d %s", sizes[i], sid, i, remotes[i])
		if o, e := shell(ctx, cmd); installFailed(o, e) {
			_, _ = shell(ctx, "pm install-abandon "+sid)
			return o, explainInstallError(outputText(o, e))
		}
	}
	out, err = shell(ctx, "pm install-commit "+sid)
	if installFailed(out, err) {
		return out, explainInstallError(outputText(out, err))
	}
	return out + " (chế độ tương thích)", nil
}

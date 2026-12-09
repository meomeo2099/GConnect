package main

import (
	"errors"
	"net/http"
	"strings"
)

var (
	allowedHosts   = map[string]bool{"127.0.0.1:8341": true, "localhost:8341": true}
	allowedOrigins = map[string]bool{"http://127.0.0.1:8341": true, "http://localhost:8341": true}
)

// localGuard chặn trang web lạ gọi API ADB của GConnect:
//   - Host phải là 127.0.0.1/localhost (chống DNS rebinding).
//   - Với /api/: Origin (nếu có) phải là chính GConnect, và Sec-Fetch-Site không được là
//     cross-site/same-site. Nếu không có lớp này, một trang web bất kỳ có thể gửi
//     POST text/plain tới /api/shell hoặc /api/install-apk mà không cần CORS preflight.
func localGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHosts[strings.ToLower(r.Host)] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && !sameOriginRequest(r) {
			jsonErr(w, http.StatusForbidden, errors.New("đã chặn yêu cầu từ trang web khác"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func sameOriginRequest(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" && !allowedOrigins[strings.ToLower(o)] {
		return false
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return true
	}
	return false
}

// postOnly dùng cho mọi API có thay đổi trạng thái (cài app, reboot, shell...).
func postOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			jsonErr(w, http.StatusMethodNotAllowed, errors.New("POST only"))
			return
		}
		h(w, r)
	}
}

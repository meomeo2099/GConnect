package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type accessUIConfig struct {
	PasswordHash  string `json:"passwordHash"`
	SessionMinutes int    `json:"sessionMinutes"`
	BankName      string `json:"bankName"`
	AccountNo     string `json:"accountNo"`
	AccountName   string `json:"accountName"`
	QRURL         string `json:"qrUrl"`
}

func init() {
	if err := prepareAccessUI(); err != nil {
		log.Printf("access UI: %v", err)
	}
}

func hashAccessPassword(password string) string {
	s := sha256.Sum256([]byte(password))
	return hex.EncodeToString(s[:])
}

func defaultAccessUIConfig() accessUIConfig {
	return accessUIConfig{
		PasswordHash:   hashAccessPassword("GConnect@2026"),
		SessionMinutes: 60,
		BankName:       "MBBank",
		AccountNo:      "67777777778",
		AccountName:    "TRAN HUU TAI",
		QRURL:          "https://img.vietqr.io/image/MB-67777777778-qr_only.png",
	}
}

func normalizeAccessUIConfig(c accessUIConfig) accessUIConfig {
	d := defaultAccessUIConfig()
	if strings.TrimSpace(c.PasswordHash) == "" {
		c.PasswordHash = d.PasswordHash
	}
	if c.SessionMinutes < 1 || c.SessionMinutes > 120 {
		c.SessionMinutes = 60
	}
	if strings.TrimSpace(c.BankName) == "" {
		c.BankName = d.BankName
	}
	if strings.TrimSpace(c.AccountNo) == "" {
		c.AccountNo = d.AccountNo
	}
	if strings.TrimSpace(c.AccountName) == "" {
		c.AccountName = d.AccountName
	}
	if strings.TrimSpace(c.QRURL) == "" {
		c.QRURL = d.QRURL
	}
	return c
}

func prepareAccessUI() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	root := filepath.Dir(exe)
	configDir := filepath.Join(root, "config")
	publicDir := filepath.Join(root, "public")
	if err := os.MkdirAll(configDir, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(publicDir, 0755); err != nil {
		return err
	}

	accessPath := filepath.Join(configDir, "access.json")
	cfg := defaultAccessUIConfig()
	if b, err := os.ReadFile(accessPath); err == nil {
		if err := json.Unmarshal(b, &cfg); err != nil {
			return fmt.Errorf("đọc access.json: %w", err)
		}
	} else if os.IsNotExist(err) {
		b, _ := json.MarshalIndent(cfg, "", "  ")
		if err := os.WriteFile(accessPath, append(b, '\n'), 0644); err != nil {
			return err
		}
	} else {
		return err
	}
	cfg = normalizeAccessUIConfig(cfg)

	cfgJSON, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	// Bản PUBLISHER (chủ phát hành) không bị khóa màn hình; access-lock.js đọc biến này.
	edJSON, _ := json.Marshal(edition)
	js := "window.GCONNECT_ACCESS_CONFIG = " + string(cfgJSON) + ";\nwindow.GCONNECT_EDITION = " + string(edJSON) + ";\n"
	if err := os.WriteFile(filepath.Join(publicDir, "access-config.js"), []byte(js), 0644); err != nil {
		return err
	}

	indexPath := filepath.Join(publicDir, "index.html")
	b, err := os.ReadFile(indexPath)
	if err != nil {
		return nil
	}
	patched := patchIndexForAccess(string(b))
	if patched != string(b) {
		if err := os.WriteFile(indexPath, []byte(patched), 0644); err != nil {
			return err
		}
	}
	return nil
}

var uiVersionRE = regexp.MustCompile(`GConnect v[0-9][0-9.]* •`)

func patchIndexForAccess(html string) string {
	// Giữ cảnh báo pháp lý ở cuối nội dung chính theo mockup đã chốt.
	warningStart := strings.Index(html, "    <!-- SAFETY WARNING -->")
	donationStart := strings.Index(html, "    <!-- DONATION -->")
	if warningStart >= 0 && donationStart > warningStart {
		warningBlock := html[warningStart:donationStart]
		html = html[:warningStart] + html[donationStart:]
		if mainEnd := strings.Index(html, "  </main>"); mainEnd >= 0 {
			html = html[:mainEnd] + "\n" + warningBlock + html[mainEnd:]
		}
	}

	// Nhãn phiên bản trên giao diện luôn theo appVersion của bản build (ldflags), không hard-code.
	html = uiVersionRE.ReplaceAllString(html, "GConnect v"+appVersion+" •")

	if !strings.Contains(html, `src="/access-config.js"`) {
		inject := "\n<script src=\"/access-config.js\"></script>\n<script src=\"/access-lock.js\"></script>\n"
		if i := strings.LastIndex(html, "</body>"); i >= 0 {
			html = html[:i] + inject + html[i:]
		}
	}
	return html
}

//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const createNoWindow = 0x08000000

// prepareHiddenCommand prevents adb.exe/cmd.exe/scrcpy child console windows
// from flashing while keeping the native scrcpy SDL window visible.
func prepareHiddenCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}


func setConsoleTitle(title string) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("SetConsoleTitleW")
	ptr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	_, _, _ = proc.Call(uintptr(unsafe.Pointer(ptr)))
}


var consoleCtrlHandler uintptr

func installConsoleCloseHandler(cleanup func()) {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	setHandler := kernel32.NewProc("SetConsoleCtrlHandler")
	consoleCtrlHandler = syscall.NewCallback(func(ctrlType uintptr) uintptr {
		switch uint32(ctrlType) {
		case 0, 1, 2, 5, 6: // Ctrl+C, Ctrl+Break, Close, Logoff, Shutdown
			cleanup()
			os.Exit(0)
			return 1
		default:
			return 0
		}
	})
	_, _, _ = setHandler.Call(consoleCtrlHandler, 1)
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func forceKillBundledADB(paths []string) {
	var targets []string
	seen := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		if _, err := os.Stat(abs); err != nil {
			continue
		}
		key := strings.ToLower(filepath.Clean(abs))
		if !seen[key] {
			seen[key] = true
			targets = append(targets, filepath.Clean(abs))
		}
	}
	if len(targets) == 0 {
		return
	}

	quoted := make([]string, 0, len(targets))
	for _, p := range targets {
		quoted = append(quoted, psQuote(p))
	}
	script := "$targets=@(" + strings.Join(quoted, ",") + "); " +
		"Get-Process adb -ErrorAction SilentlyContinue | ForEach-Object { " +
		"try { $p=[IO.Path]::GetFullPath($_.Path); " +
		"if($targets -contains $p){ Stop-Process -Id $_.Id -Force -ErrorAction SilentlyContinue } } catch {} }"

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	prepareHiddenCommand(cmd)
	_ = cmd.Run()
}

//go:build windows

package main

import (
	"os"
	"os/exec"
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
		case 0, 1, 2, 5, 6:
			cleanup()
			os.Exit(0)
			return 1
		default:
			return 0
		}
	})
	_, _, _ = setHandler.Call(consoleCtrlHandler, 1)
}

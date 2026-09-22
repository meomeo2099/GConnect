//go:build windows

package main

import (
	"os/exec"
	"syscall"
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

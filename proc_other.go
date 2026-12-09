//go:build !windows

package main

import "os/exec"

func prepareHiddenCommand(cmd *exec.Cmd) {}

func setConsoleTitle(title string) {}

func installConsoleCloseHandler(cleanup func()) {}
func forceKillBundledADB(paths []string)        {}

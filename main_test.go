package main

import (
	"strings"
	"testing"
)

func TestChooseBrowseDirKeepsRequestedWhenItExists(t *testing.T) {
	exists := map[string]bool{
		"/sdcard/Download": true,
		"/sdcard":          true,
	}
	got, err := chooseBrowseDir("/sdcard/Download", func(p string) bool { return exists[p] })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "/sdcard/Download" {
		t.Fatalf("got %q, want /sdcard/Download", got)
	}
}

func TestChooseBrowseDirFallsBackToSdcard(t *testing.T) {
	exists := map[string]bool{
		"/sdcard/Download": false,
		"/sdcard":          true,
	}
	got, err := chooseBrowseDir("/sdcard/Download", func(p string) bool { return exists[p] })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "/sdcard" {
		t.Fatalf("got %q, want /sdcard", got)
	}
}

func TestChooseBrowseDirFallsBackToEmulated0(t *testing.T) {
	exists := map[string]bool{
		"/sdcard/Download":    false,
		"/sdcard":             false,
		"/storage/emulated/0": true,
	}
	got, err := chooseBrowseDir("/sdcard/Download", func(p string) bool { return exists[p] })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "/storage/emulated/0" {
		t.Fatalf("got %q, want /storage/emulated/0", got)
	}
}

func TestChooseBrowseDirFailsWhenStorageMissing(t *testing.T) {
	_, err := chooseBrowseDir("/sdcard/Download", func(string) bool { return false })
	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestFileListScriptDoesNotContainForcedExit2(t *testing.T) {
	s := buildFileListScript("/sdcard")
	if strings.Contains(s, "exit 2") {
		t.Fatalf("script must not contain forced exit 2: %s", s)
	}
}

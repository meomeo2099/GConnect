package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func resetTestDownloadState(t *testing.T) {
	t.Helper()
	oldExeDir := exeDir
	exeDir = t.TempDir()
	if err := os.MkdirAll(libraryDownloadDir(), 0755); err != nil {
		t.Fatal(err)
	}
	libraryJobsMu.Lock()
	libraryJobs = map[string]libraryDownloadJob{}
	libraryJobsMu.Unlock()
	t.Cleanup(func() {
		exeDir = oldExeDir
		libraryJobsMu.Lock()
		libraryJobs = map[string]libraryDownloadJob{}
		libraryJobsMu.Unlock()
	})
}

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

func TestDownloadAppToCacheStoresInsideAppFolder(t *testing.T) {
	resetTestDownloadState(t)
	body := strings.Repeat("A", 128*1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="Demo.apk"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	job, err := downloadAppToCache(context.Background(), appItem{
		ID:   "demo-app",
		Name: "Demo",
		URL:  srv.URL + "/download",
	})
	if err != nil {
		t.Fatalf("downloadAppToCache: %v", err)
	}
	if job.State != "ready" || job.Percent != 100 {
		t.Fatalf("unexpected job: %+v", job)
	}
	path, name, size, ok := findCachedPackage("demo-app")
	if !ok {
		t.Fatal("cached package not found")
	}
	if name != "Demo.apk" {
		t.Fatalf("name=%q, want Demo.apk", name)
	}
	if size != int64(len(body)) {
		t.Fatalf("size=%d, want %d", size, len(body))
	}
	wantDir := filepath.Clean(libraryDownloadDir())
	if filepath.Clean(filepath.Dir(path)) != wantDir {
		t.Fatalf("cache path %q not under %q", path, wantDir)
	}
}

func TestInstallCachedLibraryDeletesFileOnSuccess(t *testing.T) {
	resetTestDownloadState(t)
	path := filepath.Join(libraryDownloadDir(), libraryCachePrefix("demo")+"Demo.apk")
	if err := os.WriteFile(path, []byte("apk"), 0644); err != nil {
		t.Fatal(err)
	}

	msg, deleted, err := installCachedLibraryPackage(context.Background(), "demo", func(ctx context.Context, gotPath, gotName string) (string, error) {
		if gotPath != path {
			t.Fatalf("installer path=%q, want %q", gotPath, path)
		}
		if gotName != "Demo.apk" {
			t.Fatalf("installer name=%q", gotName)
		}
		return "Success", nil
	})
	if err != nil {
		t.Fatalf("installCachedLibraryPackage: %v", err)
	}
	if msg != "Success" || !deleted {
		t.Fatalf("msg=%q deleted=%v", msg, deleted)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cached apk still exists after success: %v", err)
	}
	if s := libraryJobSnapshot("demo"); s.State != "idle" {
		t.Fatalf("state=%q, want idle", s.State)
	}
}

func TestInstallCachedLibraryKeepsFileOnFailure(t *testing.T) {
	resetTestDownloadState(t)
	path := filepath.Join(libraryDownloadDir(), libraryCachePrefix("demo")+"Demo.apk")
	if err := os.WriteFile(path, []byte("apk"), 0644); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("Failure [INSTALL_FAILED_TEST]")

	_, deleted, err := installCachedLibraryPackage(context.Background(), "demo", func(context.Context, string, string) (string, error) {
		return "", wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err=%v, want %v", err, wantErr)
	}
	if deleted {
		t.Fatal("file must not be deleted on install failure")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("cached apk should remain after failure: %v", err)
	}
	if s := libraryJobSnapshot("demo"); s.State != "ready" {
		t.Fatalf("state=%q, want ready", s.State)
	}
}

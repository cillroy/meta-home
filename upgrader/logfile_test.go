package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingLogKeepsHistoryAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	first, err := openRotatingLog(dir, upgraderLogName, 1024, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Write([]byte("before-upgrade\n")); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := openRotatingLog(dir, upgraderLogName, 1024, 3)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	if _, err := second.Write([]byte("after-upgrade\n")); err != nil {
		t.Fatal(err)
	}

	body, err := os.ReadFile(filepath.Join(dir, upgraderLogName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if !strings.Contains(got, "before-upgrade") || !strings.Contains(got, "after-upgrade") {
		t.Fatalf("log lost history across reopen: %q", got)
	}
}

func TestConfigureLoggerWritesHostFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("META_HOME_UPGRADER_LOG_DIR", dir)
	logger, closer := configureLogger(true)
	if closer == nil {
		t.Fatal("expected a host log file")
	}
	t.Cleanup(func() { _ = closer.Close() })
	logger.Info("install finished", "version", "901")

	body, err := os.ReadFile(filepath.Join(dir, upgraderLogName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if !strings.Contains(got, `"msg":"install finished"`) || !strings.Contains(got, `"version":"901"`) {
		t.Fatalf("host log missing JSON line: %s", got)
	}
}

func TestConfigureLoggerHealthcheckSkipsHostFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("META_HOME_UPGRADER_LOG_DIR", dir)
	_, closer := configureLogger(false)
	if closer != nil {
		t.Fatal("healthcheck should not open the host log file")
	}
	if _, err := os.Stat(filepath.Join(dir, upgraderLogName)); !os.IsNotExist(err) {
		t.Fatalf("healthcheck created a log file, err=%v", err)
	}
}

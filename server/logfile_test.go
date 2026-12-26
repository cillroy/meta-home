package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotatingLogKeepsHistoryAcrossReopen(t *testing.T) {
	dir := t.TempDir()
	first, err := openRotatingLog(dir, metaHomeLogName, 1024, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Write([]byte("before-upgrade\n")); err != nil {
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := openRotatingLog(dir, metaHomeLogName, 1024, 3)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = second.Close() })
	if _, err := second.Write([]byte("after-upgrade\n")); err != nil {
		t.Fatal(err)
	}

	body, err := os.ReadFile(filepath.Join(dir, metaHomeLogName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if !strings.Contains(got, "before-upgrade") || !strings.Contains(got, "after-upgrade") {
		t.Fatalf("log lost history across reopen: %q", got)
	}
}

func TestRotatingLogRotatesAndDropsOldest(t *testing.T) {
	dir := t.TempDir()
	log, err := openRotatingLog(dir, metaHomeLogName, 20, 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = log.Close() })

	for _, line := range []string{"aaaaaaaaaaaaaaaaaaaa\n", "bbbbbbbbbbbbbbbbbbbb\n", "cccccccccccccccccccc\n", "dddddddddddddddddddd\n"} {
		if _, err := log.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}

	current, err := os.ReadFile(filepath.Join(dir, metaHomeLogName))
	if err != nil {
		t.Fatal(err)
	}
	if string(current) != "dddddddddddddddddddd\n" {
		t.Fatalf("current log = %q", current)
	}
	first, err := os.ReadFile(filepath.Join(dir, metaHomeLogName+".1"))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != "cccccccccccccccccccc\n" {
		t.Fatalf("rotated .1 = %q", first)
	}
	second, err := os.ReadFile(filepath.Join(dir, metaHomeLogName+".2"))
	if err != nil {
		t.Fatal(err)
	}
	if string(second) != "bbbbbbbbbbbbbbbbbbbb\n" {
		t.Fatalf("rotated .2 = %q", second)
	}
	if _, err := os.Stat(filepath.Join(dir, metaHomeLogName+".3")); !os.IsNotExist(err) {
		t.Fatalf("expected oldest rotation to be removed, stat err=%v", err)
	}
}

func TestConfigureLoggerWritesHostFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("META_HOME_LOG_DIR", dir)
	logger, closer := configureLogger(0, true)
	if closer == nil {
		t.Fatal("expected a host log file")
	}
	t.Cleanup(func() { _ = closer.Close() })
	logger.Info("upgrade survived", "actionId", "porch_lights_on")

	body, err := os.ReadFile(filepath.Join(dir, metaHomeLogName))
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	if !strings.Contains(got, `"msg":"upgrade survived"`) || !strings.Contains(got, `"actionId":"porch_lights_on"`) {
		t.Fatalf("host log missing JSON line: %s", got)
	}
	if strings.Contains(got, "unlock voice") {
		t.Fatalf("host log included unexpected secret text: %s", got)
	}
}

func TestConfigureLoggerHealthcheckSkipsHostFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("META_HOME_LOG_DIR", dir)
	_, closer := configureLogger(0, false)
	if closer != nil {
		t.Fatal("healthcheck should not open the host log file")
	}
	if _, err := os.Stat(filepath.Join(dir, metaHomeLogName)); !os.IsNotExist(err) {
		t.Fatalf("healthcheck created a log file, err=%v", err)
	}
}

func TestConfigureLoggerFallsBackWhenDirectoryIsUnusable(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocked, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("META_HOME_LOG_DIR", blocked)
	logger, closer := configureLogger(0, true)
	if closer != nil {
		t.Fatal("unusable log directory should not open a file")
	}
	logger.Info("stdout only")
}

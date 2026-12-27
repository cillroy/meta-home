package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateEnvFileRecordsTheBuildAndKeepsOtherSecrets(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	original := "CLOUDFLARE_TUNNEL_TOKEN=keep-me\r\nMETA_HOME_IMAGE_VERSION=4\r\nMETA_HOME_IMAGE_REF=${META_HOME_IMAGE_VERSION}\r\nALEXA_PROXY_IMAGE_REF=example.azurecr.io/meta-home-alexaproxy:4\r\nMETA_HOME_UPGRADER_IMAGE_REF=example.azurecr.io/meta-home-upgrader:4\r\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := updateEnvFile(path, "example.azurecr.io", "meta-home", "meta-home-alexaproxy", "meta-home-upgrader", "9"); err != nil {
		t.Fatal(err)
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(updated)
	if !strings.Contains(text, "CLOUDFLARE_TUNNEL_TOKEN=keep-me") ||
		!strings.Contains(text, "META_HOME_IMAGE_VERSION=9") ||
		!strings.Contains(text, "META_HOME_IMAGE_REF=${META_HOME_IMAGE_VERSION}") ||
		!strings.Contains(text, "ALEXA_PROXY_IMAGE_REF=example.azurecr.io/meta-home-alexaproxy:9") ||
		!strings.Contains(text, "META_HOME_UPGRADER_IMAGE_REF=example.azurecr.io/meta-home-upgrader:9") ||
		!strings.Contains(text, "META_HOME_VERSION=9") ||
		!strings.Contains(text, "META_HOME_BUILD_ID=9") ||
		!strings.Contains(text, "\r\n") {
		t.Fatalf("env file:\n%s", text)
	}
	backups, err := filepath.Glob(path + ".bak-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups = %#v err=%v", backups, err)
	}
}

func TestUpdateEnvFileLeavesTheUpdaterRefUntilTheUpdaterMoves(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	original := "META_HOME_IMAGE_REF=example.azurecr.io/meta-home:4\nALEXA_PROXY_IMAGE_REF=example.azurecr.io/meta-home-alexaproxy:4\nMETA_HOME_UPGRADER_IMAGE_REF=example.azurecr.io/meta-home-upgrader:4\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := updateEnvFile(path, "example.azurecr.io", "meta-home", "meta-home-alexaproxy", "", "9"); err != nil {
		t.Fatal(err)
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(updated)
	if !strings.Contains(text, "META_HOME_IMAGE_REF=example.azurecr.io/meta-home:9") ||
		!strings.Contains(text, "ALEXA_PROXY_IMAGE_REF=example.azurecr.io/meta-home-alexaproxy:9") ||
		!strings.Contains(text, "META_HOME_UPGRADER_IMAGE_REF=example.azurecr.io/meta-home-upgrader:4") {
		t.Fatalf("env file:\n%s", text)
	}
}

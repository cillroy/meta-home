package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdminCanSaveAutoUpdateWithoutCallingAlexa(t *testing.T) {
	srv, _, identityToken, _, _ := newAdminTestServer(t)
	srv.cfg.Adapter = &fakeAdapter{devicesErr: ErrProviderAuthRequired}
	h := srv.Routes()

	put := httptest.NewRequest(http.MethodPut, "/v1/admin/settings", strings.NewReader(`{"autoUpdate":true}`))
	put.Header.Set("Content-Type", "application/json")
	put.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, put)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"autoUpdate":true`) {
		t.Fatalf("save auto-update failed: %d %s", rec.Code, rec.Body)
	}
	saved, err := os.ReadFile(srv.cfg.SettingsConfigPath)
	if err != nil || !strings.Contains(string(saved), `"autoUpdate": true`) {
		t.Fatalf("settings file unexpected: %v %s", err, saved)
	}

	get := httptest.NewRequest(http.MethodGet, "/v1/admin/releases", nil)
	get.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"autoUpdate":true`) {
		t.Fatalf("releases did not report auto-update: %d %s", rec.Code, rec.Body)
	}
}

func TestAutoUpdateInstallsOnlyWhenEnabledAndNewer(t *testing.T) {
	var posts int
	var gotVersion string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer shared-secret" {
			t.Errorf("missing upgrader token")
		}
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"builds":["9","8"],"latest":"9","job":{"status":"idle"}}`))
			return
		}
		posts++
		var body struct {
			Version string `json:"version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotVersion = body.Version
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"version":"9","status":"installing"}`))
	}))
	defer upstream.Close()

	srv := newAutoUpdateTestServer(t, "8", true, upstream.URL)
	srv.maybeAutoUpdate(context.Background())
	if posts != 1 || gotVersion != "latest" {
		t.Fatalf("enabled newer build posts=%d version=%s", posts, gotVersion)
	}

	posts = 0
	srv.cfg.Version = "9"
	srv.maybeAutoUpdate(context.Background())
	if posts != 0 {
		t.Fatalf("current build should not reinstall, posts=%d", posts)
	}

	posts = 0
	srv.cfg.Version = "8"
	srv.settingsMu.Lock()
	srv.settings.AutoUpdate = false
	srv.settingsMu.Unlock()
	srv.maybeAutoUpdate(context.Background())
	if posts != 0 {
		t.Fatalf("disabled auto-update posts=%d", posts)
	}

	posts = 0
	srv.settingsMu.Lock()
	srv.settings.AutoUpdate = true
	srv.settingsMu.Unlock()
	srv.cfg.Version = "dev"
	srv.maybeAutoUpdate(context.Background())
	if posts != 0 {
		t.Fatalf("dev build should not auto-update, posts=%d", posts)
	}
}

func TestAutoUpdateDoesNotRunWhenUpgraderIsOff(t *testing.T) {
	srv, _, _, _, _ := newAdminTestServer(t)
	srv.settings.AutoUpdate = true
	srv.cfg.Version = "8"
	srv.maybeAutoUpdate(context.Background())
}

func newAutoUpdateTestServer(t *testing.T, version string, autoUpdate bool, upstreamURL string) *Server {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "actions.json")
	if err := os.WriteFile(configPath, []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	settings := emptySettings()
	settings.AutoUpdate = autoUpdate
	srv := NewServer(ServerConfig{
		Catalog: catalog, ActionConfigPath: configPath, Settings: settings,
		SettingsConfigPath: filepath.Join(dir, "settings.json"),
		Adapter:            &fakeAdapter{}, Version: version, IdempotencyTTL: time.Minute,
		UpgraderURL: "http://upgrader:8080", UpgraderToken: "shared-secret",
	})
	srv.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	srv.upgraderClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		clone := r.Clone(r.Context())
		clone.URL.Scheme = "http"
		clone.URL.Host = strings.TrimPrefix(upstreamURL, "http://")
		return http.DefaultTransport.RoundTrip(clone)
	})}
	return srv
}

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

func newAdminTestServer(t *testing.T) (*Server, string, string, string, string) {
	t.Helper()
	key := testKey(t)
	dir := t.TempDir()
	jwksPath := filepath.Join(dir, "certs.json")
	writeJWKS(t, jwksPath, "kid-1", &key.PublicKey)
	access := mustAccess(t, jwksPath)

	configPath := filepath.Join(dir, "actions.json")
	if err := os.WriteFile(configPath, []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(ServerConfig{
		Catalog: catalog, ActionConfigPath: configPath, SettingsConfigPath: filepath.Join(dir, "settings.json"),
		AdminEmail: "admin@example.com",
		Adapter:    &fakeAdapter{}, AllowedClientIDs: []string{"client-1"}, Version: "test",
		Access: access, IdempotencyTTL: time.Minute,
	})
	srv.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	identityToken := signAccessJWT(t, key, "kid-1", map[string]any{
		"type": "app", "aud": []string{access.aud}, "iss": access.issuer,
		"exp": srv.now().Add(time.Hour).Unix(), "email": "admin@example.com",
		"sub": "user-1",
	})
	otherIdentityToken := signAccessJWT(t, key, "kid-1", map[string]any{
		"type": "app", "aud": []string{access.aud}, "iss": access.issuer,
		"exp": srv.now().Add(time.Hour).Unix(), "email": "other@example.com",
		"sub": "user-2",
	})
	serviceToken := signAccessJWT(t, key, "kid-1", map[string]any{
		"type": "app", "aud": []string{access.aud}, "iss": access.issuer,
		"exp": srv.now().Add(time.Hour).Unix(), "common_name": "client-1",
		"email": "admin@example.com", "sub": "",
	})
	return srv, configPath, identityToken, otherIdentityToken, serviceToken
}

func TestAdminCatalogRequiresAllowlistedCloudflareIdentity(t *testing.T) {
	srv, _, identityToken, otherIdentityToken, serviceToken := newAdminTestServer(t)
	h := srv.Routes()

	page := httptest.NewRequest(http.MethodGet, "/admin", nil)
	pageRec := httptest.NewRecorder()
	h.ServeHTTP(pageRec, page)
	if pageRec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 for admin page without Cloudflare assertion, got %d", pageRec.Code)
	}

	page = httptest.NewRequest(http.MethodGet, "/admin", nil)
	page.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	pageRec = httptest.NewRecorder()
	h.ServeHTTP(pageRec, page)
	if pageRec.Code != http.StatusOK ||
		!strings.Contains(pageRec.Body.String(), "Manage home actions") ||
		!strings.Contains(pageRec.Body.String(), "Running build test") ||
		!strings.Contains(pageRec.Body.String(), "Server build") ||
		!strings.Contains(pageRec.Body.String(), `id="install-latest"`) ||
		!strings.Contains(pageRec.Body.String(), `id="auto-update"`) ||
		!strings.Contains(pageRec.Body.String(), `id="show-other-builds"`) ||
		!strings.Contains(pageRec.Body.String(), `id="release-select"`) ||
		!strings.Contains(pageRec.Body.String(), `id="device-table"`) ||
		!strings.Contains(pageRec.Body.String(), `id="default-echo"`) ||
		!strings.Contains(pageRec.Body.String(), `id="unlock-voice-code"`) ||
		!strings.Contains(pageRec.Body.String(), `id="provider-diagnostics"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-list"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-table"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-filter"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-from"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-to"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-presets"`) ||
		!strings.Contains(pageRec.Body.String(), `data-range="30m"`) ||
		!strings.Contains(pageRec.Body.String(), `data-range="week"`) ||
		!strings.Contains(pageRec.Body.String(), `class="diag-column-filters"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-action"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-client"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-http"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-outcome"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-call-menu"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-outcome-menu"`) ||
		!strings.Contains(pageRec.Body.String(), `aria-multiselectable="true"`) ||
		!strings.Contains(pageRec.Body.String(), `data-select-all="call"`) ||
		!strings.Contains(pageRec.Body.String(), `id="diagnostics-active-filters"`) ||
		!strings.Contains(pageRec.Body.String(), `id="clear-diagnostics-filters"`) ||
		!strings.Contains(pageRec.Body.String(), `data-sort="at"`) ||
		!strings.Contains(pageRec.Body.String(), `id="copy-diagnostics"`) ||
		!strings.Contains(pageRec.Body.String(), `id="admin-toast"`) ||
		!strings.Contains(pageRec.Body.String(), `class="diag-table-bar"`) ||
		!strings.Contains(pageRec.Body.String(), "Cloudflare client ID") ||
		strings.Contains(pageRec.Body.String(), "{{META_HOME_VERSION}}") ||
		!strings.Contains(pageRec.Body.String(), "Visual builder") ||
		!strings.Contains(pageRec.Body.String(), `id="settings-panel"`) ||
		!strings.Contains(pageRec.Body.String(), `class="admin-toolbar"`) ||
		!strings.Contains(pageRec.Body.String(), `data-theme-choice="dark"`) ||
		strings.Contains(pageRec.Body.String(), `id="theme-heading"`) ||
		!strings.Contains(pageRec.Body.String(), "Home server") ||
		!strings.Contains(pageRec.Body.String(), `id="update-banner"`) ||
		!strings.Contains(pageRec.Body.String(), `title="Unlock"`) ||
		!strings.Contains(pageRec.Body.String(), `title="Close"`) ||
		!strings.Contains(pageRec.Body.String(), `title="Phrases"`) ||
		!strings.Contains(pageRec.Body.String(), `title="Delete"`) ||
		!strings.Contains(pageRec.Body.String(), `/admin/theme.js`) {
		t.Fatalf("admin page did not load for Access identity: %d %s", pageRec.Code, pageRec.Body)
	}

	page = httptest.NewRequest(http.MethodGet, "/admin", nil)
	page.Header.Set("Cf-Access-Jwt-Assertion", otherIdentityToken)
	pageRec = httptest.NewRecorder()
	h.ServeHTTP(pageRec, page)
	if pageRec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for non-allowlisted identity, got %d", pageRec.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/v1/admin/actions", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200 for allowlisted identity without a bearer token, got %d %s", rec.Code, rec.Body)
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/admin/actions", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", otherIdentityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for non-allowlisted identity, got %d", rec.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/admin/actions", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", serviceToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for service token with matching email claim, got %d", rec.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/admin/actions", nil)
	request.Header.Set("Cf-Access-Authenticated-User-Email", "admin@example.com")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 when caller only spoofs an email header, got %d", rec.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/actions", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("admin identity must not authorize normal client API, got %d", rec.Code)
	}
}

func TestAdminCatalogSavePersistsAndReloadsActions(t *testing.T) {
	srv, configPath, identityToken, _, serviceToken := newAdminTestServer(t)
	h := srv.Routes()

	get := httptest.NewRequest(http.MethodGet, "/v1/admin/actions", nil)
	get.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, get)
	if getRec.Code != http.StatusOK || !strings.Contains(getRec.Body.String(), "turn on porch lights") {
		t.Fatalf("admin export failed: %d %s", getRec.Code, getRec.Body)
	}

	updated := strings.Replace(testConfig, `"porch lights on"`, `"front porch on"`, 1)
	put := httptest.NewRequest(http.MethodPut, "/v1/admin/actions", strings.NewReader(updated))
	put.Header.Set("Content-Type", "application/json")
	put.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	putRec := httptest.NewRecorder()
	h.ServeHTTP(putRec, put)
	if putRec.Code != http.StatusOK {
		t.Fatalf("admin save failed: %d %s", putRec.Code, putRec.Body)
	}

	saved, err := os.ReadFile(configPath)
	if err != nil || !strings.Contains(string(saved), `"front porch on"`) {
		t.Fatalf("config was not persisted: %v %s", err, saved)
	}

	list := httptest.NewRequest(http.MethodGet, "/v1/actions", nil)
	list.Header.Set("Cf-Access-Jwt-Assertion", serviceToken)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, list)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"front porch on"`) {
		t.Fatalf("live action catalog did not update: %d %s", listRec.Code, listRec.Body)
	}
}

func TestAdminCatalogRejectsInvalidImportWithoutChangingCurrentConfig(t *testing.T) {
	srv, configPath, identityToken, _, _ := newAdminTestServer(t)
	h := srv.Routes()
	original, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}

	put := httptest.NewRequest(http.MethodPut, "/v1/admin/actions", strings.NewReader(`{"version":99,"actions":{}}`))
	put.Header.Set("Content-Type", "application/json")
	put.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, put)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for invalid import, got %d %s", rec.Code, rec.Body)
	}

	after, err := os.ReadFile(configPath)
	if err != nil || string(after) != string(original) {
		t.Fatalf("invalid import changed config: %v", err)
	}
	if _, ok := srv.currentCatalog().Actions["porch_lights_on"]; !ok {
		t.Fatal("invalid import changed the live catalog")
	}
}

func TestAdminCatalogRejectsOversizedImport(t *testing.T) {
	srv, _, identityToken, _, _ := newAdminTestServer(t)
	body := strings.Repeat(" ", maxActionConfigBytes+1)
	request := httptest.NewRequest(http.MethodPut, "/v1/admin/actions", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec := httptest.NewRecorder()
	srv.Routes().ServeHTTP(rec, request)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413 for oversized import, got %d", rec.Code)
	}
}

func TestAdminSettingsRequireAllowlistedIdentity(t *testing.T) {
	srv, _, identityToken, otherIdentityToken, serviceToken := newAdminTestServer(t)
	h := srv.Routes()

	request := httptest.NewRequest(http.MethodGet, "/v1/admin/settings", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 without assertion, got %d", rec.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/admin/settings", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", otherIdentityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for other identity, got %d", rec.Code)
	}

	request = httptest.NewRequest(http.MethodGet, "/v1/admin/settings", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", serviceToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 for service token, got %d", rec.Code)
	}

	_ = identityToken
}

func TestAdminCanSaveHouseholdDefaultEcho(t *testing.T) {
	key := testKey(t)
	dir := t.TempDir()
	jwksPath := filepath.Join(dir, "certs.json")
	writeJWKS(t, jwksPath, "kid-1", &key.PublicKey)
	access := mustAccess(t, jwksPath)
	configPath := filepath.Join(dir, "actions.json")
	if err := os.WriteFile(configPath, []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	device := EchoDevice{ID: echoDeviceID("serial-1"), Name: "Kitchen Echo", Online: true, Serial: "serial-1"}
	settingsPath := filepath.Join(dir, "settings.json")
	srv := NewServer(ServerConfig{
		Catalog: catalog, ActionConfigPath: configPath, SettingsConfigPath: settingsPath,
		AdminEmail: "admin@example.com", Adapter: &fakeAdapter{devices: []EchoDevice{device}},
		AllowedClientIDs: []string{"client-1"}, Version: "test", Access: access, IdempotencyTTL: time.Minute,
	})
	srv.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	identityToken := signAccessJWT(t, key, "kid-1", map[string]any{
		"type": "app", "aud": []string{access.aud}, "iss": access.issuer,
		"exp": srv.now().Add(time.Hour).Unix(), "email": "admin@example.com", "sub": "user-1",
	})
	h := srv.Routes()

	put := httptest.NewRequest(http.MethodPut, "/v1/admin/settings", strings.NewReader(`{"defaultDeviceId":"`+device.ID+`"}`))
	put.Header.Set("Content-Type", "application/json")
	put.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, put)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), device.ID) {
		t.Fatalf("save default failed: %d %s", rec.Code, rec.Body)
	}
	saved, err := os.ReadFile(settingsPath)
	if err != nil || !strings.Contains(string(saved), device.ID) || strings.Contains(string(saved), "serial-1") {
		t.Fatalf("settings file unexpected: %v %s", err, saved)
	}

	get := httptest.NewRequest(http.MethodGet, "/v1/admin/settings", nil)
	get.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Kitchen Echo"`) ||
		!strings.Contains(rec.Body.String(), device.ID) || strings.Contains(rec.Body.String(), "serial-1") {
		t.Fatalf("admin settings response unexpected: %d %s", rec.Code, rec.Body)
	}
}

func TestAdminCanSaveUnlockVoiceCodeWithoutReturningIt(t *testing.T) {
	key := testKey(t)
	dir := t.TempDir()
	jwksPath := filepath.Join(dir, "certs.json")
	writeJWKS(t, jwksPath, "kid-1", &key.PublicKey)
	access := mustAccess(t, jwksPath)
	configPath := filepath.Join(dir, "actions.json")
	if err := os.WriteFile(configPath, []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseCatalog([]byte(testConfig))
	if err != nil {
		t.Fatal(err)
	}
	device := EchoDevice{ID: echoDeviceID("serial-1"), Name: "Kitchen Echo", Online: true, Serial: "serial-1"}
	settingsPath := filepath.Join(dir, "settings.json")
	srv := NewServer(ServerConfig{
		Catalog: catalog, ActionConfigPath: configPath, SettingsConfigPath: settingsPath,
		AdminEmail: "admin@example.com", Adapter: &fakeAdapter{devices: []EchoDevice{device}},
		AllowedClientIDs: []string{"client-1"}, Version: "test", Access: access, IdempotencyTTL: time.Minute,
	})
	srv.now = func() time.Time { return time.Unix(1_700_000_000, 0) }
	identityToken := signAccessJWT(t, key, "kid-1", map[string]any{
		"type": "app", "aud": []string{access.aud}, "iss": access.issuer,
		"exp": srv.now().Add(time.Hour).Unix(), "email": "admin@example.com", "sub": "user-1",
	})
	h := srv.Routes()

	put := httptest.NewRequest(http.MethodPut, "/v1/admin/settings", strings.NewReader(`{"unlockVoiceCode":"1357"}`))
	put.Header.Set("Content-Type", "application/json")
	put.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, put)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unlockVoiceCodeSet":true`) || strings.Contains(rec.Body.String(), "1357") {
		t.Fatalf("save code failed: %d %s", rec.Code, rec.Body)
	}

	put = httptest.NewRequest(http.MethodPut, "/v1/admin/settings", strings.NewReader(`{"defaultDeviceId":"`+device.ID+`"}`))
	put.Header.Set("Content-Type", "application/json")
	put.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, put)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), device.ID) || strings.Contains(rec.Body.String(), "1357") {
		t.Fatalf("save default after code failed: %d %s", rec.Code, rec.Body)
	}

	saved, err := os.ReadFile(settingsPath)
	if err != nil || !strings.Contains(string(saved), `"unlockVoiceCode": "1357"`) || !strings.Contains(string(saved), device.ID) {
		t.Fatalf("settings file unexpected: %v %s", err, saved)
	}

	get := httptest.NewRequest(http.MethodGet, "/v1/admin/settings", nil)
	get.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, get)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"unlockVoiceCodeSet":true`) ||
		strings.Contains(rec.Body.String(), "1357") || strings.Contains(rec.Body.String(), `"unlockVoiceCode":`) {
		t.Fatalf("admin settings leaked the code: %d %s", rec.Code, rec.Body)
	}

	js := httptest.NewRequest(http.MethodGet, "/admin/app.js", nil)
	js.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, js)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "1357") ||
		!strings.Contains(rec.Body.String(), `savedMask = "****"`) ||
		!strings.Contains(rec.Body.String(), `copy-diagnostics`) ||
		!strings.Contains(rec.Body.String(), `admin-toast`) ||
		!strings.Contains(rec.Body.String(), `showToast`) ||
		!strings.Contains(rec.Body.String(), `diagnostics-filter`) ||
		!strings.Contains(rec.Body.String(), `diagnostics-from`) ||
		!strings.Contains(rec.Body.String(), `diagnostics-presets`) ||
		!strings.Contains(rec.Body.String(), `createColumnFilter`) ||
		!strings.Contains(rec.Body.String(), `matchesQuery`) ||
		!strings.Contains(rec.Body.String(), `selectFilterValue`) ||
		!strings.Contains(rec.Body.String(), `toggleFilterValue`) ||
		!strings.Contains(rec.Body.String(), `clearColumnFilter`) ||
		!strings.Contains(rec.Body.String(), `data-sort`) ||
		!strings.Contains(rec.Body.String(), `event.clientId`) ||
		!strings.Contains(rec.Body.String(), `autoUpdate`) ||
		!strings.Contains(rec.Body.String(), `navigator.clipboard`) ||
		!strings.Contains(rec.Body.String(), `rowAction(phrasesButton, "Phrases")`) ||
		!strings.Contains(rec.Body.String(), `rowAction(remove, "Delete")`) {
		t.Fatalf("admin script leaked the code: %d", rec.Code)
	}

	bad := httptest.NewRequest(http.MethodPut, "/v1/admin/settings", strings.NewReader(`{"unlockVoiceCode":"12"}`))
	bad.Header.Set("Content-Type", "application/json")
	bad.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for short code, got %d %s", rec.Code, rec.Body)
	}
}

func TestAdminFontRequiresAllowlistedIdentity(t *testing.T) {
	srv, _, identityToken, _, _ := newAdminTestServer(t)
	h := srv.Routes()

	missing := httptest.NewRequest(http.MethodGet, "/admin/font/instrument-sans-400.woff2", nil)
	missingRec := httptest.NewRecorder()
	h.ServeHTTP(missingRec, missing)
	if missingRec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 for font without Cloudflare assertion, got %d", missingRec.Code)
	}

	font := httptest.NewRequest(http.MethodGet, "/admin/font/instrument-sans-400.woff2", nil)
	font.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	fontRec := httptest.NewRecorder()
	h.ServeHTTP(fontRec, font)
	if fontRec.Code != http.StatusOK || fontRec.Header().Get("Content-Type") != "font/woff2" || fontRec.Body.Len() < 1000 {
		t.Fatalf("admin font did not load: %d %s %d", fontRec.Code, fontRec.Header().Get("Content-Type"), fontRec.Body.Len())
	}
	if !strings.Contains(fontRec.Header().Get("Content-Security-Policy"), "font-src 'self'") {
		t.Fatalf("font response missing font-src: %s", fontRec.Header().Get("Content-Security-Policy"))
	}

	unknown := httptest.NewRequest(http.MethodGet, "/admin/font/not-a-font.woff2", nil)
	unknown.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	unknownRec := httptest.NewRecorder()
	h.ServeHTTP(unknownRec, unknown)
	if unknownRec.Code != http.StatusNotFound {
		t.Fatalf("want 404 for unknown font, got %d", unknownRec.Code)
	}
}

func TestAdminThemeRequiresAllowlistedIdentity(t *testing.T) {
	srv, _, identityToken, _, _ := newAdminTestServer(t)
	h := srv.Routes()

	missing := httptest.NewRequest(http.MethodGet, "/admin/theme.js", nil)
	missingRec := httptest.NewRecorder()
	h.ServeHTTP(missingRec, missing)
	if missingRec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 for theme script without Cloudflare assertion, got %d", missingRec.Code)
	}

	theme := httptest.NewRequest(http.MethodGet, "/admin/theme.js", nil)
	theme.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	themeRec := httptest.NewRecorder()
	h.ServeHTTP(themeRec, theme)
	if themeRec.Code != http.StatusOK || !strings.Contains(themeRec.Header().Get("Content-Type"), "javascript") ||
		!strings.Contains(themeRec.Body.String(), "meta-home-theme") {
		t.Fatalf("admin theme script did not load: %d %s", themeRec.Code, themeRec.Body.String())
	}
}

func TestAdminDiagnosticsRequireAllowlistedIdentityAndOmitSecrets(t *testing.T) {
	srv, _, identityToken, otherIdentityToken, serviceToken := newAdminTestServer(t)
	adapter := srv.cfg.Adapter.(*fakeAdapter)
	adapter.recordDiagnostic(withDiagnosticAction(context.Background(), "front_door_unlock"), "front_door_unlock", "history", 502, ErrProviderRateLimited)
	srv.diagnostics.add(providerDiagnostic{
		ActionID:      "front_door_unlock",
		Call:          "history",
		Status:        502,
		Outcome:       "provider_rate_limited",
		ProviderError: "history API error 429: rejected 1357",
	})
	h := srv.Routes()

	denied := httptest.NewRequest(http.MethodGet, "/v1/admin/diagnostics", nil)
	deniedRec := httptest.NewRecorder()
	h.ServeHTTP(deniedRec, denied)
	if deniedRec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 without assertion, got %d", deniedRec.Code)
	}

	for _, token := range []string{otherIdentityToken, serviceToken} {
		request := httptest.NewRequest(http.MethodGet, "/v1/admin/diagnostics", nil)
		request.Header.Set("Cf-Access-Jwt-Assertion", token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, request)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("want 403 for non-admin identity, got %d %s", rec.Code, rec.Body)
		}
	}

	request := httptest.NewRequest(http.MethodGet, "/v1/admin/diagnostics", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, request)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200 for administrator, got %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if strings.Contains(body, "1357") || strings.Contains(body, "serial-1") || strings.Contains(body, "unlock the front door") {
		t.Fatalf("diagnostics leaked a secret: %s", body)
	}
	var parsed struct {
		Events []providerDiagnostic `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Events) == 0 || parsed.Events[0].Call != "history" || parsed.Events[0].Status != 502 ||
		!strings.Contains(parsed.Events[0].ProviderError, "[redacted]") {
		t.Fatalf("events=%+v", parsed.Events)
	}
	if strings.Contains(body, "client-secret") || strings.Contains(strings.ToLower(body), "token") {
		t.Fatalf("diagnostics leaked a credential: %s", body)
	}

	client := httptest.NewRequest(http.MethodGet, "/v1/actions", nil)
	client.Header.Set("CF-Access-Client-Id", "client-1")
	clientRec := httptest.NewRecorder()
	h.ServeHTTP(clientRec, client)
	if strings.Contains(clientRec.Body.String(), "history API error") || strings.Contains(clientRec.Body.String(), "provider_rate_limited") {
		t.Fatalf("client endpoint returned diagnostics: %s", clientRec.Body)
	}
}

func TestNormalizeAdminEmail(t *testing.T) {
	got, err := normalizeAdminEmail(" Admin@Example.com ")
	if err != nil || got != "admin@example.com" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := normalizeAdminEmail("Admin <admin@example.com>"); err == nil {
		t.Fatal("expected display-name email to be rejected")
	}
}

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminReleasesStayOffUntilTheUpgraderIsConfigured(t *testing.T) {
	srv, _, identityToken, _, _ := newAdminTestServer(t)
	request := httptest.NewRequest(http.MethodGet, "/v1/admin/releases", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	recorder := httptest.NewRecorder()
	srv.Routes().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"enabled":false`) || !strings.Contains(recorder.Body.String(), `"currentVersion":"test"`) || !strings.Contains(recorder.Body.String(), `"autoUpdate":false`) {
		t.Fatalf("disabled releases = %d %s", recorder.Code, recorder.Body)
	}

	post := httptest.NewRequest(http.MethodPost, "/v1/admin/releases", strings.NewReader(`{"version":"latest"}`))
	post.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	recorder = httptest.NewRecorder()
	srv.Routes().ServeHTTP(recorder, post)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("install while disabled = %d", recorder.Code)
	}
}

func TestAdminReleasesProxyOnlyForTheAdministrator(t *testing.T) {
	var gotAuth, gotVersion string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"builds":["9","8"],"latest":"9","job":{"status":"idle"}}`))
			return
		}
		var body struct {
			Version string `json:"version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotVersion = body.Version
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"version":"9","status":"installing"}`))
	}))
	defer upstream.Close()

	srv, _, identityToken, otherToken, _ := newAdminTestServer(t)
	srv.cfg.UpgraderURL = "http://upgrader:8080"
	srv.cfg.UpgraderToken = "shared-secret"
	if validUpgraderURL(upstream.URL) {
		t.Fatal("an arbitrary upstream must not be accepted as the upgrader")
	}
	srv.upgraderClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		clone := r.Clone(r.Context())
		clone.URL.Scheme = "http"
		clone.URL.Host = strings.TrimPrefix(upstream.URL, "http://")
		return http.DefaultTransport.RoundTrip(clone)
	})}

	denied := httptest.NewRequest(http.MethodGet, "/v1/admin/releases", nil)
	denied.Header.Set("Cf-Access-Jwt-Assertion", otherToken)
	recorder := httptest.NewRecorder()
	srv.Routes().ServeHTTP(recorder, denied)
	if recorder.Code != http.StatusForbidden || gotAuth != "" {
		t.Fatalf("other identity = %d", recorder.Code)
	}

	request := httptest.NewRequest(http.MethodGet, "/v1/admin/releases", nil)
	request.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	recorder = httptest.NewRecorder()
	srv.Routes().ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"enabled":true`) || !strings.Contains(recorder.Body.String(), `"currentVersion":"test"`) || !strings.Contains(recorder.Body.String(), `"latest":"9"`) || !strings.Contains(recorder.Body.String(), `"autoUpdate":false`) {
		t.Fatalf("releases = %d %s", recorder.Code, recorder.Body)
	}
	if gotAuth != "Bearer shared-secret" {
		t.Fatal("upgrader token was not forwarded")
	}

	install := httptest.NewRequest(http.MethodPost, "/v1/admin/releases", strings.NewReader(`{"version":"latest"}`))
	install.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	recorder = httptest.NewRecorder()
	srv.Routes().ServeHTTP(recorder, install)
	if recorder.Code != http.StatusAccepted || gotVersion != "latest" {
		t.Fatalf("install = %d version=%s body=%s", recorder.Code, gotVersion, recorder.Body)
	}

	bad := httptest.NewRequest(http.MethodPost, "/v1/admin/releases", strings.NewReader(`{"version":"latest;rm"}`))
	bad.Header.Set("Cf-Access-Jwt-Assertion", identityToken)
	recorder = httptest.NewRecorder()
	srv.Routes().ServeHTTP(recorder, bad)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("bad version = %d", recorder.Code)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

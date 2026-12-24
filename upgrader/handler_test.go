package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReleasesRequireTheUpgraderToken(t *testing.T) {
	deploy := &deployer{job: job{Status: "idle"}, engine: &fakeEngine{}, reg: &registry{}}
	handler := newHandler("secret-token", deploy)

	request := httptest.NewRequest(http.MethodGet, "/v1/releases", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", recorder.Code)
	}

	request = httptest.NewRequest(http.MethodPost, "/v1/releases", strings.NewReader(`{"version":"latest"}`))
	request.Header.Set("Authorization", "Bearer wrong")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("post status = %d", recorder.Code)
	}

	health := httptest.NewRequest(http.MethodGet, "/v1/health", nil)
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, health)
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), `"status":"ok"`) {
		t.Fatalf("health = %d %s", recorder.Code, recorder.Body)
	}
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

func validUpgraderURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.User != nil {
		return false
	}
	if parsed.Scheme != "http" || parsed.Hostname() != "upgrader" {
		return false
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	return parsed.Path == "" || parsed.Path == "/"
}

func (s *Server) upgraderEnabled() bool {
	return validUpgraderURL(s.cfg.UpgraderURL) && strings.TrimSpace(s.cfg.UpgraderToken) != ""
}

func (s *Server) handleAdminReleases(w http.ResponseWriter, r *http.Request) {
	if !s.upgraderEnabled() {
		if r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, map[string]any{
				"enabled":        false,
				"currentVersion": s.cfg.Version,
				"autoUpdate":     s.currentSettings().AutoUpdate,
			})
			return
		}
		writeError(w, http.StatusNotFound, "", "not_found", "Remote update is not configured.")
		return
	}
	var body []byte
	if r.Method == http.MethodPost {
		var err error
		body, err = io.ReadAll(io.LimitReader(r.Body, 2048))
		if err != nil {
			writeError(w, http.StatusBadRequest, "", "invalid_request", "Choose a published build number.")
			return
		}
		var request struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &request) != nil || !validReleaseVersion(request.Version) {
			writeError(w, http.StatusBadRequest, "", "invalid_request", "Choose a published build number.")
			return
		}
		slog.Info("remote install requested", "version", strings.TrimSpace(request.Version))
	}
	s.proxyUpgrader(w, r, body)
}

func validReleaseVersion(version string) bool {
	version = strings.TrimSpace(version)
	if version == "latest" {
		return true
	}
	if version == "" || len(version) > 12 {
		return false
	}
	for _, r := range version {
		if r < '0' || r > '9' {
			return false
		}
	}
	return version[0] != '0'
}

func (s *Server) proxyUpgrader(w http.ResponseWriter, r *http.Request, body []byte) {
	status, payload, err := s.upgraderRequest(r.Context(), r.Method, body)
	if err != nil {
		writeError(w, http.StatusBadGateway, "", "upgrader_unavailable", "Remote update is unavailable.")
		return
	}
	if r.Method == http.MethodGet && status == http.StatusOK {
		var decoded map[string]any
		if json.Unmarshal(payload, &decoded) == nil {
			decoded["enabled"] = true
			decoded["currentVersion"] = s.cfg.Version
			decoded["autoUpdate"] = s.currentSettings().AutoUpdate
			writeJSON(w, http.StatusOK, decoded)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(payload)
}

func (s *Server) upgraderRequest(ctx context.Context, method string, body []byte) (int, []byte, error) {
	endpoint := strings.TrimRight(strings.TrimSpace(s.cfg.UpgraderURL), "/") + "/v1/releases"
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.UpgraderToken)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.upgraderClient.Do(req)
	if err != nil {
		slog.Error("upgrader request failed", "err", err)
		return 0, nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, payload, nil
}

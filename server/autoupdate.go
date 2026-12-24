package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	autoUpdateStartupDelay   = 20 * time.Second
	autoUpdateInterval       = 15 * time.Minute
	autoUpdateFailureBackoff = time.Hour
)

func (s *Server) StartAutoUpdate(ctx context.Context) {
	if !s.upgraderEnabled() {
		return
	}
	go s.runAutoUpdate(ctx)
}

func (s *Server) kickAutoUpdate() {
	if s.autoUpdateKick == nil {
		return
	}
	select {
	case s.autoUpdateKick <- struct{}{}:
	default:
	}
}

func (s *Server) runAutoUpdate(ctx context.Context) {
	timer := time.NewTimer(autoUpdateStartupDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.maybeAutoUpdate(ctx)
			timer.Reset(autoUpdateInterval)
		case <-s.autoUpdateKick:
			s.maybeAutoUpdate(ctx)
		}
	}
}

func (s *Server) maybeAutoUpdate(ctx context.Context) {
	if !s.upgraderEnabled() || !s.currentSettings().AutoUpdate {
		return
	}
	current, currentOK := numericBuild(s.cfg.Version)
	if !currentOK {
		slog.Info("automatic server update skipped", "reason", "running build is not a published number")
		return
	}

	s.autoUpdateMu.Lock()
	defer s.autoUpdateMu.Unlock()

	status, payload, err := s.upgraderRequest(ctx, http.MethodGet, nil)
	if err != nil || status != http.StatusOK {
		slog.Error("automatic server update check failed", "status", status, "err", err)
		return
	}
	var listed struct {
		Latest string `json:"latest"`
		Job    struct {
			Status  string `json:"status"`
			Version string `json:"version"`
		} `json:"job"`
	}
	if json.Unmarshal(payload, &listed) != nil {
		slog.Error("automatic server update check failed", "reason", "upgrader list was not valid")
		return
	}
	if listed.Job.Status == "installing" {
		return
	}
	latest, latestOK := numericBuild(listed.Latest)
	if !latestOK || latest <= current {
		return
	}
	if s.autoFailedFor == listed.Latest && s.now().Sub(s.autoFailedAt) < autoUpdateFailureBackoff {
		return
	}

	body, err := json.Marshal(map[string]string{"version": "latest"})
	if err != nil {
		return
	}
	slog.Info("automatic server update requested", "from", s.cfg.Version, "to", listed.Latest)
	status, payload, err = s.upgraderRequest(ctx, http.MethodPost, body)
	if err != nil {
		s.autoFailedFor = listed.Latest
		s.autoFailedAt = s.now()
		slog.Error("automatic server update failed", "err", err)
		return
	}
	if status == http.StatusOK || status == http.StatusAccepted {
		s.autoFailedFor = ""
		s.autoFailedAt = time.Time{}
		return
	}
	if status == http.StatusConflict {
		return
	}
	s.autoFailedFor = listed.Latest
	s.autoFailedAt = s.now()
	slog.Error("automatic server update failed", "status", status)
}

func numericBuild(version string) (int, bool) {
	version = strings.TrimSpace(version)
	if !validReleaseVersion(version) || version == "latest" {
		return 0, false
	}
	n, err := strconv.Atoi(version)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

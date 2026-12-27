package main

import (
	"bufio"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const diagnosticsFileName = "provider-diagnostics.json"

type persistedDiagnostics struct {
	Events []providerDiagnostic `json:"events"`
}

type diagnosticLogLine struct {
	Time          string `json:"time"`
	Msg           string `json:"msg"`
	ActionID      string `json:"actionId"`
	ClientID      string `json:"clientId"`
	Status        int    `json:"status"`
	Outcome       string `json:"outcome"`
	ProviderError string `json:"providerError"`
}

func openProviderDiagnostics(dir string, limit int, now func() time.Time) *providerDiagnostics {
	d := newProviderDiagnostics(limit, now)
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return d
	}
	d.path = filepath.Join(dir, diagnosticsFileName)
	if err := d.load(); err != nil {
		slog.Warn("admin diagnostics persistence unavailable", "path", d.path, "err", err)
		d.path = ""
		return d
	}
	if len(d.events) == 0 {
		d.events = reconstructDiagnosticsFromLogs(dir, d.limit)
		d.persistLocked()
	}
	if d.path != "" {
		slog.Info("admin diagnostics persistence enabled", "path", d.path, "events", len(d.events))
	}
	return d
}

func (d *providerDiagnostics) load() error {
	if d == nil || d.path == "" {
		return nil
	}
	raw, err := os.ReadFile(d.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var stored persistedDiagnostics
	if err := json.Unmarshal(raw, &stored); err != nil {
		return err
	}
	d.events = sanitizeDiagnostics(stored.Events, d.limit)
	return nil
}

func (d *providerDiagnostics) persistLocked() {
	if d == nil || d.path == "" {
		return
	}
	raw, err := json.MarshalIndent(persistedDiagnostics{Events: d.events}, "", "  ")
	if err != nil {
		slog.Warn("admin diagnostics could not be encoded", "err", err)
		return
	}
	raw = append(raw, '\n')
	if err := writeDiagnosticsAtomic(d.path, raw); err != nil {
		slog.Warn("admin diagnostics could not be saved", "path", d.path, "err", err)
	}
}

func writeDiagnosticsAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".diagnostics-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func reconstructDiagnosticsFromLogs(dir string, limit int) []providerDiagnostic {
	var events []providerDiagnostic
	for _, path := range diagnosticLogPaths(dir) {
		events = append(events, readDiagnosticLogFile(path)...)
	}
	return sanitizeDiagnostics(events, limit)
}

func diagnosticLogPaths(dir string) []string {
	paths := make([]string, 0, defaultLogKeep+1)
	for i := defaultLogKeep; i >= 1; i-- {
		paths = append(paths, filepath.Join(dir, metaHomeLogName+"."+strconv.Itoa(i)))
	}
	return append(paths, filepath.Join(dir, metaHomeLogName))
}

func readDiagnosticLogFile(path string) []providerDiagnostic {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	var events []providerDiagnostic
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		if event, ok := diagnosticFromLogLine(scanner.Bytes()); ok {
			events = append(events, event)
		}
	}
	return events
}

func diagnosticFromLogLine(raw []byte) (providerDiagnostic, bool) {
	var line diagnosticLogLine
	if err := json.Unmarshal(raw, &line); err != nil {
		return providerDiagnostic{}, false
	}
	call := diagnosticCallFromLog(line.Msg)
	if call == "" {
		return providerDiagnostic{}, false
	}
	at := strings.TrimSpace(line.Time)
	if at == "" {
		return providerDiagnostic{}, false
	}
	outcome := strings.TrimSpace(line.Outcome)
	if outcome == "" {
		outcome = "unknown"
	}
	return providerDiagnostic{
		At:            at,
		ActionID:      strings.TrimSpace(line.ActionID),
		ClientID:      strings.TrimSpace(line.ClientID),
		Call:          call,
		Status:        line.Status,
		Outcome:       outcome,
		ProviderError: redactProviderError(line.ProviderError),
	}, true
}

func diagnosticCallFromLog(msg string) string {
	switch strings.TrimSpace(msg) {
	case "alexaproxy command", "alexaproxy command failed":
		return "command"
	case "alexaproxy history", "alexaproxy history failed":
		return "history"
	default:
		return ""
	}
}

func sanitizeDiagnostics(events []providerDiagnostic, limit int) []providerDiagnostic {
	if limit <= 0 {
		limit = providerDiagnosticLimit
	}
	out := make([]providerDiagnostic, 0, len(events))
	for _, event := range events {
		event.ActionID = strings.TrimSpace(event.ActionID)
		event.ClientID = strings.TrimSpace(event.ClientID)
		event.Call = strings.TrimSpace(event.Call)
		event.Outcome = strings.TrimSpace(event.Outcome)
		event.ProviderError = redactProviderError(event.ProviderError)
		if event.Call == "" || event.At == "" {
			continue
		}
		out = append(out, event)
	}
	if len(out) > limit {
		out = append([]providerDiagnostic(nil), out[len(out)-limit:]...)
	}
	return out
}

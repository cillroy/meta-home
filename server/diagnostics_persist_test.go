package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProviderDiagnosticsSurviveReload(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 27, 17, 0, 0, 0, time.UTC)
	first := openProviderDiagnostics(dir, 40, func() time.Time { return now })
	first.add(providerDiagnostic{
		ActionID:      "front_door_unlock",
		ClientID:      "client-1",
		Call:          "command",
		Status:        200,
		Outcome:       "ok",
		ProviderError: "history API error 429: rejected 1357",
	})

	second := openProviderDiagnostics(dir, 40, func() time.Time { return now.Add(time.Minute) })
	got := second.list()
	if len(got) != 1 {
		t.Fatalf("reloaded events = %+v", got)
	}
	if got[0].ActionID != "front_door_unlock" || got[0].ClientID != "client-1" || got[0].Call != "command" {
		t.Fatalf("reloaded event = %+v", got[0])
	}
	if strings.Contains(got[0].ProviderError, "1357") || !strings.Contains(got[0].ProviderError, "[redacted]") {
		t.Fatalf("reloaded diagnostics leaked a code: %+v", got[0])
	}
}

func TestProviderDiagnosticsReconstructFromHostLogs(t *testing.T) {
	dir := t.TempDir()
	log := strings.Join([]string{
		`{"time":"2026-12-27T17:49:28Z","level":"INFO","msg":"file logging enabled","path":"/app/logs/meta-home.log"}`,
		`{"time":"2026-12-27T17:49:40Z","level":"INFO","msg":"alexaproxy command","actionId":"porch_lights_on","clientId":"client-9","status":200,"outcome":"ok","target":"turn on the porch"}`,
		`{"time":"2026-12-27T17:49:41Z","level":"INFO","msg":"alexaproxy history","actionId":"porch_lights_on","clientId":"client-9","status":502,"outcome":"provider_rate_limited","providerError":"history API error 429: code 2468"}`,
		`{"time":"2026-12-27T17:49:42Z","level":"INFO","msg":"meta-home listening","version":"894"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, metaHomeLogName), []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}

	diag := openProviderDiagnostics(dir, 40, time.Now)
	got := diag.list()
	if len(got) != 2 {
		t.Fatalf("reconstructed events = %+v", got)
	}
	if got[0].Call != "history" || got[0].Status != 502 || got[0].ClientID != "client-9" {
		t.Fatalf("newest reconstructed event = %+v", got[0])
	}
	if got[1].Call != "command" || got[1].ActionID != "porch_lights_on" {
		t.Fatalf("older reconstructed event = %+v", got[1])
	}
	if strings.Contains(got[0].ProviderError, "2468") {
		t.Fatalf("reconstructed diagnostics leaked a code: %+v", got[0])
	}
	if _, err := os.Stat(filepath.Join(dir, diagnosticsFileName)); err != nil {
		t.Fatalf("expected reconstructed diagnostics to be saved: %v", err)
	}
}

func TestProviderDiagnosticsStayInMemoryWithoutLogDir(t *testing.T) {
	diag := openProviderDiagnostics("", 40, time.Now)
	diag.add(providerDiagnostic{Call: "command", Outcome: "ok"})
	if diag.path != "" {
		t.Fatalf("unexpected persist path %q", diag.path)
	}
	if len(diag.list()) != 1 {
		t.Fatalf("in-memory events = %+v", diag.list())
	}
}

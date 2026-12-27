package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEnsureMetaHomeLogPersistenceAddsMissingBindAndEnv(t *testing.T) {
	doc := &inspectDoc{}
	doc.Config.Env = []string{"KEEP=yes"}
	doc.Config.Labels = map[string]string{
		"com.docker.compose.project.working_dir": `C:\Users\culle\meta-home`,
	}
	doc.HostConfig = json.RawMessage(`{"Binds":["C:\\Users\\culle\\meta-home\\config:/app/config","C:\\Users\\culle\\meta-home\\cloudflare:/app/cloudflare:ro"]}`)

	if err := ensureMetaHomeLogPersistence(doc, serviceHome); err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Binds []string `json:"Binds"`
	}
	if err := json.Unmarshal(doc.HostConfig, &cfg); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, bind := range cfg.Binds {
		if bind == `C:\Users\culle\meta-home\logs:/app/logs` {
			found = true
		}
	}
	if !found {
		t.Fatalf("host config = %s", doc.HostConfig)
	}
	joined := strings.Join(doc.Config.Env, "\n")
	if !strings.Contains(joined, "META_HOME_LOG_DIR=/app/logs") || !strings.Contains(joined, "KEEP=yes") {
		t.Fatalf("env = %s", joined)
	}
}

func TestEnsureMetaHomeLogPersistenceLeavesAlexaproxyUnchanged(t *testing.T) {
	doc := &inspectDoc{}
	doc.Config.Env = []string{"KEEP=yes"}
	doc.HostConfig = json.RawMessage(`{"Binds":["alexaproxy-state:/data"]}`)
	if err := ensureMetaHomeLogPersistence(doc, serviceAlexa); err != nil {
		t.Fatal(err)
	}
	if string(doc.HostConfig) != `{"Binds":["alexaproxy-state:/data"]}` {
		t.Fatalf("host config = %s", doc.HostConfig)
	}
	if strings.Join(doc.Config.Env, ",") != "KEEP=yes" {
		t.Fatalf("env = %v", doc.Config.Env)
	}
}

func TestSplitBindHandlesWindowsSources(t *testing.T) {
	source, dest := splitBind(`C:\Users\culle\meta-home\config:/app/config`)
	if source != `C:\Users\culle\meta-home\config` || dest != "/app/config" {
		t.Fatalf("source=%q dest=%q", source, dest)
	}
	source, dest = splitBind(`/host/cloudflare:/app/cloudflare:ro`)
	if source != "/host/cloudflare" || dest != "/app/cloudflare" {
		t.Fatalf("source=%q dest=%q", source, dest)
	}
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeEngine struct {
	running      string
	images       map[string]string
	pulls        []string
	swaps        []string
	failWaitFor  string
	restored     []string
	removed      []string
	pruneCalls   int
	pruneRemoved int
	pruneErr     error
	prunedRepos  []string
	prunedKeep   []string
	pruneDone    chan struct{}
}

func (f *fakeEngine) CurrentImage(_ context.Context, _, service string) (string, error) {
	if f.images != nil {
		if tag, ok := f.images[service]; ok {
			return tag, nil
		}
	}
	return f.running, nil
}

func (f *fakeEngine) Pull(_ context.Context, image string) error {
	f.pulls = append(f.pulls, image)
	return nil
}

func (f *fakeEngine) Swap(_ context.Context, _, service, image string, _ map[string]string) (swapResult, error) {
	f.swaps = append(f.swaps, service+"="+image)
	return swapResult{NewID: service + "-new", PreviousID: service + "-old", PreviousName: service}, nil
}

func (f *fakeEngine) WaitRunning(_ context.Context, id string, _ bool) error {
	if f.failWaitFor != "" && id == f.failWaitFor {
		return errors.New("unhealthy")
	}
	return nil
}

func (f *fakeEngine) Restore(_ context.Context, result swapResult) error {
	f.restored = append(f.restored, result.PreviousID)
	return nil
}

func (f *fakeEngine) DiscardPrevious(_ context.Context, result swapResult) error {
	f.removed = append(f.removed, result.PreviousID)
	return nil
}

func (f *fakeEngine) PruneOldImages(_ context.Context, repositories, keepRefs []string) (int, error) {
	f.pruneCalls++
	f.prunedRepos = append([]string{}, repositories...)
	f.prunedKeep = append([]string{}, keepRefs...)
	if f.pruneErr != nil {
		return 0, f.pruneErr
	}
	if f.pruneDone != nil {
		close(f.pruneDone)
	}
	return f.pruneRemoved, nil
}

func TestInstallRestoresBothServicesWhenMetaHomeStaysUnhealthy(t *testing.T) {
	engine := &fakeEngine{failWaitFor: "meta-home-new"}
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("META_HOME_VERSION=4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deploy := &deployer{project: "meta-home", login: "example.azurecr.io", envFile: envFile, engine: engine}
	_, err := deploy.install(context.Background(), "9")
	if err == nil || err.Error() != "Meta Home did not become healthy, so the previous build was restored" {
		t.Fatalf("err = %v", err)
	}
	if len(engine.pulls) != 2 || engine.swaps[0] != "alexaproxy=example.azurecr.io/meta-home-alexaproxy:9" || engine.swaps[1] != "meta-home=example.azurecr.io/meta-home:9" {
		t.Fatalf("pulls=%v swaps=%v", engine.pulls, engine.swaps)
	}
	if len(engine.restored) != 2 || len(engine.removed) != 0 || engine.pruneCalls != 0 {
		t.Fatalf("restored=%v removed=%v prune=%d", engine.restored, engine.removed, engine.pruneCalls)
	}
	text, _ := os.ReadFile(envFile)
	if string(text) != "META_HOME_VERSION=4\n" {
		t.Fatalf("env changed:\n%s", text)
	}
}

func TestBeginRejectsASecondInstallAndATagOnlyOneRepositoryHas(t *testing.T) {
	engine := &fakeEngine{running: "4", pruneDone: make(chan struct{})}
	deploy := &deployer{project: "meta-home", login: "example.azurecr.io", engine: engine, job: job{Status: "installing", Version: "8"}}
	if _, _, err := deploy.begin(context.Background(), "latest"); !errors.Is(err, errBusy) {
		t.Fatalf("busy err = %v", err)
	}

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "registry-token"})
			return
		}
		tags := []map[string]string{{"name": "4", "createdTime": "2026-12-16T18:00:00Z"}, {"name": "9", "createdTime": "2026-12-16T19:00:00Z"}}
		if strings.Contains(r.URL.Path, "alexaproxy") {
			tags = []map[string]string{{"name": "4", "createdTime": "2026-12-16T18:04:00Z"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tags": tags})
	}))
	defer server.Close()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	reg := newRegistry(parsed.Hostname(), "user", "secret", registryAPIACR)
	reg.baseURL = server.URL
	client := server.Client()
	client.CheckRedirect = reg.client.CheckRedirect
	reg.client = client
	deploy.reg = reg
	deploy.job.Status = "idle"
	if _, _, err := deploy.begin(context.Background(), "9"); !errors.Is(err, errNotShared) {
		t.Fatalf("missing tag err = %v", err)
	}
	if _, status, err := deploy.begin(context.Background(), "4"); err != nil || status != "already" {
		t.Fatalf("already status=%s err=%v", status, err)
	}
	select {
	case <-engine.pruneDone:
	case <-time.After(2 * time.Second):
		t.Fatal("already-running install did not remove older local images")
	}
	if !sameRefs(engine.prunedKeep, []string{
		"example.azurecr.io/meta-home:4",
		"example.azurecr.io/meta-home-alexaproxy:4",
		"example.azurecr.io/meta-home-upgrader:4",
	}) {
		t.Fatalf("keep = %v", engine.prunedKeep)
	}
}

func TestInstallRemovesOlderLocalImagesAfterTheNewBuildIsHealthy(t *testing.T) {
	engine := &fakeEngine{
		images:       map[string]string{serviceUpgrader: "3"},
		pruneRemoved: 2,
	}
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("META_HOME_VERSION=4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	deploy := &deployer{
		project:   "meta-home",
		login:     "example.azurecr.io",
		namespace: "operator",
		envFile:   envFile,
		engine:    engine,
	}
	message, err := deploy.install(context.Background(), "9")
	if err != nil {
		t.Fatal(err)
	}
	if message != "Build 9 is running. Older local copies were removed." {
		t.Fatalf("message = %q", message)
	}
	if len(engine.removed) != 2 {
		t.Fatalf("containers removed = %v", engine.removed)
	}
	wantKeep := []string{
		"example.azurecr.io/operator/meta-home:9",
		"example.azurecr.io/operator/meta-home-alexaproxy:9",
		"example.azurecr.io/operator/meta-home-upgrader:3",
	}
	if !sameRefs(engine.prunedKeep, wantKeep) {
		t.Fatalf("keep = %v", engine.prunedKeep)
	}
	wantRepos := []string{
		"example.azurecr.io/operator/meta-home",
		"example.azurecr.io/operator/meta-home-alexaproxy",
		"example.azurecr.io/operator/meta-home-upgrader",
	}
	if !sameRefs(engine.prunedRepos, wantRepos) {
		t.Fatalf("repos = %v", engine.prunedRepos)
	}
}

func sameRefs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

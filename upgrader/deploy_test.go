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
	"sync"
	"testing"
	"time"
)

type fakeEngine struct {
	mu           sync.Mutex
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
	replaceImage string
	replaceDone  chan struct{}
	cleanupCalls int
}

func (f *fakeEngine) CurrentImage(_ context.Context, _, service string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.images != nil {
		if tag, ok := f.images[service]; ok {
			return tag, nil
		}
	}
	return f.running, nil
}

func (f *fakeEngine) Pull(_ context.Context, image string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pulls = append(f.pulls, image)
	return nil
}

func (f *fakeEngine) Swap(_ context.Context, _, service, image string, _ map[string]string) (swapResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.swaps = append(f.swaps, service+"="+image)
	if f.images == nil {
		f.images = map[string]string{}
	}
	f.images[service] = imageTag(image)
	f.running = imageTag(image)
	return swapResult{NewID: service + "-new", PreviousID: service + "-old", PreviousName: service}, nil
}

func (f *fakeEngine) WaitRunning(_ context.Context, id string, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failWaitFor != "" && id == f.failWaitFor {
		return errors.New("unhealthy")
	}
	return nil
}

func (f *fakeEngine) Restore(_ context.Context, result swapResult) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.restored = append(f.restored, result.PreviousID)
	return nil
}

func (f *fakeEngine) DiscardPrevious(_ context.Context, result swapResult) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, result.PreviousID)
	return nil
}

func (f *fakeEngine) StartUpgraderReplace(_ context.Context, _, image, _ string) error {
	f.mu.Lock()
	f.replaceImage = image
	done := f.replaceDone
	f.mu.Unlock()
	if done != nil {
		close(done)
	}
	return nil
}

func (f *fakeEngine) CleanupLeftovers(_ context.Context, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleanupCalls++
	return nil
}

func (f *fakeEngine) PruneOldImages(_ context.Context, repositories, keepRefs []string) (int, error) {
	f.mu.Lock()
	f.pruneCalls++
	f.prunedRepos = append([]string{}, repositories...)
	f.prunedKeep = append([]string{}, keepRefs...)
	err := f.pruneErr
	removed := f.pruneRemoved
	done := f.pruneDone
	f.mu.Unlock()
	if err != nil {
		return 0, err
	}
	if done != nil {
		close(done)
	}
	return removed, nil
}

func (f *fakeEngine) snapshot() fakeEngine {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeEngine{
		running:      f.running,
		images:       f.images,
		pulls:        append([]string{}, f.pulls...),
		swaps:        append([]string{}, f.swaps...),
		failWaitFor:  f.failWaitFor,
		restored:     append([]string{}, f.restored...),
		removed:      append([]string{}, f.removed...),
		pruneCalls:   f.pruneCalls,
		pruneRemoved: f.pruneRemoved,
		pruneErr:     f.pruneErr,
		prunedRepos:  append([]string{}, f.prunedRepos...),
		prunedKeep:   append([]string{}, f.prunedKeep...),
		replaceImage: f.replaceImage,
		cleanupCalls: f.cleanupCalls,
	}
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
	got := engine.snapshot()
	if !sameRefs(got.prunedKeep, []string{
		"example.azurecr.io/meta-home:4",
		"example.azurecr.io/meta-home-alexaproxy:4",
		"example.azurecr.io/meta-home-upgrader:4",
	}) {
		t.Fatalf("keep = %v", got.prunedKeep)
	}
	if got.cleanupCalls == 0 {
		t.Fatal("already-running install did not clean leftover containers")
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
	if engine.replaceImage != "" {
		t.Fatalf("upgrader replace started without a published updater tag: %s", engine.replaceImage)
	}
}

func TestInstallStartsUpgraderReplaceWhenTheMatchingUpdaterTagExists(t *testing.T) {
	engine := &fakeEngine{
		images: map[string]string{serviceHome: "4", serviceAlexa: "4", serviceUpgrader: "3"},
	}
	dir := t.TempDir()
	envFile := filepath.Join(dir, ".env")
	if err := os.WriteFile(envFile, []byte("META_HOME_VERSION=4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "registry-token"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tags": []map[string]string{{"name": "9", "createdTime": "2026-12-16T19:00:00Z"}}})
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
	deploy := &deployer{
		project: "meta-home",
		login:   "example.azurecr.io",
		envFile: envFile,
		engine:  engine,
		reg:     reg,
	}
	message, err := deploy.install(context.Background(), "9")
	if err != nil {
		t.Fatal(err)
	}
	if message != "Build 9 is running. The updater is moving to that build." {
		t.Fatalf("message = %q", message)
	}
	if engine.replaceImage != "example.azurecr.io/meta-home-upgrader:9" {
		t.Fatalf("replace image = %q", engine.replaceImage)
	}
	if !strings.Contains(strings.Join(engine.pulls, "\n"), "example.azurecr.io/meta-home-upgrader:9") {
		t.Fatalf("pulls = %v", engine.pulls)
	}
	text, _ := os.ReadFile(envFile)
	if strings.Contains(string(text), "META_HOME_UPGRADER_IMAGE_REF=") {
		t.Fatalf("upgrader ref was recorded before the updater replacement finished:\n%s", text)
	}
}

func TestAlreadyCurrentInstallCatchesTheUpdaterUp(t *testing.T) {
	engine := &fakeEngine{
		images:      map[string]string{serviceHome: "9", serviceAlexa: "9", serviceUpgrader: "3"},
		pruneDone:   make(chan struct{}),
		replaceDone: make(chan struct{}),
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "registry-token"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tags": []map[string]string{{"name": "9", "createdTime": "2026-12-16T19:00:00Z"}}})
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
	deploy := &deployer{
		project: "meta-home",
		login:   "example.azurecr.io",
		engine:  engine,
		reg:     reg,
		job:     job{Status: "idle"},
	}
	if _, status, err := deploy.begin(context.Background(), "9"); err != nil || status != "already" {
		t.Fatalf("status=%s err=%v", status, err)
	}
	select {
	case <-engine.pruneDone:
	case <-time.After(2 * time.Second):
		t.Fatal("already-running install did not finish cleanup")
	}
	select {
	case <-engine.replaceDone:
	case <-time.After(5 * time.Second):
		t.Fatal("already-running install did not start the updater replacement")
	}
	if got := engine.snapshot(); got.replaceImage != "example.azurecr.io/meta-home-upgrader:9" {
		t.Fatalf("replace image = %q", got.replaceImage)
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

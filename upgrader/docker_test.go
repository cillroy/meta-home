package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestSplitImageAllowsOnlyNumberedMetaHomeRepositories(t *testing.T) {
	if _, _, ok := splitImage("example.azurecr.io/meta-home:41"); !ok {
		t.Fatal("expected numbered meta-home image")
	}
	for _, image := range []string{
		"example.azurecr.io/meta-home:latest",
		"example.azurecr.io/other:41",
		"docker.io/library/alpine:41",
	} {
		if _, _, ok := splitImage(image); ok {
			t.Fatalf("accepted %s", image)
		}
	}
	if _, _, ok := splitImage("example.azurecr.io/meta-home-alexaproxy:41"); !ok {
		t.Fatal("expected numbered alexaproxy image")
	}
	if _, _, ok := splitImage("example.azurecr.io/meta-home-upgrader:41"); !ok {
		t.Fatal("expected numbered upgrader image")
	}
	if imageAllowedForService("example.azurecr.io", "meta-home", "example.azurecr.io/meta-home-upgrader:41") {
		t.Fatal("upgrader image must not install as meta-home")
	}
}

type fakeBox struct {
	ID      string
	Name    string
	Image   string
	Status  string
	Health  string
	Env     []string
	Network string
}

func TestSwapReplacesTheContainerWithoutDroppingItsNetwork(t *testing.T) {
	var mu sync.Mutex
	boxes := map[string]*fakeBox{
		"old": {
			ID: "old", Name: "meta-home-meta-home-1", Image: "example.azurecr.io/meta-home:4",
			Status: "running", Health: "healthy", Env: []string{"META_HOME_VERSION=4", "KEEP=yes"},
			Network: "meta-home_frontend",
		},
	}
	var created map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/containers/json":
			var listed []map[string]any
			for _, box := range boxes {
				listed = append(listed, map[string]any{
					"Id": box.ID, "Names": []string{"/" + box.Name}, "Image": box.Image, "State": box.Status,
				})
			}
			_ = json.NewEncoder(w).Encode(listed)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/json"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/containers/"), "/json")
			box := boxes[id]
			if box == nil {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Id": box.ID, "Name": "/" + box.Name,
				"Config": map[string]any{
					"Image": box.Image, "Env": box.Env, "Labels": map[string]string{"com.docker.compose.service": "meta-home"},
					"Healthcheck": map[string]any{"Test": []string{"CMD", "/app/meta-home", "healthcheck"}},
				},
				"HostConfig":      map[string]any{"Binds": []string{"/host/config:/app/config"}, "RestartPolicy": map[string]any{"Name": "unless-stopped"}},
				"NetworkSettings": map[string]any{"Networks": map[string]any{box.Network: map[string]any{"NetworkID": "net-1", "Aliases": []string{"meta-home"}}}},
				"State":           map[string]any{"Status": box.Status, "Health": map[string]any{"Status": box.Health}},
			})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/stop"):
			id := pathID(r.URL.Path, "/stop")
			boxes[id].Status = "exited"
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/disconnect"):
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/rename"):
			id := pathID(r.URL.Path, "/rename")
			boxes[id].Name = r.URL.Query().Get("name")
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/containers/create":
			body, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(body, &created)
			boxes["new"] = &fakeBox{
				ID: "new", Name: r.URL.Query().Get("name"), Image: created["Image"].(string),
				Status: "created", Network: "meta-home_frontend",
			}
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(map[string]string{"Id": "new"})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/start"):
			id := pathID(r.URL.Path, "/start")
			boxes[id].Status = "running"
			boxes[id].Health = "healthy"
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &dockerClient{base: server.URL, http: server.Client(), login: "example.azurecr.io", username: "user", password: "secret"}
	result, err := client.Swap(context.Background(), "meta-home", "meta-home", "example.azurecr.io/meta-home:9", map[string]string{
		"META_HOME_VERSION":  "9",
		"META_HOME_BUILD_ID": "9",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.NewID != "new" || result.PreviousName != "meta-home-meta-home-1" || boxes["old"].Name != "meta-home-meta-home-1-previous" {
		t.Fatalf("result=%+v old=%+v", result, boxes["old"])
	}
	if boxes["new"].Name != "meta-home-meta-home-1" || boxes["new"].Status != "running" {
		t.Fatalf("new=%+v", boxes["new"])
	}
	env, _ := created["Env"].([]any)
	joined := make([]string, 0, len(env))
	for _, item := range env {
		joined = append(joined, item.(string))
	}
	text := strings.Join(joined, "\n")
	if !strings.Contains(text, "META_HOME_VERSION=9") || !strings.Contains(text, "KEEP=yes") {
		t.Fatalf("env = %s", text)
	}
	host, _ := created["HostConfig"].(map[string]any)
	if host["NetworkMode"] != "meta-home_frontend" {
		t.Fatalf("network mode = %#v", host["NetworkMode"])
	}
	binds, _ := host["Binds"].([]any)
	joinedBinds := make([]string, 0, len(binds))
	for _, item := range binds {
		joinedBinds = append(joinedBinds, item.(string))
	}
	bindText := strings.Join(joinedBinds, "\n")
	if !strings.Contains(bindText, "/host/config:/app/config") || !strings.Contains(bindText, "/host/logs:/app/logs") {
		t.Fatalf("binds = %s", bindText)
	}
	if !strings.Contains(text, "META_HOME_LOG_DIR=/app/logs") {
		t.Fatalf("env = %s", text)
	}
}

func TestPullSendsRegistryAuthWithoutAcceptingAnotherImage(t *testing.T) {
	var auth string
	var query string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("X-Registry-Auth")
		query = r.URL.RawQuery
		_, _ = w.Write([]byte("{\"status\":\"pulled\"}\n"))
	}))
	defer server.Close()
	client := &dockerClient{base: server.URL, http: server.Client(), login: "example.azurecr.io", username: "pull-user", password: "pull-secret"}
	if err := client.Pull(context.Background(), "example.azurecr.io/meta-home:9"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(query, "fromImage=example.azurecr.io%2Fmeta-home") || !strings.Contains(query, "tag=9") {
		t.Fatalf("query = %s", query)
	}
	raw, err := base64.StdEncoding.DecodeString(auth)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]string
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["username"] != "pull-user" || payload["serveraddress"] != authServerAddress("example.azurecr.io") || payload["password"] != "pull-secret" {
		t.Fatal("registry auth was not the pull identity")
	}
	if err := client.Pull(context.Background(), "example.azurecr.io/meta-home:latest"); err == nil {
		t.Fatal("latest was pulled")
	}
	if err := client.Pull(context.Background(), "evil.azurecr.io/meta-home:9"); err == nil {
		t.Fatal("a different registry was pulled")
	}
}

func TestPruneOldImagesRemovesSupersededTagsAndLeavesTheRunningOnes(t *testing.T) {
	digest := strings.Repeat("ab", 32)
	var deleted []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/images/json":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"RepoTags": []string{"example.azurecr.io/meta-home:9", "example.azurecr.io/meta-home:4"}},
				{"RepoTags": []string{"example.azurecr.io/meta-home-alexaproxy:4"}},
				{"RepoTags": []string{"alpine:3.20"}},
				{"RepoTags": []string{"evil.example/meta-home:4"}},
				{"RepoDigests": []string{"example.azurecr.io/meta-home@sha256:" + digest}},
				{"RepoTags": []string{"example.azurecr.io/operator/meta-home-upgrader:3"}},
			})
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/images/"):
			ref := strings.TrimPrefix(r.URL.Path, "/images/")
			deleted = append(deleted, ref)
			if ref == "example.azurecr.io/meta-home:4" {
				http.Error(w, "in use", http.StatusConflict)
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := &dockerClient{base: server.URL, http: server.Client(), login: "example.azurecr.io"}
	if _, err := client.PruneOldImages(context.Background(), []string{"evil.example/meta-home"}, nil); err == nil {
		t.Fatal("an unexpected registry was cleaned")
	}
	if len(deleted) != 0 {
		t.Fatalf("unexpected deletes after refusal: %v", deleted)
	}
	removed, err := client.PruneOldImages(context.Background(), []string{
		"example.azurecr.io/meta-home",
		"example.azurecr.io/meta-home-alexaproxy",
		"example.azurecr.io/operator/meta-home-upgrader",
	}, []string{
		"example.azurecr.io/meta-home:9",
		"example.azurecr.io/meta-home-alexaproxy:9",
		"example.azurecr.io/operator/meta-home-upgrader:3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, deleted = %v", removed, deleted)
	}
	want := []string{
		"example.azurecr.io/meta-home-alexaproxy:4",
		"example.azurecr.io/meta-home:4",
		"example.azurecr.io/meta-home@sha256:" + digest,
	}
	if !sameRefs(deleted, want) {
		t.Fatalf("deleted = %v", deleted)
	}
}

func TestImageRefsToRemoveKeepsAPortRegistryTag(t *testing.T) {
	got := imageRefsToRemove(
		[]string{"localhost:5000/meta-home"},
		[]string{"localhost:5000/meta-home:9"},
		[]listedImage{{RepoTags: []string{"localhost:5000/meta-home:8", "localhost:5000/meta-home:9"}}},
	)
	if !sameRefs(got, []string{"localhost:5000/meta-home:8"}) {
		t.Fatalf("refs = %v", got)
	}
}

func pathID(path, suffix string) string {
	path = strings.TrimPrefix(path, "/containers/")
	return strings.TrimSuffix(path, suffix)
}

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestCommonBuildsKeepSharedNumericTagsNewestFirst(t *testing.T) {
	got := commonBuilds(
		[]string{"dev", "10", "8", "8", "latest", "07"},
		[]string{"8", "10", "9", "dev"},
	)
	if len(got) != 2 || got[0] != "10" || got[1] != "8" {
		t.Fatalf("shared builds = %#v", got)
	}
}

func TestValidLoginServerAcceptsCommonRegistries(t *testing.T) {
	for _, server := range []string{"ghcr.io", "docker.io", "example.azurecr.io", "registry.example.com"} {
		if !validLoginServer(server) {
			t.Fatalf("expected valid login server %q", server)
		}
	}
	for _, server := range []string{"", "localhost", "bad/host", "host:5000", "evil example.com", "myregistry.azurecr.io/meta-home"} {
		if validLoginServer(server) {
			t.Fatalf("expected invalid login server %q", server)
		}
	}
}

func TestResolveRegistryAPI(t *testing.T) {
	if got := resolveRegistryAPI(registryAPIAuto, "example.azurecr.io"); got != registryAPIACR {
		t.Fatalf("acr auto = %s", got)
	}
	if got := resolveRegistryAPI(registryAPIAuto, "ghcr.io"); got != registryAPIOCI {
		t.Fatalf("oci auto = %s", got)
	}
	if got := resolveRegistryAPI(registryAPIOCI, "example.azurecr.io"); got != registryAPIOCI {
		t.Fatalf("forced oci = %s", got)
	}
}

func TestJoinRepository(t *testing.T) {
	if got := joinRepository("", "meta-home"); got != "meta-home" {
		t.Fatalf("flat = %s", got)
	}
	if got := joinRepository("myorg", "meta-home"); got != "myorg/meta-home" {
		t.Fatalf("namespaced = %s", got)
	}
}

func TestRegistryListsBothRepositories(t *testing.T) {
	var sawUser bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			user, password, ok := r.BasicAuth()
			if !ok || user != "pull-user" || password != "pull-secret" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			sawUser = true
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "registry-token"})
			return
		}
		if r.Header.Get("Authorization") != "Bearer registry-token" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		tags := []map[string]string{{"name": "4", "createdTime": "2026-12-16T18:00:00Z"}, {"name": "dev", "createdTime": "2026-12-01T00:00:00Z"}}
		if r.URL.Path == "/acr/v1/meta-home-alexaproxy/_tags" {
			tags = []map[string]string{{"name": "4", "createdTime": "2026-12-16T18:05:00Z"}, {"name": "5", "createdTime": "2026-12-16T19:00:00Z"}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"tags": tags})
	}))
	defer server.Close()

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	reg := newRegistry(parsed.Hostname(), "pull-user", "pull-secret", registryAPIACR)
	reg.baseURL = server.URL
	client := server.Client()
	client.Timeout = reg.client.Timeout
	client.CheckRedirect = reg.client.CheckRedirect
	reg.client = client

	tags, err := reg.tags(context.Background(), "meta-home")
	if err != nil {
		t.Fatal(err)
	}
	if !sawUser || len(tags) != 2 || tags[0].Name != "4" || !tags[0].Created.Equal(time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("tags = %#v user=%v", tags, sawUser)
	}
}

func TestRegistryListsOCITags(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v2/":
			w.Header().Set("Www-Authenticate", `Bearer realm="https://`+r.Host+`/token",service="ghcr.io",scope="repository:myorg/meta-home:pull"`)
			w.WriteHeader(http.StatusUnauthorized)
		case r.URL.Path == "/token":
			user, password, ok := r.BasicAuth()
			if !ok || user != "pull-user" || password != "pull-secret" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "oci-token"})
		case r.URL.Path == "/v2/myorg/meta-home/tags/list":
			if r.Header.Get("Authorization") != "Bearer oci-token" {
				http.Error(w, "no", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "myorg/meta-home", "tags": []string{"dev", "12", "8"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	reg := newRegistry(parsed.Hostname(), "pull-user", "pull-secret", registryAPIOCI)
	reg.baseURL = server.URL
	reg.apiHost = parsed.Hostname()
	client := server.Client()
	client.Timeout = reg.client.Timeout
	client.CheckRedirect = reg.client.CheckRedirect
	reg.client = client

	tags, err := reg.tags(context.Background(), "myorg/meta-home")
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 3 || tags[0].Name != "dev" || tags[1].Name != "12" || tags[2].Name != "8" {
		t.Fatalf("oci tags = %#v", tags)
	}
}

func TestNextLinkStaysOnTheRegistry(t *testing.T) {
	if got := nextLink(`</v2/meta-home/tags/list?n=1&last=4>; rel="next"`, "example.azurecr.io"); got != "https://example.azurecr.io/v2/meta-home/tags/list?n=1&last=4" {
		t.Fatalf("next = %s", got)
	}
	if got := nextLink(`<https://evil.example/v2/meta-home/tags/list>; rel="next"`, "example.azurecr.io"); got != "" {
		t.Fatalf("off-registry next = %s", got)
	}
}

func TestAuthServerAddressForDockerHub(t *testing.T) {
	if got := authServerAddress("docker.io"); got != "https://index.docker.io/v1/" {
		t.Fatalf("docker hub auth = %s", got)
	}
	if got := authServerAddress("ghcr.io"); got != "ghcr.io" {
		t.Fatalf("ghcr auth = %s", got)
	}
}

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxRegistryPages = 10

type registryAPI string

const (
	registryAPIAuto registryAPI = "auto"
	registryAPIACR  registryAPI = "acr"
	registryAPIOCI  registryAPI = "oci"
)

type registry struct {
	baseURL  string
	login    string
	apiHost  string
	api      registryAPI
	username string
	password string
	client   *http.Client
}

func newRegistry(login, username, password string, api registryAPI) *registry {
	apiHost := registryAPIHost(login)
	resolved := resolveRegistryAPI(api, login)
	return &registry{
		baseURL:  "https://" + apiHost,
		login:    login,
		apiHost:  apiHost,
		api:      resolved,
		username: username,
		password: password,
		client: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if req.URL.Hostname() != apiHost || len(via) >= maxRegistryPages {
					return fmt.Errorf("refusing registry redirect")
				}
				return nil
			},
		},
	}
}

func resolveRegistryAPI(api registryAPI, login string) registryAPI {
	switch api {
	case registryAPIACR, registryAPIOCI:
		return api
	default:
		if strings.HasSuffix(strings.ToLower(login), ".azurecr.io") {
			return registryAPIACR
		}
		return registryAPIOCI
	}
}

func registryAPIHost(login string) string {
	switch strings.ToLower(strings.TrimSpace(login)) {
	case "docker.io", "index.docker.io":
		return "registry-1.docker.io"
	default:
		return login
	}
}

func authServerAddress(login string) string {
	switch strings.ToLower(strings.TrimSpace(login)) {
	case "docker.io", "registry-1.docker.io", "index.docker.io":
		return "https://index.docker.io/v1/"
	default:
		return login
	}
}

func validLoginServer(server string) bool {
	server = strings.TrimSpace(server)
	if server == "" || strings.ContainsAny(server, "/\\@ ") || strings.Contains(server, ":") {
		return false
	}
	if len(server) > 253 {
		return false
	}
	for _, label := range strings.Split(server, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for i, r := range label {
			ok := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-'
			if !ok || (r == '-' && (i == 0 || i == len(label)-1)) {
				return false
			}
		}
	}
	return strings.Contains(server, ".")
}

func parseRegistryAPI(raw string) registryAPI {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "auto":
		return registryAPIAuto
	case "acr":
		return registryAPIACR
	case "oci":
		return registryAPIOCI
	default:
		return ""
	}
}

func numericTag(tag string) (int64, bool) {
	if tag == "" || len(tag) > 12 || tag[0] == '0' && len(tag) > 1 {
		return 0, false
	}
	for _, r := range tag {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(tag, 10, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// commonBuilds returns numeric tags present in both repositories, newest first.
func commonBuilds(left, right []string) []string {
	have := make(map[string]struct{}, len(right))
	for _, tag := range right {
		if _, ok := numericTag(tag); ok {
			have[tag] = struct{}{}
		}
	}
	seen := make(map[string]struct{})
	var out []string
	for _, tag := range left {
		if _, ok := have[tag]; !ok {
			continue
		}
		if _, dup := seen[tag]; dup {
			continue
		}
		if _, ok := numericTag(tag); !ok {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := numericTag(out[i])
		b, _ := numericTag(out[j])
		return a > b
	})
	return out
}

type publishedTag struct {
	Name    string
	Created time.Time
}

func (r *registry) tags(ctx context.Context, repository string) ([]publishedTag, error) {
	if r.username == "" || r.password == "" {
		return nil, fmt.Errorf("registry pull identity is not configured")
	}
	if !validRepo(repository) {
		return nil, fmt.Errorf("invalid repository")
	}
	switch r.api {
	case registryAPIACR:
		return r.acrTags(ctx, repository)
	default:
		return r.ociTags(ctx, repository)
	}
}

func (r *registry) acrTags(ctx context.Context, repository string) ([]publishedTag, error) {
	token, err := r.acrToken(ctx, repository)
	if err != nil {
		return nil, err
	}
	var tags []publishedTag
	next := r.baseURL + "/acr/v1/" + repository + "/_tags?n=100&orderby=timedesc"
	for page := 0; page < maxRegistryPages && next != ""; page++ {
		batch, link, err := r.acrTagPage(ctx, next, token)
		if err != nil {
			return nil, err
		}
		tags = append(tags, batch...)
		next = link
	}
	return tags, nil
}

func (r *registry) ociTags(ctx context.Context, repository string) ([]publishedTag, error) {
	token, err := r.ociToken(ctx, repository)
	if err != nil {
		return nil, err
	}
	var tags []publishedTag
	next := r.baseURL + "/v2/" + repository + "/tags/list?n=100"
	for page := 0; page < maxRegistryPages && next != ""; page++ {
		batch, link, err := r.ociTagPage(ctx, next, token)
		if err != nil {
			return nil, err
		}
		tags = append(tags, batch...)
		next = link
	}
	return tags, nil
}

func (r *registry) acrToken(ctx context.Context, repository string) (string, error) {
	scope := "repository:" + repository + ":metadata_read"
	endpoint := r.baseURL + "/oauth2/token?service=" + url.QueryEscape(r.login) + "&scope=" + url.QueryEscape(scope)
	return r.fetchToken(ctx, endpoint)
}

func (r *registry) ociToken(ctx context.Context, repository string) (string, error) {
	probe, err := http.NewRequestWithContext(ctx, http.MethodGet, r.baseURL+"/v2/", nil)
	if err != nil {
		return "", err
	}
	resp, err := r.client.Do(probe)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		return "", nil
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return "", fmt.Errorf("registry rejected the pull identity")
	}
	realm, service, scope, ok := parseBearerChallenge(resp.Header.Get("Www-Authenticate"), repository)
	if !ok {
		return "", fmt.Errorf("registry authentication challenge was invalid")
	}
	endpoint, err := url.Parse(realm)
	if err != nil || endpoint.Scheme != "https" {
		return "", fmt.Errorf("registry authentication challenge was invalid")
	}
	query := endpoint.Query()
	if service != "" {
		query.Set("service", service)
	}
	if scope != "" {
		query.Set("scope", scope)
	}
	endpoint.RawQuery = query.Encode()
	return r.fetchToken(ctx, endpoint.String())
}

func parseBearerChallenge(header, repository string) (realm, service, scope string, ok bool) {
	header = strings.TrimSpace(header)
	if header == "" || !strings.HasPrefix(strings.ToLower(header), "bearer ") {
		return "", "", "", false
	}
	parts := map[string]string{}
	for _, field := range strings.Split(header[len("bearer "):], ",") {
		field = strings.TrimSpace(field)
		name, value, found := strings.Cut(field, "=")
		if !found {
			continue
		}
		parts[strings.ToLower(strings.TrimSpace(name))] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	realm = parts["realm"]
	service = parts["service"]
	scope = parts["scope"]
	if scope == "" {
		scope = "repository:" + repository + ":pull"
	}
	if realm == "" {
		return "", "", "", false
	}
	return realm, service, scope, true
}

func (r *registry) fetchToken(ctx context.Context, endpoint string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(r.username, r.password)
	resp, err := r.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry rejected the pull identity")
	}
	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("registry token response was invalid")
	}
	if payload.Token == "" {
		payload.Token = payload.AccessToken
	}
	if payload.Token == "" {
		return "", fmt.Errorf("registry token response was empty")
	}
	return payload.Token, nil
}

func (r *registry) acrTagPage(ctx context.Context, endpoint, token string) ([]publishedTag, string, error) {
	body, link, err := r.getAuthorized(ctx, endpoint, token)
	if err != nil {
		return nil, "", err
	}
	var payload struct {
		Tags []struct {
			Name        string    `json:"name"`
			CreatedTime time.Time `json:"createdTime"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "", fmt.Errorf("build list was invalid")
	}
	tags := make([]publishedTag, 0, len(payload.Tags))
	for _, tag := range payload.Tags {
		tags = append(tags, publishedTag{Name: tag.Name, Created: tag.CreatedTime.UTC()})
	}
	return tags, link, nil
}

func (r *registry) ociTagPage(ctx context.Context, endpoint, token string) ([]publishedTag, string, error) {
	body, link, err := r.getAuthorized(ctx, endpoint, token)
	if err != nil {
		return nil, "", err
	}
	var payload struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, "", fmt.Errorf("build list was invalid")
	}
	tags := make([]publishedTag, 0, len(payload.Tags))
	for _, name := range payload.Tags {
		tags = append(tags, publishedTag{Name: name})
	}
	return tags, link, nil
}

func (r *registry) getAuthorized(ctx context.Context, endpoint, token string) ([]byte, string, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil || parsed.Hostname() != r.apiHost || parsed.Scheme != "https" {
		return nil, "", fmt.Errorf("refusing registry address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.SetBasicAuth(r.username, r.password)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("could not list builds")
	}
	return body, nextLink(resp.Header.Get("Link"), r.apiHost), nil
}

func nextLink(header, login string) string {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, `rel="next"`) && !strings.Contains(part, "rel=next") {
			continue
		}
		start := strings.Index(part, "<")
		end := strings.Index(part, ">")
		if start < 0 || end <= start {
			continue
		}
		ref := part[start+1 : end]
		parsed, err := url.Parse(ref)
		if err != nil {
			continue
		}
		if parsed.Host == "" {
			parsed.Scheme = "https"
			parsed.Host = login
		}
		if parsed.Scheme != "https" || parsed.Hostname() != login {
			continue
		}
		return parsed.String()
	}
	return ""
}

func validRepo(repository string) bool {
	if repository == "" || len(repository) > 128 {
		return false
	}
	for _, r := range repository {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' && r != '/' && r != '.' {
			return false
		}
	}
	return !strings.HasPrefix(repository, "/") && !strings.HasSuffix(repository, "/") && !strings.Contains(repository, "//")
}

func joinRepository(namespace, repository string) string {
	namespace = strings.Trim(strings.TrimSpace(namespace), "/")
	repository = strings.Trim(strings.TrimSpace(repository), "/")
	if namespace == "" {
		return repository
	}
	return namespace + "/" + repository
}

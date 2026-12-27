package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type endpoint struct {
	Name    string
	Aliases []string
	Links   []string
	IPAM    json.RawMessage
}

type swapResult struct {
	NewID        string
	PreviousID   string
	PreviousName string
	Networks     []endpoint
}

type dockerClient struct {
	base     string
	socket   string
	username string
	password string
	login    string
	http     *http.Client
}

func newDockerClient(socket, login, username, password string) *dockerClient {
	client := &dockerClient{
		base:     "http://docker",
		socket:   socket,
		username: username,
		password: password,
		login:    login,
	}
	client.http = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", client.socket)
		},
	}}
	return client
}

type listedContainer struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	Image  string            `json:"Image"`
	State  string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}

type inspectDoc struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Config struct {
		Image        string            `json:"Image"`
		User         string            `json:"User"`
		Env          []string          `json:"Env"`
		Cmd          json.RawMessage   `json:"Cmd"`
		Entrypoint   json.RawMessage   `json:"Entrypoint"`
		Labels       map[string]string `json:"Labels"`
		WorkingDir   string            `json:"WorkingDir"`
		ExposedPorts json.RawMessage   `json:"ExposedPorts"`
		Healthcheck  json.RawMessage   `json:"Healthcheck"`
		StopSignal   string            `json:"StopSignal"`
		StopTimeout  *int              `json:"StopTimeout"`
		Hostname     string            `json:"Hostname"`
	} `json:"Config"`
	HostConfig      json.RawMessage `json:"HostConfig"`
	NetworkSettings struct {
		Networks map[string]struct {
			NetworkID  string          `json:"NetworkID"`
			Aliases    []string        `json:"Aliases"`
			Links      []string        `json:"Links"`
			IPAMConfig json.RawMessage `json:"IPAMConfig"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
	State struct {
		Status string `json:"Status"`
		Health *struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
}

func (c *dockerClient) CurrentImage(ctx context.Context, project, service string) (string, error) {
	active, _, err := c.find(ctx, project, service)
	if err != nil || active == nil {
		return "", err
	}
	doc, err := c.inspect(ctx, active.ID)
	if err != nil {
		return "", err
	}
	return imageTag(doc.Config.Image), nil
}

func imageTag(image string) string {
	image = strings.TrimSpace(image)
	if i := strings.Index(image, "@"); i >= 0 {
		image = image[:i]
	}
	if i := strings.LastIndex(image, ":"); i >= 0 && !strings.Contains(image[i+1:], "/") {
		return image[i+1:]
	}
	return ""
}

func (c *dockerClient) Pull(ctx context.Context, image string) error {
	name, tag, ok := imageAllowed(c.login, image)
	if !ok {
		return fmt.Errorf("refusing to pull an unexpected image")
	}
	if c.username == "" || c.password == "" {
		return fmt.Errorf("registry pull identity is not configured")
	}
	query := url.Values{}
	query.Set("fromImage", name)
	query.Set("tag", tag)
	resp, err := c.do(ctx, http.MethodPost, "/images/create?"+query.Encode(), nil, map[string]string{
		"X-Registry-Auth": registryAuth(c.username, c.password, c.login),
	})
	if err != nil {
		return fmt.Errorf("could not pull the selected build")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("could not pull the selected build")
	}
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		var line struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(scanner.Bytes(), &line) == nil && line.Error != "" {
			return fmt.Errorf("could not pull the selected build")
		}
	}
	return scanner.Err()
}

func imageAllowed(login, image string) (string, string, bool) {
	if login == "" || !strings.HasPrefix(image, login+"/") {
		return "", "", false
	}
	return splitImage(image)
}

func splitImage(image string) (string, string, bool) {
	slash := strings.LastIndex(image, "/")
	colon := strings.LastIndex(image, ":")
	if slash < 0 || colon < slash || strings.Contains(image, "@") {
		return "", "", false
	}
	name, tag := image[:colon], image[colon+1:]
	if _, ok := numericTag(tag); !ok {
		return "", "", false
	}
	if !strings.HasSuffix(name, "/meta-home") && !strings.HasSuffix(name, "/meta-home-alexaproxy") && !strings.HasSuffix(name, "/meta-home-upgrader") {
		return "", "", false
	}
	return name, tag, true
}

func imageAllowedForService(login, service, image string) bool {
	name, _, ok := imageAllowed(login, image)
	if !ok {
		return false
	}
	switch service {
	case serviceHome:
		return strings.HasSuffix(name, "/meta-home")
	case serviceAlexa:
		return strings.HasSuffix(name, "/meta-home-alexaproxy")
	case serviceUpgrader:
		return strings.HasSuffix(name, "/meta-home-upgrader")
	default:
		return false
	}
}

func registryAuth(username, password, login string) string {
	raw, _ := json.Marshal(map[string]string{
		"username":      username,
		"password":      password,
		"serveraddress": authServerAddress(login),
	})
	return base64.StdEncoding.EncodeToString(raw)
}

func (c *dockerClient) Swap(ctx context.Context, project, service, image string, env map[string]string) (swapResult, error) {
	if !imageAllowedForService(c.login, service, image) {
		return swapResult{}, fmt.Errorf("refusing to install an unexpected image")
	}
	active, previous, err := c.find(ctx, project, service)
	if err != nil {
		return swapResult{}, err
	}
	if active == nil && previous != nil {
		original := strings.TrimSuffix(containerName(previous), "-previous")
		if err := c.rename(ctx, previous.ID, original); err != nil {
			return swapResult{}, fmt.Errorf("could not recover the previous %s container", service)
		}
		active = previous
		active.Names = []string{"/" + original}
		previous = nil
	}
	if active == nil {
		return swapResult{}, fmt.Errorf("%s is not running, so there is no container to update", service)
	}
	if previous != nil {
		_ = c.remove(ctx, previous.ID)
	}
	doc, err := c.inspect(ctx, active.ID)
	if err != nil {
		return swapResult{}, err
	}
	if err := ensureMetaHomeLogPersistence(doc, service); err != nil {
		return swapResult{}, err
	}
	original := containerName(active)
	networks := endpoints(doc, service)
	if len(networks) == 0 {
		return swapResult{}, fmt.Errorf("%s is not attached to a Docker network", service)
	}
	result := swapResult{PreviousID: doc.ID, PreviousName: original, Networks: networks}
	if err := c.stop(ctx, doc.ID); err != nil {
		return swapResult{}, fmt.Errorf("could not stop %s", service)
	}
	for _, net := range networks {
		if err := c.disconnect(ctx, net.Name, doc.ID); err != nil {
			_ = c.Restore(ctx, result)
			return swapResult{}, fmt.Errorf("could not detach %s", service)
		}
	}
	if err := c.rename(ctx, doc.ID, original+"-previous"); err != nil {
		_ = c.Restore(ctx, result)
		return swapResult{}, fmt.Errorf("could not move the current %s container aside", service)
	}
	newID, err := c.create(ctx, original, image, doc, env, networks)
	if err != nil {
		_ = c.Restore(ctx, result)
		return swapResult{}, fmt.Errorf("could not create the new %s container", service)
	}
	result.NewID = newID
	if err := c.start(ctx, newID); err != nil {
		_ = c.Restore(ctx, result)
		return swapResult{}, fmt.Errorf("could not start the new %s container", service)
	}
	return result, nil
}

func (c *dockerClient) WaitRunning(ctx context.Context, id string, requireHealthy bool) error {
	limit := 30 * time.Second
	if requireHealthy {
		limit = 90 * time.Second
	}
	deadline := time.Now().Add(limit)
	for {
		doc, err := c.inspect(ctx, id)
		if err != nil {
			return fmt.Errorf("could not inspect the new container")
		}
		health := ""
		if doc.State.Health != nil {
			health = doc.State.Health.Status
		}
		if health == "unhealthy" || doc.State.Status == "dead" || doc.State.Status == "exited" {
			return fmt.Errorf("the new container stopped")
		}
		if requireHealthy && health == "healthy" {
			return nil
		}
		if !requireHealthy && doc.State.Status == "running" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the new container did not become ready")
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (c *dockerClient) Restore(ctx context.Context, result swapResult) error {
	if result.PreviousID == "" {
		return nil
	}
	if result.NewID != "" {
		_ = c.stop(ctx, result.NewID)
		_ = c.remove(ctx, result.NewID)
	}
	_ = c.rename(ctx, result.PreviousID, result.PreviousName)
	for _, net := range result.Networks {
		_ = c.connect(ctx, net, result.PreviousID)
	}
	return c.start(ctx, result.PreviousID)
}

func (c *dockerClient) DiscardPrevious(ctx context.Context, result swapResult) error {
	if result.PreviousID == "" {
		return nil
	}
	return c.remove(ctx, result.PreviousID)
}

func (c *dockerClient) find(ctx context.Context, project, service string) (active, previous *listedContainer, err error) {
	if !validName(project) || !validName(service) {
		return nil, nil, fmt.Errorf("invalid compose service")
	}
	filters := fmt.Sprintf(`{"label":["com.docker.compose.project=%s","com.docker.compose.service=%s"]}`, project, service)
	resp, err := c.do(ctx, http.MethodGet, "/containers/json?all=1&filters="+url.QueryEscape(filters), nil, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("could not reach the Docker engine")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("could not reach the Docker engine")
	}
	var listed []listedContainer
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&listed); err != nil {
		return nil, nil, fmt.Errorf("Docker returned an unexpected container list")
	}
	for i := range listed {
		name := containerName(&listed[i])
		if strings.HasSuffix(name, "-previous") {
			if previous == nil {
				previous = &listed[i]
			}
			continue
		}
		if active == nil {
			active = &listed[i]
		}
	}
	return active, previous, nil
}

func containerName(item *listedContainer) string {
	if item == nil || len(item.Names) == 0 {
		return ""
	}
	return strings.TrimPrefix(item.Names[0], "/")
}

func (c *dockerClient) inspect(ctx context.Context, id string) (*inspectDoc, error) {
	resp, err := c.do(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("could not reach the Docker engine")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("could not inspect a container")
	}
	var doc inspectDoc
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&doc); err != nil {
		return nil, fmt.Errorf("Docker returned an unexpected container")
	}
	return &doc, nil
}

func endpoints(doc *inspectDoc, service string) []endpoint {
	names := make([]string, 0, len(doc.NetworkSettings.Networks))
	for name := range doc.NetworkSettings.Networks {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]endpoint, 0, len(names))
	for _, name := range names {
		net := doc.NetworkSettings.Networks[name]
		aliases := append([]string{}, net.Aliases...)
		if service != "" && !contains(aliases, service) {
			aliases = append(aliases, service)
		}
		out = append(out, endpoint{Name: name, Aliases: aliases, Links: net.Links, IPAM: net.IPAMConfig})
	}
	return out
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func (c *dockerClient) create(ctx context.Context, name, image string, doc *inspectDoc, env map[string]string, networks []endpoint) (string, error) {
	hostCfg, err := sanitizeHostConfig(doc.HostConfig, networks[0].Name)
	if err != nil {
		return "", err
	}
	payload := map[string]any{
		"Image":      image,
		"Env":        replaceEnv(doc.Config.Env, env),
		"Labels":     doc.Config.Labels,
		"HostConfig": hostCfg,
		"NetworkingConfig": map[string]any{
			"EndpointsConfig": map[string]any{
				networks[0].Name: endpointConfig(networks[0]),
			},
		},
	}
	if doc.Config.User != "" {
		payload["User"] = doc.Config.User
	}
	if doc.Config.Hostname != "" {
		payload["Hostname"] = doc.Config.Hostname
	}
	if doc.Config.WorkingDir != "" {
		payload["WorkingDir"] = doc.Config.WorkingDir
	}
	if doc.Config.StopSignal != "" {
		payload["StopSignal"] = doc.Config.StopSignal
	}
	if doc.Config.StopTimeout != nil {
		payload["StopTimeout"] = *doc.Config.StopTimeout
	}
	addRaw(payload, "Cmd", doc.Config.Cmd)
	addRaw(payload, "Entrypoint", doc.Config.Entrypoint)
	addRaw(payload, "ExposedPorts", doc.Config.ExposedPorts)
	addRaw(payload, "Healthcheck", doc.Config.Healthcheck)
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	resp, err := c.do(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), body, map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("create failed")
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil || created.ID == "" {
		return "", fmt.Errorf("create did not return a container id")
	}
	for _, net := range networks[1:] {
		if err := c.connect(ctx, net, created.ID); err != nil {
			_ = c.remove(ctx, created.ID)
			return "", err
		}
	}
	return created.ID, nil
}

func addRaw(payload map[string]any, key string, raw json.RawMessage) {
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	payload[key] = raw
}

func endpointConfig(net endpoint) map[string]any {
	cfg := map[string]any{}
	if len(net.Aliases) > 0 {
		cfg["Aliases"] = net.Aliases
	}
	if len(net.Links) > 0 {
		cfg["Links"] = net.Links
	}
	if len(net.IPAM) > 0 && string(net.IPAM) != "null" {
		cfg["IPAMConfig"] = net.IPAM
	}
	return cfg
}

func sanitizeHostConfig(raw json.RawMessage, networkMode string) (map[string]any, error) {
	cfg := map[string]any{}
	if len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
	}
	if binds, ok := cfg["Binds"].([]any); ok && len(binds) > 0 {
		delete(cfg, "Mounts")
	}
	cfg["AutoRemove"] = false
	cfg["NetworkMode"] = networkMode
	return cfg, nil
}

func replaceEnv(env []string, updates map[string]string) []string {
	if len(updates) == 0 {
		return append([]string{}, env...)
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(env)+len(updates))
	for _, item := range env {
		key, _, ok := strings.Cut(item, "=")
		if !ok {
			out = append(out, item)
			continue
		}
		if value, replace := updates[key]; replace {
			out = append(out, key+"="+value)
			seen[key] = true
			continue
		}
		out = append(out, item)
	}
	keys := make([]string, 0, len(updates))
	for key := range updates {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		out = append(out, key+"="+updates[key])
	}
	return out
}

func (c *dockerClient) stop(ctx context.Context, id string) error {
	resp, err := c.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/stop?t=20", nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotModified || resp.StatusCode == http.StatusOK {
		return nil
	}
	return fmt.Errorf("stop failed")
}

func (c *dockerClient) start(ctx context.Context, id string) error {
	resp, err := c.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotModified {
		return nil
	}
	return fmt.Errorf("start failed")
}

func (c *dockerClient) rename(ctx context.Context, id, name string) error {
	resp, err := c.do(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/rename?name="+url.QueryEscape(name), nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return fmt.Errorf("rename failed")
}

type listedImage struct {
	RepoTags    []string `json:"RepoTags"`
	RepoDigests []string `json:"RepoDigests"`
}

func (c *dockerClient) PruneOldImages(ctx context.Context, repositories, keepRefs []string) (int, error) {
	allowed := make([]string, 0, len(repositories))
	for _, repository := range repositories {
		if !repositoryAllowed(c.login, repository) {
			return 0, fmt.Errorf("refusing to clean an unexpected image")
		}
		allowed = append(allowed, repository)
	}
	images, err := c.listImages(ctx)
	if err != nil {
		return 0, err
	}
	removed := 0
	var firstErr error
	for _, ref := range imageRefsToRemove(allowed, keepRefs, images) {
		if !refAllowed(allowed, ref) {
			continue
		}
		status, err := c.removeImage(ctx, ref)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if status == http.StatusConflict {
			slog.Info("left a local image that is still in use", "image", ref)
			continue
		}
		if status == http.StatusNotFound || (status >= 200 && status < 300) {
			removed++
			continue
		}
		if firstErr == nil {
			firstErr = fmt.Errorf("could not remove an old image")
		}
	}
	if firstErr != nil {
		return removed, fmt.Errorf("could not remove older local images")
	}
	return removed, nil
}

func repositoryAllowed(login, repository string) bool {
	if login == "" || strings.Contains(login, "/") || strings.Contains(repository, " ") {
		return false
	}
	name, ok := strings.CutPrefix(repository, login+"/")
	if !ok || name == "" || strings.Contains(name, ":") || strings.Contains(name, "@") {
		return false
	}
	return validRepo(name)
}

func refAllowed(repositories []string, ref string) bool {
	allowed := make(map[string]struct{}, len(repositories))
	for _, repository := range repositories {
		allowed[repository] = struct{}{}
	}
	return managedImageRef(ref, allowed) || managedDigestRef(ref, allowed)
}

func imageRefsToRemove(repositories, keepRefs []string, images []listedImage) []string {
	allowed := make(map[string]struct{}, len(repositories))
	for _, repository := range repositories {
		if repository != "" {
			allowed[repository] = struct{}{}
		}
	}
	keep := make(map[string]struct{}, len(keepRefs))
	for _, ref := range keepRefs {
		if ref != "" {
			keep[ref] = struct{}{}
		}
	}
	seen := map[string]struct{}{}
	var out []string
	add := func(ref string) {
		if _, ok := keep[ref]; ok {
			return
		}
		if _, ok := seen[ref]; ok {
			return
		}
		seen[ref] = struct{}{}
		out = append(out, ref)
	}
	for _, image := range images {
		holdsKeep := false
		var extra []string
		tagged := false
		for _, ref := range image.RepoTags {
			if ref == "" || ref == "<none>:<none>" {
				continue
			}
			tagged = true
			if _, ok := keep[ref]; ok {
				holdsKeep = true
				continue
			}
			if managedImageRef(ref, allowed) {
				extra = append(extra, ref)
			}
		}
		for _, ref := range extra {
			add(ref)
		}
		if holdsKeep || tagged {
			continue
		}
		for _, ref := range image.RepoDigests {
			if managedDigestRef(ref, allowed) {
				add(ref)
			}
		}
	}
	sort.Strings(out)
	return out
}

func managedImageRef(ref string, allowed map[string]struct{}) bool {
	if strings.Contains(ref, "@") {
		return false
	}
	colon := strings.LastIndex(ref, ":")
	if colon <= 0 {
		return false
	}
	tag := ref[colon+1:]
	if tag == "" || tag == "<none>" || strings.Contains(tag, "/") {
		return false
	}
	_, ok := allowed[ref[:colon]]
	return ok
}

func managedDigestRef(ref string, allowed map[string]struct{}) bool {
	name, digest, ok := strings.Cut(ref, "@")
	if !ok || !validDigest(digest) {
		return false
	}
	_, ok = allowed[name]
	return ok
}

func validDigest(digest string) bool {
	hexPart, ok := strings.CutPrefix(digest, "sha256:")
	if !ok || len(hexPart) != 64 {
		return false
	}
	for _, r := range hexPart {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func (c *dockerClient) listImages(ctx context.Context) ([]listedImage, error) {
	resp, err := c.do(ctx, http.MethodGet, "/images/json", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("could not reach the Docker engine")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("could not list local images")
	}
	var images []listedImage
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&images); err != nil {
		return nil, fmt.Errorf("Docker returned an unexpected image list")
	}
	return images, nil
}

func (c *dockerClient) removeImage(ctx context.Context, ref string) (int, error) {
	resp, err := c.do(ctx, http.MethodDelete, "/images/"+url.PathEscape(ref), nil, nil)
	if err != nil {
		return 0, fmt.Errorf("could not reach the Docker engine")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, nil
}

func (c *dockerClient) remove(ctx context.Context, id string) error {
	resp, err := c.do(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id)+"?force=true", nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("remove failed")
}

func (c *dockerClient) disconnect(ctx context.Context, network, id string) error {
	body, _ := json.Marshal(map[string]any{"Container": id, "Force": true})
	resp, err := c.do(ctx, http.MethodPost, "/networks/"+url.PathEscape(network)+"/disconnect", body, map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if bytes.Contains(bytes.ToLower(raw), []byte("not connected")) {
		return nil
	}
	return fmt.Errorf("disconnect failed")
}

func (c *dockerClient) connect(ctx context.Context, net endpoint, id string) error {
	body, _ := json.Marshal(map[string]any{
		"Container":      id,
		"EndpointConfig": endpointConfig(net),
	})
	resp, err := c.do(ctx, http.MethodPost, "/networks/"+url.PathEscape(net.Name)+"/connect", body, map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	if bytes.Contains(bytes.ToLower(raw), []byte("already exists")) {
		return nil
	}
	return fmt.Errorf("connect failed")
}

func (c *dockerClient) do(ctx context.Context, method, path string, body []byte, headers map[string]string) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return nil, err
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	return c.http.Do(req)
}

func validName(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

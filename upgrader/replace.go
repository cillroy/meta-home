package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const helperSuffix = "-upgrader-replace"

func helperName(project string) string {
	return project + helperSuffix
}

func (c *dockerClient) StartUpgraderReplace(ctx context.Context, project, image, version string) error {
	if !validName(project) {
		return fmt.Errorf("invalid compose service")
	}
	if !imageAllowedForService(c.login, serviceUpgrader, image) {
		return fmt.Errorf("refusing to install an unexpected image")
	}
	if _, ok := numericTag(version); !ok {
		return fmt.Errorf("choose a published build number")
	}
	if err := c.CleanupLeftovers(ctx, project); err != nil {
		slog.Error("could not clean leftover install containers", "err", err)
	}
	if running, err := c.containerRunning(ctx, helperName(project)); err != nil {
		return err
	} else if running {
		return nil
	}
	if err := c.removeNamed(ctx, helperName(project)); err != nil {
		return err
	}
	active, _, err := c.find(ctx, project, serviceUpgrader)
	if err != nil {
		return err
	}
	if active == nil {
		return fmt.Errorf("upgrader is not running, so there is no container to update")
	}
	doc, err := c.inspect(ctx, active.ID)
	if err != nil {
		return err
	}
	hostCfg, err := sanitizeHostConfig(doc.HostConfig, "none")
	if err != nil {
		return err
	}
	hostCfg["AutoRemove"] = true
	hostCfg["NetworkMode"] = "none"
	hostCfg["RestartPolicy"] = map[string]any{"Name": "no"}
	payload := map[string]any{
		"Image":      image,
		"Env":        doc.Config.Env,
		"Cmd":        []string{"replace", version},
		"HostConfig": hostCfg,
		"Labels": map[string]string{
			"com.docker.compose.project": project,
			"meta-home.upgrader.helper":  "replace",
		},
	}
	if len(doc.Config.Entrypoint) > 0 {
		payload["Entrypoint"] = doc.Config.Entrypoint
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	resp, err := c.do(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(helperName(project)), body, map[string]string{
		"Content-Type": "application/json",
	})
	if err != nil {
		return fmt.Errorf("could not reach the Docker engine")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("could not create the updater replacement")
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil || created.ID == "" {
		return fmt.Errorf("could not create the updater replacement")
	}
	if err := c.start(ctx, created.ID); err != nil {
		_ = c.remove(ctx, created.ID)
		return fmt.Errorf("could not start the updater replacement")
	}
	return nil
}

func (c *dockerClient) CleanupLeftovers(ctx context.Context, project string) error {
	if !validName(project) {
		return fmt.Errorf("invalid compose service")
	}
	listed, err := c.listContainers(ctx)
	if err != nil {
		return err
	}
	active := map[string]bool{}
	for _, item := range listed {
		name := containerName(&item)
		if item.Labels["com.docker.compose.project"] != project {
			continue
		}
		if !strings.HasSuffix(name, "-previous") && name != helperName(project) {
			active[strings.TrimSuffix(name, "-previous")] = item.State == "running"
		}
	}
	var firstErr error
	for _, item := range listed {
		name := containerName(&item)
		switch {
		case name == helperName(project) && item.State != "running":
			if err := c.remove(ctx, item.ID); err != nil && firstErr == nil {
				firstErr = err
			}
		case item.Labels["com.docker.compose.project"] == project && strings.HasSuffix(name, "-previous"):
			base := strings.TrimSuffix(name, "-previous")
			if active[base] {
				if err := c.remove(ctx, item.ID); err != nil && firstErr == nil {
					firstErr = err
				}
			}
		}
	}
	return firstErr
}

func (c *dockerClient) removeNamed(ctx context.Context, name string) error {
	listed, err := c.listContainers(ctx)
	if err != nil {
		return err
	}
	for _, item := range listed {
		if containerName(&item) == name && item.State != "running" {
			return c.remove(ctx, item.ID)
		}
	}
	return nil
}

func (c *dockerClient) containerRunning(ctx context.Context, name string) (bool, error) {
	listed, err := c.listContainers(ctx)
	if err != nil {
		return false, err
	}
	for _, item := range listed {
		if containerName(&item) == name {
			return item.State == "running", nil
		}
	}
	return false, nil
}

func (c *dockerClient) listContainers(ctx context.Context) ([]listedContainer, error) {
	resp, err := c.do(ctx, http.MethodGet, "/containers/json?all=1", nil, nil)
	if err != nil {
		return nil, fmt.Errorf("could not reach the Docker engine")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("could not reach the Docker engine")
	}
	var listed []listedContainer
	if err := json.NewDecoder(resp.Body).Decode(&listed); err != nil {
		return nil, fmt.Errorf("Docker returned an unexpected container list")
	}
	return listed, nil
}

func runReplace(args []string) int {
	if len(args) != 1 {
		slog.Error("updater replacement needs one published build number")
		return 1
	}
	version := strings.TrimSpace(args[0])
	if _, ok := numericTag(version); !ok {
		slog.Error("updater replacement needs one published build number")
		return 1
	}
	time.Sleep(2 * time.Second)
	login := firstEnv("META_HOME_REGISTRY_LOGIN_SERVER", "META_HOME_ACR_LOGIN_SERVER", "ACR_LOGIN_SERVER")
	if login == "" || !validLoginServer(login) {
		slog.Error("registry login server is required")
		return 1
	}
	project := env("META_HOME_COMPOSE_PROJECT", "meta-home")
	namespace := strings.Trim(env("META_HOME_REGISTRY_NAMESPACE", ""), "/")
	repoApp := env("META_HOME_REPO_APP", repoMetaHome)
	repoAlexa := env("META_HOME_REPO_ALEXA", repoAlexaproxy)
	image := imageRef(login, joinRepository(namespace, repoUpgrader), version)
	engine := newDockerClient(env("META_HOME_DOCKER_SOCKET", "/var/run/docker.sock"), login, firstEnv("META_HOME_REGISTRY_USERNAME", "META_HOME_ACR_USERNAME"), firstEnv("META_HOME_REGISTRY_PASSWORD", "META_HOME_ACR_PASSWORD"))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	current, err := engine.CurrentImage(ctx, project, serviceUpgrader)
	if err == nil && current == version {
		_ = engine.CleanupLeftovers(ctx, project)
		return 0
	}
	slog.Info("replacing upgrader", "version", version)
	result, err := engine.Swap(ctx, project, serviceUpgrader, image, nil)
	if err != nil {
		slog.Error("could not replace the upgrader", "version", version, "err", err)
		return 1
	}
	if err := engine.WaitRunning(ctx, result.NewID, true); err != nil {
		_ = engine.Restore(ctx, result)
		slog.Error("the new upgrader did not become healthy, so the previous updater was restored", "version", version)
		return 1
	}
	_ = engine.DiscardPrevious(ctx, result)
	_ = engine.CleanupLeftovers(ctx, project)
	if err := updateEnvFile(env("META_HOME_ENV_FILE", "/deploy/.env"), login, joinRepository(namespace, repoApp), joinRepository(namespace, repoAlexa), joinRepository(namespace, repoUpgrader), version); err != nil {
		slog.Error("running updater build was not recorded", "version", version, "err", err)
	}
	deploy := &deployer{
		project:   project,
		login:     login,
		namespace: namespace,
		repoApp:   repoApp,
		repoAlexa: repoAlexa,
		engine:    engine,
	}
	appTag, _ := engine.CurrentImage(ctx, project, serviceHome)
	alexaTag, _ := engine.CurrentImage(ctx, project, serviceAlexa)
	if appTag == "" {
		appTag = version
	}
	if alexaTag == "" {
		alexaTag = version
	}
	removed, pruneErr := deploy.pruneExcept(ctx, appTag, alexaTag)
	if pruneErr != nil {
		slog.Error("could not remove older local images", "version", version, "err", pruneErr)
	} else if removed > 0 {
		slog.Info("removed older local images", "version", version, "count", removed)
	}
	slog.Info("upgrader replacement finished", "version", version)
	return 0
}

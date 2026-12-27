package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

const (
	repoMetaHome    = "meta-home"
	repoAlexaproxy  = "meta-home-alexaproxy"
	repoUpgrader    = "meta-home-upgrader"
	serviceHome     = "meta-home"
	serviceAlexa    = "alexaproxy"
	serviceUpgrader = "upgrader"
)

type engine interface {
	CurrentImage(ctx context.Context, project, service string) (string, error)
	Pull(ctx context.Context, image string) error
	Swap(ctx context.Context, project, service, image string, env map[string]string) (swapResult, error)
	WaitRunning(ctx context.Context, id string, requireHealthy bool) error
	Restore(ctx context.Context, result swapResult) error
	DiscardPrevious(ctx context.Context, result swapResult) error
	PruneOldImages(ctx context.Context, repositories, keepRefs []string) (int, error)
	StartUpgraderReplace(ctx context.Context, project, image, version string) error
	CleanupLeftovers(ctx context.Context, project string) error
}

type job struct {
	Status  string `json:"status"`
	Version string `json:"version,omitempty"`
	Message string `json:"message,omitempty"`
}

type deployer struct {
	project   string
	login     string
	namespace string
	repoApp   string
	repoAlexa string
	envFile   string
	engine    engine
	reg       *registry

	opMu sync.Mutex
	mu   sync.Mutex
	job  job
}

func (d *deployer) appRepository() string {
	repo := d.repoApp
	if repo == "" {
		repo = repoMetaHome
	}
	return joinRepository(d.namespace, repo)
}

func (d *deployer) alexaRepository() string {
	repo := d.repoAlexa
	if repo == "" {
		repo = repoAlexaproxy
	}
	return joinRepository(d.namespace, repo)
}

func (d *deployer) upgraderRepository() string {
	return joinRepository(d.namespace, repoUpgrader)
}

func (d *deployer) snapshot() job {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.job
}

type listedBuild struct {
	Version string `json:"version"`
	Created string `json:"created,omitempty"`
}

func tagNames(tags []publishedTag) []string {
	names := make([]string, len(tags))
	for i, tag := range tags {
		names[i] = tag.Name
	}
	return names
}

func createdByName(tags []publishedTag) map[string]time.Time {
	out := make(map[string]time.Time, len(tags))
	for _, tag := range tags {
		if prev, ok := out[tag.Name]; !ok || tag.Created.After(prev) {
			out[tag.Name] = tag.Created
		}
	}
	return out
}

func laterTime(left, right time.Time) time.Time {
	if left.After(right) {
		return left
	}
	return right
}

func (d *deployer) shared(ctx context.Context) ([]string, map[string]time.Time, error) {
	home, err := d.reg.tags(ctx, d.appRepository())
	if err != nil {
		return nil, nil, err
	}
	alexa, err := d.reg.tags(ctx, d.alexaRepository())
	if err != nil {
		return nil, nil, err
	}
	names := commonBuilds(tagNames(home), tagNames(alexa))
	homeCreated := createdByName(home)
	alexaCreated := createdByName(alexa)
	created := make(map[string]time.Time, len(names))
	for _, name := range names {
		created[name] = laterTime(homeCreated[name], alexaCreated[name])
	}
	return names, created, nil
}

func (d *deployer) list(ctx context.Context) ([]listedBuild, string, error) {
	names, created, err := d.shared(ctx)
	if err != nil {
		return nil, "", err
	}
	latest := ""
	if len(names) > 0 {
		latest = names[0]
	}
	if len(names) > 100 {
		names = names[:100]
	}
	builds := make([]listedBuild, 0, len(names))
	for _, name := range names {
		item := listedBuild{Version: name}
		if when := created[name]; !when.IsZero() {
			item.Created = when.UTC().Format(time.RFC3339)
		}
		builds = append(builds, item)
	}
	return builds, latest, nil
}

var (
	errBusy       = errors.New("an install is already running")
	errNoBuilds   = errors.New("no shared numeric build tags were found")
	errNotShared  = errors.New("that build must exist for both Meta Home and alexaproxy")
	errBadVersion = errors.New("choose a published build number")
)

func (d *deployer) begin(ctx context.Context, requested string) (string, string, error) {
	d.mu.Lock()
	busy := d.job.Status == "installing"
	d.mu.Unlock()
	if busy {
		return "", "", errBusy
	}
	version, err := d.resolve(ctx, requested)
	if err != nil {
		return "", "", err
	}
	running, err := d.engine.CurrentImage(ctx, d.project, serviceHome)
	if err == nil && running == version {
		go d.syncAfterCurrent(version)
		return version, "already", nil
	}
	d.mu.Lock()
	if d.job.Status == "installing" {
		d.mu.Unlock()
		return "", "", errBusy
	}
	d.job = job{Status: "installing", Version: version, Message: "Installing build " + version + ". This page will reconnect."}
	d.mu.Unlock()
	go d.run(version)
	return version, "installing", nil
}

func (d *deployer) resolve(ctx context.Context, requested string) (string, error) {
	builds, _, err := d.shared(ctx)
	if err != nil {
		return "", err
	}
	if requested == "latest" {
		if len(builds) == 0 {
			return "", errNoBuilds
		}
		return builds[0], nil
	}
	if _, ok := numericTag(requested); !ok {
		return "", errBadVersion
	}
	for _, build := range builds {
		if build == requested {
			return requested, nil
		}
	}
	return "", errNotShared
}

func (d *deployer) run(version string) {
	d.opMu.Lock()
	defer d.opMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			slog.Error("install panicked", "version", version)
			d.finish("failed", version, "Install stopped unexpectedly. The previous build was kept when that was still possible.")
		}
	}()
	message, err := d.install(ctx, version)
	if err != nil {
		slog.Error("install failed", "version", version, "err", err)
		d.finish("failed", version, err.Error())
		return
	}
	slog.Info("install finished", "version", version)
	d.finish("succeeded", version, message)
}

func (d *deployer) finish(status, version, message string) {
	d.mu.Lock()
	d.job = job{Status: status, Version: version, Message: message}
	d.mu.Unlock()
}

func (d *deployer) install(ctx context.Context, version string) (string, error) {
	homeImage := imageRef(d.login, d.appRepository(), version)
	alexaImage := imageRef(d.login, d.alexaRepository(), version)
	slog.Info("pulling selected build", "version", version)
	if err := d.engine.Pull(ctx, homeImage); err != nil {
		return "", errors.New("could not pull Meta Home")
	}
	if err := d.engine.Pull(ctx, alexaImage); err != nil {
		return "", errors.New("could not pull alexaproxy")
	}
	slog.Info("replacing alexaproxy", "version", version)
	alexa, err := d.engine.Swap(ctx, d.project, serviceAlexa, alexaImage, nil)
	if err != nil {
		return "", errors.New("could not restart alexaproxy, so Meta Home was left unchanged")
	}
	if err := d.engine.WaitRunning(ctx, alexa.NewID, false); err != nil {
		_ = d.engine.Restore(ctx, alexa)
		return "", errors.New("alexaproxy did not stay running, so the previous build was restored")
	}
	slog.Info("replacing meta-home", "version", version)
	home, err := d.engine.Swap(ctx, d.project, serviceHome, homeImage, map[string]string{
		"META_HOME_VERSION":  version,
		"META_HOME_BUILD_ID": version,
	})
	if err != nil {
		_ = d.engine.Restore(ctx, alexa)
		return "", errors.New("could not restart Meta Home, so the previous build was restored")
	}
	if err := d.engine.WaitRunning(ctx, home.NewID, true); err != nil {
		_ = d.engine.Restore(ctx, home)
		_ = d.engine.Restore(ctx, alexa)
		return "", errors.New("Meta Home did not become healthy, so the previous build was restored")
	}
	_ = d.engine.DiscardPrevious(ctx, home)
	_ = d.engine.DiscardPrevious(ctx, alexa)
	_ = d.engine.CleanupLeftovers(ctx, d.project)
	upgraderRepo := ""
	if tag, err := d.engine.CurrentImage(ctx, d.project, serviceUpgrader); err == nil && tag == version {
		upgraderRepo = d.upgraderRepository()
	}
	envErr := updateEnvFile(d.envFile, d.login, d.appRepository(), d.alexaRepository(), upgraderRepo, version)
	if envErr != nil {
		slog.Error("running build was not recorded", "version", version, "err", envErr)
	}
	removed, pruneErr := d.pruneExcept(ctx, version, version)
	if pruneErr != nil {
		slog.Error("could not remove older local images", "version", version, "err", pruneErr)
	} else if removed > 0 {
		slog.Info("removed older local images", "version", version, "count", removed)
	}
	syncErr := d.syncUpgrader(ctx, version)
	if syncErr != nil {
		slog.Error("upgrader was not updated to the installed build", "version", version, "err", syncErr)
	}
	if envErr != nil {
		return "Build " + version + " is running, but a later restart may return to the previous build because the deployment file could not be updated.", nil
	}
	if pruneErr != nil {
		return "Build " + version + " is running. Older local images are still on this server.", nil
	}
	if syncErr != nil {
		return "Build " + version + " is running. The updater is still on its previous image.", nil
	}
	if current, err := d.engine.CurrentImage(ctx, d.project, serviceUpgrader); err == nil && current != "" && current != version && d.reg != nil && d.upgraderTagPublished(ctx, version) {
		return "Build " + version + " is running. The updater is moving to that build.", nil
	}
	if removed > 0 {
		return "Build " + version + " is running. Older local copies were removed.", nil
	}
	return "Build " + version + " is running.", nil
}

func (d *deployer) syncAfterCurrent(version string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	d.opMu.Lock()
	defer d.opMu.Unlock()
	_ = d.engine.CleanupLeftovers(ctx, d.project)
	appTag, appErr := d.engine.CurrentImage(ctx, d.project, serviceHome)
	alexaTag, alexaErr := d.engine.CurrentImage(ctx, d.project, serviceAlexa)
	if appErr != nil || alexaErr != nil {
		slog.Error("could not inspect the running build", "app", appErr, "alexa", alexaErr)
	}
	removed, err := d.pruneExcept(ctx, appTag, alexaTag)
	if err != nil {
		slog.Error("could not remove older local images", "err", err)
	} else if removed > 0 {
		slog.Info("removed older local images", "count", removed)
	}
	if err := d.syncUpgrader(ctx, version); err != nil {
		slog.Error("upgrader was not updated to the installed build", "version", version, "err", err)
	}
}

func (d *deployer) syncUpgrader(ctx context.Context, version string) error {
	if d.engine == nil || version == "" {
		return nil
	}
	alexa, alexaErr := d.engine.CurrentImage(ctx, d.project, serviceAlexa)
	if alexaErr != nil || alexa != version {
		return nil
	}
	current, err := d.engine.CurrentImage(ctx, d.project, serviceUpgrader)
	if err != nil || current == "" || current == version {
		return nil
	}
	if d.reg == nil || !d.upgraderTagPublished(ctx, version) {
		return nil
	}
	image := imageRef(d.login, d.upgraderRepository(), version)
	slog.Info("updating upgrader to the installed build", "version", version)
	if err := d.engine.Pull(ctx, image); err != nil {
		return errors.New("could not pull the matching updater")
	}
	if err := d.engine.StartUpgraderReplace(ctx, d.project, image, version); err != nil {
		return errors.New("could not start the updater replacement")
	}
	return nil
}

func (d *deployer) upgraderTagPublished(ctx context.Context, version string) bool {
	if d.reg == nil {
		return false
	}
	tags, err := d.reg.tags(ctx, d.upgraderRepository())
	if err != nil {
		slog.Error("could not list updater builds", "err", err)
		return false
	}
	for _, tag := range tags {
		if tag.Name == version {
			return true
		}
	}
	return false
}

func (d *deployer) pruneExcept(ctx context.Context, appTag, alexaTag string) (int, error) {
	var repositories, keep []string
	add := func(repository, tag string) {
		if tag == "" || d.login == "" || !validRepo(repository) {
			return
		}
		repositories = append(repositories, d.login+"/"+repository)
		keep = append(keep, imageRef(d.login, repository, tag))
	}
	add(d.appRepository(), appTag)
	add(d.alexaRepository(), alexaTag)
	if tag, err := d.engine.CurrentImage(ctx, d.project, serviceUpgrader); err == nil {
		add(joinRepository(d.namespace, repoUpgrader), tag)
	}
	if len(repositories) == 0 {
		return 0, nil
	}
	return d.engine.PruneOldImages(ctx, repositories, keep)
}

func imageRef(login, repository, version string) string {
	return fmt.Sprintf("%s/%s:%s", login, repository, version)
}

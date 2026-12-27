package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	healthcheck := len(os.Args) > 1 && os.Args[1] == "healthcheck"
	replace := len(os.Args) > 1 && os.Args[1] == "replace"
	logger, logCloser := configureLogger(!healthcheck)
	slog.SetDefault(logger)
	if logCloser != nil {
		defer logCloser.Close()
	}

	if healthcheck {
		os.Exit(runHealthcheck())
	}
	ensureHostLogDir()
	if replace {
		os.Exit(runReplace(os.Args[2:]))
	}

	login := firstEnv("META_HOME_REGISTRY_LOGIN_SERVER", "META_HOME_ACR_LOGIN_SERVER", "ACR_LOGIN_SERVER")
	if login == "" {
		logger.Error("registry login server is required (set META_HOME_REGISTRY_LOGIN_SERVER)")
		os.Exit(1)
	}
	if !validLoginServer(login) {
		logger.Error("registry login server is invalid")
		os.Exit(1)
	}
	api := parseRegistryAPI(env("META_HOME_REGISTRY_API", "auto"))
	if api == "" {
		logger.Error("META_HOME_REGISTRY_API must be auto, acr, or oci")
		os.Exit(1)
	}
	username := firstEnv("META_HOME_REGISTRY_USERNAME", "META_HOME_ACR_USERNAME")
	password := firstEnv("META_HOME_REGISTRY_PASSWORD", "META_HOME_ACR_PASSWORD")
	token := strings.TrimSpace(os.Getenv("META_HOME_UPGRADER_TOKEN"))
	reg := newRegistry(login, username, password, api)
	engine := newDockerClient(env("META_HOME_DOCKER_SOCKET", "/var/run/docker.sock"), login, reg.username, reg.password)
	deploy := &deployer{
		project:   env("META_HOME_COMPOSE_PROJECT", "meta-home"),
		login:     login,
		namespace: strings.Trim(env("META_HOME_REGISTRY_NAMESPACE", ""), "/"),
		repoApp:   env("META_HOME_REPO_APP", "meta-home"),
		repoAlexa: env("META_HOME_REPO_ALEXA", "meta-home-alexaproxy"),
		envFile:   env("META_HOME_ENV_FILE", "/deploy/.env"),
		engine:    engine,
		reg:       reg,
		job:       job{Status: "idle"},
	}
	if !validRepo(deploy.repoApp) || !validRepo(deploy.repoAlexa) || (deploy.namespace != "" && !validRepo(deploy.namespace)) {
		logger.Error("registry repository or namespace is invalid")
		os.Exit(1)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		_ = engine.CleanupLeftovers(ctx, deploy.project)
		version, err := engine.CurrentImage(ctx, deploy.project, serviceHome)
		if err != nil {
			slog.Error("could not inspect the running build", "err", err)
			return
		}
		deploy.syncAfterCurrent(version)
	}()
	server := &http.Server{
		Addr:              ":" + env("META_HOME_UPGRADER_PORT", "8080"),
		Handler:           newHandler(token, deploy),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	logger.Info("upgrader listening",
		"addr", server.Addr,
		"registry", login,
		"api", string(reg.api),
		"configured", token != "" && reg.username != "" && reg.password != "",
	)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("upgrader failed", "err", err)
		os.Exit(1)
	}
}

func newHandler(token string, deploy *deployer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /v1/releases", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Not authorized.")
			return
		}
		builds, latest, err := deploy.list(r.Context())
		if err != nil {
			writeMapped(w, err, "Could not list published builds.")
			return
		}
		if builds == nil {
			builds = []listedBuild{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"builds": builds,
			"latest": latest,
			"job":    deploy.snapshot(),
		})
	})
	mux.HandleFunc("POST /v1/releases", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, token) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Not authorized.")
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 2048))
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "Choose a published build number.")
			return
		}
		var request struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_request", "Choose a published build number.")
			return
		}
		version, status, err := deploy.begin(r.Context(), strings.TrimSpace(request.Version))
		if err != nil {
			writeMapped(w, err, "Could not install that build.")
			return
		}
		code := http.StatusAccepted
		if status == "already" {
			code = http.StatusOK
		}
		writeJSON(w, code, map[string]string{
			"version": version,
			"status":  status,
			"message": installMessage(status, version),
		})
	})
	return mux
}

func installMessage(status, version string) string {
	if status == "already" {
		return "Build " + version + " is already running."
	}
	return "Installing build " + version + ". This page will reconnect."
}

func authorized(r *http.Request, token string) bool {
	if token == "" {
		return false
	}
	header := r.Header.Get("Authorization")
	got, ok := strings.CutPrefix(header, "Bearer ")
	if !ok || strings.TrimSpace(got) != got {
		return false
	}
	sumGot := sha256.Sum256([]byte(got))
	sumWant := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(sumGot[:], sumWant[:]) == 1
}

func writeMapped(w http.ResponseWriter, err error, fallback string) {
	switch {
	case errors.Is(err, errBusy):
		writeError(w, http.StatusConflict, "install_in_progress", "An install is already running.")
	case errors.Is(err, errBadVersion):
		writeError(w, http.StatusBadRequest, "invalid_request", "Choose a published build number.")
	case errors.Is(err, errNotShared):
		writeError(w, http.StatusBadRequest, "invalid_request", "That build must exist for both Meta Home and alexaproxy.")
	case errors.Is(err, errNoBuilds):
		writeError(w, http.StatusBadRequest, "invalid_request", "No shared published builds were found.")
	default:
		if strings.Contains(err.Error(), "not configured") {
			writeError(w, http.StatusServiceUnavailable, "not_configured", "Remote update is not configured.")
			return
		}
		message := err.Error()
		if message == "" || len(message) > 300 {
			message = fallback
		}
		writeError(w, http.StatusBadGateway, "update_failed", message)
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		status = http.StatusInternalServerError
		body = []byte(`{"error":{"code":"internal","message":"Could not update the server."}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func runHealthcheck() int {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + env("META_HOME_UPGRADER_PORT", "8080") + "/v1/health")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func firstEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

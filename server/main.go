// Command meta-home is the Meta Home backend API.
//
// It exposes the narrow allow-listed contract in contracts/openapi.yaml and
// forwards approved actions to Amazon Alexa through AlexaAdapter (alexaproxy).
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	healthcheck := len(os.Args) > 1 && os.Args[1] == "healthcheck"
	logger, logCloser := configureLogger(parseLevel(env("META_HOME_LOG_LEVEL", "info")), !healthcheck)
	slog.SetDefault(logger)
	if logCloser != nil {
		defer logCloser.Close()
	}

	if healthcheck {
		os.Exit(runHealthcheck())
	}

	cfgPath := env("META_HOME_ACTION_CONFIG", "/app/config/actions.json")
	catalog, err := LoadCatalog(cfgPath)
	if err != nil {
		logger.Error("action config could not be loaded; refusing to start", "path", cfgPath, "err", err)
		os.Exit(1)
	}
	settingsPath := strings.TrimSpace(os.Getenv("META_HOME_SETTINGS_CONFIG"))
	if settingsPath == "" {
		settingsPath = filepath.Join(filepath.Dir(cfgPath), "settings.json")
	}
	settings, err := LoadSettings(settingsPath)
	if err != nil {
		logger.Error("settings could not be loaded; refusing to start", "path", settingsPath, "err", err)
		os.Exit(1)
	}

	timeout := time.Duration(envInt("ALEXA_PROVIDER_TIMEOUT_SECONDS", 10)) * time.Second
	apiKey := os.Getenv("ALEXAPROXY_API_KEY")
	if apiKey == "" {
		logger.Warn("ALEXAPROXY_API_KEY is empty; alexaproxy will refuse requests from the Compose network")
	}
	adapter := NewAlexaproxyAdapter(env("ALEXA_PROXY_BASE_URL", "http://alexaproxy:8787"), apiKey, timeout)

	access, err := loadAccess(os.Getenv("META_HOME_ACCESS_TEAM_DOMAIN"), os.Getenv("META_HOME_ACCESS_AUD"), os.Getenv("META_HOME_ACCESS_JWKS_FILE"))
	if err != nil {
		logger.Error("cloudflare access could not be configured; refusing to start", "err", err)
		os.Exit(1)
	}
	adminEmail, err := normalizeAdminEmail(os.Getenv("META_HOME_ADMIN_EMAIL"))
	if err != nil {
		logger.Error("admin identity could not be configured", "err", err)
		os.Exit(1)
	}
	if adminEmail != "" {
		if access == nil {
			logger.Error("admin catalog management requires Cloudflare Access verification")
			os.Exit(1)
		}
	}

	srv := NewServer(ServerConfig{
		Catalog:            catalog,
		ActionConfigPath:   cfgPath,
		Settings:           settings,
		SettingsConfigPath: settingsPath,
		AdminEmail:         adminEmail,
		Adapter:            adapter,
		Version:            env("META_HOME_VERSION", "dev"),
		BuildID:            env("META_HOME_BUILD_ID", "local"),
		CommitSHA:          env("META_HOME_COMMIT_SHA", "unknown"),
		AllowedClientIDs:   splitList(os.Getenv("META_HOME_ALLOWED_CLIENT_IDS")),
		Access:             access,
		RateLimitEnabled:   envBool("META_HOME_RATE_LIMIT_ENABLED", true),
		RateLimitPerMinute: envInt("META_HOME_RATE_LIMIT_PER_MINUTE", 30),
		IdempotencyEnabled: envBool("META_HOME_IDEMPOTENCY_ENABLED", true),
		IdempotencyTTL:     10 * time.Minute,
		UpgraderURL:        env("META_HOME_UPGRADER_URL", ""),
		UpgraderToken:      strings.TrimSpace(os.Getenv("META_HOME_UPGRADER_TOKEN")),
	})

	addr := env("META_HOME_HOST", "0.0.0.0") + ":" + env("META_HOME_PORT", "8080")
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      70 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	autoCtx, stopAuto := context.WithCancel(context.Background())
	defer stopAuto()
	srv.StartAutoUpdate(autoCtx)

	go func() {
		logger.Info("meta-home listening", "addr", addr, "actions", len(catalog.Actions), "version", env("META_HOME_VERSION", "dev"))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	stopAuto()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
	logger.Info("meta-home stopped")
}

// runHealthcheck lets the distroless image run a Docker HEALTHCHECK without a shell or curl.
func runHealthcheck() int {
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + env("META_HOME_PORT", "8080") + "/v1/health")
	if err != nil {
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func env(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(env(key, "")); err == nil && v > 0 {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, err := strconv.ParseBool(env(key, "")); err == nil {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	}
	return slog.LevelInfo
}

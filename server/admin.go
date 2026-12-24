package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxActionConfigBytes = 1 << 20

//go:embed admin.html admin.js theme.js fonts
var adminFiles embed.FS

func (s *Server) adminEnabled() bool {
	return s.adminEmail != "" && s.cfg.ActionConfigPath != "" && s.cfg.Access != nil
}

func (s *Server) currentCatalog() *Catalog {
	s.catalogMu.RLock()
	defer s.catalogMu.RUnlock()
	return s.catalog
}

func (s *Server) currentSettings() Settings {
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()
	return s.settings
}

func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Access == nil {
			http.NotFound(w, r)
			return
		}
		claims, err := s.cfg.Access.verify(r.Header.Get("Cf-Access-Jwt-Assertion"), s.now())
		if err != nil {
			writeError(w, http.StatusUnauthorized, "", "unauthorized", "Not authorized.")
			return
		}
		// Cloudflare sets type "app" on browser application tokens and on
		// service tokens. Browser tokens carry email; service tokens carry
		// common_name (the client id) and are never an administrator.
		if strings.TrimSpace(claims.CommonName) != "" || !strings.EqualFold(strings.TrimSpace(claims.Email), s.adminEmail) {
			writeError(w, http.StatusForbidden, "", "forbidden", "Not authorized.")
			return
		}
		next(w, r)
	}
}

func normalizeAdminEmail(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return "", errors.New("META_HOME_ADMIN_EMAIL must be a single email address")
	}
	return strings.ToLower(value), nil
}

func (s *Server) handleAdminPage(w http.ResponseWriter, r *http.Request) {
	data, err := adminFiles.ReadFile("admin.html")
	if err != nil {
		slog.Error("admin interface asset unavailable", "asset", "admin.html", "err", err)
		http.Error(w, "Admin interface unavailable.", http.StatusInternalServerError)
		return
	}
	version := strings.TrimSpace(s.cfg.Version)
	if version == "" {
		version = "dev"
	}
	page := strings.ReplaceAll(string(data), "{{META_HOME_VERSION}}", html.EscapeString(version))
	s.writeAdminAsset(w, "text/html; charset=utf-8", []byte(page))
}

func (s *Server) handleAdminJS(w http.ResponseWriter, r *http.Request) {
	s.serveAdminAsset(w, "admin.js", "text/javascript; charset=utf-8")
}

func (s *Server) handleAdminTheme(w http.ResponseWriter, r *http.Request) {
	s.serveAdminAsset(w, "theme.js", "text/javascript; charset=utf-8")
}

func (s *Server) handleAdminFont(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	switch name {
	case "instrument-sans-400.woff2", "instrument-sans-500.woff2", "instrument-sans-600.woff2",
		"instrument-serif-400.woff2", "instrument-serif-400-italic.woff2":
		s.serveAdminAsset(w, "fonts/"+name, "font/woff2")
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) serveAdminAsset(w http.ResponseWriter, name, contentType string) {
	data, err := adminFiles.ReadFile(name)
	if err != nil {
		slog.Error("admin interface asset unavailable", "asset", name, "err", err)
		http.Error(w, "Admin interface unavailable.", http.StatusInternalServerError)
		return
	}
	s.writeAdminAsset(w, contentType, data)
}

func (s *Server) writeAdminAsset(w http.ResponseWriter, contentType string, data []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleAdminActions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		catalog := s.currentCatalog()
		writeJSON(w, http.StatusOK, catalogFile{Version: catalog.Version, Actions: catalog.Actions})
	case http.MethodPut:
		s.replaceAdminCatalog(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
	}
}

func (s *Server) replaceAdminCatalog(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "", "invalid_action_config", "Upload a JSON action catalog.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxActionConfigBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "", "invalid_action_config", "Action catalog could not be read.")
		return
	}
	if len(raw) > maxActionConfigBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "", "invalid_action_config", "Action catalog is too large.")
		return
	}
	catalog, err := ParseCatalog(raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, "", "invalid_action_config", err.Error())
		return
	}
	normalized, err := json.MarshalIndent(catalogFile{Version: catalog.Version, Actions: catalog.Actions}, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", "service_unavailable", "Action catalog could not be saved.")
		return
	}
	normalized = append(normalized, '\n')

	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if err := writeCatalogAtomic(s.cfg.ActionConfigPath, normalized); err != nil {
		slog.Error("admin action catalog save failed", "err", err)
		writeError(w, http.StatusInternalServerError, "", "service_unavailable", "Action catalog could not be saved.")
		return
	}
	s.catalog = catalog
	writeJSON(w, http.StatusOK, map[string]int{"actions": len(catalog.Actions)})
}

func writeCatalogAtomic(path string, data []byte) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("action config path is empty")
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".actions-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func (s *Server) handleAdminSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.writeAdminSettings(w, r)
	case http.MethodPut:
		s.replaceAdminSettings(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT")
		http.Error(w, "Method not allowed.", http.StatusMethodNotAllowed)
	}
}

func (s *Server) writeAdminSettings(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	devices, err := s.cfg.Adapter.Devices(ctx)
	if err != nil {
		status := http.StatusBadGateway
		message := "Alexa didn't respond."
		if errors.Is(err, ErrProviderAuthRequired) {
			status = http.StatusServiceUnavailable
			message = "Alexa sign-in needs attention."
		}
		writeError(w, status, "", "alexa_unavailable", message)
		return
	}
	settings := s.currentSettings()
	writeJSON(w, http.StatusOK, map[string]any{
		"defaultDeviceId":    settings.DefaultDeviceID,
		"unlockVoiceCodeSet": settings.unlockVoiceCodeSet(),
		"autoUpdate":         settings.AutoUpdate,
		"devices":            devices,
	})
}

func (s *Server) replaceAdminSettings(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "", "invalid_settings", "Upload JSON settings.")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, (4<<10)+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "", "invalid_settings", "Settings could not be read.")
		return
	}
	if len(raw) > 4<<10 {
		writeError(w, http.StatusRequestEntityTooLarge, "", "invalid_settings", "Settings are too large.")
		return
	}
	var incoming struct {
		DefaultDeviceID *string `json:"defaultDeviceId"`
		UnlockVoiceCode *string `json:"unlockVoiceCode"`
		AutoUpdate      *bool   `json:"autoUpdate"`
	}
	dec := json.NewDecoder(bytesReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&incoming); err != nil {
		writeError(w, http.StatusBadRequest, "", "invalid_settings", "Settings body is not valid.")
		return
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "", "invalid_settings", "Settings body is not valid.")
		return
	}
	if incoming.DefaultDeviceID == nil && incoming.UnlockVoiceCode == nil && incoming.AutoUpdate == nil {
		writeError(w, http.StatusBadRequest, "", "invalid_settings", "Settings body is not valid.")
		return
	}
	var defaultDeviceID string
	if incoming.DefaultDeviceID != nil {
		defaultDeviceID = strings.TrimSpace(*incoming.DefaultDeviceID)
		if defaultDeviceID != "" && !echoDeviceIDPattern.MatchString(defaultDeviceID) {
			writeError(w, http.StatusBadRequest, "", "invalid_settings", "Choose an Echo from the current list.")
			return
		}
		if defaultDeviceID != "" {
			ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
			defer cancel()
			devices, err := s.cfg.Adapter.Devices(ctx)
			if err != nil {
				status := http.StatusBadGateway
				message := "Alexa didn't respond."
				if errors.Is(err, ErrProviderAuthRequired) {
					status = http.StatusServiceUnavailable
					message = "Alexa sign-in needs attention."
				}
				writeError(w, status, "", "alexa_unavailable", message)
				return
			}
			found := false
			for _, device := range devices {
				if device.ID == defaultDeviceID {
					found = true
					break
				}
			}
			if !found {
				writeError(w, http.StatusNotFound, "", "unknown_device", "That Echo isn't available.")
				return
			}
		}
	}
	var unlockVoiceCode string
	if incoming.UnlockVoiceCode != nil {
		unlockVoiceCode = strings.TrimSpace(*incoming.UnlockVoiceCode)
		if unlockVoiceCode != "" && !unlockVoiceCodePattern.MatchString(unlockVoiceCode) {
			writeError(w, http.StatusBadRequest, "", "invalid_settings", "Enter the four-digit Alexa voice code.")
			return
		}
	}

	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	next := s.settings
	next.Version = 1
	if incoming.DefaultDeviceID != nil {
		next.DefaultDeviceID = defaultDeviceID
	}
	if incoming.UnlockVoiceCode != nil {
		next.UnlockVoiceCode = unlockVoiceCode
	}
	if incoming.AutoUpdate != nil {
		next.AutoUpdate = *incoming.AutoUpdate
	}
	encoded, err := encodeSettings(next)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "", "service_unavailable", "Settings could not be saved.")
		return
	}
	if strings.TrimSpace(s.cfg.SettingsConfigPath) == "" {
		writeError(w, http.StatusInternalServerError, "", "service_unavailable", "Settings could not be saved.")
		return
	}
	if err := writeCatalogAtomic(s.cfg.SettingsConfigPath, encoded); err != nil {
		slog.Error("admin settings save failed", "err", err)
		writeError(w, http.StatusInternalServerError, "", "service_unavailable", "Settings could not be saved.")
		return
	}
	s.settings = next
	if incoming.UnlockVoiceCode != nil {
		slog.Info("unlock voice code saved", "set", next.unlockVoiceCodeSet())
	}
	if incoming.AutoUpdate != nil {
		slog.Info("automatic server updates saved", "enabled", next.AutoUpdate)
		if next.AutoUpdate {
			s.kickAutoUpdate()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"defaultDeviceId":    next.DefaultDeviceID,
		"unlockVoiceCodeSet": next.unlockVoiceCodeSet(),
		"autoUpdate":         next.AutoUpdate,
	})
}

func (s *Server) handleAdminDiagnostics(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"events": s.diagnostics.list()})
}

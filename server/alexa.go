package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// AlexaAdapter is the provider seam. Replace this implementation, not the public API,
// if alexaproxy stops working.
type AlexaAdapter interface {
	Execute(ctx context.Context, a Action) error
	Ask(ctx context.Context, a Action, text string) (string, error)
	Command(ctx context.Context, a Action, text string) error
	History(ctx context.Context) ([]AlexaHistoryRecord, error)
	Devices(ctx context.Context) ([]EchoDevice, error)
	Health(ctx context.Context) ProviderHealth
}

// AlexaHistoryRecord is one recent Alexa turn. Reply text stays inside the
// server and is never written to logs or returned to clients.
type AlexaHistoryRecord struct {
	Timestamp    int64
	DeviceSerial string
	RecordKey    string
	Response     string
}

type EchoDevice struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Family string `json:"family"`
	Type   string `json:"type"`
	Online bool   `json:"online"`
	Serial string `json:"-"`
}

type ProviderHealth string

const (
	ProviderOK           ProviderHealth = "ok"
	ProviderAuthRequired ProviderHealth = "auth_required"
	ProviderUnavailable  ProviderHealth = "unavailable"
)

// Normalized provider errors. Upstream bodies are never returned to clients.
var (
	ErrProviderAuthRequired = errors.New("provider_auth_required")
	ErrProviderUnavailable  = errors.New("provider_unavailable")
	ErrProviderRateLimited  = errors.New("provider_rate_limited")
	ErrProviderTimeout      = errors.New("provider_timeout")
	ErrActionFailed         = errors.New("action_failed")
	ErrUnlockCodeRequired   = errors.New("unlock_code_required")
	ErrUnlockCodeRejected   = errors.New("unlock_code_rejected")
	ErrUnlockLockFailed     = errors.New("unlock_lock_failed")
)

type alexaproxyAdapter struct {
	baseURL   string
	apiKey    string
	client    *http.Client
	askClient *http.Client
	diag      *providerDiagnostics
}

// apiKey is required because alexaproxy refuses non-tailnet callers (such as the
// Compose network) unless it runs with --allow-all, and then it requires a key.
func NewAlexaproxyAdapter(baseURL, apiKey string, timeout time.Duration) AlexaAdapter {
	askTimeout := timeout
	if askTimeout < 30*time.Second {
		askTimeout = 30 * time.Second
	}
	return &alexaproxyAdapter{
		baseURL:   strings.TrimRight(baseURL, "/"),
		apiKey:    apiKey,
		client:    &http.Client{Timeout: timeout},
		askClient: &http.Client{Timeout: askTimeout},
	}
}

// Execute maps an approved action to a fixed alexaproxy call.
// Upstream (README): POST /command {text, device} runs a voice command as if spoken.
func (p *alexaproxyAdapter) Execute(ctx context.Context, a Action) error {
	if a.Operation != "command" {
		return ErrActionFailed
	}
	body := map[string]string{"text": a.Target}
	if a.Device != "" {
		body["device"] = a.Device
	}
	resp, err := p.do(ctx, http.MethodPost, "/command", body)
	if err != nil {
		slog.Warn("alexaproxy command failed", diagnosticLogAttrs(ctx, a.ID, 0, err, "")...)
		p.recordDiagnostic(ctx, a.ID, "command", 0, err, "")
		return err
	}
	status := resp.StatusCode
	err, detail := p.interpret(resp)
	logAlexaproxyCommand(ctx, a.ID, a.Target, true, status, err, detail)
	p.recordDiagnostic(ctx, a.ID, "command", status, err, detail)
	return err
}

// Command sends fixed text to one Echo. The text is not logged, so an unlock
// voice code cannot land in Meta Home logs.
func (p *alexaproxyAdapter) Command(ctx context.Context, a Action, text string) error {
	body := map[string]string{"text": text}
	if a.Device != "" {
		body["device"] = a.Device
	}
	resp, err := p.do(ctx, http.MethodPost, "/command", body)
	if err != nil {
		slog.Warn("alexaproxy command failed", diagnosticLogAttrs(ctx, a.ID, 0, err, "")...)
		p.recordDiagnostic(ctx, a.ID, "command", 0, err, "")
		return err
	}
	status := resp.StatusCode
	err, detail := p.interpret(resp)
	logAlexaproxyCommand(ctx, a.ID, "", false, status, err, detail)
	p.recordDiagnostic(ctx, a.ID, "command", status, err, detail)
	return err
}

// History reads recent Alexa turns. Upstream: GET /history?limit=20.
// Successful history bodies stay inside the server. A failed history call logs
// the status and a redacted provider error, including alexaproxy 502 responses.
func (p *alexaproxyAdapter) History(ctx context.Context) ([]AlexaHistoryRecord, error) {
	resp, err := p.do(ctx, http.MethodGet, "/history?limit=20", nil)
	if err != nil {
		slog.Warn("alexaproxy history failed", diagnosticLogAttrs(ctx, diagnosticAction(ctx), 0, err, "")...)
		p.recordDiagnostic(ctx, "", "history", 0, err, "")
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		p.recordDiagnostic(ctx, "", "history", resp.StatusCode, ErrProviderUnavailable, "")
		return nil, ErrProviderUnavailable
	}
	var upstreamError struct {
		LoginRequired bool   `json:"login_required"`
		Error         string `json:"error"`
	}
	_ = json.Unmarshal(raw, &upstreamError)
	detail := strings.TrimSpace(upstreamError.Error)
	if upstreamError.LoginRequired {
		logAlexaproxyHistory(ctx, resp.StatusCode, ErrProviderAuthRequired, detail)
		p.recordDiagnostic(ctx, "", "history", resp.StatusCode, ErrProviderAuthRequired, detail)
		return nil, ErrProviderAuthRequired
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode != http.StatusOK {
		fail := ErrProviderUnavailable
		if providerRateLimited(detail) {
			fail = ErrProviderRateLimited
		}
		logAlexaproxyHistory(ctx, resp.StatusCode, fail, detail)
		p.recordDiagnostic(ctx, "", "history", resp.StatusCode, fail, detail)
		return nil, fail
	}
	var parsed []struct {
		RecordKey string `json:"recordKey"`
		Timestamp int64  `json:"timestamp"`
		Device    string `json:"device"`
		Response  string `json:"alexaResponse"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		logAlexaproxyHistory(ctx, resp.StatusCode, ErrProviderUnavailable, "unreadable")
		p.recordDiagnostic(ctx, "", "history", resp.StatusCode, ErrProviderUnavailable, "unreadable")
		return nil, ErrProviderUnavailable
	}
	logAlexaproxyHistory(ctx, resp.StatusCode, nil, "")
	p.recordDiagnostic(ctx, "", "history", resp.StatusCode, nil, "")
	records := make([]AlexaHistoryRecord, 0, len(parsed))
	for _, item := range parsed {
		records = append(records, AlexaHistoryRecord{
			Timestamp:    item.Timestamp,
			DeviceSerial: item.Device,
			RecordKey:    item.RecordKey,
			Response:     item.Response,
		})
	}
	return records, nil
}

// Ask sends a fixed utterance and returns Alexa's spoken reply.
// Upstream: POST /ask {text, device, timeout} waits for the history reply.
// The reply text is returned to the caller and is never written to logs.
func (p *alexaproxyAdapter) Ask(ctx context.Context, a Action, text string) (string, error) {
	body := map[string]any{"text": text, "timeout": 15}
	if a.Device != "" {
		body["device"] = a.Device
	}
	resp, err := p.doAsk(ctx, body)
	if err != nil {
		slog.Warn("alexaproxy ask failed", "actionId", a.ID, "outcome", outcome(err))
		return "", err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", ErrProviderUnavailable
	}
	var parsed struct {
		OK            bool   `json:"ok"`
		LoginRequired bool   `json:"login_required"`
		Response      string `json:"response"`
	}
	_ = json.Unmarshal(raw, &parsed)
	switch {
	case parsed.LoginRequired:
		err = ErrProviderAuthRequired
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		err = ErrProviderUnavailable
	case resp.StatusCode >= 500:
		err = ErrProviderUnavailable
	case resp.StatusCode == http.StatusOK && parsed.OK && strings.TrimSpace(parsed.Response) != "":
		slog.Info("alexaproxy ask", "actionId", a.ID, "status", resp.StatusCode, "outcome", "ok")
		return parsed.Response, nil
	default:
		err = ErrActionFailed
	}
	slog.Info("alexaproxy ask", "actionId", a.ID, "status", resp.StatusCode, "outcome", outcome(err))
	return "", err
}

func (p *alexaproxyAdapter) doAsk(ctx context.Context, body any) (*http.Response, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/ask", bytes.NewReader(b))
	if err != nil {
		return nil, ErrProviderUnavailable
	}
	req.Header.Set("Content-Type", "application/json")
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.askClient.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
			return nil, ErrProviderTimeout
		}
		return nil, ErrProviderUnavailable
	}
	return resp, nil
}

func (p *alexaproxyAdapter) Devices(ctx context.Context) ([]EchoDevice, error) {
	resp, err := p.do(ctx, http.MethodGet, "/devices", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read device list", ErrProviderUnavailable)
	}

	var upstreamError struct {
		LoginRequired bool   `json:"login_required"`
		Error         string `json:"error"`
	}
	_ = json.Unmarshal(raw, &upstreamError)
	if upstreamError.LoginRequired {
		return nil, ErrProviderAuthRequired
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden ||
		resp.StatusCode >= http.StatusInternalServerError || resp.StatusCode != http.StatusOK {
		if providerRateLimited(strings.TrimSpace(upstreamError.Error)) {
			return nil, ErrProviderRateLimited
		}
		return nil, ErrProviderUnavailable
	}

	var response []struct {
		Name   string `json:"name"`
		Serial string `json:"serial"`
		Family string `json:"family"`
		Type   string `json:"type"`
		Online bool   `json:"online"`
	}
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("%w: invalid device list response", ErrProviderUnavailable)
	}

	devices := make([]EchoDevice, 0, len(response))
	for _, device := range response {
		if device.Name == "" || device.Serial == "" {
			return nil, fmt.Errorf("%w: device list is missing required fields", ErrProviderUnavailable)
		}
		devices = append(devices, EchoDevice{
			ID:     echoDeviceID(device.Serial),
			Name:   device.Name,
			Family: device.Family,
			Type:   device.Type,
			Online: device.Online,
			Serial: device.Serial,
		})
	}
	sort.Slice(devices, func(i, j int) bool {
		if devices[i].Name == devices[j].Name {
			return devices[i].ID < devices[j].ID
		}
		return devices[i].Name < devices[j].Name
	})
	return devices, nil
}

func echoDeviceID(serial string) string {
	sum := sha256.Sum256([]byte(serial))
	return hex.EncodeToString(sum[:])
}

// Health uses GET /status; upstream reports auth.state ok|unchecked|not_logged_in|invalid.
func (p *alexaproxyAdapter) Health(ctx context.Context) ProviderHealth {
	resp, err := p.do(ctx, http.MethodGet, "/status", nil)
	if err != nil {
		return ProviderUnavailable
	}
	defer resp.Body.Close()
	var s struct {
		Auth struct {
			State string `json:"state"`
		} `json:"auth"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&s)
	state := s.Auth.State
	if state == "" {
		state = resp.Header.Get("X-Alexa-Auth")
	}
	switch state {
	case "ok", "unchecked":
		return ProviderOK
	case "not_logged_in", "invalid":
		return ProviderAuthRequired
	}
	return ProviderUnavailable
}

func (p *alexaproxyAdapter) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+path, r)
	if err != nil {
		return nil, ErrProviderUnavailable
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
			return nil, ErrProviderTimeout
		}
		return nil, ErrProviderUnavailable
	}
	return resp, nil
}

func (p *alexaproxyAdapter) interpret(resp *http.Response) (error, string) {
	defer resp.Body.Close()
	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if readErr != nil {
		return ErrProviderUnavailable, "unreadable"
	}
	var r struct {
		OK            bool   `json:"ok"`
		LoginRequired bool   `json:"login_required"`
		Error         string `json:"error"`
	}
	_ = json.Unmarshal(raw, &r)
	detail := strings.TrimSpace(r.Error)
	switch {
	case r.LoginRequired:
		return ErrProviderAuthRequired, detail
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		// api_key_required / not reachable: a configuration problem, not an Amazon login problem.
		return ErrProviderUnavailable, detail
	case resp.StatusCode >= 500:
		if providerRateLimited(detail) {
			return ErrProviderRateLimited, detail
		}
		return ErrProviderUnavailable, detail
	case resp.StatusCode == http.StatusOK && r.OK:
		return nil, ""
	}
	// Anything not explicitly ok is a failure: never report false success.
	return ErrActionFailed, detail
}

// logAlexaproxyHistory records the history outcome. Reply text is never logged,
// and any provider error is redacted before logging.
func logAlexaproxyHistory(ctx context.Context, status int, err error, detail string) {
	slog.Info("alexaproxy history", diagnosticLogAttrs(ctx, diagnosticAction(ctx), status, err, detail)...)
}

func logAlexaproxyCommand(ctx context.Context, actionID, target string, includeTarget bool, status int, err error, detail string) {
	attrs := diagnosticLogAttrs(ctx, actionID, status, err, detail)
	if includeTarget {
		attrs = append(attrs, "target", target)
	}
	slog.Info("alexaproxy command", attrs...)
}

func diagnosticLogAttrs(ctx context.Context, actionID string, status int, err error, detail string) []any {
	attrs := []any{"status", status, "outcome", outcome(err)}
	if actionID != "" {
		attrs = append(attrs, "actionId", actionID)
	}
	if clientID := diagnosticClient(ctx); clientID != "" {
		attrs = append(attrs, "clientId", clientID)
	}
	if err != nil {
		if redacted := redactProviderError(detail); redacted != "" {
			attrs = append(attrs, "providerError", redacted)
		}
	}
	return attrs
}

var (
	providerDigitRun   = regexp.MustCompile(`\d{4,}`)
	providerDigitWords = regexp.MustCompile(`(?i)\b(?:zero|one|two|three|four|five|six|seven|eight|nine)(?:\s+(?:zero|one|two|three|four|five|six|seven|eight|nine)){3}\b`)
)

func providerRateLimited(detail string) bool {
	return strings.Contains(detail, "API error 429")
}

func redactProviderError(detail string) string {
	detail = strings.TrimSpace(detail)
	if detail == "" {
		return ""
	}
	detail = providerDigitRun.ReplaceAllString(detail, "[redacted]")
	detail = providerDigitWords.ReplaceAllString(detail, "[redacted]")
	if utf8.RuneCountInString(detail) > 240 {
		detail = string([]rune(detail)[:240])
	}
	return detail
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}

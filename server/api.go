package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

type ServerConfig struct {
	Catalog            *Catalog
	ActionConfigPath   string
	Settings           Settings
	SettingsConfigPath string
	AdminEmail         string
	Adapter            AlexaAdapter
	Version            string
	BuildID            string
	CommitSHA          string
	AllowedClientIDs   []string
	Access             *accessVerifier
	RateLimitEnabled   bool
	RateLimitPerMinute int
	IdempotencyEnabled bool
	IdempotencyTTL     time.Duration
	UpgraderURL        string
	UpgraderToken      string
	UnlockReplyWait    time.Duration
	ProviderWait       time.Duration
}

type Server struct {
	cfg            ServerConfig
	catalogMu      sync.RWMutex
	catalog        *Catalog
	settingsMu     sync.RWMutex
	settings       Settings
	adminEmail     string
	limiter        *rateLimiter
	idem           *idempotencyStore
	confirmations  *confirmationStore
	now            func() time.Time
	upgraderClient *http.Client
	diagnostics    *providerDiagnostics
	autoUpdateKick chan struct{}
	autoUpdateMu   sync.Mutex
	autoFailedFor  string
	autoFailedAt   time.Time
	providerGate   chan struct{}
	healthMu       sync.Mutex
	lastHealth     ProviderHealth
}

func NewServer(cfg ServerConfig) *Server {
	settings := cfg.Settings
	if settings.Version == 0 {
		settings = emptySettings()
	}
	s := &Server{
		cfg:           cfg,
		catalog:       cfg.Catalog,
		settings:      settings,
		limiter:       newRateLimiter(cfg.RateLimitPerMinute, time.Minute),
		idem:          newIdempotencyStore(cfg.IdempotencyTTL),
		confirmations: newConfirmationStore(30 * time.Second),
		now:           time.Now,
		adminEmail:    cfg.AdminEmail,
		upgraderClient: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("upgrader redirect refused")
			},
		},
		autoUpdateKick: make(chan struct{}, 1),
		providerGate:   make(chan struct{}, 1),
	}
	s.diagnostics = openProviderDiagnostics(strings.TrimSpace(os.Getenv("META_HOME_LOG_DIR")), providerDiagnosticLimit, func() time.Time { return s.now() })
	if sink, ok := cfg.Adapter.(diagnosticSink); ok {
		sink.setDiagnostics(s.diagnostics)
	}
	return s
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", s.handleHealth)
	mux.HandleFunc("GET /v1/actions", s.requireClient(s.handleActions))
	mux.HandleFunc("GET /v1/devices", s.requireClient(s.handleDevices))
	mux.HandleFunc("POST /v1/actions/execute", s.requireClient(s.handleExecute))
	if s.adminEnabled() {
		mux.HandleFunc("GET /admin", s.requireAdmin(s.handleAdminPage))
		mux.HandleFunc("GET /admin/app.js", s.requireAdmin(s.handleAdminJS))
		mux.HandleFunc("GET /admin/theme.js", s.requireAdmin(s.handleAdminTheme))
		mux.HandleFunc("GET /admin/font/{name}", s.requireAdmin(s.handleAdminFont))
		mux.HandleFunc("GET /v1/admin/actions", s.requireAdmin(s.handleAdminActions))
		mux.HandleFunc("PUT /v1/admin/actions", s.requireAdmin(s.handleAdminActions))
		mux.HandleFunc("GET /v1/admin/settings", s.requireAdmin(s.handleAdminSettings))
		mux.HandleFunc("PUT /v1/admin/settings", s.requireAdmin(s.handleAdminSettings))
		mux.HandleFunc("GET /v1/admin/releases", s.requireAdmin(s.handleAdminReleases))
		mux.HandleFunc("POST /v1/admin/releases", s.requireAdmin(s.handleAdminReleases))
		mux.HandleFunc("GET /v1/admin/diagnostics", s.requireAdmin(s.handleAdminDiagnostics))
	}
	return mux
}

// --- handlers ---

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"version":  s.cfg.Version,
		"buildId":  s.cfg.BuildID,
		"commit":   s.cfg.CommitSHA,
		"provider": s.providerHealth(ctx),
	})
}

func (s *Server) handleActions(w http.ResponseWriter, r *http.Request) {
	type pub struct {
		ID          string   `json:"id"`
		Description string   `json:"description"`
		Phrases     []string `json:"phrases"`
	}
	list := []pub{}
	for _, a := range s.currentCatalog().Enabled() {
		list = append(list, pub{
			ID:          a.ID,
			Description: a.Description,
			Phrases:     append([]string{}, a.Phrases...),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"actions": list})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), s.providerWait())
	defer cancel()

	devices, err := s.providerDevices(ctx)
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
	payload := map[string]any{"devices": devices}
	if id := s.currentSettings().DefaultDeviceID; id != "" {
		payload["defaultDeviceId"] = id
	}
	writeJSON(w, http.StatusOK, payload)
}

type executeRequest struct {
	RequestID       string `json:"requestId"`
	ActionID        string `json:"actionId"`
	DeviceID        string `json:"deviceId,omitempty"`
	ConfirmationID  string `json:"confirmationId,omitempty"`
	Source          string `json:"source"`
	ClientTimestamp string `json:"clientTimestamp"`
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var echoDeviceIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var allowedSources = map[string]bool{"rayban-gen2": true, "android-debug": true}

func (s *Server) handleExecute(w http.ResponseWriter, r *http.Request) {
	var req executeRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "", "invalid_request", "Request body is not valid.")
		return
	}
	if !uuidPattern.MatchString(req.RequestID) || !actionIDPattern.MatchString(req.ActionID) ||
		!allowedSources[req.Source] || !validTimestamp(req.ClientTimestamp) ||
		(req.DeviceID != "" && !echoDeviceIDPattern.MatchString(req.DeviceID)) ||
		(req.ConfirmationID != "" && !uuidPattern.MatchString(req.ConfirmationID)) {
		writeError(w, http.StatusBadRequest, req.RequestID, "invalid_request", "Request fields are missing or invalid.")
		return
	}

	client := r.Header.Get("CF-Access-Client-Id")
	if s.cfg.RateLimitEnabled && !s.limiter.Allow(client, s.now()) {
		writeError(w, http.StatusTooManyRequests, req.RequestID, "rate_limited", "Too many requests. Try again shortly.")
		return
	}

	// Idempotency: same requestId returns the original outcome; never re-executes.
	if s.cfg.IdempotencyEnabled {
		fingerprint := req.ActionID + "\x00" + req.DeviceID
		if prev, ok, inFlight := s.idem.Begin(req.RequestID, fingerprint, s.now()); ok {
			if inFlight || prev.fingerprint != fingerprint {
				writeError(w, http.StatusConflict, req.RequestID, "invalid_request", "This requestId is already in use.")
				return
			}
			w.Header().Set("Idempotent-Replay", "true")
			writeRaw(w, prev.status, prev.body)
			return
		}
	}
	status, body := s.execute(r.Context(), req, client)
	if s.cfg.IdempotencyEnabled {
		s.idem.Finish(req.RequestID, status, body, s.now())
	}
	writeRaw(w, status, body)
}

func (s *Server) execute(ctx context.Context, req executeRequest, clientID string) (int, []byte) {
	ctx = withDiagnosticClient(ctx, clientID)
	a, ok := s.currentCatalog().Actions[req.ActionID]
	if !ok {
		return errorBody(http.StatusNotFound, req.RequestID, "unknown_action", "That action isn't available.")
	}
	if !a.Enabled {
		return errorBody(http.StatusForbidden, req.RequestID, "action_blocked", "That action is turned off.")
	}
	if a.ConfirmationRequired {
		if req.ConfirmationID == "" {
			id := s.confirmations.Issue(clientID, req.ActionID, req.DeviceID, s.now())
			slog.Info("confirmation issued", "requestId", req.RequestID, "actionId", req.ActionID, "source", req.Source)
			return confirmationBody(req.RequestID, id, "Say yes to "+a.Description+".")
		}
		if !s.confirmations.Consume(req.ConfirmationID, clientID, req.ActionID, req.DeviceID, s.now()) {
			slog.Info("confirmation rejected", "requestId", req.RequestID, "actionId", req.ActionID, "source", req.Source)
			return errorBody(http.StatusConflict, req.RequestID, "confirmation_required", "Say yes again to "+a.Description+".")
		}
		slog.Info("confirmation accepted", "requestId", req.RequestID, "actionId", req.ActionID, "source", req.Source)
	} else if req.ConfirmationID != "" {
		return errorBody(http.StatusBadRequest, req.RequestID, "invalid_request", "That action does not use confirmation.")
	}
	targetID := req.DeviceID
	if targetID == "" && strings.TrimSpace(a.Device) == "" {
		targetID = s.currentSettings().DefaultDeviceID
	}
	if err := s.acquireProvider(ctx); err != nil {
		return errorBody(http.StatusBadGateway, req.RequestID, "alexa_unavailable", "Alexa didn't respond.")
	}
	defer s.releaseProvider()
	if targetID != "" {
		devices, err := s.providerDevicesLocked(ctx)
		if err != nil {
			if errors.Is(err, ErrProviderAuthRequired) {
				return errorBody(http.StatusServiceUnavailable, req.RequestID, "alexa_unavailable", "Alexa sign-in needs attention.")
			}
			return errorBody(http.StatusBadGateway, req.RequestID, "alexa_unavailable", "Alexa didn't respond.")
		}
		found := false
		for _, device := range devices {
			if device.ID == targetID {
				if !device.Online {
					return errorBody(http.StatusConflict, req.RequestID, "device_unavailable", "That Echo is offline.")
				}
				a.Device = device.Serial
				found = true
				break
			}
		}
		if !found {
			return errorBody(http.StatusNotFound, req.RequestID, "unknown_device", "That Echo isn't available.")
		}
	}

	start := s.now()
	err := s.runProvider(ctx, a)
	slog.Info("action executed", "requestId", req.RequestID, "actionId", a.ID, "source", req.Source,
		"clientId", clientID, "outcome", outcome(err), "latencyMs", s.now().Sub(start).Milliseconds())

	switch {
	case err == nil:
		b, _ := json.Marshal(map[string]any{"requestId": req.RequestID, "accepted": true, "message": a.Description})
		return http.StatusOK, b
	case errors.Is(err, ErrUnlockCodeRequired):
		return errorBody(http.StatusConflict, req.RequestID, "alexa_unavailable", "Save the Alexa unlock voice code in admin.")
	case errors.Is(err, ErrUnlockCodeRejected):
		return errorBody(http.StatusBadGateway, req.RequestID, "alexa_unavailable", "Alexa still asked for the voice code.")
	case errors.Is(err, ErrUnlockLockFailed):
		return errorBody(http.StatusBadGateway, req.RequestID, "alexa_unavailable", "The lock is not responding.")
	case errors.Is(err, ErrProviderAuthRequired):
		return errorBody(http.StatusServiceUnavailable, req.RequestID, "alexa_unavailable", "Alexa sign-in needs attention.")
	case errors.Is(err, ErrProviderTimeout), errors.Is(err, ErrProviderUnavailable), errors.Is(err, ErrProviderRateLimited):
		return errorBody(http.StatusBadGateway, req.RequestID, "alexa_unavailable", "Alexa didn't respond.")
	default:
		return errorBody(http.StatusBadGateway, req.RequestID, "alexa_unavailable", "Alexa couldn't complete that action.")
	}
}

func (s *Server) runProvider(ctx context.Context, a Action) error {
	ctx = withDiagnosticAction(ctx, a.ID)
	if !strings.HasSuffix(a.ID, "_unlock") {
		return s.executeWithRateLimitRetry(ctx, a)
	}
	code := s.currentSettings().UnlockVoiceCode
	text, ok := unlockCommandText(a.Target, code)
	if !ok {
		slog.Info("unlock voice code missing", "actionId", a.ID)
		return ErrUnlockCodeRequired
	}
	// Live unlock succeeded when the catalog phrase and the saved code, spoken
	// as digit words, went out as one /command. A second bare-digit command was
	// rejected, and a later follow-up did not finish the unlock. Keep watching
	// history after Alexa starts unlocking so a later "not responding" fails closed.
	started := s.now()
	if err := s.commandUnlockText(ctx, a, text, "unlock command rate limited"); err != nil {
		return err
	}
	return s.waitForUnlockResult(ctx, a, started)
}

func (s *Server) waitForUnlockResult(ctx context.Context, a Action, started time.Time) error {
	deadline := started.Add(s.unlockReplyWait())
	sinceMs := started.Add(-2 * time.Second).UnixMilli()
	var last string
	var lastErr error
	startedUnlock := false
	rateAttempt := 0
	for {
		records, err := s.cfg.Adapter.History(ctx)
		wait := s.unlockHistoryPoll()
		if err != nil {
			lastErr = err
			if errors.Is(err, ErrProviderAuthRequired) {
				return err
			}
			if errors.Is(err, ErrProviderRateLimited) {
				rateAttempt++
				wait = s.unlockRateLimitWait(rateAttempt)
				slog.Info("unlock history rate limited", "actionId", diagnosticAction(ctx))
			} else {
				rateAttempt = 0
			}
		} else if reply := latestAlexaReply(records, a.Device, sinceMs); reply != "" && reply != last {
			last = reply
			lastErr = nil
			rateAttempt = 0
			switch {
			case asksForVoiceCode(reply):
				slog.Info("unlock voice code rejected", "actionId", a.ID)
				return ErrUnlockCodeRejected
			case unlockReplyFailed(reply):
				slog.Info("unlock lock failed", "actionId", a.ID)
				return ErrUnlockLockFailed
			case unlockReplyStarted(reply):
				startedUnlock = true
			}
		} else {
			lastErr = nil
			rateAttempt = 0
		}
		if !s.now().Before(deadline) {
			if startedUnlock {
				slog.Info("unlock command accepted", "actionId", a.ID)
				return nil
			}
			if last != "" {
				return ErrActionFailed
			}
			if errors.Is(lastErr, ErrProviderRateLimited) {
				return ErrProviderRateLimited
			}
			if lastErr != nil {
				return lastErr
			}
			return ErrProviderTimeout
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ErrProviderTimeout
		case <-timer.C:
		}
	}
}

func (s *Server) unlockReplyWait() time.Duration {
	if s.cfg.UnlockReplyWait > 0 {
		return s.cfg.UnlockReplyWait
	}
	return 20 * time.Second
}

func (s *Server) unlockHistoryPoll() time.Duration {
	if s.cfg.UnlockReplyWait > 0 && s.cfg.UnlockReplyWait < time.Second {
		return s.cfg.UnlockReplyWait / 2
	}
	return 2 * time.Second
}

func (s *Server) unlockRateLimitWait(attempt int) time.Duration {
	if s.cfg.UnlockReplyWait > 0 && s.cfg.UnlockReplyWait < time.Second {
		return time.Millisecond
	}
	return time.Duration(attempt) * 2 * time.Second
}

func (s *Server) providerWait() time.Duration {
	if s.cfg.ProviderWait > 0 {
		return s.cfg.ProviderWait
	}
	return 45 * time.Second
}

func (s *Server) acquireProvider(ctx context.Context) error {
	select {
	case s.providerGate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) tryAcquireProvider() bool {
	select {
	case s.providerGate <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Server) releaseProvider() {
	select {
	case <-s.providerGate:
	default:
	}
}

func (s *Server) providerHealth(ctx context.Context) ProviderHealth {
	if !s.tryAcquireProvider() {
		s.healthMu.Lock()
		cached := s.lastHealth
		s.healthMu.Unlock()
		if cached != "" {
			return cached
		}
		return ProviderOK
	}
	defer s.releaseProvider()
	health := s.cfg.Adapter.Health(ctx)
	s.healthMu.Lock()
	s.lastHealth = health
	s.healthMu.Unlock()
	return health
}

func (s *Server) providerDevices(ctx context.Context) ([]EchoDevice, error) {
	if err := s.acquireProvider(ctx); err != nil {
		return nil, ErrProviderTimeout
	}
	defer s.releaseProvider()
	return s.providerDevicesLocked(ctx)
}

func (s *Server) providerDevicesLocked(ctx context.Context) ([]EchoDevice, error) {
	const maxAttempts = 3
	var devices []EchoDevice
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		devices, err = s.cfg.Adapter.Devices(ctx)
		if err == nil || !errors.Is(err, ErrProviderRateLimited) || attempt == maxAttempts {
			return devices, err
		}
		slog.Info("device list rate limited")
		timer := time.NewTimer(s.unlockRateLimitWait(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ErrProviderTimeout
		case <-timer.C:
		}
	}
	return devices, err
}

func (s *Server) executeWithRateLimitRetry(ctx context.Context, a Action) error {
	const maxAttempts = 3
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err = s.cfg.Adapter.Execute(ctx, a)
		if err == nil || !errors.Is(err, ErrProviderRateLimited) || attempt == maxAttempts {
			return err
		}
		slog.Info("command rate limited", "actionId", a.ID)
		timer := time.NewTimer(s.unlockRateLimitWait(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ErrProviderTimeout
		case <-timer.C:
		}
	}
	return err
}

// commandUnlockText sends the catalog unlock phrase together with the stored
// voice code as digit words. Amazon 429 means the command was not accepted, so
// the same text is retried after a pause. Any other provider failure, including
// a 400, fails closed without a retry. The command text is never written to logs.
func (s *Server) commandUnlockText(ctx context.Context, a Action, text, rateLimitLog string) error {
	const maxAttempts = 3
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		err = s.cfg.Adapter.Command(ctx, a, text)
		if err == nil || !errors.Is(err, ErrProviderRateLimited) || attempt == maxAttempts {
			return err
		}
		slog.Info(rateLimitLog, "actionId", a.ID)
		timer := time.NewTimer(s.unlockRateLimitWait(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return ErrProviderTimeout
		case <-timer.C:
		}
	}
	return err
}

func latestAlexaReply(records []AlexaHistoryRecord, serial string, sinceMs int64) string {
	var best AlexaHistoryRecord
	found := false
	for _, record := range records {
		if strings.TrimSpace(record.Response) == "" || record.Timestamp < sinceMs {
			continue
		}
		if serial != "" && record.DeviceSerial != serial && !strings.Contains(record.RecordKey, serial) {
			continue
		}
		if !found || record.Timestamp >= best.Timestamp {
			best = record
			found = true
		}
	}
	if !found {
		return ""
	}
	return best.Response
}

// requireClient is server-side authorization in addition to Cloudflare Access.
//
// When Access verification is configured, CF-Access-Client-Id is not trusted:
// Cloudflare strips it, and a caller who can reach the container could spoof it.
// The client id is the verified JWT common_name claim. Otherwise the raw header
// is used, which is the pre-Access and unit-test path.
// An empty allow-list denies every caller.
func (s *Server) requireClient(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var id string
		if s.cfg.Access != nil {
			verified, err := s.cfg.Access.clientID(r.Header.Get("Cf-Access-Jwt-Assertion"), s.now())
			if err != nil {
				slog.Info("access token rejected")
				writeError(w, http.StatusUnauthorized, "", "unauthorized", "Not authorized.")
				return
			}
			id = verified
			r.Header.Set("CF-Access-Client-Id", id)
		} else {
			id = r.Header.Get("CF-Access-Client-Id")
		}
		if id == "" || !s.clientAllowed(id) {
			writeError(w, http.StatusUnauthorized, "", "unauthorized", "Not authorized.")
			return
		}
		next(w, r)
	}
}

func (s *Server) clientAllowed(id string) bool {
	ok := false
	for _, allowed := range s.cfg.AllowedClientIDs {
		if subtle.ConstantTimeCompare([]byte(allowed), []byte(id)) == 1 {
			ok = true
		}
	}
	return ok
}

// --- helpers ---

func validTimestamp(s string) bool {
	_, err := time.Parse(time.RFC3339, s)
	return err == nil
}

func outcome(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

func confirmationBody(requestID, confirmationID, msg string) (int, []byte) {
	b, _ := json.Marshal(map[string]any{
		"requestId":      requestID,
		"accepted":       false,
		"confirmationId": confirmationID,
		"error":          map[string]string{"code": "confirmation_required", "message": msg},
	})
	return http.StatusConflict, b
}

func errorBody(status int, requestID, code, msg string) (int, []byte) {
	b, _ := json.Marshal(map[string]any{
		"requestId": requestID,
		"accepted":  false,
		"error":     map[string]string{"code": code, "message": msg},
	})
	return status, b
}

func writeError(w http.ResponseWriter, status int, requestID, code, msg string) {
	st, b := errorBody(status, requestID, code, msg)
	writeRaw(w, st, b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, _ := json.Marshal(v)
	writeRaw(w, status, b)
}

func writeRaw(w http.ResponseWriter, status int, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// --- rate limiting (fixed window per client id) ---

type rateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string]*windowCount
}

type windowCount struct {
	start time.Time
	n     int
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, hits: map[string]*windowCount{}}
}

func (l *rateLimiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	wc, ok := l.hits[key]
	if !ok || now.Sub(wc.start) >= l.window {
		if len(l.hits) > 1000 {
			l.hits = map[string]*windowCount{}
		}
		l.hits[key] = &windowCount{start: now, n: 1}
		return true
	}
	if wc.n >= l.limit {
		return false
	}
	wc.n++
	return true
}

// --- spoken confirmation for lock, unlock, open, and close ---

type pendingConfirmation struct {
	clientID string
	actionID string
	deviceID string
	expires  time.Time
}

type confirmationStore struct {
	mu    sync.Mutex
	ttl   time.Duration
	items map[string]pendingConfirmation
}

func newConfirmationStore(ttl time.Duration) *confirmationStore {
	return &confirmationStore{ttl: ttl, items: map[string]pendingConfirmation{}}
}

func (s *confirmationStore) Issue(clientID, actionID, deviceID string, now time.Time) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, item := range s.items {
		if now.After(item.expires) {
			delete(s.items, id)
		}
	}
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	id := hex.EncodeToString(raw[0:4]) + "-" + hex.EncodeToString(raw[4:6]) + "-" +
		hex.EncodeToString(raw[6:8]) + "-" + hex.EncodeToString(raw[8:10]) + "-" +
		hex.EncodeToString(raw[10:16])
	s.items[id] = pendingConfirmation{
		clientID: clientID,
		actionID: actionID,
		deviceID: deviceID,
		expires:  now.Add(s.ttl),
	}
	return id
}

func (s *confirmationStore) Consume(id, clientID, actionID, deviceID string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[id]
	delete(s.items, id)
	if !ok || now.After(item.expires) {
		return false
	}
	return item.clientID == clientID && item.actionID == actionID && item.deviceID == deviceID
}

// --- idempotency (in-memory, TTL) ---

type idemEntry struct {
	fingerprint string
	status      int
	body        []byte
	done        bool
	at          time.Time
}

type idempotencyStore struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]*idemEntry
}

func newIdempotencyStore(ttl time.Duration) *idempotencyStore {
	return &idempotencyStore{ttl: ttl, entries: map[string]*idemEntry{}}
}

// Begin returns (previous, found, inFlight). If not found, it reserves the id.
func (s *idempotencyStore) Begin(id, fingerprint string, now time.Time) (idemEntry, bool, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, e := range s.entries {
		if now.Sub(e.at) > s.ttl {
			delete(s.entries, k)
		}
	}
	if e, ok := s.entries[id]; ok {
		return *e, true, !e.done
	}
	s.entries[id] = &idemEntry{fingerprint: fingerprint, at: now}
	return idemEntry{}, false, false
}

func (s *idempotencyStore) Finish(id string, status int, body []byte, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.entries[id]; ok {
		e.status, e.body, e.done, e.at = status, body, true, now
	}
}
